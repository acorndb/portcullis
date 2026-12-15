package timefmt

import (
	"testing"
	"time"
)

func TestRFC3339(t *testing.T) {
	loc := time.FixedZone("UTC+8", 8*60*60)
	got := RFC3339(time.Date(2026, 12, 5, 12, 0, 0, 0, loc))
	if want := "2026-12-05T04:00:00Z"; got != want {
		t.Fatalf("RFC3339 = %q, want %q", got, want)
	}
}

func TestRFC3339Ptr(t *testing.T) {
	if got := RFC3339Ptr(nil); got != nil {
		t.Fatalf("RFC3339Ptr(nil) = %v, want nil", got)
	}
	ts := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	got := RFC3339Ptr(&ts)
	if got == nil || *got != "2026-12-05T00:00:00Z" {
		t.Fatalf("RFC3339Ptr = %v", got)
	}
}
