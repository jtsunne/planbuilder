package executor

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPatternMatchError(t *testing.T) {
	err := &PatternMatchError{Pattern: "test", Output: "some output"}
	assert.Contains(t, err.Error(), "test")
	assert.Contains(t, err.Error(), "matched error pattern")
}

func TestMatchErrorPatterns(t *testing.T) {
	tests := []struct {
		name     string
		output   string
		patterns []string
		wantErr  bool
	}{
		{
			name:     "no match",
			output:   "all good",
			patterns: []string{`error`, `fail`},
			wantErr:  false,
		},
		{
			name:     "match found",
			output:   "rate limit exceeded",
			patterns: []string{`(?i)rate.?limit`},
			wantErr:  true,
		},
		{
			name:     "invalid regex skipped",
			output:   "some text",
			patterns: []string{`[invalid`},
			wantErr:  false,
		},
		{
			name:     "empty patterns",
			output:   "anything",
			patterns: nil,
			wantErr:  false,
		},
		{
			name:     "429 pattern",
			output:   "HTTP 429 Too Many Requests",
			patterns: DefaultRateLimitPatterns,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := matchErrorPatterns(tt.output, tt.patterns)
			if tt.wantErr {
				require.Error(t, err)
				var pme *PatternMatchError
				assert.ErrorAs(t, err, &pme)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestStreamWriter(t *testing.T) {
	t.Run("nil writer", func(t *testing.T) {
		var sw *StreamWriter
		sw.write([]byte("test"))
	})

	t.Run("nil inner writer", func(t *testing.T) {
		sw := &StreamWriter{}
		sw.write([]byte("test"))
	})

	t.Run("writes to buffer", func(t *testing.T) {
		var buf bytes.Buffer
		sw := &StreamWriter{W: &buf}
		sw.write([]byte("hello"))
		assert.Equal(t, "hello", buf.String())
	})
}
