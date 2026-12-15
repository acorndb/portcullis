// Package admin implements the /api/v1 administrative management surface:
// users, identity providers, databases and settings. The handlers delegate to
// the identity, database and settings services so lifecycle, secret handling and
// probe semantics stay single-sourced.
package admin

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"

	identityapi "github.com/acorndb/portcullis/backend/biz/handler/identity"
	settingsapi "github.com/acorndb/portcullis/backend/biz/handler/settings"
	databasesvc "github.com/acorndb/portcullis/backend/biz/service/database"
)

// Handler serves the /api/v1 admin endpoints.
type Handler struct {
	platform  *identityapi.PlatformDeps
	databases *databasesvc.Service
	settings  *settingsapi.Deps
}

// NewHandler binds the identity, database and settings dependencies.
func NewHandler(
	platform *identityapi.PlatformDeps,
	databases *databasesvc.Service,
	settings *settingsapi.Deps,
) *Handler {
	return &Handler{platform: platform, databases: databases, settings: settings}
}

// ---- users ---------------------------------------------------------------

// ListUsers returns a cursor-paged user list.
func (h *Handler) ListUsers(ctx context.Context, c *app.RequestContext) {
	h.platform.HandleListUsers(ctx, c)
}

// CreateUser creates a local account.
func (h *Handler) CreateUser(ctx context.Context, c *app.RequestContext) {
	h.platform.HandleCreateUser(ctx, c)
}

// UpdateUser updates display name, email or role under optimistic locking.
func (h *Handler) UpdateUser(ctx context.Context, c *app.RequestContext) {
	h.platform.HandleUpdateUser(ctx, c)
}

// ResetUserPassword resets a local non-builtin user's password.
func (h *Handler) ResetUserPassword(ctx context.Context, c *app.RequestContext) {
	h.platform.HandleResetUserPassword(ctx, c)
}

// DeleteUser deletes a user after the transactional reference checks.
func (h *Handler) DeleteUser(ctx context.Context, c *app.RequestContext) {
	h.platform.HandleDeleteUser(ctx, c)
}

// GetUserDeletionImpact reports the references blocking a user deletion.
func (h *Handler) GetUserDeletionImpact(ctx context.Context, c *app.RequestContext) {
	h.platform.HandleUserDeletionImpact(ctx, c)
}

// ---- identity providers --------------------------------------------------

// ListIdentityProviders returns a cursor-paged provider list.
func (h *Handler) ListIdentityProviders(ctx context.Context, c *app.RequestContext) {
	h.platform.HandleListIdentityProviders(ctx, c)
}

// CreateIdentityProvider creates an LDAP or OIDC provider.
func (h *Handler) CreateIdentityProvider(ctx context.Context, c *app.RequestContext) {
	h.platform.HandleCreateIdentityProvider(ctx, c)
}

// GetIdentityProvider returns one provider.
func (h *Handler) GetIdentityProvider(ctx context.Context, c *app.RequestContext) {
	h.platform.HandleGetIdentityProvider(ctx, c)
}

// ReplaceIdentityProvider replaces a provider under optimistic locking.
func (h *Handler) ReplaceIdentityProvider(ctx context.Context, c *app.RequestContext) {
	h.platform.HandleReplaceIdentityProvider(ctx, c)
}

// DeleteIdentityProvider deletes a provider under optimistic locking.
func (h *Handler) DeleteIdentityProvider(ctx context.Context, c *app.RequestContext) {
	h.platform.HandleDeleteIdentityProvider(ctx, c)
}

// TestIdentityProviderConnection runs a connectivity test with the saved secret.
func (h *Handler) TestIdentityProviderConnection(ctx context.Context, c *app.RequestContext) {
	h.platform.HandleTestIdentityProviderConnection(ctx, c)
}

// ---- settings ------------------------------------------------------------

// GetSettingsNamespace returns one namespace with its defaults applied.
func (h *Handler) GetSettingsNamespace(ctx context.Context, c *app.RequestContext) {
	h.settings.HandleGet(ctx, c)
}

// ReplaceSettingsNamespace replaces a namespace under optimistic locking.
func (h *Handler) ReplaceSettingsNamespace(ctx context.Context, c *app.RequestContext) {
	h.settings.HandleReplace(ctx, c)
}

// AssessSettingsImpact evaluates a proposed change and issues an impact token.
func (h *Handler) AssessSettingsImpact(ctx context.Context, c *app.RequestContext) {
	h.settings.HandleAssess(ctx, c)
}

// GetSettingsSchema returns the namespace JSON schema and UI hints.
func (h *Handler) GetSettingsSchema(ctx context.Context, c *app.RequestContext) {
	h.settings.HandleSchema(ctx, c)
}

// ListSettingsRevisions returns the namespace revision history.
func (h *Handler) ListSettingsRevisions(ctx context.Context, c *app.RequestContext) {
	h.settings.HandleRevisions(ctx, c)
}
