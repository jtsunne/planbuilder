package processor

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jtsunne/planbuilder/pkg/config"
	"github.com/jtsunne/planbuilder/pkg/executor"
	"github.com/jtsunne/planbuilder/pkg/input"
	"github.com/jtsunne/planbuilder/pkg/progress"
	"github.com/jtsunne/planbuilder/pkg/status"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockExecutor implements executor.Executor for testing.
type mockExecutor struct {
	results []*executor.Result
	errors  []error
	calls   []string
	idx     int
}

func (m *mockExecutor) Run(_ context.Context, prompt string) (*executor.Result, error) {
	m.calls = append(m.calls, prompt)
	i := m.idx
	if i >= len(m.results) {
		return &executor.Result{}, fmt.Errorf("unexpected call %d", i)
	}
	m.idx++
	return m.results[i], m.errors[i]
}

// mockInput implements input.Collector for testing.
type mockInput struct {
	questionAnswers []string
	reviewResults   []*input.ReviewResult
	questionIdx     int
	reviewIdx       int
}

func (m *mockInput) AskQuestion(_ context.Context, _ string, _ []string) (string, error) {
	if m.questionIdx >= len(m.questionAnswers) {
		return "", fmt.Errorf("unexpected question call")
	}
	ans := m.questionAnswers[m.questionIdx]
	m.questionIdx++
	return ans, nil
}

func (m *mockInput) AskDraftReview(_ context.Context, _ string) (*input.ReviewResult, error) {
	if m.reviewIdx >= len(m.reviewResults) {
		return nil, fmt.Errorf("unexpected review call")
	}
	r := m.reviewResults[m.reviewIdx]
	m.reviewIdx++
	return r, nil
}

func newTestRunner(t *testing.T, claude *mockExecutor, codex *mockExecutor, inp *mockInput) *Runner {
	t.Helper()
	dir := t.TempDir()
	progressDir := filepath.Join(dir, "progress")
	outputDir := filepath.Join(dir, "output")

	// Create a minimal config directory with embedded prompt files
	configDir := filepath.Join(dir, "config")
	promptsDir := filepath.Join(configDir, "prompts")
	require.NoError(t, os.MkdirAll(promptsDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(promptsDir, "create_plan.txt"),
		[]byte("Create: {{PLAN_DESCRIPTION}} output={{OUTPUT_DIR}} progress={{PROGRESS_FILE}}"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(promptsDir, "verify_plan.txt"),
		[]byte("Verify: {{PLAN_CONTENT}}"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(promptsDir, "fix_plan.txt"),
		[]byte("Fix: {{PLAN_CONTENT}} findings={{CODEX_FINDINGS}}"), 0o644))

	p, err := progress.New(progressDir, "test plan")
	require.NoError(t, err)
	t.Cleanup(func() { p.Close() })

	return &Runner{
		Claude:      claude,
		Codex:       codex,
		Input:       inp,
		Progress:    p,
		Description: "test plan",
		ConfigDir:   configDir,
		Config: &config.Config{
			MaxIterations:       10,
			MaxVerifyIterations: 5,
			OutputDir:           outputDir,
			IterationDelay:      0,
		},
		sleep: func(d time.Duration) {},
	}
}

func TestRunnerCreationLoop_AcceptDraft(t *testing.T) {
	claude := &mockExecutor{
		results: []*executor.Result{
			{Signal: status.PlanDraft, PlanDraftContent: "# My Plan\nStep 1"},
		},
		errors: []error{nil},
	}
	codex := &mockExecutor{
		results: []*executor.Result{
			{Output: "No issues found. The plan looks good."},
		},
		errors: []error{nil},
	}
	inp := &mockInput{
		reviewResults: []*input.ReviewResult{
			{Action: input.ReviewAccept},
		},
	}

	r := newTestRunner(t, claude, codex, inp)
	path, err := r.Run(context.Background())
	require.NoError(t, err)
	assert.FileExists(t, path)

	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "# My Plan\nStep 1", string(content))
}

func TestRunnerCreationLoop_QuestionThenDraft(t *testing.T) {
	claude := &mockExecutor{
		results: []*executor.Result{
			{
				Signal: status.Question,
				QuestionPayload: &executor.QuestionData{
					Question: "What framework?",
					Options:  []string{"React", "Vue"},
				},
			},
			{Signal: status.PlanDraft, PlanDraftContent: "# Plan v2"},
		},
		errors: []error{nil, nil},
	}
	codex := &mockExecutor{
		results: []*executor.Result{
			{Output: "no issues detected"},
		},
		errors: []error{nil},
	}
	inp := &mockInput{
		questionAnswers: []string{"React"},
		reviewResults: []*input.ReviewResult{
			{Action: input.ReviewAccept},
		},
	}

	r := newTestRunner(t, claude, codex, inp)
	path, err := r.Run(context.Background())
	require.NoError(t, err)
	assert.FileExists(t, path)
	assert.Equal(t, 2, len(claude.calls))
	// Verify that the user's answer was fed back to Claude
	assert.Contains(t, claude.calls[1], "USER REVISION FEEDBACK")
	assert.Contains(t, claude.calls[1], "React")
}

func TestRunnerCreationLoop_ReviseDraft(t *testing.T) {
	claude := &mockExecutor{
		results: []*executor.Result{
			{Signal: status.PlanDraft, PlanDraftContent: "# Draft 1"},
			{Signal: status.PlanDraft, PlanDraftContent: "# Draft 2 revised"},
		},
		errors: []error{nil, nil},
	}
	codex := &mockExecutor{
		results: []*executor.Result{
			{Output: "no issues found"},
		},
		errors: []error{nil},
	}
	inp := &mockInput{
		reviewResults: []*input.ReviewResult{
			{Action: input.ReviewRevise, Feedback: "add more detail"},
			{Action: input.ReviewAccept},
		},
	}

	r := newTestRunner(t, claude, codex, inp)
	path, err := r.Run(context.Background())
	require.NoError(t, err)
	assert.FileExists(t, path)
	// Second prompt should include revision feedback
	assert.Contains(t, claude.calls[1], "USER REVISION FEEDBACK")
	assert.Contains(t, claude.calls[1], "add more detail")
}

func TestRunnerCreationLoop_RejectThenAccept(t *testing.T) {
	claude := &mockExecutor{
		results: []*executor.Result{
			{Signal: status.PlanDraft, PlanDraftContent: "# Bad Plan"},
			{Signal: status.PlanDraft, PlanDraftContent: "# Good Plan"},
		},
		errors: []error{nil, nil},
	}
	codex := &mockExecutor{
		results: []*executor.Result{
			{Output: "no problems found"},
		},
		errors: []error{nil},
	}
	inp := &mockInput{
		reviewResults: []*input.ReviewResult{
			{Action: input.ReviewReject},
			{Action: input.ReviewAccept},
		},
	}

	r := newTestRunner(t, claude, codex, inp)
	path, err := r.Run(context.Background())
	require.NoError(t, err)

	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "# Good Plan", string(content))
}

func TestRunnerCreationLoop_PlanReady(t *testing.T) {
	claude := &mockExecutor{
		results: []*executor.Result{
			{Signal: status.PlanReady, PlanDraftContent: "# Ready Plan"},
		},
		errors: []error{nil},
	}
	codex := &mockExecutor{
		results: []*executor.Result{
			{Output: "no issues found"},
		},
		errors: []error{nil},
	}
	inp := &mockInput{}

	r := newTestRunner(t, claude, codex, inp)
	path, err := r.Run(context.Background())
	require.NoError(t, err)
	assert.FileExists(t, path)
}

func TestRunnerCreationLoop_FailedSignal(t *testing.T) {
	claude := &mockExecutor{
		results: []*executor.Result{
			{Signal: status.Failed},
		},
		errors: []error{nil},
	}
	inp := &mockInput{}

	r := newTestRunner(t, claude, &mockExecutor{}, inp)
	_, err := r.Run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failure")
}

func TestRunnerCreationLoop_MaxIterations(t *testing.T) {
	results := make([]*executor.Result, 3)
	errors := make([]error, 3)
	for i := range results {
		results[i] = &executor.Result{}
		errors[i] = nil
	}
	claude := &mockExecutor{results: results, errors: errors}
	inp := &mockInput{}

	r := newTestRunner(t, claude, &mockExecutor{}, inp)
	r.Config.MaxIterations = 3
	_, err := r.Run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "max creation iterations")
}

func TestRunnerCreationLoop_ClaudeError(t *testing.T) {
	claude := &mockExecutor{
		results: []*executor.Result{{}},
		errors:  []error{fmt.Errorf("connection refused")},
	}
	inp := &mockInput{}

	r := newTestRunner(t, claude, &mockExecutor{}, inp)
	_, err := r.Run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "connection refused")
}

func TestRunnerVerificationLoop_IssuesFixed(t *testing.T) {
	claude := &mockExecutor{
		results: []*executor.Result{
			{Signal: status.PlanDraft, PlanDraftContent: "# Plan v1"},
			// fix response after codex finds issues
			{Signal: status.PlanDraft, PlanDraftContent: "# Plan v2 fixed"},
		},
		errors: []error{nil, nil},
	}
	codex := &mockExecutor{
		results: []*executor.Result{
			{Output: "Issue 1: missing error handling\nIssue 2: ambiguous step 3"},
			{Output: "no issues found"},
		},
		errors: []error{nil, nil},
	}
	inp := &mockInput{
		reviewResults: []*input.ReviewResult{
			{Action: input.ReviewAccept},
		},
	}

	r := newTestRunner(t, claude, codex, inp)
	path, err := r.Run(context.Background())
	require.NoError(t, err)

	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "# Plan v2 fixed", string(content))
}

func TestRunnerVerificationLoop_MaxIterations(t *testing.T) {
	claude := &mockExecutor{
		results: []*executor.Result{
			{Signal: status.PlanDraft, PlanDraftContent: "# Plan"},
			// fix attempts
			{Signal: status.PlanDraft, PlanDraftContent: "# Plan fix 1"},
			{Signal: status.PlanDraft, PlanDraftContent: "# Plan fix 2"},
		},
		errors: []error{nil, nil, nil},
	}
	codex := &mockExecutor{
		results: []*executor.Result{
			{Output: "issue found"},
			{Output: "still has issues"},
		},
		errors: []error{nil, nil},
	}
	inp := &mockInput{
		reviewResults: []*input.ReviewResult{
			{Action: input.ReviewAccept},
		},
	}

	r := newTestRunner(t, claude, codex, inp)
	r.Config.MaxVerifyIterations = 2

	_, err := r.Run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "verification failed after 2 iterations")
	assert.Contains(t, err.Error(), "still has issues")
}

func TestRunnerVerificationLoop_FixPassFailed(t *testing.T) {
	claude := &mockExecutor{
		results: []*executor.Result{
			{Signal: status.PlanDraft, PlanDraftContent: "# Plan v1"},
			// fix response returns FAILED signal
			{Signal: status.Failed},
		},
		errors: []error{nil, nil},
	}
	codex := &mockExecutor{
		results: []*executor.Result{
			{Output: "Issue 1: missing error handling"},
		},
		errors: []error{nil},
	}
	inp := &mockInput{
		reviewResults: []*input.ReviewResult{
			{Action: input.ReviewAccept},
		},
	}

	r := newTestRunner(t, claude, codex, inp)
	_, err := r.Run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "claude fix reported failure")
}

func TestRunnerVerificationLoop_FixPassEmptyContent(t *testing.T) {
	claude := &mockExecutor{
		results: []*executor.Result{
			{Signal: status.PlanDraft, PlanDraftContent: "# Plan v1"},
			// first fix response returns no plan content
			{Signal: "", PlanDraftContent: ""},
			// second fix response succeeds
			{Signal: status.PlanDraft, PlanDraftContent: "# Plan v1 fixed"},
		},
		errors: []error{nil, nil, nil},
	}
	codex := &mockExecutor{
		results: []*executor.Result{
			{Output: "Issue 1: missing step"},
			// re-verifies same plan after failed fix
			{Output: "Issue 1: missing step"},
			// verifies the fixed plan
			{Output: "no issues found"},
		},
		errors: []error{nil, nil, nil},
	}
	inp := &mockInput{
		reviewResults: []*input.ReviewResult{
			{Action: input.ReviewAccept},
		},
	}

	r := newTestRunner(t, claude, codex, inp)
	path, err := r.Run(context.Background())
	require.NoError(t, err)
	// Should retry and use the fixed plan from the second attempt
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "# Plan v1 fixed", string(content))
	// Should have called codex 3 times (original + retry + final verification)
	assert.Equal(t, 3, len(codex.calls))
}

func TestRunnerCreationLoop_QAHistoryAccumulated(t *testing.T) {
	claude := &mockExecutor{
		results: []*executor.Result{
			{
				Signal: status.Question,
				QuestionPayload: &executor.QuestionData{
					Question: "What framework?",
					Options:  []string{"React", "Vue"},
				},
			},
			{
				Signal: status.Question,
				QuestionPayload: &executor.QuestionData{
					Question: "What database?",
					Options:  []string{"Postgres", "MySQL"},
				},
			},
			{Signal: status.PlanDraft, PlanDraftContent: "# Plan with both answers"},
		},
		errors: []error{nil, nil, nil},
	}
	codex := &mockExecutor{
		results: []*executor.Result{
			{Output: "no issues detected"},
		},
		errors: []error{nil},
	}
	inp := &mockInput{
		questionAnswers: []string{"React", "Postgres"},
		reviewResults: []*input.ReviewResult{
			{Action: input.ReviewAccept},
		},
	}

	r := newTestRunner(t, claude, codex, inp)
	_, err := r.Run(context.Background())
	require.NoError(t, err)

	// Third call should contain BOTH Q&A pairs
	assert.Contains(t, claude.calls[2], "What framework?")
	assert.Contains(t, claude.calls[2], "React")
	assert.Contains(t, claude.calls[2], "What database?")
	assert.Contains(t, claude.calls[2], "Postgres")
	assert.Contains(t, claude.calls[2], "PREVIOUS Q&A")
}

func TestRunnerCreationLoop_RevisionFeedbackPreservedAcrossQuestion(t *testing.T) {
	claude := &mockExecutor{
		results: []*executor.Result{
			// First: draft
			{Signal: status.PlanDraft, PlanDraftContent: "# Draft 1"},
			// Second: user revised, but Claude asks a question instead of revising
			{
				Signal: status.Question,
				QuestionPayload: &executor.QuestionData{
					Question: "What testing framework?",
					Options:  []string{"testify", "stdlib"},
				},
			},
			// Third: should have BOTH revision feedback AND Q&A history
			{Signal: status.PlanDraft, PlanDraftContent: "# Draft 2 revised"},
		},
		errors: []error{nil, nil, nil},
	}
	codex := &mockExecutor{
		results: []*executor.Result{
			{Output: "no issues found"},
		},
		errors: []error{nil},
	}
	inp := &mockInput{
		questionAnswers: []string{"testify"},
		reviewResults: []*input.ReviewResult{
			{Action: input.ReviewRevise, Feedback: "add error handling section"},
			{Action: input.ReviewAccept},
		},
	}

	r := newTestRunner(t, claude, codex, inp)
	path, err := r.Run(context.Background())
	require.NoError(t, err)
	assert.FileExists(t, path)

	// The third Claude call should contain BOTH the original revision feedback
	// AND the Q&A history (revision feedback must not be lost when Claude asks a question)
	assert.Contains(t, claude.calls[2], "add error handling section")
	assert.Contains(t, claude.calls[2], "What testing framework?")
	assert.Contains(t, claude.calls[2], "testify")
}

func TestRunnerGracefulShutdown(t *testing.T) {
	claude := &mockExecutor{
		results: []*executor.Result{{}},
		errors:  []error{nil},
	}

	r := newTestRunner(t, claude, &mockExecutor{}, &mockInput{})
	r.Config.MaxIterations = 1

	// Cancel context before Run starts - simulates signal handling from caller
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := r.Run(ctx)
	require.Error(t, err)
}

func TestRunnerIterationDelay(t *testing.T) {
	var sleepCalls []time.Duration
	claude := &mockExecutor{
		results: []*executor.Result{
			{}, // no signal, causes loop continue
			{Signal: status.PlanDraft, PlanDraftContent: "# Plan"},
		},
		errors: []error{nil, nil},
	}
	codex := &mockExecutor{
		results: []*executor.Result{
			{Output: "no issues found"},
		},
		errors: []error{nil},
	}
	inp := &mockInput{
		reviewResults: []*input.ReviewResult{
			{Action: input.ReviewAccept},
		},
	}

	r := newTestRunner(t, claude, codex, inp)
	r.Config.IterationDelay = 500 * time.Millisecond
	r.sleep = func(d time.Duration) {
		sleepCalls = append(sleepCalls, d)
	}

	_, err := r.Run(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, len(sleepCalls))
	assert.Equal(t, 500*time.Millisecond, sleepCalls[0])
}

func TestRunnerContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	claude := &mockExecutor{
		results: []*executor.Result{{}},
		errors:  []error{nil},
	}

	r := newTestRunner(t, claude, &mockExecutor{}, &mockInput{})
	_, err := r.Run(ctx)
	require.Error(t, err)
}

func TestRunnerInteractiveReview(t *testing.T) {
	claude := &mockExecutor{
		results: []*executor.Result{
			{Signal: status.PlanDraft, PlanDraftContent: "# Original"},
			{Signal: status.PlanDraft, PlanDraftContent: "# With edits"},
		},
		errors: []error{nil, nil},
	}
	codex := &mockExecutor{
		results: []*executor.Result{
			{Output: "no issues found"},
		},
		errors: []error{nil},
	}
	inp := &mockInput{
		reviewResults: []*input.ReviewResult{
			{Action: input.ReviewInteractive, Feedback: "Added step 3"},
			{Action: input.ReviewAccept},
		},
	}

	r := newTestRunner(t, claude, codex, inp)
	path, err := r.Run(context.Background())
	require.NoError(t, err)
	assert.FileExists(t, path)
	assert.Contains(t, claude.calls[1], "USER REVISION FEEDBACK")
}
