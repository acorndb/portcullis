// Package identity persists the identity domain in the metadata store: users,
// external identities, auth sessions, admin login security and providers.
package identity

import (
	"context"

	"gorm.io/gorm"

	settingsmodel "github.com/acorndb/portcullis/backend/internal/models/settings"
	"github.com/acorndb/portcullis/backend/pkg/dbtx"
)

// ErrNotFound reports that a queried identity row does not exist.
var ErrNotFound = gorm.ErrRecordNotFound

// Repo is the identity repository over the metadata store.
type Repo struct {
	db *gorm.DB
}

// NewRepository constructs a Repo over db.
func NewRepository(db *gorm.DB) *Repo {
	return &Repo{db: db}
}

// IsNil reports whether the repository or its underlying connection is nil.
func (r *Repo) IsNil() bool {
	return r == nil || r.db == nil
}

// Tx exposes repository operations inside one metadata transaction.
type Tx struct {
	db *gorm.DB
}

// Transaction runs fn in a transaction-scoped repository.
func (r *Repo) Transaction(ctx context.Context, fn func(tx *Tx) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(&Tx{db: tx})
	})
}

// Serializable runs fn in a retried SERIALIZABLE transaction.
func (r *Repo) Serializable(ctx context.Context, fn func(tx *Tx) error) error {
	return dbtx.Serializable(ctx, r.db, func(tx *gorm.DB) error {
		return fn(&Tx{db: tx})
	})
}

func tableFor(db *gorm.DB, name string) string {
	return settingsmodel.Table(db, name)
}
