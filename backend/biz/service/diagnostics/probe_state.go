// probe_state.go Normalization helpers for OpenAPI DiagnosticsProbeStatus values
// and dynamic-field zero-leak checks in diagnostics AI prompts.
package diagnostics

import (
	"github.com/acorndb/portcullis/backend/internal/database"
)

func normalizeProbeState(raw string) string {
	switch raw {
	case string(database.StatsProbeReady),
		string(database.StatsProbeDisabled),
		string(database.StatsProbeInsufficientPriv),
		string(database.StatsProbeUnsupportedEngine),
		string(database.StatsProbeNoSamples),
		string(database.StatsProbeCollectionFailed):
		return raw
	default:
		return string(database.StatsProbeNoSamples)
	}
}
