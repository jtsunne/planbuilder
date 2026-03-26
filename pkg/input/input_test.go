package input

import (
	"bufio"
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestInput(stdin string, useFzf bool, fzfResult string) *TerminalInput {
	var out strings.Builder
	t := &TerminalInput{
		in:  bufio.NewReader(strings.NewReader(stdin)),
		out: &out,
		hasFzf: func() bool {
			return useFzf
		},
		runFzf: func(_ context.Context, options []string) (string, error) {
			return fzfResult, nil
		},
		getEditor: func() string { return "cat" },
		runEditor: func(path string) error { return nil },
	}
	return t
}

func outputOf(t *TerminalInput) string {
	return t.out.(*strings.Builder).String()
}

func TestAskQuestion_NumberedFallback(t *testing.T) {
	tests := []struct {
		name     string
		options  []string
		stdin    string
		want     string
		wantErr  bool
	}{
		{
			name:    "select first option",
			options: []string{"Option A", "Option B"},
			stdin:   "1\n",
			want:    "Option A",
		},
		{
			name:    "select second option",
			options: []string{"Option A", "Option B"},
			stdin:   "2\n",
			want:    "Option B",
		},
		{
			name:    "select other and type answer",
			options: []string{"Option A"},
			stdin:   "2\nmy custom answer\n",
			want:    "my custom answer",
		},
		{
			name:    "invalid selection",
			options: []string{"Option A"},
			stdin:   "99\n",
			wantErr: true,
		},
		{
			name:    "non-numeric selection",
			options: []string{"Option A"},
			stdin:   "abc\n",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ti := newTestInput(tt.stdin, false, "")
			result, err := ti.AskQuestion(context.Background(), "Pick one", tt.options)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, result)
		})
	}
}

func TestAskQuestion_FzfPath(t *testing.T) {
	ti := newTestInput("", true, "Option B")
	result, err := ti.AskQuestion(context.Background(), "Pick one", []string{"Option A", "Option B"})
	require.NoError(t, err)
	assert.Equal(t, "Option B", result)
}

func TestAskQuestion_FzfOther(t *testing.T) {
	ti := newTestInput("my typed answer\n", true, "Other (type your own answer)")
	result, err := ti.AskQuestion(context.Background(), "Pick one", []string{"A"})
	require.NoError(t, err)
	assert.Equal(t, "my typed answer", result)
}

func TestAskQuestion_DisplaysQuestion(t *testing.T) {
	ti := newTestInput("1\n", false, "")
	_, err := ti.AskQuestion(context.Background(), "What color?", []string{"Red"})
	require.NoError(t, err)
	assert.Contains(t, outputOf(ti), "What color?")
}

func TestAskQuestion_OtherAppended(t *testing.T) {
	ti := newTestInput("2\nfoo\n", false, "")
	_, err := ti.AskQuestion(context.Background(), "Pick", []string{"A"})
	require.NoError(t, err)
	output := outputOf(ti)
	assert.Contains(t, output, "Other (type your own answer)")
}

func TestAskDraftReview_Accept(t *testing.T) {
	tests := []struct {
		name      string
		useFzf    bool
		fzfResult string
		stdin     string
		wantAction ReviewAction
	}{
		{
			name:       "accept via fzf",
			useFzf:     true,
			fzfResult:  "Accept - use this plan as-is",
			wantAction: ReviewAccept,
		},
		{
			name:       "accept via numbered",
			useFzf:     false,
			stdin:      "1\n",
			wantAction: ReviewAccept,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ti := newTestInput(tt.stdin, tt.useFzf, tt.fzfResult)
			result, err := ti.AskDraftReview(context.Background(), "# Plan\nSome content")
			require.NoError(t, err)
			assert.Equal(t, tt.wantAction, result.Action)
			assert.Empty(t, result.Feedback)
		})
	}
}

func TestAskDraftReview_Revise(t *testing.T) {
	ti := newTestInput("2\nplease add more detail\n", false, "")
	result, err := ti.AskDraftReview(context.Background(), "# Plan")
	require.NoError(t, err)
	assert.Equal(t, ReviewRevise, result.Action)
	assert.Equal(t, "please add more detail", result.Feedback)
}

func TestAskDraftReview_Reject(t *testing.T) {
	ti := newTestInput("4\n", false, "")
	result, err := ti.AskDraftReview(context.Background(), "# Plan")
	require.NoError(t, err)
	assert.Equal(t, ReviewReject, result.Action)
}

func TestAskDraftReview_Interactive_NoChanges(t *testing.T) {
	ti := newTestInput("3\n", false, "")
	// runEditor is a no-op, so file stays unchanged
	result, err := ti.AskDraftReview(context.Background(), "# Plan")
	require.NoError(t, err)
	assert.Equal(t, ReviewInteractive, result.Action)
	assert.Equal(t, "No changes made during interactive review.", result.Feedback)
}

func TestAskDraftReview_DisplaysPlan(t *testing.T) {
	ti := newTestInput("1\n", false, "")
	_, err := ti.AskDraftReview(context.Background(), "# My Plan Content")
	require.NoError(t, err)
	assert.Contains(t, outputOf(ti), "# My Plan Content")
	assert.Contains(t, outputOf(ti), "--- Plan Draft ---")
	assert.Contains(t, outputOf(ti), "--- End Draft ---")
}

func TestComputeDiffFeedback(t *testing.T) {
	tests := []struct {
		name     string
		original string
		edited   string
		wantAdd  string
		wantRm   string
	}{
		{
			name:     "line added",
			original: "line1\nline2",
			edited:   "line1\nline2\nline3",
			wantAdd:  "Added: line3",
		},
		{
			name:     "line removed",
			original: "line1\nline2\nline3",
			edited:   "line1\nline3",
			wantRm:   "Removed: line2",
		},
		{
			name:     "line changed",
			original: "old line",
			edited:   "new line",
			wantAdd:  "Added: new line",
			wantRm:   "Removed: old line",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := computeDiffFeedback(tt.original, tt.edited)
			assert.Contains(t, result, "Changes from interactive review:")
			if tt.wantAdd != "" {
				assert.Contains(t, result, tt.wantAdd)
			}
			if tt.wantRm != "" {
				assert.Contains(t, result, tt.wantRm)
			}
		})
	}
}

func TestComputeDiffFeedback_Reordering(t *testing.T) {
	original := "line1\nline2\nline3"
	edited := "line3\nline1\nline2"
	result := computeDiffFeedback(original, edited)
	// Reordering should be detected: line3 moved before line1
	assert.Contains(t, result, "Added: line3")
}

func TestComputeDiffFeedback_DuplicateLines(t *testing.T) {
	original := "header\nitem\nitem\nfooter"
	edited := "header\nitem\nnew-item\nfooter"
	result := computeDiffFeedback(original, edited)
	// One "item" removed, "new-item" added
	assert.Contains(t, result, "Removed: item")
	assert.Contains(t, result, "Added: new-item")
}

func TestNumberedSelection_InvalidRange(t *testing.T) {
	ti := newTestInput("0\n", false, "")
	_, err := ti.numberedSelection([]string{"A", "B"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid selection")
}

func TestReviewAction_Values(t *testing.T) {
	assert.Equal(t, ReviewAction("accept"), ReviewAccept)
	assert.Equal(t, ReviewAction("revise"), ReviewRevise)
	assert.Equal(t, ReviewAction("interactive"), ReviewInteractive)
	assert.Equal(t, ReviewAction("reject"), ReviewReject)
}

func TestDefaultGetEditor(t *testing.T) {
	t.Run("returns EDITOR env var when set", func(t *testing.T) {
		t.Setenv("EDITOR", "nano")
		assert.Equal(t, "nano", defaultGetEditor())
	})

	t.Run("falls back to vi when EDITOR unset", func(t *testing.T) {
		t.Setenv("EDITOR", "")
		assert.Equal(t, "vi", defaultGetEditor())
	})
}
