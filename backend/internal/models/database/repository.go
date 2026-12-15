// Package database persists the database-first domain in the MySQL metadata
// store: connection identity, credential presence and TLS material presence.
package database

import (
	"context"
	"strconv"

	"gorm.io/gorm"

	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
)

// Repo is the MySQL read repository for the database list/detail surfaces.
type Repo struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repo {
	return &Repo{db: db}
}

// List returns one keyset page ordered by (created_at, id) and the cursor of
// the last row.
func (r *Repo) List(ctx context.Context, limit int, after, search string) ([]DatabaseModel, *int64, error) {
	q := r.db.WithContext(ctx).Order("created_at asc, id asc").Limit(limit + 1)
	q, err := r.applyCursor(ctx, q, after)
	if err != nil {
		return nil, nil, err
	}
	if search != "" {
		needle := "%" + search + "%"
		q = q.Where("name like ? or host like ?", needle, needle)
	}
	return r.page(q, limit)
}

// ListScoped is List restricted to the given ids.
func (r *Repo) ListScoped(ctx context.Context, ids []int64, search string, limit int, after string) ([]DatabaseModel, *int64, error) {
	if len(ids) == 0 {
		return nil, nil, nil
	}
	q := r.db.WithContext(ctx).Where("id in ?", ids).Order("created_at asc, id asc").Limit(limit + 1)
	q, err := r.applyCursor(ctx, q, after)
	if err != nil {
		return nil, nil, err
	}
	if search != "" {
		needle := "%" + search + "%"
		q = q.Where("name like ? or host like ?", needle, needle)
	}
	return r.page(q, limit)
}

// Get returns one database row; a missing id is reported as not found.
func (r *Repo) Get(ctx context.Context, id int64) (*DatabaseModel, error) {
	var row DatabaseModel
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&row).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, bizerr.ErrNotFound
		}
		return nil, err
	}
	return &row, nil
}

// IDsCreatedBy lists the databases the user created.
func (r *Repo) IDsCreatedBy(ctx context.Context, userID int64) ([]int64, error) {
	var ids []int64
	err := r.db.WithContext(ctx).Model(&DatabaseModel{}).
		Where("created_by_user_id = ?", userID).Pluck("id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// CredentialPurposes reports the enabled credential purposes per database.
func (r *Repo) CredentialPurposes(ctx context.Context, ids []int64) (map[int64]map[string]bool, error) {
	out := make(map[int64]map[string]bool, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		DatabaseID int64  `gorm:"column:database_id"`
		Purpose    string `gorm:"column:purpose"`
	}
	err := r.db.WithContext(ctx).Table("t_database_credentials").
		Select("database_id, purpose").
		Where("database_id in ? and enabled = ?", ids, true).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if out[row.DatabaseID] == nil {
			out[row.DatabaseID] = map[string]bool{}
		}
		out[row.DatabaseID][row.Purpose] = true
	}
	return out, nil
}

// TLSVerified reports whether any TLS material row exists per database.
func (r *Repo) TLSVerified(ctx context.Context, ids []int64) (map[int64]bool, error) {
	out := make(map[int64]bool, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		DatabaseID int64 `gorm:"column:database_id"`
	}
	err := r.db.WithContext(ctx).Table("t_database_tls_materials").
		Select("distinct database_id").
		Where("database_id in ?", ids).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.DatabaseID] = true
	}
	return out, nil
}

// Credential returns the enabled credential row for one purpose; nil when absent.
func (r *Repo) Credential(ctx context.Context, databaseID int64, purpose string) (*CredentialModel, error) {
	var rows []CredentialModel
	if err := r.db.WithContext(ctx).
		Where("database_id = ? and purpose = ? and enabled = ?", databaseID, purpose, true).
		Limit(1).Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

// TLSMaterial returns the first TLS material row for a database; nil when absent.
func (r *Repo) TLSMaterial(ctx context.Context, databaseID int64) (*TLSMaterialModel, error) {
	var rows []TLSMaterialModel
	if err := r.db.WithContext(ctx).
		Where("database_id = ?", databaseID).Limit(1).Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

// applyCursor moves the query past the given database id.
func (r *Repo) applyCursor(ctx context.Context, q *gorm.DB, after string) (*gorm.DB, error) {
	if after == "" {
		return q, nil
	}
	id, perr := strconv.ParseInt(after, 10, 64)
	if perr != nil || id <= 0 {
		return nil, bizerr.ErrNotFound
	}
	var cursor DatabaseModel
	if err := r.db.WithContext(ctx).Select("created_at", "id").
		Where("id = ?", id).First(&cursor).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, bizerr.ErrNotFound
		}
		return nil, err
	}
	return q.Where("(created_at, id) > (?, ?)", cursor.CreatedAt, cursor.ID), nil
}

func (r *Repo) page(q *gorm.DB, limit int) ([]DatabaseModel, *int64, error) {
	var rows []DatabaseModel
	if err := q.Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	var next *int64
	if hasMore && len(rows) > 0 {
		next = &rows[len(rows)-1].ID
	}
	return rows, next, nil
}
