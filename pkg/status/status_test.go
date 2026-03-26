package status

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSignalConstants(t *testing.T) {
	tests := []struct {
		name     string
		signal   Signal
		expected string
	}{
		{"Question", Question, "QUESTION"},
		{"PlanDraft", PlanDraft, "PLAN_DRAFT"},
		{"PlanReady", PlanReady, "PLAN_READY"},
		{"Failed", Failed, "FAILED"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, Signal(tt.expected), tt.signal)
		})
	}
}

func TestMarker(t *testing.T) {
	tests := []struct {
		name     string
		signal   Signal
		expected string
	}{
		{"Question marker", Question, "<<<PLANBUILDER:QUESTION>>>"},
		{"PlanDraft marker", PlanDraft, "<<<PLANBUILDER:PLAN_DRAFT>>>"},
		{"PlanReady marker", PlanReady, "<<<PLANBUILDER:PLAN_READY>>>"},
		{"Failed marker", Failed, "<<<PLANBUILDER:FAILED>>>"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, Marker(tt.signal))
		})
	}
}

func TestEndMarker(t *testing.T) {
	assert.Equal(t, "<<<PLANBUILDER:END>>>", EndMarker())
}
