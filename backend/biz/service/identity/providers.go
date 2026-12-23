// providers.go IdentityProvider management: global singleton LDAP, multi-instance OIDC,
// immutable Provider Key, write-only Secret, and deletion blocked (disable allowed) when external identity bindings exist.
package identity

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"strconv"

	"github.com/acorndb/portcullis/backend/internal/authorization/auditlog"
	"github.com/acorndb/portcullis/backend/internal/crypto"
	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	identitymodel "github.com/acorndb/portcullis/backend/internal/models/identity"
	"github.com/acorndb/portcullis/backend/pkg/dbtx"
	"github.com/acorndb/portcullis/backend/pkg/ptr"
)

// ProviderView is the API response view for a Provider; exposes only secret_configured and never the Secret itself.
type ProviderView struct {
	ID               int64           `json:"id"`
	ProviderKey      string          `json:"provider_key"`
	ProviderKind     string          `json:"provider_kind"`
	DisplayName      string          `json:"display_name"`
	Enabled          bool            `json:"enabled"`
	Configuration    json.RawMessage `json:"configuration"`
	SecretConfigured bool            `json:"secret_configured"`
	Version          int64           `json:"version"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

// ProviderViewOf converts a provider model into its response view.
func ProviderViewOf(p *IdentityProviderModel) ProviderView {
	return ProviderView{
		ID: p.ID, ProviderKey: p.ProviderKey, ProviderKind: p.ProviderKind,
		DisplayName: p.DisplayName, Enabled: p.Enabled,
		Configuration:    json.RawMessage(p.Configuration),
		SecretConfigured: p.SecretCiphertext != nil,
		Version:          p.Version, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

// validateProviderConfig validates provider configuration according to its kind.
func validateProviderConfig(kind string, config json.RawMessage) error {
	switch kind {
	case "ldap":
		var cfg LDAPConfiguration
		if err := json.Unmarshal(config, &cfg); err != nil {
			return bizerr.ErrValidationFailed
		}
		if err := cfg.Validate(); err != nil {
			return bizerr.ErrValidationFailed
		}
	case "oidc":
		var cfg OIDCConfiguration
		if err := json.Unmarshal(config, &cfg); err != nil {
			return bizerr.ErrValidationFailed
		}
		if err := cfg.Validate(); err != nil {
			return bizerr.ErrValidationFailed
		}
	default:
		return bizerr.ErrValidationFailed
	}
	return nil
}

// CreateProvider creates a Provider: LDAP is a global singleton; OIDC requires client_secret;
// Secret is immediately envelope-encrypted with AAD bound to the row.
func (s *Service) CreateProvider(ctx context.Context, actor ActorRef, providerKey, kind, displayName string, enabled bool, config json.RawMessage, secret []byte, meta RequestMeta) (*ProviderView, error) {
	if kind != "ldap" && kind != "oidc" {
		return nil, bizerr.ErrValidationFailed
	}
	if providerKey == "" || displayName == "" {
		return nil, bizerr.ErrValidationFailed
	}
	if err := validateProviderConfig(kind, config); err != nil {
		return nil, err
	}
	if kind == "oidc" && len(secret) == 0 {
		return nil, bizerr.ErrValidationFailed
	}
	if len(secret) > 0 && s.crypter == nil {
		return nil, fmt.Errorf("identity: crypter unavailable")
	}
	now := time.Now().UTC()
	row := IdentityProviderModel{
		ProviderKey:       providerKey,
		ProviderKind:      kind,
		DisplayName:       displayName,
		Enabled:           enabled,
		Configuration:     config,
		ConfigurationHash: configHash(config),
		Version:           1,
		CreatedByUserID:   actor.UserID,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	if len(secret) > 0 {
		env, err := s.crypter.SealColumn(crypto.PurposeProviderSecret, crypto.ColumnRef{
			Table:      "identity_providers",
			PrimaryKey: row.ID,
			Column:     "secret",
		}, secret)
		if err != nil {
			return nil, err
		}
		row.SecretCiphertext, row.SecretNonce = env.Ciphertext, env.Nonce
		row.SecretKeyID, row.SecretAlgorithm = ptr.NonZero(env.KeyID), ptr.NonZero(env.Algorithm)
	}
	if err := s.repo.CreateProvider(ctx, &row); err != nil {
		if dbtx.IsUniqueViolation(err) {
			// Unique provider_key conflict or singleton LDAP index conflict.
			return nil, bizerr.ErrAlreadyExists
		}
		return nil, err
	}
	view := ProviderViewOf(&row)
	_ = s.audit.Audit(ctx, nil, auditlog.AuditInput{
		EventType: "identity_provider.created", ActorKind: "user",
		ActorID: &actor.UserID, ActorUsername: &actor.Username,
		ResourceType: "identity_provider", ResourceID: &row.ID,
		Action: "create_identity_provider", Outcome: "succeeded",
		RequestID: ptr.NonZero(meta.RequestID),
		Metadata:  map[string]any{"provider_key": providerKey, "provider_kind": kind},
	})
	return &view, nil
}

// ReplaceProvider updates a Provider: provider_key is immutable; Secret is preserved when omitted.
func (s *Service) ReplaceProvider(ctx context.Context, actor ActorRef, providerID int64, expectVersion int64, displayName string, enabled bool, config json.RawMessage, secret []byte, meta RequestMeta) (*ProviderView, error) {
	row, err := s.repo.FindProviderByID(ctx, providerID)
	if err != nil {
		if errors.Is(err, identitymodel.ErrNotFound) {
			return nil, bizerr.ErrNotFound
		}
		return nil, err
	}
	if row.Version != expectVersion {
		return nil, bizerr.ErrVersionConflict
	}
	if displayName == "" {
		return nil, bizerr.ErrValidationFailed
	}
	if err := validateProviderConfig(row.ProviderKind, config); err != nil {
		return nil, err
	}
	update := identitymodel.ProviderUpdate{
		DisplayName:       displayName,
		Enabled:           enabled,
		Configuration:     config,
		ConfigurationHash: configHash(config),
		Now:               time.Now().UTC(),
	}
	if len(secret) > 0 {
		if s.crypter == nil {
			return nil, fmt.Errorf("identity: crypter unavailable")
		}
		env, err := s.crypter.SealColumn(crypto.PurposeProviderSecret, crypto.ColumnRef{
			Table:      "identity_providers",
			PrimaryKey: row.ID,
			Column:     "secret",
		}, secret)
		if err != nil {
			return nil, err
		}
		update.Secret = &identitymodel.ProviderSecretUpdate{
			Ciphertext: env.Ciphertext,
			Nonce:      env.Nonce,
			KeyID:      env.KeyID,
			Algorithm:  env.Algorithm,
		}
	}
	rows, err := s.repo.UpdateProvider(ctx, providerID, expectVersion, update)
	if err != nil {
		return nil, err
	}
	if rows == 0 {
		if s.repo.ProviderExists(ctx, providerID) {
			return nil, bizerr.ErrVersionConflict
		}
		return nil, bizerr.ErrNotFound
	}
	row, err = s.repo.FindProviderByID(ctx, providerID)
	if err != nil {
		return nil, err
	}
	view := ProviderViewOf(row)
	_ = s.audit.Audit(ctx, nil, auditlog.AuditInput{
		EventType: "identity_provider.updated", ActorKind: "user",
		ActorID: &actor.UserID, ActorUsername: &actor.Username,
		ResourceType: "identity_provider", ResourceID: &providerID,
		Action: "replace_identity_provider", Outcome: "succeeded",
		RequestID: ptr.NonZero(meta.RequestID),
	})
	return &view, nil
}

// DeleteProvider deletes a Provider: forbidden when ExternalIdentity bindings exist (1106/1006).
func (s *Service) DeleteProvider(ctx context.Context, actor ActorRef, providerID int64, expectVersion int64, meta RequestMeta) error {
	return s.repo.Transaction(ctx, func(tx *identitymodel.Tx) error {
		row, err := tx.LockProviderForUpdate(ctx, providerID)
		if err != nil {
			if errors.Is(err, identitymodel.ErrNotFound) {
				return bizerr.ErrNotFound
			}
			return err
		}
		if row.Version != expectVersion {
			return bizerr.ErrConcurrentModification
		}
		bindings, err := tx.CountExternalIdentitiesByProviderKey(ctx, row.ProviderKey)
		if err != nil {
			return err
		}
		if bindings > 0 {
			return bizerr.ErrReferenced
		}
		if err := tx.DeleteProvider(ctx, providerID); err != nil {
			return err
		}
		return s.audit.Audit(ctx, nil, auditlog.AuditInput{
			EventType: "identity_provider.deleted", ActorKind: "user",
			ActorID: &actor.UserID, ActorUsername: &actor.Username,
			ResourceType: "identity_provider", ResourceID: &providerID,
			Action: "delete_identity_provider", Outcome: "succeeded",
			RequestID: ptr.NonZero(meta.RequestID),
		})
	})
}

// ListProviders / GetProvider read provider views.
func (s *Service) ListProviders(ctx context.Context, limit int, after string) ([]ProviderView, *string, error) {
	if limit < 1 || limit > 200 {
		return nil, nil, bizerr.ErrValidationFailed
	}
	var cursor *IdentityProviderModel
	if after != "" {
		c, err := s.repo.FindProviderCursor(ctx, after)
		if err != nil {
			return nil, nil, bizerr.ErrNotFound
		}
		cursor = c
	}
	rows, err := s.repo.ListProviders(ctx, limit, cursor)
	if err != nil {
		return nil, nil, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	views := make([]ProviderView, 0, len(rows))
	for i := range rows {
		views = append(views, ProviderViewOf(&rows[i]))
	}
	var next *string
	if hasMore && len(rows) > 0 {
		cursor := strconv.FormatInt(rows[len(rows)-1].ID, 10)
		next = &cursor
	}
	return views, next, nil
}

// GetProvider returns a single Provider view.
func (s *Service) GetProvider(ctx context.Context, providerID int64) (*ProviderView, error) {
	row, err := s.repo.FindProviderByID(ctx, providerID)
	if err != nil {
		if errors.Is(err, identitymodel.ErrNotFound) {
			return nil, bizerr.ErrNotFound
		}
		return nil, err
	}
	view := ProviderViewOf(row)
	return &view, nil
}

// LDAPProvider returns the enabled LDAP Provider (global singleton).
func (s *Service) LDAPProvider(ctx context.Context) (*IdentityProviderModel, *LDAPConfiguration, []byte, error) {
	row, err := s.repo.FindEnabledLDAPProvider(ctx)
	if errors.Is(err, identitymodel.ErrNotFound) {
		return nil, nil, nil, bizerr.ErrNotFound
	}
	if err != nil {
		return nil, nil, nil, err
	}
	var cfg LDAPConfiguration
	if err := json.Unmarshal(row.Configuration, &cfg); err != nil {
		return nil, nil, nil, fmt.Errorf("identity: ldap configuration malformed")
	}
	secret, err := s.ProviderSecret(ctx, row)
	if err != nil {
		return nil, nil, nil, err
	}
	return row, &cfg, secret, nil
}

// OIDCProviderByKey returns the enabled OIDC Provider matching key.
func (s *Service) OIDCProviderByKey(ctx context.Context, providerKey string) (*IdentityProviderModel, *OIDCConfiguration, []byte, error) {
	row, err := s.repo.FindEnabledOIDCProviderByKey(ctx, providerKey)
	if errors.Is(err, identitymodel.ErrNotFound) {
		return nil, nil, nil, bizerr.ErrNotFound
	}
	if err != nil {
		return nil, nil, nil, err
	}
	var cfg OIDCConfiguration
	if err := json.Unmarshal(row.Configuration, &cfg); err != nil {
		return nil, nil, nil, fmt.Errorf("identity: oidc configuration malformed")
	}
	secret, err := s.ProviderSecret(ctx, row)
	if err != nil {
		return nil, nil, nil, err
	}
	return row, &cfg, secret, nil
}

// providerByID loads one provider of kind regardless of its enabled state, used
// by the connectivity tests that must work before a provider is enabled.
func (s *Service) providerByID(ctx context.Context, providerID int64, kind string) (*IdentityProviderModel, error) {
	row, err := s.repo.FindProviderByIDAndKind(ctx, providerID, kind)
	if err != nil {
		if errors.Is(err, identitymodel.ErrNotFound) {
			return nil, bizerr.ErrNotFound
		}
		return nil, err
	}
	return row, nil
}

// OIDCProviderByID loads an OIDC Provider by ID (including decrypted Secret, regardless of enabled),
// used for connectivity testing — symmetric with LDAPProviderByID so administrators can verify
// connectivity on a disabled Provider before enabling it (F12 #013: previously loaded by key+enabled,
// causing disabled providers to return ErrNotFound which the handler mapped to 500).
func (s *Service) OIDCProviderByID(ctx context.Context, providerID int64) (*IdentityProviderModel, *OIDCConfiguration, []byte, error) {
	row, err := s.providerByID(ctx, providerID, "oidc")
	if err != nil {
		return nil, nil, nil, err
	}
	var cfg OIDCConfiguration
	if err := json.Unmarshal(row.Configuration, &cfg); err != nil {
		return nil, nil, nil, fmt.Errorf("identity: oidc configuration malformed")
	}
	secret, err := s.ProviderSecret(ctx, row)
	if err != nil {
		return nil, nil, nil, err
	}
	return row, &cfg, secret, nil
}

// ListEnabledOIDC returns all enabled OIDC Providers (displayed on the login page).
func (s *Service) ListEnabledOIDC(ctx context.Context) ([]ProviderView, error) {
	rows, err := s.repo.ListEnabledOIDC(ctx)
	if err != nil {
		return nil, err
	}
	views := make([]ProviderView, 0, len(rows))
	for i := range rows {
		views = append(views, ProviderViewOf(&rows[i]))
	}
	return views, nil
}

// LDAPEnabled reports whether an enabled LDAP Provider exists (displayed on the login page).
func (s *Service) LDAPEnabled(ctx context.Context) bool {
	return s.repo.LDAPEnabled(ctx)
}

func configHash(config json.RawMessage) string {
	sum := sha256.Sum256(config)
	return fmt.Sprintf("%x", sum)
}

// LDAPProviderByID loads an LDAP Provider by ID (including decrypted Secret) for connectivity testing.
func (s *Service) LDAPProviderByID(ctx context.Context, providerID int64) (*IdentityProviderModel, *LDAPConfiguration, []byte, error) {
	row, err := s.providerByID(ctx, providerID, "ldap")
	if err != nil {
		return nil, nil, nil, err
	}
	var cfg LDAPConfiguration
	if err := json.Unmarshal(row.Configuration, &cfg); err != nil {
		return nil, nil, nil, fmt.Errorf("identity: ldap configuration malformed")
	}
	secret, err := s.ProviderSecret(ctx, row)
	if err != nil {
		return nil, nil, nil, err
	}
	return row, &cfg, secret, nil
}
