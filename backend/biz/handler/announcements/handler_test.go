package announcements

import (
	"strings"
	"testing"
	"time"

	model "github.com/acorndb/portcullis/backend/biz/model/announcements"
	announcementsvc "github.com/acorndb/portcullis/backend/biz/service/announcements"
)

func TestParseRevisionCursor(t *testing.T) {
	cases := []struct {
		raw    string
		want   int64
		wantOK bool
	}{
		{"", 0, true},
		{"12", 12, true},
		{"  7 ", 7, true},
		{"0", 0, false},
		{"-3", 0, false},
		{"abc", 0, false},
		{"1.5", 0, false},
	}
	for _, tc := range cases {
		got, ok := parseRevisionCursor(tc.raw)
		if got != tc.want || ok != tc.wantOK {
			t.Fatalf("parseRevisionCursor(%q) = %d, %v; want %d, %v", tc.raw, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestRevisionOfProjectsWireType(t *testing.T) {
	created := time.Date(2026, 12, 1, 9, 30, 0, 0, time.FixedZone("CST", 8*3600))
	view := &announcementsvc.RevisionView{
		ID:                1,
		RevisionNumber:    4,
		Title:             "maintenance",
		Category:          "maintenance",
		Pinned:            true,
		SanitizedHTML:     "<p>body</p>",
		ContentSHA256:     strings.Repeat("a", 64),
		SanitizerPolicy:   "allowlist-1",
		CreatedByUsername: "alice",
		CreatedAt:         created,
	}
	got := revisionOf(view)
	want := &model.AnnouncementRevision{
		ID:                     view.ID,
		RevisionNumber:         4,
		Title:                  "maintenance",
		Category:               "maintenance",
		Pinned:                 true,
		SanitizedHTML:          "<p>body</p>",
		ContentSha256:          strings.Repeat("a", 64),
		SanitizerPolicyVersion: "allowlist-1",
		CreatedByUsername:      "alice",
		CreatedAt:              "2026-12-01T01:30:00Z",
	}
	if got.ID != want.ID || got.RevisionNumber != want.RevisionNumber || got.CreatedAt != want.CreatedAt {
		t.Fatalf("projection = %+v, want %+v", got, want)
	}
	if got.SanitizedHTML != want.SanitizedHTML || got.SanitizerPolicyVersion != want.SanitizerPolicyVersion {
		t.Fatalf("projection content = %+v", got)
	}
	if revisionOf(nil) != nil {
		t.Fatal("revisionOf(nil) must be nil")
	}
}

func TestPublicationOfProjectsWireType(t *testing.T) {
	published := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	view := &announcementsvc.PublicationView{
		Revision:            announcementsvc.RevisionView{ID: 1, Title: "live"},
		PublishedByUsername: "admin",
		PublishedAt:         published,
		Version:             2,
	}
	got := publicationOf(view)
	if got.Revision.ID != 1 || got.PublishedByUsername != "admin" ||
		got.PublishedAt != "2026-12-01T10:00:00Z" || got.Version != 2 {
		t.Fatalf("publication projection = %+v", got)
	}
	if publicationOf(nil) != nil {
		t.Fatal("publicationOf(nil) must be nil")
	}
}
