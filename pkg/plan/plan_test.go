package plan

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenerateFilename(t *testing.T) {
	tests := []struct {
		name        string
		description string
		wantSuffix  string
	}{
		{
			name:        "simple description",
			description: "add user auth",
			wantSuffix:  "add-user-auth.md",
		},
		{
			name:        "special characters",
			description: "Fix bug #123 in API!",
			wantSuffix:  "fix-bug-123-in-api.md",
		},
		{
			name:        "long description truncated",
			description: "this is a very long description that should be truncated to sixty characters maximum for the slug portion",
			wantSuffix:  ".md",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filename := GenerateFilename(tt.description)
			assert.Contains(t, filename, tt.wantSuffix)
			assert.Regexp(t, `^\d{4}-\d{2}-\d{2}-`, filename)
		})
	}
}

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	outputDir := filepath.Join(dir, "plans")

	path, err := Write(outputDir, "test-plan.md", "# My Plan\n\nStep 1")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(outputDir, "test-plan.md"), path)

	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "# My Plan\n\nStep 1", string(content))
}

func TestWriteCreatesDirectory(t *testing.T) {
	dir := t.TempDir()
	nested := filepath.Join(dir, "a", "b", "c")

	path, err := Write(nested, "plan.md", "content")
	require.NoError(t, err)
	assert.FileExists(t, path)
}

func TestSlugify(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"simple", "hello world", "hello-world"},
		{"uppercase", "Hello World", "hello-world"},
		{"special chars", "foo@bar#baz", "foo-bar-baz"},
		{"numbers", "plan 42", "plan-42"},
		{"no trailing dash", "test!", "test"},
		{"no leading dash", " test", "test"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, Slugify(tt.input))
		})
	}
}
