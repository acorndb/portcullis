package identity

import (
	"context"
	"encoding/json"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ProviderSecretUpdate carries an envelope-encrypted provider secret.
type ProviderSecretUpdate struct {
	Ciphertext []byte
	Nonce      []byte
	KeyID      string
	Algorithm  string
}

// ProviderUpdate describes fields of an optimistic-lock provider replacement.
type ProviderUpdate struct {
	DisplayName       string
	Enabled           bool
	Configuration     json.RawMessage
	ConfigurationHash string
	Now               time.Time
	Secret            *ProviderSecretUpdate
}

// CreateProvider inserts a provider row.
func (r *Repo) CreateProvider(ctx context.Context, row *IdentityProviderModel) error {
	return r.db.WithContext(ctx).Table(tableFor(r.db, "identity_providers")).Create(row).Error
}

// FindProviderByID loads a provider row by ID.
func (r *Repo) FindProviderByID(ctx context.Context, providerID int64) (*IdentityProviderModel, error) {
	var row IdentityProviderModel
	if err := r.db.WithContext(ctx).Table(tableFor(r.db, "identity_providers")).Where("id = ?", providerID).First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// FindProviderCursor loads the cursor row for a providers page.
func (r *Repo) FindProviderCursor(ctx context.Context, after string) (*IdentityProviderModel, error) {
	var cursor IdentityProviderModel
	if err := r.db.WithContext(ctx).Table(tableFor(r.db, "identity_providers")).Select("created_at", "id").
		Where("id = ?", after).First(&cursor).Error; err != nil {
		return nil, err
	}
	return &cursor, nil
}

// ListProviders returns one keyset page of providers ordered by (created_at, id).
func (r *Repo) ListProviders(ctx context.Context, limit int, cursor *IdentityProviderModel) ([]IdentityProviderModel, error) {
	q := r.db.WithContext(ctx).Table(tableFor(r.db, "identity_providers")).
		Order("created_at asc, id asc").Limit(limit + 1)
	if cursor != nil {
		q = q.Where("(created_at, id) > (?, ?)", cursor.CreatedAt, cursor.ID)
	}
	var rows []IdentityProviderModel
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// UpdateProvider updates a provider with an optimistic version bump and returns rows affected.
func (r *Repo) UpdateProvider(ctx context.Context, providerID, expectVersion int64, u ProviderUpdate) (int64, error) {
	updates := map[string]any{
		"display_name": u.DisplayName, "enabled": u.Enabled,
		"configuration": u.Configuration, "configuration_hash": u.ConfigurationHash,
		"version": gorm.Expr("version + 1"), "updated_at": u.Now,
	}
	if u.Secret != nil {
		updates["secret_ciphertext"] = u.Secret.Ciphertext
		updates["secret_nonce"] = u.Secret.Nonce
		updates["secret_key_id"] = u.Secret.KeyID
		updates["secret_algorithm"] = u.Secret.Algorithm
	}
	res := r.db.WithContext(ctx).Table(tableFor(r.db, "identity_providers")).
		Where("id = ? and version = ?", providerID, expectVersion).Updates(updates)
	if res.Error != nil {
		return 0, res.Error
	}
	return res.RowsAffected, nil
}

// ProviderExists reports whether a provider row with the given ID exists.
func (r *Repo) ProviderExists(ctx context.Context, providerID int64) bool {
	var count int64
	_ = r.db.WithContext(ctx).Table(tableFor(r.db, "identity_providers")).Where("id = ?", providerID).Count(&count).Error
	return count > 0
}

// FindEnabledLDAPProvider loads the enabled LDAP provider.
func (r *Repo) FindEnabledLDAPProvider(ctx context.Context) (*IdentityProviderModel, error) {
	var row IdentityProviderModel
	err := r.db.WithContext(ctx).Table(tableFor(r.db, "identity_providers")).
		Where("provider_kind = 'ldap' and enabled = true").First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// FindEnabledOIDCProviderByKey loads the enabled OIDC provider matching providerKey.
func (r *Repo) FindEnabledOIDCProviderByKey(ctx context.Context, providerKey string) (*IdentityProviderModel, error) {
	var row IdentityProviderModel
	err := r.db.WithContext(ctx).Table(tableFor(r.db, "identity_providers")).
		Where("provider_kind = 'oidc' and provider_key = ? and enabled = true", providerKey).
		First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// FindProviderByIDAndKind loads one provider of the given kind regardless of enabled state.
func (r *Repo) FindProviderByIDAndKind(ctx context.Context, providerID int64, kind string) (*IdentityProviderModel, error) {
	var row IdentityProviderModel
	if err := r.db.WithContext(ctx).Table(tableFor(r.db, "identity_providers")).
		Where("id = ? and provider_kind = ?", providerID, kind).First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// ListEnabledOIDC returns all enabled OIDC providers in creation order.
func (r *Repo) ListEnabledOIDC(ctx context.Context) ([]IdentityProviderModel, error) {
	var rows []IdentityProviderModel
	err := r.db.WithContext(ctx).Table(tableFor(r.db, "identity_providers")).
		Where("provider_kind = 'oidc' and enabled = true").
		Order("created_at asc").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// LDAPEnabled reports whether an enabled LDAP provider exists.
func (r *Repo) LDAPEnabled(ctx context.Context) bool {
	var count int64
	_ = r.db.WithContext(ctx).Table(tableFor(r.db, "identity_providers")).
		Where("provider_kind = 'ldap' and enabled = true").Count(&count).Error
	return count > 0
}

func countExternalIdentitiesByProviderKey(db *gorm.DB, ctx context.Context, providerKey string) (int64, error) {
	var count int64
	err := db.WithContext(ctx).Table(tableFor(db, "external_identities")).
		Where("provider_key = ?", providerKey).Count(&count).Error
	return count, err
}

// LockProviderForUpdate loads a provider row FOR UPDATE.
func (tx *Tx) LockProviderForUpdate(ctx context.Context, providerID int64) (*IdentityProviderModel, error) {
	var row IdentityProviderModel
	err := tx.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", providerID).First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// CountExternalIdentitiesByProviderKey counts bindings referencing providerKey.
func (tx *Tx) CountExternalIdentitiesByProviderKey(ctx context.Context, providerKey string) (int64, error) {
	return countExternalIdentitiesByProviderKey(tx.db, ctx, providerKey)
}

// DeleteProvider deletes a provider row.
func (tx *Tx) DeleteProvider(ctx context.Context, providerID int64) error {
	return tx.db.WithContext(ctx).Table(tableFor(tx.db, "identity_providers")).
		Where("id = ?", providerID).Delete(&IdentityProviderModel{}).Error
}
