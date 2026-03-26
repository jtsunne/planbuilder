package processor

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jtsunne/planbuilder/pkg/config"
	"github.com/jtsunne/planbuilder/pkg/executor"
	"github.com/jtsunne/planbuilder/pkg/input"
	"github.com/jtsunne/planbuilder/pkg/plan"
	"github.com/jtsunne/planbuilder/pkg/progress"
	"github.com/jtsunne/planbuilder/pkg/status"
)

// Runner orchestrates the plan creation and verification loops.
type Runner struct {
	Claude    executor.Executor
	Codex     executor.Executor
	Input     input.Collector
	Progress  *progress.Progress
	Config    *config.Config
	ConfigDir string

	Description string

	// sleep is overridable for testing; defaults to time.Sleep.
	sleep func(time.Duration)
}

// Run executes the full plan creation and verification workflow.
// The caller is responsible for context cancellation on signals.
func (r *Runner) Run(ctx context.Context) (string, error) {
	r.Progress.LogMessage("Starting plan creation for: %s", r.Description)

	planContent, err := r.creationLoop(ctx)
	if err != nil {
		return "", fmt.Errorf("creation loop: %w", err)
	}

	r.Progress.LogMessage("Plan accepted, starting verification")

	verifiedContent, err := r.verificationLoop(ctx, planContent)
	if err != nil {
		return "", fmt.Errorf("verification loop: %w", err)
	}

	filename := plan.GenerateFilename(r.Description)
	path, err := plan.Write(r.Config.OutputDir, filename, verifiedContent)
	if err != nil {
		return "", fmt.Errorf("write plan: %w", err)
	}

	r.Progress.LogMessage("Plan written to %s", path)
	return path, nil
}

func (r *Runner) creationLoop(ctx context.Context) (string, error) {
	var revisionFeedback string
	var qaHistory []string

	for i := 1; i <= r.Config.MaxIterations; i++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		r.Progress.LogMessage("Creation iteration %d/%d", i, r.Config.MaxIterations)

		prompt, err := buildCreatePlanPrompt(r.Config, r.ConfigDir, r.Description, r.Progress.Path())
		if err != nil {
			return "", fmt.Errorf("build create prompt: %w", err)
		}

		// Build combined feedback: accumulated Q&A history + latest revision feedback.
		combinedFeedback := buildCombinedFeedback(qaHistory, revisionFeedback)
		if combinedFeedback != "" {
			prompt = prependRevisionFeedback(prompt, combinedFeedback)
		}

		result, err := r.Claude.Run(ctx, prompt)
		if err != nil {
			r.Progress.LogMessage("Claude error: %v", err)
			return "", fmt.Errorf("claude run: %w", err)
		}

		content, action, err := r.handleSignal(ctx, result)
		if err != nil {
			return "", err
		}

		switch action {
		case actionAccepted:
			return content, nil
		case actionRevise:
			// If this was a Q&A exchange, accumulate in history but preserve
			// any pending revision feedback (Claude didn't address it yet).
			if result.Signal == status.Question {
				qaHistory = append(qaHistory, content)
			} else {
				// Draft was produced, so any prior revision feedback was addressed.
				// Replace with the new revision feedback.
				revisionFeedback = content
			}
		case actionReject:
			r.Progress.LogMessage("Plan rejected by user, restarting")
			// Clear all accumulated context on reject since we're starting fresh.
			qaHistory = nil
			revisionFeedback = ""
		case actionContinue:
			// loop continues (e.g. after answering a question)
		case actionFailed:
			return "", fmt.Errorf("claude reported failure")
		}

		if i < r.Config.MaxIterations {
			r.doSleep()
		}
	}

	return "", fmt.Errorf("max creation iterations (%d) reached", r.Config.MaxIterations)
}

// buildCombinedFeedback merges accumulated Q&A history with any revision feedback
// into a single string for prepending to the next prompt.
func buildCombinedFeedback(qaHistory []string, revisionFeedback string) string {
	if len(qaHistory) == 0 && revisionFeedback == "" {
		return ""
	}
	var parts []string
	if len(qaHistory) > 0 {
		parts = append(parts, "PREVIOUS Q&A:")
		for _, qa := range qaHistory {
			parts = append(parts, qa)
		}
		parts = append(parts, "")
	}
	if revisionFeedback != "" {
		parts = append(parts, revisionFeedback)
	}
	return strings.Join(parts, "\n")
}

type loopAction int

const (
	actionContinue loopAction = iota
	actionAccepted
	actionRevise
	actionReject
	actionFailed
)

func (r *Runner) handleSignal(ctx context.Context, result *executor.Result) (string, loopAction, error) {
	switch result.Signal {
	case status.Question:
		return r.handleQuestion(ctx, result)

	case status.PlanDraft:
		return r.handleDraft(ctx, result)

	case status.PlanReady:
		r.Progress.LogMessage("Plan marked as ready")
		if result.PlanDraftContent == "" {
			r.Progress.LogMessage("PlanReady signal but content is empty, continuing")
			return "", actionContinue, nil
		}
		return result.PlanDraftContent, actionAccepted, nil

	case status.Failed:
		r.Progress.LogMessage("Claude reported failure")
		return "", actionFailed, nil

	default:
		r.Progress.LogMessage("No signal detected, continuing")
		return "", actionContinue, nil
	}
}

func (r *Runner) handleQuestion(ctx context.Context, result *executor.Result) (string, loopAction, error) {
	if result.QuestionPayload == nil {
		r.Progress.LogMessage("Question signal but no payload, continuing")
		return "", actionContinue, nil
	}

	q := result.QuestionPayload.Question
	opts := result.QuestionPayload.Options
	r.Progress.LogQuestion(q, opts)

	answer, err := r.Input.AskQuestion(ctx, q, opts)
	if err != nil {
		return "", 0, fmt.Errorf("ask question: %w", err)
	}

	r.Progress.LogAnswer(answer)
	feedback := fmt.Sprintf("Question: %s\nAnswer: %s", q, answer)
	return feedback, actionRevise, nil
}

func (r *Runner) handleDraft(ctx context.Context, result *executor.Result) (string, loopAction, error) {
	content := result.PlanDraftContent
	if content == "" {
		r.Progress.LogMessage("Empty plan draft, continuing")
		return "", actionContinue, nil
	}

	review, err := r.Input.AskDraftReview(ctx, content)
	if err != nil {
		return "", 0, fmt.Errorf("ask draft review: %w", err)
	}

	r.Progress.LogDraftReview(string(review.Action), review.Feedback)

	switch review.Action {
	case input.ReviewAccept:
		return content, actionAccepted, nil
	case input.ReviewRevise, input.ReviewInteractive:
		return review.Feedback, actionRevise, nil
	case input.ReviewReject:
		return "", actionReject, nil
	default:
		return "", actionContinue, nil
	}
}

func (r *Runner) verificationLoop(ctx context.Context, planContent string) (string, error) {
	var lastIssues string

	for i := 1; i <= r.Config.MaxVerifyIterations; i++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		r.Progress.LogMessage("Verification iteration %d/%d", i, r.Config.MaxVerifyIterations)

		prompt, err := buildVerifyPlanPrompt(r.Config, r.ConfigDir, planContent)
		if err != nil {
			return "", fmt.Errorf("build verify prompt: %w", err)
		}

		result, err := r.Codex.Run(ctx, prompt)
		if err != nil {
			r.Progress.LogMessage("Codex error: %v", err)
			return "", fmt.Errorf("codex run: %w", err)
		}

		r.Progress.LogVerification(i, result.Output)

		if !executor.HasIssues(result.Output) {
			r.Progress.LogMessage("Verification passed, no issues found")
			return planContent, nil
		}

		lastIssues = result.Output
		r.Progress.LogMessage("Issues found, running fix iteration")

		fixPrompt, err := buildFixPlanPrompt(r.Config, r.ConfigDir, planContent, result.Output)
		if err != nil {
			return "", fmt.Errorf("build fix prompt: %w", err)
		}

		fixResult, err := r.Claude.Run(ctx, fixPrompt)
		if err != nil {
			r.Progress.LogMessage("Claude fix error: %v", err)
			return "", fmt.Errorf("claude fix run: %w", err)
		}

		if fixResult.Signal == status.Failed {
			r.Progress.LogMessage("Claude reported failure during fix pass")
			return "", fmt.Errorf("claude fix reported failure")
		}

		if fixResult.PlanDraftContent != "" {
			planContent = fixResult.PlanDraftContent
			r.Progress.LogMessage("Plan updated from fix iteration")
		} else {
			// Fix pass returned no usable content (unexpected signal or empty response).
			// Continue the loop to retry - Claude may produce valid output on next attempt.
			r.Progress.LogMessage("Fix pass returned no plan content (signal: %s), retrying", fixResult.Signal)
		}

		if i < r.Config.MaxVerifyIterations {
			r.doSleep()
		}
	}

	if lastIssues != "" {
		r.Progress.LogMessage("Verification failed: unresolved issues after %d iterations", r.Config.MaxVerifyIterations)
		return "", fmt.Errorf("verification failed after %d iterations with unresolved issues:\n%s", r.Config.MaxVerifyIterations, lastIssues)
	}
	r.Progress.LogMessage("Verification loop ended, using last version")
	return planContent, nil
}

func (r *Runner) doSleep() {
	if r.Config.IterationDelay <= 0 {
		return
	}
	sleepFn := r.sleep
	if sleepFn == nil {
		sleepFn = time.Sleep
	}
	sleepFn(r.Config.IterationDelay)
}
