package executor

import (
	"context"
	"fmt"
	"io"
	"regexp"

	"github.com/jtsunne/planbuilder/pkg/status"
)

// Result holds the output from an executor run.
type Result struct {
	Output           string
	Signal           status.Signal
	ExitCode         int
	QuestionPayload  *QuestionData
	PlanDraftContent string
}

// QuestionData holds a parsed QUESTION signal payload.
type QuestionData struct {
	Question string   `json:"question"`
	Options  []string `json:"options"`
}

// PatternMatchError indicates a known error pattern was detected in output.
type PatternMatchError struct {
	Pattern string
	Output  string
}

func (e *PatternMatchError) Error() string {
	return fmt.Sprintf("matched error pattern %q in output", e.Pattern)
}

// Executor runs a CLI tool with a prompt and returns the result.
type Executor interface {
	Run(ctx context.Context, prompt string) (*Result, error)
}

// matchErrorPatterns checks output against a list of regex patterns.
// Returns a PatternMatchError if any pattern matches, nil otherwise.
func matchErrorPatterns(output string, patterns []string) error {
	for _, p := range patterns {
		re, err := regexp.Compile(p)
		if err != nil {
			continue
		}
		if re.MatchString(output) {
			return &PatternMatchError{Pattern: p, Output: output}
		}
	}
	return nil
}

// StreamWriter wraps an io.Writer for streaming executor output.
// If nil, streaming output is discarded.
type StreamWriter struct {
	W io.Writer
}

func (sw *StreamWriter) write(p []byte) {
	if sw != nil && sw.W != nil {
		_, _ = sw.W.Write(p)
	}
}
