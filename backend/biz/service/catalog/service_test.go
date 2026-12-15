package catalog

import (
	"context"
	"testing"
	"time"

	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	catalogmodel "github.com/acorndb/portcullis/backend/internal/models/catalog"
)

type fakeRepo struct {
	profiles  map[int64]*catalogmodel.ProfileModel
	stats     []catalogmodel.TableStatModel
	members   []catalogmodel.MemberModel
	lastLimit int
	lastAfter string
}

func (f *fakeRepo) DatabaseIDsForUser(ctx context.Context, userID int64) ([]int64, error) {
	ids := make([]int64, 0)
	for i := range f.members {
		if f.members[i].UserID == userID && f.members[i].CanQuery {
			ids = append(ids, f.members[i].DatabaseID)
		}
	}
	return ids, nil
}

func (f *fakeRepo) MembershipsForUser(ctx context.Context, userID int64, limit int) ([]catalogmodel.MemberModel, error) {
	out := make([]catalogmodel.MemberModel, 0, len(f.members))
	for i := range f.members {
		if f.members[i].UserID == userID && f.members[i].CanQuery {
			out = append(out, f.members[i])
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeRepo) GetMember(ctx context.Context, databaseID, userID int64) (*catalogmodel.MemberModel, error) {
	for i := range f.members {
		if f.members[i].DatabaseID == databaseID && f.members[i].UserID == userID {
			return &f.members[i], nil
		}
	}
	return nil, catalogmodel.ErrMemberNotFound
}

func (f *fakeRepo) AddMember(ctx context.Context, row *catalogmodel.MemberModel) error {
	for i := range f.members {
		if f.members[i].DatabaseID == row.DatabaseID && f.members[i].UserID == row.UserID {
			return catalogmodel.ErrMemberExists
		}
	}
	f.members = append(f.members, *row)
	return nil
}

func (f *fakeRepo) DeleteMember(ctx context.Context, databaseID, userID int64) error {
	for i := range f.members {
		if f.members[i].DatabaseID == databaseID && f.members[i].UserID == userID {
			f.members = append(f.members[:i], f.members[i+1:]...)
			return nil
		}
	}
	return catalogmodel.ErrMemberNotFound
}

type fakeUsers struct {
	names map[int64][2]string
	err   error
}

func (f *fakeUsers) LookupUser(ctx context.Context, userID int64) (string, string, error) {
	if f.err != nil {
		return "", "", f.err
	}
	if name, ok := f.names[userID]; ok {
		return name[0], name[1], nil
	}
	return "", "", bizerr.ErrNotFound
}

func (f *fakeRepo) ProfilesByDatabaseIDs(ctx context.Context, ids []int64) (map[int64]*catalogmodel.ProfileModel, error) {
	out := map[int64]*catalogmodel.ProfileModel{}
	for _, id := range ids {
		if p, ok := f.profiles[id]; ok {
			out[id] = p
		}
	}
	return out, nil
}

func (f *fakeRepo) OwnersByDatabaseIDs(ctx context.Context, ids []int64) (map[int64]*catalogmodel.MemberModel, error) {
	out := map[int64]*catalogmodel.MemberModel{}
	for _, id := range ids {
		for i := range f.members {
			member := &f.members[i]
			if member.DatabaseID != id {
				continue
			}
			if member.Source == "owner" {
				out[id] = member
				break
			}
			if member.Source == "creator" {
				if _, ok := out[id]; !ok {
					out[id] = member
				}
			}
		}
	}
	return out, nil
}

func (f *fakeRepo) QueryFlagsByUser(ctx context.Context, ids []int64, userID int64) (map[int64]bool, error) {
	out := map[int64]bool{}
	for _, id := range ids {
		for i := range f.members {
			member := &f.members[i]
			if member.DatabaseID == id && member.UserID == userID {
				out[id] = member.Source == "creator" || member.Source == "owner" || member.CanQuery
			}
		}
	}
	return out, nil
}

func (f *fakeRepo) TableStatsPage(ctx context.Context, databaseID int64, limit int, afterName string) ([]catalogmodel.TableStatModel, error) {
	f.lastLimit = limit
	f.lastAfter = afterName
	var out []catalogmodel.TableStatModel
	for i := range f.stats {
		if afterName != "" && f.stats[i].Name <= afterName {
			continue
		}
		out = append(out, f.stats[i])
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

func (f *fakeRepo) Members(ctx context.Context, databaseID int64) ([]catalogmodel.MemberModel, error) {
	return f.members, nil
}

func strPtr(v string) *string { return &v }
func i64Ptr(v int64) *int64   { return &v }

func TestListTablesPaginates(t *testing.T) {
	repo := &fakeRepo{stats: []catalogmodel.TableStatModel{
		{Name: "customers", DatabaseID: 1},
		{Name: "invoices", DatabaseID: 1, RowCount: i64Ptr(12), SizeBytes: i64Ptr(4096)},
		{Name: "orders", DatabaseID: 1},
	}}
	svc := New(repo, &fakeUsers{})

	items, next, err := svc.ListTables(context.Background(), 1, 2, "")
	if err != nil {
		t.Fatalf("ListTables: %v", err)
	}
	if repo.lastLimit != 3 {
		t.Fatalf("repo limit = %d, want limit+1 = 3", repo.lastLimit)
	}
	if len(items) != 2 || items[1].Name != "invoices" || items[1].RowCount == nil || *items[1].RowCount != 12 {
		t.Fatalf("items = %+v", items)
	}
	if next == nil || *next != "invoices" {
		t.Fatalf("next = %v, want invoices", next)
	}

	rest, next, err := svc.ListTables(context.Background(), 1, 2, "invoices")
	if err != nil {
		t.Fatalf("second ListTables: %v", err)
	}
	if len(rest) != 1 || rest[0].Name != "orders" || next != nil {
		t.Fatalf("second page = %+v next %v", rest, next)
	}
	if repo.lastAfter != "invoices" {
		t.Fatalf("cursor not forwarded: %q", repo.lastAfter)
	}
}

func TestListTablesClampsLimitAndTrimsCursor(t *testing.T) {
	repo := &fakeRepo{}
	if _, _, err := New(repo, &fakeUsers{}).ListTables(context.Background(), 1, 5000, "  orders  "); err != nil {
		t.Fatalf("ListTables: %v", err)
	}
	if repo.lastLimit != 101 {
		t.Fatalf("limit not clamped: %d", repo.lastLimit)
	}
	if repo.lastAfter != "orders" {
		t.Fatalf("cursor not trimmed: %q", repo.lastAfter)
	}
}

func TestListMembersPrefersOwnerOverCreator(t *testing.T) {
	created := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	granted := time.Date(2026, 11, 20, 9, 30, 0, 0, time.UTC)
	repo := &fakeRepo{members: []catalogmodel.MemberModel{
		{UserID: 2, UsernameSnapshot: strPtr("creator"), DisplayNameSnapshot: strPtr("创建人"), Source: "creator", CanQuery: true, CreatedAt: created},
		{UserID: 3, UsernameSnapshot: strPtr("owner"), DisplayNameSnapshot: strPtr("负责人"), Source: "owner", CanQuery: true, CreatedAt: granted},
	}}
	items, owner, err := New(repo, &fakeUsers{}).ListMembers(context.Background(), 1)
	if err != nil {
		t.Fatalf("ListMembers: %v", err)
	}
	if len(items) != 2 || items[0].Source != "creator" || items[1].Source != "owner" {
		t.Fatalf("items = %+v", items)
	}
	if owner == nil || owner.UserID != 3 || owner.Username != "owner" {
		t.Fatalf("owner = %+v, want the source=owner row", owner)
	}
}

func TestListMembersFallsBackToCreator(t *testing.T) {
	created := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	repo := &fakeRepo{members: []catalogmodel.MemberModel{
		{UserID: 2, Source: "creator", CanQuery: true, CreatedAt: created},
		{UserID: 4, Source: "admin", CanQuery: true, CreatedAt: created.Add(time.Hour)},
	}}
	items, owner, err := New(repo, &fakeUsers{}).ListMembers(context.Background(), 1)
	if err != nil {
		t.Fatalf("ListMembers: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("items = %+v", items)
	}
	if owner == nil || owner.UserID != 2 {
		t.Fatalf("owner = %+v, want creator fallback", owner)
	}
	if items[0].Username != "" || items[0].DisplayName != "" {
		t.Fatalf("null snapshots must project empty strings: %+v", items[0])
	}
}

func TestListMembersWithoutOwnerOrCreator(t *testing.T) {
	repo := &fakeRepo{members: []catalogmodel.MemberModel{
		{UserID: 4, Source: "admin", CanQuery: true},
	}}
	_, owner, err := New(repo, &fakeUsers{}).ListMembers(context.Background(), 1)
	if err != nil {
		t.Fatalf("ListMembers: %v", err)
	}
	if owner != nil {
		t.Fatalf("owner = %+v, want nil", owner)
	}
}

func TestGrantMemberSnapshotsUser(t *testing.T) {
	repo := &fakeRepo{}
	users := &fakeUsers{names: map[int64][2]string{1: {"lin", "林晓"}}}
	svc := New(repo, users)
	svc.now = func() time.Time { return time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC) }

	member, err := svc.GrantMember(context.Background(), 1, 1)
	if err != nil {
		t.Fatalf("GrantMember: %v", err)
	}
	if member.UserID != 1 || member.Username != "lin" || member.DisplayName != "林晓" || member.Source != "admin" || !member.CanQuery {
		t.Fatalf("member = %+v", member)
	}
	if len(repo.members) != 1 || repo.members[0].CreatedAt.IsZero() {
		t.Fatalf("row not persisted: %+v", repo.members)
	}
}

func TestGrantMemberDuplicate(t *testing.T) {
	repo := &fakeRepo{members: []catalogmodel.MemberModel{{DatabaseID: 1, UserID: 1, Source: "admin", CanQuery: true}}}
	svc := New(repo, &fakeUsers{names: map[int64][2]string{1: {"lin", "林晓"}}})
	if _, err := svc.GrantMember(context.Background(), 1, 1); err != bizerr.ErrAlreadyExists {
		t.Fatalf("duplicate grant err = %v, want ErrAlreadyExists", err)
	}
}

func TestGrantMemberUnknownUser(t *testing.T) {
	svc := New(&fakeRepo{}, &fakeUsers{})
	if _, err := svc.GrantMember(context.Background(), 1, 999); err != bizerr.ErrNotFound {
		t.Fatalf("unknown grantee err = %v, want ErrNotFound", err)
	}
}

func TestRevokeMember(t *testing.T) {
	repo := &fakeRepo{members: []catalogmodel.MemberModel{
		{DatabaseID: 1, UserID: 2, Source: "creator", CanQuery: true},
		{DatabaseID: 1, UserID: 4, Source: "admin", CanQuery: true},
	}}
	svc := New(repo, &fakeUsers{})

	if err := svc.RevokeMember(context.Background(), 1, 2); !errorsIsInvalidState(err) {
		t.Fatalf("creator revoke err = %v, want InvalidState", err)
	}
	if err := svc.RevokeMember(context.Background(), 1, 4); err != nil {
		t.Fatalf("admin revoke: %v", err)
	}
	if len(repo.members) != 1 {
		t.Fatalf("admin grant not removed: %+v", repo.members)
	}
	if err := svc.RevokeMember(context.Background(), 1, 999); err != bizerr.ErrNotFound {
		t.Fatalf("missing revoke err = %v, want ErrNotFound", err)
	}
}

// errorsIsInvalidState reports whether err is the coded invalid-state error.
func errorsIsInvalidState(err error) bool {
	coded, ok := bizerr.Resolve(err)
	return ok && coded.BizCode() == bizerr.CodeInvalidStateTransition
}
func TestProfileProjectsMetadata(t *testing.T) {
	level := "C"
	environment := "staging"
	expiresAt := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	repo := &fakeRepo{profiles: map[int64]*catalogmodel.ProfileModel{
		1: {
			DatabaseID: 1, BusinessLevel: &level, Environment: &environment,
			ExpiresAt: &expiresAt, Version: 3,
		},
	}}
	svc := New(repo, &fakeUsers{})
	profile, err := svc.Profile(context.Background(), 1)
	if err != nil {
		t.Fatalf("Profile: %v", err)
	}
	if profile == nil || profile.BusinessLevel == nil || *profile.BusinessLevel != "C" ||
		profile.Environment == nil || *profile.Environment != "staging" || profile.Version != 3 {
		t.Fatalf("profile = %+v", profile)
	}
	if profile.ExpiresAt == nil || !profile.ExpiresAt.Equal(expiresAt) {
		t.Fatalf("expires_at = %v", profile.ExpiresAt)
	}

	missing, err := svc.Profile(context.Background(), 2)
	if err != nil || missing != nil {
		t.Fatalf("missing profile = %v, %v; want nil, nil", missing, err)
	}
}
