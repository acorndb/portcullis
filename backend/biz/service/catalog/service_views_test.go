package catalog

import (
	"context"
	"testing"

	catalogmodel "github.com/acorndb/portcullis/backend/internal/models/catalog"
)

func TestProfilesExposeCatalogFields(t *testing.T) {
	repo := &fakeRepo{profiles: map[int64]*catalogmodel.ProfileModel{
		1: {DatabaseID: 1, BusinessLevel: strPtr("B"), Environment: strPtr("prod"), EngineVersion: strPtr("8.0.36"), Version: 2},
	}}
	svc := New(repo, &fakeUsers{})

	profiles, err := svc.Profiles(context.Background(), []int64{1, 2})
	if err != nil {
		t.Fatalf("Profiles: %v", err)
	}
	view, ok := profiles[1]
	if !ok {
		t.Fatal("db1 profile missing")
	}
	if view.EngineVersion == nil || *view.EngineVersion != "8.0.36" {
		t.Fatalf("engine_version = %v", view.EngineVersion)
	}
	if _, ok := profiles[2]; ok {
		t.Fatal("db2 must stay absent without a profile row")
	}
}

func TestOwnersPreferOwnerOverCreator(t *testing.T) {
	repo := &fakeRepo{members: []catalogmodel.MemberModel{
		{DatabaseID: 1, UserID: 2, Source: "creator", CanQuery: true},
		{DatabaseID: 1, UserID: 3, Source: "owner", CanQuery: true},
		{DatabaseID: 2, UserID: 5, Source: "creator", CanQuery: true},
	}}
	svc := New(repo, &fakeUsers{})

	owners, err := svc.Owners(context.Background(), []int64{1, 2, 3})
	if err != nil {
		t.Fatalf("Owners: %v", err)
	}
	if owners[1].UserID != 3 {
		t.Fatalf("db1 owner = %d, want owner row", owners[1].UserID)
	}
	if owners[2].UserID != 5 {
		t.Fatalf("db2 owner = %d, want creator fallback", owners[2].UserID)
	}
	if _, ok := owners[3]; ok {
		t.Fatal("db3 must stay absent without a member row")
	}
}

func TestCanQueryHonoursGrantFlag(t *testing.T) {
	repo := &fakeRepo{members: []catalogmodel.MemberModel{
		{DatabaseID: 1, UserID: 6, Source: "creator", CanQuery: false},
		{DatabaseID: 2, UserID: 6, Source: "admin", CanQuery: false},
		{DatabaseID: 3, UserID: 6, Source: "admin", CanQuery: true},
	}}
	svc := New(repo, &fakeUsers{})

	flags, err := svc.CanQuery(context.Background(), []int64{1, 2, 3, 4}, 6)
	if err != nil {
		t.Fatalf("CanQuery: %v", err)
	}
	if !flags[1] || flags[2] || !flags[3] || flags[4] {
		t.Fatalf("flags = %v", flags)
	}
}
