package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadEmbeddedDefaults(t *testing.T) {
	cfg, err := loadEmbeddedDefaults()
	require.NoError(t, err)

	assert.Equal(t, 10, cfg.MaxIterations)
	assert.Equal(t, 5, cfg.MaxVerifyIterations)
	assert.Equal(t, "docs/plans", cfg.OutputDir)
	assert.Equal(t, "claude", cfg.ClaudeCommand)
	assert.Equal(t, "codex", cfg.CodexCommand)
	assert.Equal(t, "", cfg.ClaudeArgs)
	assert.Equal(t, "", cfg.CodexArgs)
	assert.Equal(t, "2s", cfg.IterationDelay.String())
}

func TestParseINI(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		check   func(t *testing.T, cfg *Config)
		wantErr bool
	}{
		{
			name:  "basic key=value",
			input: "max_iterations = 20\noutput_dir = plans/",
			check: func(t *testing.T, cfg *Config) {
				assert.Equal(t, 20, cfg.MaxIterations)
				assert.Equal(t, "plans/", cfg.OutputDir)
			},
		},
		{
			name:  "comments and sections ignored",
			input: "# comment\n; another comment\n[section]\nmax_iterations = 3",
			check: func(t *testing.T, cfg *Config) {
				assert.Equal(t, 3, cfg.MaxIterations)
			},
		},
		{
			name:  "empty values skipped",
			input: "claude_command = \ncodex_command = mycodex",
			check: func(t *testing.T, cfg *Config) {
				assert.Equal(t, "", cfg.ClaudeCommand)
				assert.Equal(t, "mycodex", cfg.CodexCommand)
			},
		},
		{
			name:    "invalid integer",
			input:   "max_iterations = abc",
			wantErr: true,
		},
		{
			name:    "invalid duration",
			input:   "iteration_delay = notaduration",
			wantErr: true,
		},
		{
			name:  "iteration delay",
			input: "iteration_delay = 5s",
			check: func(t *testing.T, cfg *Config) {
				assert.Equal(t, "5s", cfg.IterationDelay.String())
			},
		},
		{
			name:  "all commands",
			input: "claude_command = /usr/bin/claude\ncodex_command = /usr/bin/codex\nclaude_args = --model opus\ncodex_args = --quiet",
			check: func(t *testing.T, cfg *Config) {
				assert.Equal(t, "/usr/bin/claude", cfg.ClaudeCommand)
				assert.Equal(t, "/usr/bin/codex", cfg.CodexCommand)
				assert.Equal(t, "--model opus", cfg.ClaudeArgs)
				assert.Equal(t, "--quiet", cfg.CodexArgs)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{}
			err := parseINI(tt.input, cfg)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			tt.check(t, cfg)
		})
	}
}

func TestMergeFromFile(t *testing.T) {
	t.Run("nonexistent file is not an error", func(t *testing.T) {
		cfg := &Config{MaxIterations: 10}
		err := mergeFromFile(cfg, "/nonexistent/path/config")
		require.NoError(t, err)
		assert.Equal(t, 10, cfg.MaxIterations)
	})

	t.Run("existing file overrides values", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "config")
		err := os.WriteFile(path, []byte("max_iterations = 25\n"), 0o644)
		require.NoError(t, err)

		cfg := &Config{MaxIterations: 10, OutputDir: "plans/"}
		err = mergeFromFile(cfg, path)
		require.NoError(t, err)
		assert.Equal(t, 25, cfg.MaxIterations)
		assert.Equal(t, "plans/", cfg.OutputDir)
	})
}

func TestApplyOverrides(t *testing.T) {
	tests := []struct {
		name      string
		overrides CLIOverrides
		check     func(t *testing.T, cfg *Config)
	}{
		{
			name:      "no overrides",
			overrides: CLIOverrides{},
			check: func(t *testing.T, cfg *Config) {
				assert.Equal(t, 10, cfg.MaxIterations)
				assert.Equal(t, "docs/plans", cfg.OutputDir)
			},
		},
		{
			name:      "output dir override",
			overrides: CLIOverrides{OutputDir: "custom/plans"},
			check: func(t *testing.T, cfg *Config) {
				assert.Equal(t, "custom/plans", cfg.OutputDir)
			},
		},
		{
			name:      "max iterations override",
			overrides: CLIOverrides{MaxIterations: 20},
			check: func(t *testing.T, cfg *Config) {
				assert.Equal(t, 20, cfg.MaxIterations)
			},
		},
		{
			name:      "max verify iterations override",
			overrides: CLIOverrides{MaxVerifyIterations: 3},
			check: func(t *testing.T, cfg *Config) {
				assert.Equal(t, 3, cfg.MaxVerifyIterations)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{MaxIterations: 10, MaxVerifyIterations: 5, OutputDir: "docs/plans"}
			applyOverrides(cfg, tt.overrides)
			tt.check(t, cfg)
		})
	}
}

func TestLoadPromptEmbedded(t *testing.T) {
	prompts := []string{"create_plan", "verify_plan", "fix_plan"}
	for _, name := range prompts {
		t.Run(name, func(t *testing.T) {
			content, err := LoadPrompt(name, "")
			require.NoError(t, err)
			assert.NotEmpty(t, content)
		})
	}
}

func TestLoadPromptFromCustomDir(t *testing.T) {
	dir := t.TempDir()
	promptDir := filepath.Join(dir, "prompts")
	require.NoError(t, os.MkdirAll(promptDir, 0o755))

	customContent := "custom prompt for {{PLAN_DESCRIPTION}}"
	require.NoError(t, os.WriteFile(filepath.Join(promptDir, "create_plan.txt"), []byte(customContent), 0o644))

	content, err := LoadPrompt("create_plan", dir)
	require.NoError(t, err)
	assert.Equal(t, customContent, content)
}

func TestLoadPromptNotFound(t *testing.T) {
	_, err := LoadPrompt("nonexistent_prompt", "")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestReplaceVariables(t *testing.T) {
	tests := []struct {
		name     string
		prompt   string
		vars     map[string]string
		expected string
	}{
		{
			name:     "single variable",
			prompt:   "Plan: {{PLAN_DESCRIPTION}}",
			vars:     map[string]string{"PLAN_DESCRIPTION": "build a widget"},
			expected: "Plan: build a widget",
		},
		{
			name:     "multiple variables",
			prompt:   "{{PLAN_DESCRIPTION}} -> {{OUTPUT_DIR}} ({{PROGRESS_FILE}})",
			vars:     map[string]string{"PLAN_DESCRIPTION": "test", "OUTPUT_DIR": "plans/", "PROGRESS_FILE": "log.txt"},
			expected: "test -> plans/ (log.txt)",
		},
		{
			name:     "repeated variable",
			prompt:   "{{X}} and {{X}}",
			vars:     map[string]string{"X": "hello"},
			expected: "hello and hello",
		},
		{
			name:     "no variables",
			prompt:   "no placeholders here",
			vars:     map[string]string{"UNUSED": "value"},
			expected: "no placeholders here",
		},
		{
			name:     "empty vars map",
			prompt:   "{{PLAN_DESCRIPTION}} stays",
			vars:     map[string]string{},
			expected: "{{PLAN_DESCRIPTION}} stays",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ReplaceVariables(tt.prompt, tt.vars)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestLoadWithOverrides(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config")
	err := os.WriteFile(configPath, []byte("max_iterations = 42\n"), 0o644)
	require.NoError(t, err)

	cfg, err := Load(CLIOverrides{ConfigDir: dir, MaxVerifyIterations: 8})
	require.NoError(t, err)
	assert.Equal(t, 42, cfg.MaxIterations)
	assert.Equal(t, 8, cfg.MaxVerifyIterations)
}
