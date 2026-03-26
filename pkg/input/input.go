package input

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// ReviewAction represents the user's decision when reviewing a plan draft.
type ReviewAction string

const (
	ReviewAccept      ReviewAction = "accept"
	ReviewRevise      ReviewAction = "revise"
	ReviewInteractive ReviewAction = "interactive"
	ReviewReject      ReviewAction = "reject"
)

// ReviewResult holds the outcome of a draft review.
type ReviewResult struct {
	Action   ReviewAction
	Feedback string
}

// Collector gathers user input for questions and draft reviews.
type Collector interface {
	AskQuestion(ctx context.Context, question string, options []string) (string, error)
	AskDraftReview(ctx context.Context, planContent string) (*ReviewResult, error)
}

// TerminalInput implements Collector using terminal I/O with fzf selection
// and a numbered fallback when fzf is not available.
type TerminalInput struct {
	in       *bufio.Reader
	out      io.Writer
	hasFzf   func() bool
	runFzf   func(ctx context.Context, options []string) (string, error)
	getEditor func() string
	runEditor func(path string) error
}

// New creates a TerminalInput that reads from stdin and writes to stderr.
func New() *TerminalInput {
	t := &TerminalInput{
		in:  bufio.NewReader(os.Stdin),
		out: os.Stderr,
	}
	t.hasFzf = func() bool {
		_, err := exec.LookPath("fzf")
		return err == nil
	}
	t.runFzf = t.defaultRunFzf
	t.getEditor = defaultGetEditor
	t.runEditor = func(path string) error {
		editor := t.getEditor()
		cmd := exec.Command(editor, path)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
	return t
}

// AskQuestion presents a question with options and returns the user's selection.
// Options are augmented with "Other (type your own answer)" as the last choice.
// Uses fzf if available, otherwise falls back to numbered selection.
func (t *TerminalInput) AskQuestion(ctx context.Context, question string, options []string) (string, error) {
	allOptions := make([]string, len(options))
	copy(allOptions, options)
	allOptions = append(allOptions, "Other (type your own answer)")

	fmt.Fprintf(t.out, "\n%s\n\n", question)

	var selected string
	var err error

	if t.hasFzf() {
		selected, err = t.runFzf(ctx, allOptions)
	} else {
		selected, err = t.numberedSelection(allOptions)
	}
	if err != nil {
		return "", err
	}

	if selected == "Other (type your own answer)" {
		fmt.Fprintf(t.out, "Your answer: ")
		answer, err := t.readLine()
		if err != nil {
			return "", fmt.Errorf("read answer: %w", err)
		}
		return strings.TrimSpace(answer), nil
	}

	return selected, nil
}

// AskDraftReview displays the plan content and asks the user to accept, revise,
// interactively review, or reject it.
func (t *TerminalInput) AskDraftReview(ctx context.Context, planContent string) (*ReviewResult, error) {
	fmt.Fprintf(t.out, "\n--- Plan Draft ---\n%s\n--- End Draft ---\n\n", planContent)

	options := []string{
		"Accept - use this plan as-is",
		"Revise - provide feedback for changes",
		"Interactive review - edit in $EDITOR",
		"Reject - discard and start over",
	}

	fmt.Fprintf(t.out, "Review the plan draft:\n\n")

	var selected string
	var err error

	if t.hasFzf() {
		selected, err = t.runFzf(ctx, options)
	} else {
		selected, err = t.numberedSelection(options)
	}
	if err != nil {
		return nil, err
	}

	switch {
	case strings.HasPrefix(selected, "Accept"):
		return &ReviewResult{Action: ReviewAccept}, nil

	case strings.HasPrefix(selected, "Revise"):
		fmt.Fprintf(t.out, "Revision feedback: ")
		feedback, err := t.readLine()
		if err != nil {
			return nil, fmt.Errorf("read feedback: %w", err)
		}
		return &ReviewResult{Action: ReviewRevise, Feedback: strings.TrimSpace(feedback)}, nil

	case strings.HasPrefix(selected, "Interactive"):
		feedback, err := t.interactiveReview(planContent)
		if err != nil {
			return nil, fmt.Errorf("interactive review: %w", err)
		}
		return &ReviewResult{Action: ReviewInteractive, Feedback: feedback}, nil

	case strings.HasPrefix(selected, "Reject"):
		return &ReviewResult{Action: ReviewReject}, nil

	default:
		return nil, fmt.Errorf("unexpected selection: %s", selected)
	}
}

func (t *TerminalInput) numberedSelection(options []string) (string, error) {
	for i, opt := range options {
		fmt.Fprintf(t.out, "  %d. %s\n", i+1, opt)
	}
	fmt.Fprintf(t.out, "\nSelect [1-%d]: ", len(options))

	line, err := t.readLine()
	if err != nil {
		return "", fmt.Errorf("read selection: %w", err)
	}

	num, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || num < 1 || num > len(options) {
		return "", fmt.Errorf("invalid selection: %s", strings.TrimSpace(line))
	}

	return options[num-1], nil
}

func (t *TerminalInput) defaultRunFzf(ctx context.Context, options []string) (string, error) {
	input := strings.Join(options, "\n")
	cmd := exec.CommandContext(ctx, "fzf", "--height=~40%", "--reverse", "--no-info")
	cmd.Stdin = strings.NewReader(input)
	cmd.Stderr = os.Stderr

	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("fzf selection: %w", err)
	}

	return strings.TrimSpace(string(out)), nil
}

func (t *TerminalInput) interactiveReview(planContent string) (string, error) {
	editable, err := os.CreateTemp("", "planbuilder-review-*.md")
	if err != nil {
		return "", fmt.Errorf("create temp file: %w", err)
	}
	editablePath := editable.Name()
	defer os.Remove(editablePath)

	if _, err := editable.WriteString(planContent); err != nil {
		editable.Close()
		return "", fmt.Errorf("write editable: %w", err)
	}
	editable.Close()

	if err := t.runEditor(editablePath); err != nil {
		return "", fmt.Errorf("run editor: %w", err)
	}

	edited, err := os.ReadFile(editablePath)
	if err != nil {
		return "", fmt.Errorf("read edited file: %w", err)
	}

	if string(edited) == planContent {
		return "No changes made during interactive review.", nil
	}

	return computeDiffFeedback(planContent, string(edited)), nil
}

func computeDiffFeedback(original, edited string) string {
	origLines := strings.Split(original, "\n")
	editLines := strings.Split(edited, "\n")

	var feedback strings.Builder
	feedback.WriteString("Changes from interactive review:\n\n")

	// Use a simple positional diff that handles reordering and duplicates.
	lcs := longestCommonSubsequence(origLines, editLines)

	oi, ei, li := 0, 0, 0
	for li < len(lcs) {
		// Advance past lines removed from original
		for oi < len(origLines) && origLines[oi] != lcs[li] {
			feedback.WriteString("- Removed: " + origLines[oi] + "\n")
			oi++
		}
		// Advance past lines added in edited
		for ei < len(editLines) && editLines[ei] != lcs[li] {
			feedback.WriteString("- Added: " + editLines[ei] + "\n")
			ei++
		}
		// Skip the common line
		oi++
		ei++
		li++
	}
	// Remaining removals
	for oi < len(origLines) {
		feedback.WriteString("- Removed: " + origLines[oi] + "\n")
		oi++
	}
	// Remaining additions
	for ei < len(editLines) {
		feedback.WriteString("- Added: " + editLines[ei] + "\n")
		ei++
	}

	return feedback.String()
}

// longestCommonSubsequence returns the LCS of two string slices.
func longestCommonSubsequence(a, b []string) []string {
	m, n := len(a), len(b)
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := 1; i <= m; i++ {
		for j := 1; j <= n; j++ {
			if a[i-1] == b[j-1] {
				dp[i][j] = dp[i-1][j-1] + 1
			} else if dp[i-1][j] >= dp[i][j-1] {
				dp[i][j] = dp[i-1][j]
			} else {
				dp[i][j] = dp[i][j-1]
			}
		}
	}

	result := make([]string, 0, dp[m][n])
	i, j := m, n
	for i > 0 && j > 0 {
		if a[i-1] == b[j-1] {
			result = append(result, a[i-1])
			i--
			j--
		} else if dp[i-1][j] >= dp[i][j-1] {
			i--
		} else {
			j--
		}
	}
	// Reverse
	for l, r := 0, len(result)-1; l < r; l, r = l+1, r-1 {
		result[l], result[r] = result[r], result[l]
	}
	return result
}

func (t *TerminalInput) readLine() (string, error) {
	line, err := t.in.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	return strings.TrimRight(line, "\n\r"), nil
}

func defaultGetEditor() string {
	if editor := os.Getenv("EDITOR"); editor != "" {
		return editor
	}
	return "vi"
}
