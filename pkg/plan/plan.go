package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// GenerateFilename creates a plan filename in the format YYYY-MM-DD-slug.md.
func GenerateFilename(description string) string {
	date := time.Now().Format("2006-01-02")
	slug := Slugify(description)
	return fmt.Sprintf("%s-%s.md", date, slug)
}

// Write creates the output directory if needed and writes the plan content to a file.
// Returns the full path to the written file.
func Write(outputDir, filename, content string) (string, error) {
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return "", fmt.Errorf("create output directory: %w", err)
	}

	path := filepath.Join(outputDir, filename)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return "", fmt.Errorf("write plan file: %w", err)
	}

	return path, nil
}

// Slugify converts a string to a URL-friendly slug.
func Slugify(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevDash = false
		default:
			if !prevDash && b.Len() > 0 {
				b.WriteRune('-')
				prevDash = true
			}
		}
	}
	result := strings.TrimRight(b.String(), "-")
	if len(result) > 60 {
		result = result[:60]
		result = strings.TrimRight(result, "-")
	}
	return result
}
