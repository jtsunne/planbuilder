package progress

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var fixedTime = time.Date(2026, 3, 26, 14, 30, 0, 0, time.UTC)

func fixedClock() time.Time {
	return fixedTime
}

func newTestProgress(t *testing.T, desc string) (*Progress, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "progress")
	p, err := newWithClock(dir, desc, fixedClock)
	require.NoError(t, err)
	return p, dir
}

func readProgressFile(t *testing.T, p *Progress) string {
	t.Helper()
	require.NoError(t, p.Close())
	data, err := os.ReadFile(p.Path())
	require.NoError(t, err)
	return string(data)
}

func TestNew_CreatesDirectoryAndFile(t *testing.T) {
	p, dir := newTestProgress(t, "test plan")
	defer p.Close()

	assert.DirExists(t, dir)
	assert.FileExists(t, p.Path())
	assert.Contains(t, p.Path(), "progress-2026-03-26-test-plan.txt")
}

func TestNew_WritesHeader(t *testing.T) {
	p, _ := newTestProgress(t, "my cool plan")
	content := readProgressFile(t, p)

	assert.Contains(t, content, "=== PlanBuilder session started at 2026-03-26 14:30:00 ===")
	assert.Contains(t, content, "Plan: my cool plan")
}

func TestNew_ErrorOnInvalidDir(t *testing.T) {
	_, err := New("/dev/null/impossible", "test")
	assert.Error(t, err)
}

func TestLogMessage(t *testing.T) {
	p, _ := newTestProgress(t, "test")
	p.LogMessage("step %d: %s", 1, "starting")
	content := readProgressFile(t, p)

	assert.Contains(t, content, "[14:30:00] step 1: starting")
}

func TestLogQuestion(t *testing.T) {
	p, _ := newTestProgress(t, "test")
	p.LogQuestion("Which database?", []string{"PostgreSQL", "MySQL", "SQLite"})
	content := readProgressFile(t, p)

	assert.Contains(t, content, "[14:30:00] QUESTION: Which database?")
	assert.Contains(t, content, "  1. PostgreSQL")
	assert.Contains(t, content, "  2. MySQL")
	assert.Contains(t, content, "  3. SQLite")
}

func TestLogQuestion_EmptyOptions(t *testing.T) {
	p, _ := newTestProgress(t, "test")
	p.LogQuestion("What next?", nil)
	content := readProgressFile(t, p)

	assert.Contains(t, content, "QUESTION: What next?")
	assert.NotContains(t, content, "  1.")
}

func TestLogAnswer(t *testing.T) {
	p, _ := newTestProgress(t, "test")
	p.LogAnswer("PostgreSQL")
	content := readProgressFile(t, p)

	assert.Contains(t, content, "[14:30:00] ANSWER: PostgreSQL")
}

func TestLogDraftReview(t *testing.T) {
	tests := []struct {
		name     string
		action   string
		feedback string
		wantFB   bool
	}{
		{"accept", "accept", "", false},
		{"revise with feedback", "revise", "add more detail to step 3", true},
		{"reject", "reject", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, _ := newTestProgress(t, "test")
			p.LogDraftReview(tt.action, tt.feedback)
			content := readProgressFile(t, p)

			assert.Contains(t, content, "DRAFT REVIEW: "+tt.action)
			if tt.wantFB {
				assert.Contains(t, content, "Feedback: "+tt.feedback)
			}
		})
	}
}

func TestLogVerification(t *testing.T) {
	p, _ := newTestProgress(t, "test")
	findings := "Issue 1: missing dependency\nIssue 2: ambiguous step"
	p.LogVerification(2, findings)
	content := readProgressFile(t, p)

	assert.Contains(t, content, "VERIFICATION (iteration 2):")
	assert.Contains(t, content, "  Issue 1: missing dependency")
	assert.Contains(t, content, "  Issue 2: ambiguous step")
}

func TestLogVerification_SingleLine(t *testing.T) {
	p, _ := newTestProgress(t, "test")
	p.LogVerification(1, "no issues found")
	content := readProgressFile(t, p)

	assert.Contains(t, content, "VERIFICATION (iteration 1):")
	assert.Contains(t, content, "  no issues found")
}

func TestClose_WritesFooter(t *testing.T) {
	p, _ := newTestProgress(t, "test")
	content := readProgressFile(t, p)

	assert.Contains(t, content, "=== Session completed at 2026-03-26 14:30:00")
	assert.Contains(t, content, "elapsed: 0s")
}

func TestPath(t *testing.T) {
	p, dir := newTestProgress(t, "test")
	defer p.Close()

	assert.Equal(t, filepath.Join(dir, "progress-2026-03-26-test.txt"), p.Path())
}

func TestFullSession(t *testing.T) {
	p, _ := newTestProgress(t, "build auth system")

	p.LogMessage("starting plan creation")
	p.LogQuestion("Which auth provider?", []string{"OAuth2", "SAML"})
	p.LogAnswer("OAuth2")
	p.LogDraftReview("revise", "add rate limiting section")
	p.LogVerification(1, "missing error handling steps")
	p.LogVerification(2, "no issues found")

	content := readProgressFile(t, p)

	lines := strings.Split(content, "\n")
	assert.True(t, len(lines) > 10, "expected multiple log lines, got %d", len(lines))
	assert.Contains(t, content, "starting plan creation")
	assert.Contains(t, content, "QUESTION: Which auth provider?")
	assert.Contains(t, content, "ANSWER: OAuth2")
	assert.Contains(t, content, "DRAFT REVIEW: revise")
	assert.Contains(t, content, "VERIFICATION (iteration 1)")
	assert.Contains(t, content, "VERIFICATION (iteration 2)")
	assert.Contains(t, content, "Session completed")
}
