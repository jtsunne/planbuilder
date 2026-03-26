package executor

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewCodexExecutor(t *testing.T) {
	tests := []struct {
		name      string
		command   string
		extraArgs string
		wantArgs  []string
	}{
		{
			name:      "no extra args",
			command:   "codex",
			extraArgs: "",
			wantArgs:  nil,
		},
		{
			name:      "with extra args",
			command:   "/usr/local/bin/codex",
			extraArgs: "--model o3 --full-auto",
			wantArgs:  []string{"--model", "o3", "--full-auto"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := NewCodexExecutor(tt.command, tt.extraArgs)
			assert.Equal(t, tt.command, e.Command)
			assert.Equal(t, tt.wantArgs, e.Args)
			assert.Equal(t, DefaultRateLimitPatterns, e.ErrorPatterns)
		})
	}
}

func TestCodexExecutorRun(t *testing.T) {
	tests := []struct {
		name       string
		envOutput  string
		envExit    string
		wantOutput string
		wantErr    bool
	}{
		{
			name:       "successful run",
			envOutput:  "No issues found. The plan looks good.",
			wantOutput: "No issues found. The plan looks good.\n",
		},
		{
			name:       "run with findings",
			envOutput:  "Issue 1: Missing dependency\nIssue 2: Ambiguous step",
			wantOutput: "Issue 1: Missing dependency\nIssue 2: Ambiguous step\n",
		},
		{
			name:    "non-zero exit code",
			envExit: "1",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := &CodexExecutor{
				Command:       "echo",
				ErrorPatterns: DefaultRateLimitPatterns,
				commandFunc: func(ctx context.Context, name string, args ...string) *exec.Cmd {
					cs := []string{"-test.run=TestHelperProcess", "--"}
					cs = append(cs, args...)
					cmd := exec.CommandContext(ctx, os.Args[0], cs...)
					cmd.Env = []string{
						"GO_WANT_HELPER_PROCESS=1",
						fmt.Sprintf("MOCK_OUTPUT=%s", tt.envOutput),
						fmt.Sprintf("MOCK_EXIT=%s", tt.envExit),
					}
					return cmd
				},
			}

			result, err := e.Run(context.Background(), "test prompt")
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Contains(t, result.Output, strings.TrimSpace(tt.wantOutput))
		})
	}
}

func TestCodexExecutorRunRateLimit(t *testing.T) {
	e := &CodexExecutor{
		Command:       "echo",
		ErrorPatterns: DefaultRateLimitPatterns,
		commandFunc: func(ctx context.Context, name string, args ...string) *exec.Cmd {
			cs := []string{"-test.run=TestHelperProcess", "--"}
			cs = append(cs, args...)
			cmd := exec.CommandContext(ctx, os.Args[0], cs...)
			cmd.Env = []string{
				"GO_WANT_HELPER_PROCESS=1",
				"MOCK_OUTPUT=Error: rate limit exceeded",
			}
			return cmd
		},
	}

	result, err := e.Run(context.Background(), "prompt")
	require.Error(t, err)
	var pme *PatternMatchError
	assert.ErrorAs(t, err, &pme)
	assert.Contains(t, result.Output, "rate limit")
}

func TestCodexExecutorRunWritesPromptToTempFile(t *testing.T) {
	var capturedArgs []string
	e := &CodexExecutor{
		Command:       "echo",
		Args:          []string{"--full-auto"},
		ErrorPatterns: DefaultRateLimitPatterns,
		commandFunc: func(ctx context.Context, name string, args ...string) *exec.Cmd {
			capturedArgs = args
			cs := []string{"-test.run=TestHelperProcess", "--"}
			cs = append(cs, args...)
			cmd := exec.CommandContext(ctx, os.Args[0], cs...)
			cmd.Env = []string{
				"GO_WANT_HELPER_PROCESS=1",
				"MOCK_OUTPUT=ok",
			}
			return cmd
		},
	}

	_, err := e.Run(context.Background(), "verify this plan")
	require.NoError(t, err)

	// The last arg should be the temp file path (after --full-auto)
	require.Len(t, capturedArgs, 2)
	assert.Equal(t, "--full-auto", capturedArgs[0])
	// Temp file should have been created (and cleaned up after run)
	assert.Contains(t, capturedArgs[1], "planbuilder-codex-")
}

func TestHasIssues(t *testing.T) {
	tests := []struct {
		name   string
		output string
		want   bool
	}{
		{
			name:   "empty output",
			output: "",
			want:   false,
		},
		{
			name:   "whitespace only",
			output: "   \n\t  ",
			want:   false,
		},
		{
			name:   "no issues found",
			output: "Review complete. No issues found.",
			want:   false,
		},
		{
			name:   "no issues detected",
			output: "After thorough review, no issues detected in the plan.",
			want:   false,
		},
		{
			name:   "no problems found",
			output: "No problems found with the implementation plan.",
			want:   false,
		},
		{
			name:   "looks good with issues is not clean",
			output: "The plan looks good overall, but ISSUE: missing migration step.",
			want:   true,
		},
		{
			name:   "no concerns is not a clean verdict",
			output: "I have no concerns about this plan.",
			want:   true,
		},
		{
			name:   "no significant issues is not a clean verdict",
			output: "There are no significant issues with this plan.",
			want:   true,
		},
		{
			name:   "clean verdict with issue markers overridden",
			output: "No significant issues overall.\nISSUE: add rollback test\n  SEVERITY: low\n  SUGGESTION: add a test",
			want:   true,
		},
		{
			name:   "no issues found but has issue markers",
			output: "No issues found with most steps.\nISSUE: step 3 is ambiguous\n  SEVERITY: medium",
			want:   true,
		},
		{
			name:   "has issues",
			output: "Issue 1: Step 3 references a file that doesn't exist.\nIssue 2: Missing dependency declaration.",
			want:   true,
		},
		{
			name:   "has findings",
			output: "The plan has several problems:\n- Missing error handling\n- Incorrect file path",
			want:   true,
		},
		{
			name:   "case insensitive no issues",
			output: "NO ISSUES FOUND in the plan.",
			want:   false,
		},
		{
			name:   "underscore format no issues",
			output: "NO_ISSUES_FOUND",
			want:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, HasIssues(tt.output))
		})
	}
}
