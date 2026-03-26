package executor

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/jtsunne/planbuilder/pkg/status"
)

// DefaultRateLimitPatterns contains common rate limit error patterns.
var DefaultRateLimitPatterns = []string{
	`(?i)rate.?limit`,
	`(?i)too many requests`,
	`(?i)429`,
}

// ClaudeExecutor runs the Claude CLI and parses stream-json output.
type ClaudeExecutor struct {
	Command       string
	Args          []string
	ErrorPatterns []string
	Stream        *StreamWriter

	// commandFunc allows overriding command creation for tests.
	commandFunc func(ctx context.Context, name string, args ...string) *exec.Cmd
}

// NewClaudeExecutor creates a ClaudeExecutor with the given command and extra args.
func NewClaudeExecutor(command string, extraArgs string, stream *StreamWriter) *ClaudeExecutor {
	var args []string
	if extraArgs != "" {
		args = strings.Fields(extraArgs)
	}
	return &ClaudeExecutor{
		Command:       command,
		Args:          args,
		ErrorPatterns: DefaultRateLimitPatterns,
		Stream:        stream,
	}
}

// Run executes Claude CLI with the given prompt via stdin, parses stream-json output,
// and returns the accumulated result with detected signals.
func (c *ClaudeExecutor) Run(ctx context.Context, prompt string) (*Result, error) {
	args := append(append([]string{}, c.Args...), "--output-format", "stream-json", "--print")
	cmdFunc := c.commandFunc
	if cmdFunc == nil {
		cmdFunc = exec.CommandContext
	}
	cmd := cmdFunc(ctx, c.Command, args...)
	cmd.Stdin = strings.NewReader(prompt)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}

	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start claude: %w", err)
	}

	result := &Result{}
	var outputBuf strings.Builder

	if err := parseStreamJSON(stdout, &outputBuf, result, c.Stream); err != nil {
		_ = cmd.Wait()
		return nil, fmt.Errorf("parse stream: %w", err)
	}

	waitErr := cmd.Wait()
	result.Output = outputBuf.String()

	if cmd.ProcessState != nil {
		result.ExitCode = cmd.ProcessState.ExitCode()
	}

	if patErr := matchErrorPatterns(result.Output, c.ErrorPatterns); patErr != nil {
		return result, patErr
	}

	if waitErr != nil {
		return result, fmt.Errorf("claude exited with error: %w (stderr: %s)", waitErr, stderrBuf.String())
	}

	return result, nil
}

// streamEvent represents a single event from Claude's stream-json output.
type streamEvent struct {
	Type    string          `json:"type"`
	Content json.RawMessage `json:"content,omitempty"`
	Delta   json.RawMessage `json:"delta,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Message json.RawMessage `json:"message,omitempty"`

	// For content_block_delta events.
	Index int `json:"index,omitempty"`
}

// textDelta represents the delta payload with text content.
type textDelta struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// resultContent represents the result event content.
type resultContent struct {
	Text string `json:"text,omitempty"`
}

// parseStreamJSON reads stream-json lines from Claude CLI output and accumulates text.
func parseStreamJSON(r io.Reader, output *strings.Builder, result *Result, stream *StreamWriter) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 1024*1024), 10*1024*1024)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		var event streamEvent
		if err := json.Unmarshal(line, &event); err != nil {
			continue
		}

		text := extractText(&event)
		if text != "" {
			output.WriteString(text)
			if stream != nil {
				stream.write([]byte(text))
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return err
	}

	detectSignals(output.String(), result)
	return nil
}

// extractText pulls text content from various stream-json event types.
func extractText(event *streamEvent) string {
	switch event.Type {
	case "content_block_delta":
		var delta textDelta
		if json.Unmarshal(event.Delta, &delta) == nil && delta.Type == "text_delta" {
			return delta.Text
		}
	case "assistant":
		if event.Content != nil {
			var blocks []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			}
			if json.Unmarshal(event.Content, &blocks) == nil {
				var sb strings.Builder
				for _, b := range blocks {
					if b.Type == "text" {
						sb.WriteString(b.Text)
					}
				}
				return sb.String()
			}
		}
	case "result":
		if event.Result != nil {
			var rc resultContent
			if json.Unmarshal(event.Result, &rc) == nil {
				return rc.Text
			}
		}
	}
	return ""
}

// detectSignals scans the accumulated output for PlanBuilder signal markers
// and populates the result accordingly.
func detectSignals(output string, result *Result) {
	endMarker := status.EndMarker()

	switch {
	case strings.Contains(output, status.Marker(status.Failed)):
		result.Signal = status.Failed

	case strings.Contains(output, status.Marker(status.PlanReady)):
		result.Signal = status.PlanReady
		start := strings.Index(output, status.Marker(status.PlanReady))
		after := start + len(status.Marker(status.PlanReady))
		content := output[after:]
		if endIdx := strings.Index(content, endMarker); endIdx >= 0 {
			content = content[:endIdx]
		}
		if trimmed := strings.TrimSpace(content); trimmed != "" {
			result.PlanDraftContent = trimmed
		}

	case strings.Contains(output, status.Marker(status.PlanDraft)):
		result.Signal = status.PlanDraft
		start := strings.Index(output, status.Marker(status.PlanDraft))
		after := start + len(status.Marker(status.PlanDraft))
		content := output[after:]
		if endIdx := strings.Index(content, endMarker); endIdx >= 0 {
			content = content[:endIdx]
		}
		result.PlanDraftContent = strings.TrimSpace(content)

	case strings.Contains(output, status.Marker(status.Question)):
		result.Signal = status.Question
		start := strings.Index(output, status.Marker(status.Question))
		after := start + len(status.Marker(status.Question))
		payload := output[after:]
		if endIdx := strings.Index(payload, endMarker); endIdx >= 0 {
			payload = payload[:endIdx]
		}
		payload = strings.TrimSpace(payload)
		var qd QuestionData
		if json.Unmarshal([]byte(payload), &qd) == nil {
			result.QuestionPayload = &qd
		}
	}
}
