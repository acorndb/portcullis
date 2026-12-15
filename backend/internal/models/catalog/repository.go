package catalog

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
)

// Repo reads the MySQL metadata catalog. It never writes.
type Repo struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repo {
	return &Repo{db: db}
}

// ProfilesByDatabaseIDs returns profiles keyed by database id; databases
// without a profile row are simply absent.
func (r *Repo) ProfilesByDatabaseIDs(ctx context.Context, ids []int64) (map[int64]*ProfileModel, error) {
	out := make(map[int64]*ProfileModel, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []ProfileModel
	if err := r.db.WithContext(ctx).Where("database_id in ?", ids).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read database profiles: %w", err)
	}
	for i := range rows {
		out[rows[i].DatabaseID] = &rows[i]
	}
	return out, nil
}

// TableStats lists the collected statistics of one database, ordered by table
// name so the detail page is stable between reads.
func (r *Repo) TableStats(ctx context.Context, databaseID int64) ([]TableStatModel, error) {
	var rows []TableStatModel
	err := r.db.WithContext(ctx).Where("database_id = ?", databaseID).
		Order("table_name asc").Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read table statistics: %w", err)
	}
	return rows, nil
}

// TableStatsPage lists collected statistics after the table_name keyset
// cursor, ordered by name; the caller asks for one extra row to detect a next
// page.
func (r *Repo) TableStatsPage(ctx context.Context, databaseID int64, limit int, afterName string) ([]TableStatModel, error) {
	query := r.db.WithContext(ctx).Where("database_id = ?", databaseID)
	if afterName != "" {
		query = query.Where("table_name > ?", afterName)
	}
	var rows []TableStatModel
	if err := query.Order("table_name asc").Limit(limit).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read table statistics page: %w", err)
	}
	return rows, nil
}

// Members lists the query members of one database; the creator row sorts
// first, the rest by grant time.
func (r *Repo) Members(ctx context.Context, databaseID int64) ([]MemberModel, error) {
	var rows []MemberModel
	err := r.db.WithContext(ctx).Where("database_id = ?", databaseID).
		Order("case source when 'creator' then 0 else 1 end, created_at asc").
		Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read database members: %w", err)
	}
	return rows, nil
}

// CreatorsByDatabaseIDs returns the creator member row per database, keyed by
// database id; databases without a creator row are absent.
func (r *Repo) CreatorsByDatabaseIDs(ctx context.Context, ids []int64) (map[int64]*MemberModel, error) {
	out := make(map[int64]*MemberModel, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []MemberModel
	err := r.db.WithContext(ctx).Where("database_id in ? and source = ?", ids, "creator").Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read database creators: %w", err)
	}
	for i := range rows {
		out[rows[i].DatabaseID] = &rows[i]
	}
	return out, nil
}

// OwnersByDatabaseIDs returns the owner row per database, falling back to the
// creator row for databases registered before ownership existed.
func (r *Repo) OwnersByDatabaseIDs(ctx context.Context, ids []int64) (map[int64]*MemberModel, error) {
	out := make(map[int64]*MemberModel, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []MemberModel
	err := r.db.WithContext(ctx).
		Where("database_id in ? and source in ?", ids, []string{"owner", "creator"}).
		Order("case source when 'owner' then 0 else 1 end, created_at asc").
		Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read database owners: %w", err)
	}
	for i := range rows {
		if _, exists := out[rows[i].DatabaseID]; !exists {
			out[rows[i].DatabaseID] = &rows[i]
		}
	}
	return out, nil
}

// QueryFlagsByUser reports, per database, whether the user may query it.
// Creator and owner rows carry intrinsic access; granted rows honour can_query.
func (r *Repo) QueryFlagsByUser(ctx context.Context, ids []int64, userID int64) (map[int64]bool, error) {
	out := make(map[int64]bool, len(ids))
	if len(ids) == 0 || userID == 0 {
		return out, nil
	}
	var rows []struct {
		DatabaseID int64  `gorm:"column:database_id"`
		Source     string `gorm:"column:source"`
		CanQuery   bool   `gorm:"column:can_query"`
	}
	err := r.db.WithContext(ctx).Table("t_database_members").
		Select("database_id, source, can_query").
		Where("database_id in ? and user_id = ?", ids, userID).
		Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read database query flags: %w", err)
	}
	for i := range rows {
		out[rows[i].DatabaseID] = rows[i].Source == "creator" || rows[i].Source == "owner" || rows[i].CanQuery
	}
	return out, nil
}

// DatabaseIDsForUser returns the databases the user holds a query member row
// on. Databases created before the member table existed are covered by the
// service layer falling back to the catalog's created_by column.
func (r *Repo) DatabaseIDsForUser(ctx context.Context, userID int64) ([]int64, error) {
	var ids []int64
	err := r.db.WithContext(ctx).Model(&MemberModel{}).
		Where("user_id = ? and can_query = ?", userID, true).
		Pluck("database_id", &ids).Error
	if err != nil {
		return nil, fmt.Errorf("read member databases: %w", err)
	}
	return ids, nil
}

// MembershipsForUser lists the user's member rows, newest grant first. The
// home page uses the source and grant time; the database name is joined by
// the caller against the catalog.
func (r *Repo) MembershipsForUser(ctx context.Context, userID int64, limit int) ([]MemberModel, error) {
	if userID == 0 {
		return nil, nil
	}
	query := r.db.WithContext(ctx).Where("user_id = ? and can_query = ?", userID, true).
		Order("created_at desc, id desc")
	if limit > 0 {
		query = query.Limit(limit)
	}
	var rows []MemberModel
	if err := query.Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read user memberships: %w", err)
	}
	return rows, nil
}

// Member read/write errors: a grant already exists, or the row is absent.
var (
	ErrMemberExists   = errors.New("catalog: member already granted")
	ErrMemberNotFound = errors.New("catalog: member not found")
)

// GetMember loads one grant row; ErrMemberNotFound when absent.
func (r *Repo) GetMember(ctx context.Context, databaseID, userID int64) (*MemberModel, error) {
	var row MemberModel
	err := r.db.WithContext(ctx).Where("database_id = ? and user_id = ?", databaseID, userID).
		First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrMemberNotFound
		}
		return nil, fmt.Errorf("read database member: %w", err)
	}
	return &row, nil
}

// AddMember inserts one grant; the unique (database_id, user_id) key reports a
// duplicate as ErrMemberExists.
func (r *Repo) AddMember(ctx context.Context, row *MemberModel) error {
	if err := r.db.WithContext(ctx).Create(row).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return ErrMemberExists
		}
		return fmt.Errorf("create database member: %w", err)
	}
	return nil
}

// DeleteMember removes one grant; ErrMemberNotFound when no row matched.
func (r *Repo) DeleteMember(ctx context.Context, databaseID, userID int64) error {
	res := r.db.WithContext(ctx).
		Where("database_id = ? and user_id = ?", databaseID, userID).
		Delete(&MemberModel{})
	if res.Error != nil {
		return fmt.Errorf("delete database member: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrMemberNotFound
	}
	return nil
}
