package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	flags "github.com/jessevdk/go-flags"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jtsunne/planbuilder/pkg/config"
)

func TestOptionsParsing(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		wantDesc    string
		wantVerbose bool
		wantVersion bool
		wantInit    bool
		wantReset   bool
	}{
		{
			name:     "description flag",
			args:     []string{"--description", "build a widget"},
			wantDesc: "build a widget",
		},
		{
			name:        "verbose flag",
			args:        []string{"-v", "--description", "test"},
			wantVerbose: true,
			wantDesc:    "test",
		},
		{
			name:        "version flag",
			args:        []string{"--version"},
			wantVersion: true,
		},
		{
			name:     "positional description",
			args:     []string{"create login page"},
			wantDesc: "create login page",
		},
		{
			name:     "init flag",
			args:     []string{"--init"},
			wantInit: true,
		},
		{
			name:      "reset flag",
			args:      []string{"--reset"},
			wantReset: true,
		},
		{
			name:     "config-dir flag",
			args:     []string{"-c", "/tmp/myconfig", "-d", "test"},
			wantDesc: "test",
		},
		{
			name:     "output-dir flag",
			args:     []string{"-o", "/tmp/plans", "-d", "test"},
			wantDesc: "test",
		},
		{
			name:     "max-iterations flag",
			args:     []string{"--max-iterations", "20", "-d", "test"},
			wantDesc: "test",
		},
		{
			name:     "max-verify-iterations flag",
			args:     []string{"--max-verify-iterations", "3", "-d", "test"},
			wantDesc: "test",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var opts Options
			parser := flags.NewParser(&opts, flags.Default&^flags.PrintErrors)
			_, err := parser.ParseArgs(tt.args)
			require.NoError(t, err)

			desc := opts.Description
			if desc == "" {
				desc = opts.Positional.Description
			}
			assert.Equal(t, tt.wantDesc, desc)
			assert.Equal(t, tt.wantVerbose, opts.Verbose)
			assert.Equal(t, tt.wantVersion, opts.Version)
			assert.Equal(t, tt.wantInit, opts.Init)
			assert.Equal(t, tt.wantReset, opts.Reset)
		})
	}
}

func TestCommentOutConfig(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		content string
		want    string
	}{
		{
			name:    "config file gets commented",
			path:    "config",
			content: "[planbuilder]\nmax_iterations = 10\noutput_dir = docs/plans\n",
			want:    "[planbuilder]\n# max_iterations = 10\n# output_dir = docs/plans\n",
		},
		{
			name:    "already commented lines stay as is",
			path:    "config",
			content: "# this is a comment\nkey = value\n",
			want:    "# this is a comment\n# key = value\n",
		},
		{
			name:    "prompt files are not commented",
			path:    "prompts/create_plan.txt",
			content: "You are PlanBuilder.\nDo things.\n",
			want:    "You are PlanBuilder.\nDo things.\n",
		},
		{
			name:    "empty lines preserved",
			path:    "config",
			content: "[section]\n\nkey = val\n",
			want:    "[section]\n\n# key = val\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := commentOutConfig(tt.path, tt.content)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestInitLocalConfig(t *testing.T) {
	origDir, err := os.Getwd()
	require.NoError(t, err)

	tmpDir := t.TempDir()
	require.NoError(t, os.Chdir(tmpDir))
	t.Cleanup(func() { os.Chdir(origDir) })

	err = initLocalConfig(false)
	require.NoError(t, err)

	// Verify config file exists and is commented out
	configPath := filepath.Join(localConfigDir, "config")
	content, err := os.ReadFile(configPath)
	require.NoError(t, err)
	assert.Contains(t, string(content), "# max_iterations")
	assert.Contains(t, string(content), "[planbuilder]")

	// Verify prompts exist
	for _, name := range []string{"create_plan.txt", "verify_plan.txt", "fix_plan.txt"} {
		path := filepath.Join(localConfigDir, "prompts", name)
		_, err := os.Stat(path)
		assert.NoError(t, err, "prompt %s should exist", name)
	}

	// Second init should fail (already exists)
	err = initLocalConfig(false)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
}

func TestInitLocalConfigReset(t *testing.T) {
	origDir, err := os.Getwd()
	require.NoError(t, err)

	tmpDir := t.TempDir()
	require.NoError(t, os.Chdir(tmpDir))
	t.Cleanup(func() { os.Chdir(origDir) })

	// Create initial config
	err = initLocalConfig(false)
	require.NoError(t, err)

	// Modify a file
	configPath := filepath.Join(localConfigDir, "config")
	require.NoError(t, os.WriteFile(configPath, []byte("custom content"), 0o644))

	// Reset should replace with defaults
	err = initLocalConfig(true)
	require.NoError(t, err)

	content, err := os.ReadFile(configPath)
	require.NoError(t, err)
	assert.Contains(t, string(content), "# max_iterations")
	assert.NotContains(t, string(content), "custom content")
}

func TestPrintBanner(t *testing.T) {
	cfg := &config.Config{
		MaxIterations:       10,
		MaxVerifyIterations: 5,
		OutputDir:           "docs/plans",
		ClaudeCommand:       "claude",
		CodexCommand:        "codex",
	}
	opts := Options{Verbose: true, ConfigDir: "/tmp/test"}

	// Capture stdout
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	printBanner(cfg, opts)

	w.Close()
	os.Stdout = old

	var buf bytes.Buffer
	_, _ = buf.ReadFrom(r)
	output := buf.String()

	assert.Contains(t, output, "planbuilder")
	assert.Contains(t, output, "docs/plans")
	assert.Contains(t, output, "claude")
	assert.Contains(t, output, "codex")
	assert.Contains(t, output, "verbose")
	assert.Contains(t, output, "/tmp/test")
}

func TestDescriptionResolution(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantDesc string
	}{
		{
			name:     "flag takes precedence",
			args:     []string{"-d", "from flag"},
			wantDesc: "from flag",
		},
		{
			name:     "positional when no flag",
			args:     []string{"from positional"},
			wantDesc: "from positional",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var opts Options
			parser := flags.NewParser(&opts, flags.Default&^flags.PrintErrors)
			_, err := parser.ParseArgs(tt.args)
			require.NoError(t, err)

			desc := opts.Description
			if desc == "" {
				desc = opts.Positional.Description
			}
			assert.Equal(t, tt.wantDesc, desc)
		})
	}
}

func TestCLIOverridesMapping(t *testing.T) {
	var opts Options
	parser := flags.NewParser(&opts, flags.Default&^flags.PrintErrors)
	_, err := parser.ParseArgs([]string{
		"-c", "/custom/config",
		"-o", "/custom/output",
		"--max-iterations", "15",
		"--max-verify-iterations", "3",
		"-d", "test plan",
	})
	require.NoError(t, err)

	assert.Equal(t, "/custom/config", opts.ConfigDir)
	assert.Equal(t, "/custom/output", opts.OutputDir)
	assert.Equal(t, 15, opts.MaxIterations)
	assert.Equal(t, 3, opts.MaxVerifyIter)
}

func TestInitCreatesPromptsUncommented(t *testing.T) {
	origDir, err := os.Getwd()
	require.NoError(t, err)

	tmpDir := t.TempDir()
	require.NoError(t, os.Chdir(tmpDir))
	t.Cleanup(func() { os.Chdir(origDir) })

	err = initLocalConfig(false)
	require.NoError(t, err)

	// Prompt files should NOT be commented out
	content, err := os.ReadFile(filepath.Join(localConfigDir, "prompts", "create_plan.txt"))
	require.NoError(t, err)

	lines := strings.Split(string(content), "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		// Prompt files should not have "# " prefix on every line
		// (some lines may naturally start with # as markdown headers, that's fine)
		if strings.HasPrefix(trimmed, "You are") {
			assert.False(t, strings.HasPrefix(line, "# "),
				"prompt content should not be commented out: %s", line)
		}
	}
}
