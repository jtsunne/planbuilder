package status

import "fmt"

// Signal represents a communication signal between PlanBuilder components.
type Signal string

const (
	Question  Signal = "QUESTION"
	PlanDraft Signal = "PLAN_DRAFT"
	PlanReady Signal = "PLAN_READY"
	Failed    Signal = "FAILED"
)

const (
	markerPrefix = "<<<PLANBUILDER:"
	markerSuffix = ">>>"
	endSignal    = "END"
)

// Marker returns the opening marker for a signal, e.g. <<<PLANBUILDER:QUESTION>>>.
func Marker(s Signal) string {
	return fmt.Sprintf("%s%s%s", markerPrefix, string(s), markerSuffix)
}

// EndMarker returns the closing marker: <<<PLANBUILDER:END>>>.
func EndMarker() string {
	return fmt.Sprintf("%s%s%s", markerPrefix, endSignal, markerSuffix)
}
