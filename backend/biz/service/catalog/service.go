// Package catalog implements the v1 database-detail catalog surface: the table
// statistics page, the query-member list with its owner, and member grants.
// Rows live in the MySQL metadata store (t_database_table_stats /
// t_database_members).
package catalog

import (
	"context"
	"errors"
	"strings"
	"time"

	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	catalogmodel "github.com/acorndb/portcullis/backend/internal/models/catalog"
	"github.com/acorndb/portcullis/backend/pkg/pagination"
)

// Repo is the catalog persistence port (owned by internal/models/catalog).
type Repo interface {
	ProfilesByDatabaseIDs(ctx context.Context, ids []int64) (map[int64]*catalogmodel.ProfileModel, error)
	OwnersByDatabaseIDs(ctx context.Context, ids []int64) (map[int64]*catalogmodel.MemberModel, error)
	QueryFlagsByUser(ctx context.Context, ids []int64, userID int64) (map[int64]bool, error)
	TableStatsPage(ctx context.Context, databaseID int64, limit int, afterName string) ([]catalogmodel.TableStatModel, error)
	Members(ctx context.Context, databaseID int64) ([]catalogmodel.MemberModel, error)
	DatabaseIDsForUser(ctx context.Context, userID int64) ([]int64, error)
	MembershipsForUser(ctx context.Context, userID int64, limit int) ([]catalogmodel.MemberModel, error)
	GetMember(ctx context.Context, databaseID, userID int64) (*catalogmodel.MemberModel, error)
	AddMember(ctx context.Context, row *catalogmodel.MemberModel) error
	DeleteMember(ctx context.Context, databaseID, userID int64) error
}

// UserDirectory resolves the grantee snapshot for member grants.
type UserDirectory interface {
	LookupUser(ctx context.Context, userID int64) (username, displayName string, err error)
}

// Service implements the database-detail catalog reads and member grants.
type Service struct {
	repo  Repo
	users UserDirectory
	now   func() time.Time
}

// New builds the catalog service over the MySQL catalog repository and the
// MySQL user directory.
func New(repo Repo, users UserDirectory) *Service {
	return &Service{repo: repo, users: users, now: time.Now}
}

// ProfileView is the database-detail metadata projection; every field stays
// null until collection/CMDB integration populates it.
type ProfileView struct {
	BusinessLevel *string
	Environment   *string
	EngineVersion *string
	CharsetName   *string
	CollationName *string
	InstanceID    *string
	Region        *string
	IDC           *string
	Deployment    *string
	Zone          *string
	BinlogStatus  *string
	SyncMode      *string
	ExpiresAt     *time.Time
	Version       int64
}

// TableView is the wire projection of one table statistic row.
type TableView struct {
	Name          string
	RowCount      *int64
	SizeBytes     *int64
	LastChangedAt *time.Time
}

// MemberView is the wire projection of one query grant.
type MemberView struct {
	UserID      int64
	DisplayName string
	Username    string
	Source      string
	CanQuery    bool
	GrantedAt   *time.Time
}

// OwnerView is the database owner shown next to the member list.
type OwnerView struct {
	UserID      int64
	DisplayName string
	Username    string
	CreatedAt   time.Time
}

// Profile returns the database-detail metadata; (nil, nil) when no profile row
// exists yet.
func (s *Service) Profile(ctx context.Context, databaseID int64) (*ProfileView, error) {
	profiles, err := s.Profiles(ctx, []int64{databaseID})
	if err != nil {
		return nil, err
	}
	view, ok := profiles[databaseID]
	if !ok {
		return nil, nil
	}
	return &view, nil
}

// Profiles returns the metadata of the given databases, keyed by id; databases
// without a profile row are absent.
func (s *Service) Profiles(ctx context.Context, ids []int64) (map[int64]ProfileView, error) {
	rows, err := s.repo.ProfilesByDatabaseIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]ProfileView, len(rows))
	for id := range rows {
		if rows[id] != nil {
			out[id] = profileViewOf(rows[id])
		}
	}
	return out, nil
}

// Owners returns the owner per database, falling back to the creator row for
// databases registered before ownership existed.
func (s *Service) Owners(ctx context.Context, ids []int64) (map[int64]OwnerView, error) {
	rows, err := s.repo.OwnersByDatabaseIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]OwnerView, len(rows))
	for id := range rows {
		if rows[id] != nil {
			out[id] = *ownerView(rows[id])
		}
	}
	return out, nil
}

// CanQuery reports, per database, whether the user may query it.
func (s *Service) CanQuery(ctx context.Context, ids []int64, userID int64) (map[int64]bool, error) {
	return s.repo.QueryFlagsByUser(ctx, ids, userID)
}

func profileViewOf(profile *catalogmodel.ProfileModel) ProfileView {
	return ProfileView{
		BusinessLevel: profile.BusinessLevel,
		Environment:   profile.Environment,
		EngineVersion: profile.EngineVersion,
		CharsetName:   profile.Charset,
		CollationName: profile.Collation,
		InstanceID:    profile.InstanceID,
		Region:        profile.Region,
		IDC:           profile.IDC,
		Deployment:    profile.Deployment,
		Zone:          profile.Zone,
		BinlogStatus:  profile.BinlogStatus,
		SyncMode:      profile.SyncMode,
		ExpiresAt:     profile.ExpiresAt,
		Version:       profile.Version,
	}
}

// ListTables returns one keyset page of table statistics ordered by table name
// plus the next cursor (the last table name). afterName is exclusive.
func (s *Service) ListTables(ctx context.Context, databaseID int64, limit int, afterName string) ([]TableView, *string, error) {
	limit = pagination.ClampLimit(limit, 50, 100)
	rows, err := s.repo.TableStatsPage(ctx, databaseID, limit+1, strings.TrimSpace(afterName))
	if err != nil {
		return nil, nil, err
	}
	var next *string
	if len(rows) > limit {
		rows = rows[:limit]
		cursor := rows[len(rows)-1].Name
		next = &cursor
	}
	out := make([]TableView, 0, len(rows))
	for i := range rows {
		out = append(out, TableView{
			Name:          rows[i].Name,
			RowCount:      rows[i].RowCount,
			SizeBytes:     rows[i].SizeBytes,
			LastChangedAt: rows[i].LastChangedAt,
		})
	}
	return out, next, nil
}

// ListMembers returns the query members and the database owner. The owner is
// the first row with source=owner, falling back to the creator row (databases
// registered before ownership existed have no owner row).
func (s *Service) ListMembers(ctx context.Context, databaseID int64) ([]MemberView, *OwnerView, error) {
	rows, err := s.repo.Members(ctx, databaseID)
	if err != nil {
		return nil, nil, err
	}
	out := make([]MemberView, 0, len(rows))
	for i := range rows {
		out = append(out, *memberViewOf(&rows[i]))
	}
	return out, ownerOf(rows), nil
}

// MemberDatabaseIDs returns the databases the user holds an active query grant
// on. The catalog read scope is the union of this set and the datasources the
// user created (the intrinsic query right).
func (s *Service) MemberDatabaseIDs(ctx context.Context, userID int64) ([]int64, error) {
	return s.repo.DatabaseIDsForUser(ctx, userID)
}

// MembershipView is one query grant of the caller, used by the home page to
// show the grant source and time next to the database.
type MembershipView struct {
	DatabaseID int64
	Source     string
	CanQuery   bool
	GrantedAt  time.Time
}

// Memberships lists the caller's query grants, newest first.
func (s *Service) Memberships(ctx context.Context, userID int64, limit int) ([]MembershipView, error) {
	rows, err := s.repo.MembershipsForUser(ctx, userID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]MembershipView, 0, len(rows))
	for i := range rows {
		out = append(out, MembershipView{
			DatabaseID: rows[i].DatabaseID,
			Source:     rows[i].Source,
			CanQuery:   rows[i].CanQuery,
			GrantedAt:  rows[i].CreatedAt,
		})
	}
	return out, nil
}

// GrantMember adds a query grant for userID. Grants are admin-issued until the
// owner-driven grant flow lands, so the row carries source=admin.
func (s *Service) GrantMember(ctx context.Context, databaseID, userID int64) (*MemberView, error) {
	username, displayName, err := s.lookupUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	row := &catalogmodel.MemberModel{
		DatabaseID:          databaseID,
		UserID:              userID,
		UsernameSnapshot:    &username,
		DisplayNameSnapshot: &displayName,
		Source:              "admin",
		CanQuery:            true,
		CreatedAt:           s.now().UTC(),
	}
	if err := s.repo.AddMember(ctx, row); err != nil {
		if errors.Is(err, catalogmodel.ErrMemberExists) {
			return nil, bizerr.ErrAlreadyExists
		}
		return nil, err
	}
	return memberViewOf(row), nil
}

// RevokeMember removes one grant. Creator and owner rows carry intrinsic access
// and are rejected rather than silently protected.
func (s *Service) RevokeMember(ctx context.Context, databaseID, userID int64) error {
	member, err := s.repo.GetMember(ctx, databaseID, userID)
	if err != nil {
		return translateMemberError(err)
	}
	if member.Source == "creator" || member.Source == "owner" {
		return bizerr.InvalidState("creator and owner access cannot be revoked")
	}
	if err := s.repo.DeleteMember(ctx, databaseID, userID); err != nil {
		return translateMemberError(err)
	}
	return nil
}

func (s *Service) lookupUser(ctx context.Context, userID int64) (username, displayName string, err error) {
	if s.users == nil {
		return "", "", errors.New("catalog: user directory not configured")
	}
	username, displayName, err = s.users.LookupUser(ctx, userID)
	if err != nil {
		return "", "", err
	}
	return username, displayName, nil
}

func translateMemberError(err error) error {
	if errors.Is(err, catalogmodel.ErrMemberNotFound) {
		return bizerr.ErrNotFound
	}
	return err
}

func memberViewOf(row *catalogmodel.MemberModel) *MemberView {
	if row == nil {
		return nil
	}
	return &MemberView{
		UserID:      row.UserID,
		DisplayName: deref(row.DisplayNameSnapshot),
		Username:    deref(row.UsernameSnapshot),
		Source:      row.Source,
		CanQuery:    row.CanQuery,
		GrantedAt:   &row.CreatedAt,
	}
}

func ownerOf(rows []catalogmodel.MemberModel) *OwnerView {
	fallback := -1
	for i := range rows {
		switch rows[i].Source {
		case "owner":
			return ownerView(&rows[i])
		case "creator":
			if fallback < 0 {
				fallback = i
			}
		}
	}
	if fallback >= 0 {
		return ownerView(&rows[fallback])
	}
	return nil
}

func ownerView(row *catalogmodel.MemberModel) *OwnerView {
	return &OwnerView{
		UserID:      row.UserID,
		DisplayName: deref(row.DisplayNameSnapshot),
		Username:    deref(row.UsernameSnapshot),
		CreatedAt:   row.CreatedAt,
	}
}

func deref(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
