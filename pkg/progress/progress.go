package progress

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jtsunne/planbuilder/pkg/plan"
)

// Progress provides timestamped file-based logging for plan creation sessions.
type Progress struct {
	file    *os.File
	started time.Time
	now     func() time.Time
}

// New creates a Progress logger that writes to the given directory.
// The filename is derived from the plan description.
func New(dir, description string) (*Progress, error) {
	return newWithClock(dir, description, time.Now)
}

func newWithClock(dir, description string, clock func() time.Time) (*Progress, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create progress directory: %w", err)
	}

	now := clock()
	slug := plan.Slugify(description)
	filename := fmt.Sprintf("progress-%s-%s.txt", now.Format("2006-01-02"), slug)
	path := filepath.Join(dir, filename)

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open progress file: %w", err)
	}

	p := &Progress{
		file:    f,
		started: now,
		now:     clock,
	}

	p.writeHeader(description)
	return p, nil
}

// Path returns the path to the progress file.
func (p *Progress) Path() string {
	return p.file.Name()
}

// LogMessage writes a general timestamped log entry.
func (p *Progress) LogMessage(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	p.writeLine(fmt.Sprintf("[%s] %s", p.timestamp(), msg))
}

// LogQuestion logs a question presented to the user along with available options.
func (p *Progress) LogQuestion(question string, options []string) {
	p.writeLine(fmt.Sprintf("[%s] QUESTION: %s", p.timestamp(), question))
	for i, opt := range options {
		p.writeLine(fmt.Sprintf("  %d. %s", i+1, opt))
	}
}

// LogAnswer logs the user's answer to a question.
func (p *Progress) LogAnswer(answer string) {
	p.writeLine(fmt.Sprintf("[%s] ANSWER: %s", p.timestamp(), answer))
}

// LogDraftReview logs a draft review decision and optional feedback.
func (p *Progress) LogDraftReview(action, feedback string) {
	p.writeLine(fmt.Sprintf("[%s] DRAFT REVIEW: %s", p.timestamp(), action))
	if feedback != "" {
		p.writeLine(fmt.Sprintf("  Feedback: %s", feedback))
	}
}

// LogVerification logs codex verification results for a given iteration.
func (p *Progress) LogVerification(iteration int, findings string) {
	p.writeLine(fmt.Sprintf("[%s] VERIFICATION (iteration %d):", p.timestamp(), iteration))
	for _, line := range strings.Split(findings, "\n") {
		p.writeLine(fmt.Sprintf("  %s", line))
	}
}

// Close writes a completion footer and closes the file.
func (p *Progress) Close() error {
	elapsed := p.now().Sub(p.started)
	p.writeLine("")
	p.writeLine(fmt.Sprintf("=== Session completed at %s (elapsed: %s) ===",
		p.now().Format("2006-01-02 15:04:05"), elapsed.Round(time.Second)))
	return p.file.Close()
}

func (p *Progress) writeHeader(description string) {
	p.writeLine(fmt.Sprintf("=== PlanBuilder session started at %s ===", p.started.Format("2006-01-02 15:04:05")))
	p.writeLine(fmt.Sprintf("Plan: %s", description))
	p.writeLine("")
}

func (p *Progress) writeLine(line string) {
	fmt.Fprintln(p.file, line)
}

func (p *Progress) timestamp() string {
	return p.now().Format("15:04:05")
}

