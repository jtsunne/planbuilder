package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/jtsunne/planbuilder/pkg/status"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewClaudeExecutor(t *testing.T) {
	tests := []struct {
		name      string
		command   string
		extraArgs string
		wantArgs  []string
	}{
		{
			name:      "no extra args",
			command:   "claude",
			extraArgs: "",
			wantArgs:  nil,
		},
		{
			name:      "with extra args",
			command:   "/usr/bin/claude",
			extraArgs: "--model opus --verbose",
			wantArgs:  []string{"--model", "opus", "--verbose"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := NewClaudeExecutor(tt.command, tt.extraArgs, nil)
			assert.Equal(t, tt.command, e.Command)
			assert.Equal(t, tt.wantArgs, e.Args)
			assert.Equal(t, DefaultRateLimitPatterns, e.ErrorPatterns)
		})
	}
}

// mockStreamJSON creates a stream-json line for a content_block_delta event.
func mockStreamJSON(text string) string {
	delta := map[string]string{"type": "text_delta", "text": text}
	deltaBytes, _ := json.Marshal(delta)
	event := map[string]interface{}{
		"type":  "content_block_delta",
		"index": 0,
		"delta": json.RawMessage(deltaBytes),
	}
	line, _ := json.Marshal(event)
	return string(line)
}

// mockAssistantEvent creates a stream-json line for an assistant event.
func mockAssistantEvent(text string) string {
	content := []map[string]string{{"type": "text", "text": text}}
	contentBytes, _ := json.Marshal(content)
	event := map[string]interface{}{
		"type":    "assistant",
		"content": json.RawMessage(contentBytes),
	}
	line, _ := json.Marshal(event)
	return string(line)
}

// mockResultEvent creates a stream-json line for a result event.
func mockResultEvent(text string) string {
	result := map[string]string{"text": text}
	resultBytes, _ := json.Marshal(result)
	event := map[string]interface{}{
		"type":   "result",
		"result": json.RawMessage(resultBytes),
	}
	line, _ := json.Marshal(event)
	return string(line)
}

func TestParseStreamJSON(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantOutput string
		wantSignal status.Signal
	}{
		{
			name:       "content block delta events",
			input:      mockStreamJSON("Hello ") + "\n" + mockStreamJSON("World"),
			wantOutput: "Hello World",
		},
		{
			name:       "assistant event",
			input:      mockAssistantEvent("Full message"),
			wantOutput: "Full message",
		},
		{
			name:       "result event",
			input:      mockResultEvent("Final result"),
			wantOutput: "Final result",
		},
		{
			name:       "empty lines skipped",
			input:      "\n\n" + mockStreamJSON("text") + "\n\n",
			wantOutput: "text",
		},
		{
			name:       "invalid JSON skipped",
			input:      "not json\n" + mockStreamJSON("valid"),
			wantOutput: "valid",
		},
		{
			name:       "plan ready signal",
			input:      mockStreamJSON(status.Marker(status.PlanReady)),
			wantOutput: status.Marker(status.PlanReady),
			wantSignal: status.PlanReady,
		},
		{
			name:       "failed signal",
			input:      mockStreamJSON(status.Marker(status.Failed)),
			wantOutput: status.Marker(status.Failed),
			wantSignal: status.Failed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := strings.NewReader(tt.input)
			var output strings.Builder
			result := &Result{}
			err := parseStreamJSON(r, &output, result, nil)
			require.NoError(t, err)
			assert.Equal(t, tt.wantOutput, output.String())
			assert.Equal(t, tt.wantSignal, result.Signal)
		})
	}
}

func TestParseStreamJSONWithStreaming(t *testing.T) {
	var streamBuf bytes.Buffer
	sw := &StreamWriter{W: &streamBuf}
	input := mockStreamJSON("streamed text")
	r := strings.NewReader(input)
	var output strings.Builder
	result := &Result{}

	err := parseStreamJSON(r, &output, result, sw)
	require.NoError(t, err)
	assert.Equal(t, "streamed text", streamBuf.String())
}

func TestDetectSignals(t *testing.T) {
	tests := []struct {
		name             string
		output           string
		wantSignal       status.Signal
		wantPlanDraft    string
		wantQuestionData *QuestionData
	}{
		{
			name:       "no signal",
			output:     "just regular output",
			wantSignal: "",
		},
		{
			name:       "plan ready",
			output:     "some text " + status.Marker(status.PlanReady) + " more",
			wantSignal: status.PlanReady,
		},
		{
			name:       "failed",
			output:     status.Marker(status.Failed) + " something went wrong",
			wantSignal: status.Failed,
		},
		{
			name:          "plan draft with end marker",
			output:        "prefix " + status.Marker(status.PlanDraft) + "\n# My Plan\n\nStep 1\n" + status.EndMarker() + " suffix",
			wantSignal:    status.PlanDraft,
			wantPlanDraft: "# My Plan\n\nStep 1",
		},
		{
			name:          "plan draft without end marker",
			output:        status.Marker(status.PlanDraft) + "\n# Plan content here\n",
			wantSignal:    status.PlanDraft,
			wantPlanDraft: "# Plan content here",
		},
		{
			name:       "question with valid JSON",
			output:     status.Marker(status.Question) + `{"question":"What framework?","options":["React","Vue"]}` + status.EndMarker(),
			wantSignal: status.Question,
			wantQuestionData: &QuestionData{
				Question: "What framework?",
				Options:  []string{"React", "Vue"},
			},
		},
		{
			name:       "question with invalid JSON",
			output:     status.Marker(status.Question) + "not json" + status.EndMarker(),
			wantSignal: status.Question,
		},
		{
			name:       "failed takes priority over plan ready",
			output:     status.Marker(status.Failed) + " " + status.Marker(status.PlanReady),
			wantSignal: status.Failed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := &Result{}
			detectSignals(tt.output, result)
			assert.Equal(t, tt.wantSignal, result.Signal)
			if tt.wantPlanDraft != "" {
				assert.Equal(t, tt.wantPlanDraft, result.PlanDraftContent)
			}
			if tt.wantQuestionData != nil {
				require.NotNil(t, result.QuestionPayload)
				assert.Equal(t, tt.wantQuestionData.Question, result.QuestionPayload.Question)
				assert.Equal(t, tt.wantQuestionData.Options, result.QuestionPayload.Options)
			}
		})
	}
}

// TestClaudeExecutorRun uses a helper process pattern to mock the claude binary.
func TestClaudeExecutorRun(t *testing.T) {
	tests := []struct {
		name       string
		envOutput  string
		envExit    string
		wantOutput string
		wantSignal status.Signal
		wantErr    bool
	}{
		{
			name:       "successful run with text",
			envOutput:  mockStreamJSON("Hello from Claude"),
			wantOutput: "Hello from Claude",
		},
		{
			name:       "run with plan draft signal",
			envOutput:  mockStreamJSON(status.Marker(status.PlanDraft) + "\n# Plan\n" + status.EndMarker()),
			wantOutput: status.Marker(status.PlanDraft) + "\n# Plan\n" + status.EndMarker(),
			wantSignal: status.PlanDraft,
		},
		{
			name:    "non-zero exit code",
			envExit: "1",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := &ClaudeExecutor{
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
			assert.Equal(t, tt.wantOutput, result.Output)
			assert.Equal(t, tt.wantSignal, result.Signal)
		})
	}
}

func TestClaudeExecutorRunRateLimit(t *testing.T) {
	e := &ClaudeExecutor{
		Command:       "echo",
		ErrorPatterns: DefaultRateLimitPatterns,
		commandFunc: func(ctx context.Context, name string, args ...string) *exec.Cmd {
			cs := []string{"-test.run=TestHelperProcess", "--"}
			cs = append(cs, args...)
			cmd := exec.CommandContext(ctx, os.Args[0], cs...)
			cmd.Env = []string{
				"GO_WANT_HELPER_PROCESS=1",
				fmt.Sprintf("MOCK_OUTPUT=%s", mockStreamJSON("Error: rate limit exceeded")),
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

func TestClaudeExecutorRunWithStreamWriter(t *testing.T) {
	var streamBuf bytes.Buffer
	e := &ClaudeExecutor{
		Command:       "echo",
		ErrorPatterns: DefaultRateLimitPatterns,
		Stream:        &StreamWriter{W: &streamBuf},
		commandFunc: func(ctx context.Context, name string, args ...string) *exec.Cmd {
			cs := []string{"-test.run=TestHelperProcess", "--"}
			cs = append(cs, args...)
			cmd := exec.CommandContext(ctx, os.Args[0], cs...)
			cmd.Env = []string{
				"GO_WANT_HELPER_PROCESS=1",
				fmt.Sprintf("MOCK_OUTPUT=%s", mockStreamJSON("streamed")),
			}
			return cmd
		},
	}

	result, err := e.Run(context.Background(), "prompt")
	require.NoError(t, err)
	assert.Equal(t, "streamed", result.Output)
	assert.Equal(t, "streamed", streamBuf.String())
}

// TestHelperProcess is a helper for mocking external commands.
// It is not a real test - it is invoked by the test above as a subprocess.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}

	output := os.Getenv("MOCK_OUTPUT")
	exitCode := os.Getenv("MOCK_EXIT")

	if output != "" {
		fmt.Fprintln(os.Stdout, output)
	}

	if exitCode == "1" {
		os.Exit(1)
	}
	os.Exit(0)
}
