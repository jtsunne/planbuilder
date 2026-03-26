package processor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jtsunne/planbuilder/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildCreatePlanPrompt(t *testing.T) {
	cfg := &config.Config{OutputDir: "docs/plans"}

	t.Run("replaces all variables", func(t *testing.T) {
		result, err := buildCreatePlanPrompt(cfg, "", "build a REST API", "/tmp/progress.log")
		require.NoError(t, err)
		assert.Contains(t, result, "build a REST API")
		assert.Contains(t, result, "/tmp/progress.log")
		assert.Contains(t, result, "docs/plans")
		assert.NotContains(t, result, "{{PLAN_DESCRIPTION}}")
		assert.NotContains(t, result, "{{PROGRESS_FILE}}")
		assert.NotContains(t, result, "{{OUTPUT_DIR}}")
	})

	t.Run("loads from custom config dir", func(t *testing.T) {
		dir := t.TempDir()
		promptDir := filepath.Join(dir, "prompts")
		require.NoError(t, os.MkdirAll(promptDir, 0o755))
		require.NoError(t, os.WriteFile(
			filepath.Join(promptDir, "create_plan.txt"),
			[]byte("Custom: {{PLAN_DESCRIPTION}} out={{OUTPUT_DIR}}"),
			0o644,
		))

		result, err := buildCreatePlanPrompt(cfg, dir, "my task", "/tmp/p.log")
		require.NoError(t, err)
		assert.Equal(t, "Custom: my task out=docs/plans", result)
	})

	t.Run("falls back to embedded when custom dir has no prompts", func(t *testing.T) {
		dir := t.TempDir()
		result, err := buildCreatePlanPrompt(cfg, dir, "test", "/tmp/p.log")
		require.NoError(t, err)
		assert.Contains(t, result, "test")
	})
}

func TestBuildVerifyPlanPrompt(t *testing.T) {
	cfg := &config.Config{}

	t.Run("injects plan content", func(t *testing.T) {
		plan := "# My Plan\n## Task 1\n- [ ] do something"
		result, err := buildVerifyPlanPrompt(cfg, "", plan)
		require.NoError(t, err)
		assert.Contains(t, result, plan)
		assert.NotContains(t, result, "{{PLAN_CONTENT}}")
	})

	t.Run("loads custom verify prompt", func(t *testing.T) {
		dir := t.TempDir()
		promptDir := filepath.Join(dir, "prompts")
		require.NoError(t, os.MkdirAll(promptDir, 0o755))
		require.NoError(t, os.WriteFile(
			filepath.Join(promptDir, "verify_plan.txt"),
			[]byte("Review this: {{PLAN_CONTENT}}"),
			0o644,
		))

		result, err := buildVerifyPlanPrompt(cfg, dir, "some plan")
		require.NoError(t, err)
		assert.Equal(t, "Review this: some plan", result)
	})
}

func TestBuildFixPlanPrompt(t *testing.T) {
	cfg := &config.Config{}

	t.Run("injects plan and findings", func(t *testing.T) {
		plan := "# Plan\n- [ ] step 1"
		findings := "ISSUE: Missing error handling\nSEVERITY: high"
		result, err := buildFixPlanPrompt(cfg, "", plan, findings)
		require.NoError(t, err)
		assert.Contains(t, result, plan)
		assert.Contains(t, result, findings)
		assert.NotContains(t, result, "{{PLAN_CONTENT}}")
		assert.NotContains(t, result, "{{CODEX_FINDINGS}}")
	})

	t.Run("loads custom fix prompt", func(t *testing.T) {
		dir := t.TempDir()
		promptDir := filepath.Join(dir, "prompts")
		require.NoError(t, os.MkdirAll(promptDir, 0o755))
		require.NoError(t, os.WriteFile(
			filepath.Join(promptDir, "fix_plan.txt"),
			[]byte("Fix: {{PLAN_CONTENT}} because: {{CODEX_FINDINGS}}"),
			0o644,
		))

		result, err := buildFixPlanPrompt(cfg, dir, "the plan", "the findings")
		require.NoError(t, err)
		assert.Equal(t, "Fix: the plan because: the findings", result)
	})
}

func TestPrependRevisionFeedback(t *testing.T) {
	tests := []struct {
		name     string
		prompt   string
		feedback string
		want     string
	}{
		{
			name:     "empty feedback returns prompt unchanged",
			prompt:   "original prompt",
			feedback: "",
			want:     "original prompt",
		},
		{
			name:     "prepends feedback to prompt",
			prompt:   "original prompt",
			feedback: "please add more detail to task 3",
			want:     "USER REVISION FEEDBACK:\nplease add more detail to task 3\n\noriginal prompt",
		},
		{
			name:     "multiline feedback",
			prompt:   "do the thing",
			feedback: "line one\nline two",
			want:     "USER REVISION FEEDBACK:\nline one\nline two\n\ndo the thing",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := prependRevisionFeedback(tt.prompt, tt.feedback)
			assert.Equal(t, tt.want, got)
		})
	}
}
