package diagnostics

import (
	"testing"
	"time"

	diagdomain "github.com/acorndb/portcullis/backend/internal/models/diagnostics"
)

func TestOverviewOfPreservesShape(t *testing.T) {
	from := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	to := from.Add(time.Hour)
	view := &diagdomain.DiagnosticsOverviewView{
		DatabaseID:        1,
		Engine:            "mysql",
		CompatibilityMode: "mysql",
		ProbeState:        "ready",
		State:             "active",
		CoverageMode:      "window_delta",
		From:              from,
		To:                to,
		SnapshotCount:     2,
		LoadTrend: []diagdomain.DiagnosticsLoadBucketPointView{{
			BucketStart:     from,
			BucketEnd:       to,
			TotalExecTimeMS: 12.5,
			Calls:           7,
			AvgExecTimeMS:   1.785,
		}},
		Statements: []diagdomain.DiagnosticsStatementRowView{{
			StatementID:    1,
			TemplateStatus: "available",
			Calls:          7,
			FirstSeenAt:    from,
			LastSeenAt:     to,
		}},
	}

	out := overviewOf(view)
	if out.From != "2026-12-02T10:00:00Z" || out.To != "2026-12-02T11:00:00Z" {
		t.Fatalf("window timestamps = %q..%q", out.From, out.To)
	}
	if len(out.LoadTrend) != 1 || out.LoadTrend[0].TotalExecTimeMs != 12.5 {
		t.Fatalf("load trend not projected: %+v", out.LoadTrend)
	}
	if len(out.Statements) != 1 || out.Statements[0].StatementID != 1 {
		t.Fatalf("statements not projected: %+v", out.Statements)
	}
}

func TestStatusOfFormatsOptionalTimestamps(t *testing.T) {
	collected := time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC)
	out := statusOf(&diagdomain.DatabaseDiagnosticsConfigView{
		DatabaseID:               1,
		Enabled:                  true,
		State:                    "active",
		LastProbeState:           "ready",
		LastCollectedAt:          &collected,
		IntervalSeconds:          60,
		EffectiveIntervalSeconds: 60,
	})
	if out.LastCollectedAt == nil || *out.LastCollectedAt != "2026-12-02T09:30:00Z" {
		t.Fatalf("last_collected_at = %v", out.LastCollectedAt)
	}
	if out.LastProbeAt != nil {
		t.Fatalf("last_probe_at = %v, want nil", out.LastProbeAt)
	}
}
