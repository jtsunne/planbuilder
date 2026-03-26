package executor

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// noIssuesIndicators are phrases that indicate codex found no problems.
// These must only match when the output is purely a clean verdict with no
// actual issue markers present.
var noIssuesIndicators = []string{
	"no issues found",
	"no_issues_found",
	"no issues detected",
	"no problems found",
	"no problems detected",
}

// issueMarkers are patterns that indicate actual issues exist in the output,
// overriding any "no issues" preamble text.
var issueMarkers = []string{
	"issue:",
	"severity:",
	"suggestion:",
}

// CodexExecutor runs the Codex CLI to verify plans.
type CodexExecutor struct {
	Command       string
	Args          []string
	ErrorPatterns []string

	// commandFunc allows overriding command creation for tests.
	commandFunc func(ctx context.Context, name string, args ...string) *exec.Cmd
}

// NewCodexExecutor creates a CodexExecutor with the given command and extra args.
func NewCodexExecutor(command string, extraArgs string) *CodexExecutor {
	var args []string
	if extraArgs != "" {
		args = strings.Fields(extraArgs)
	}
	return &CodexExecutor{
		Command:       command,
		Args:          args,
		ErrorPatterns: DefaultRateLimitPatterns,
	}
}

// Run executes Codex CLI with the given prompt written to a temp file.
func (c *CodexExecutor) Run(ctx context.Context, prompt string) (*Result, error) {
	tmpFile, err := os.CreateTemp("", "planbuilder-codex-*.txt")
	if err != nil {
		return nil, fmt.Errorf("create temp file: %w", err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.WriteString(prompt); err != nil {
		tmpFile.Close()
		return nil, fmt.Errorf("write prompt to temp file: %w", err)
	}
	tmpFile.Close()

	args := append(append([]string{}, c.Args...), tmpFile.Name())
	cmdFunc := c.commandFunc
	if cmdFunc == nil {
		cmdFunc = exec.CommandContext
	}
	cmd := cmdFunc(ctx, c.Command, args...)

	output, runErr := cmd.CombinedOutput()
	result := &Result{
		Output: string(output),
	}

	if cmd.ProcessState != nil {
		result.ExitCode = cmd.ProcessState.ExitCode()
	}

	if patErr := matchErrorPatterns(result.Output, c.ErrorPatterns); patErr != nil {
		return result, patErr
	}

	if runErr != nil {
		return result, fmt.Errorf("codex exited with error: %w", runErr)
	}

	return result, nil
}

// HasIssues returns true if the codex output indicates problems were found.
// It first checks for explicit issue markers (ISSUE:, SEVERITY:, SUGGESTION:)
// which override any "no issues" preamble. Then checks for clean verdict phrases.
func HasIssues(output string) bool {
	output = strings.TrimSpace(output)
	if output == "" {
		return false
	}
	lower := strings.ToLower(output)

	// Explicit issue markers always mean issues exist, even if the output
	// also contains phrases like "no significant issues".
	for _, marker := range issueMarkers {
		if strings.Contains(lower, marker) {
			return true
		}
	}

	for _, indicator := range noIssuesIndicators {
		if strings.Contains(lower, indicator) {
			return false
		}
	}
	return true
}
