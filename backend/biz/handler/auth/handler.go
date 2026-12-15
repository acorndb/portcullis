// Package auth implements the /api/v1 authentication entry points. The
// handlers delegate to the existing identity application service so session
// issuance, CSRF cookies and OIDC/LDAP flows keep their v4 semantics.
package auth

import (
	"context"
	"net/http"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/biz/common/response"
	identityapi "github.com/acorndb/portcullis/backend/biz/handler/identity"
	model "github.com/acorndb/portcullis/backend/biz/model/auth"
)

// Handler serves the /api/v1 auth endpoints.
type Handler struct {
	platform *identityapi.PlatformDeps
}

// NewHandler binds the identity platform dependencies.
func NewHandler(platform *identityapi.PlatformDeps) *Handler {
	return &Handler{platform: platform}
}

// Login authenticates a local account and issues the session cookies.
func (h *Handler) Login(ctx context.Context, c *app.RequestContext) {
	h.platform.HandleLogin(ctx, c)
}

// Register creates a local account when self-registration is enabled.
func (h *Handler) Register(ctx context.Context, c *app.RequestContext) {
	h.platform.HandleRegister(ctx, c)
}

// ListAuthenticationProviders reports the enabled login methods. The v1
// surface builds its own OIDC start URLs so the browser stays on /api/v1.
func (h *Handler) ListAuthenticationProviders(ctx context.Context, c *app.RequestContext) {
	providers, err := h.platform.Identity.ListEnabledOIDC(ctx)
	if err != nil {
		response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		return
	}
	oidc := make([]*model.OidcProvider, 0, len(providers))
	for _, provider := range providers {
		oidc = append(oidc, &model.OidcProvider{
			Key:      provider.ProviderKey,
			Label:    provider.DisplayName,
			StartURL: "/api/v1/auth/oidc/" + provider.ProviderKey + "/start",
		})
	}
	branding := h.platform.Settings.ReadPublicBranding(ctx)
	response.WriteSuccess(c, &model.ListAuthenticationProvidersResponse{
		Local: true,
		Ldap:  h.platform.Identity.LDAPEnabled(ctx),
		Oidc:  oidc,
		Branding: &model.Branding{
			ProductName:      branding.ProductName,
			LoginDescription: branding.LoginDescription,
		},
	})
}

// LoginWithLdap authenticates against the configured LDAP directory.
func (h *Handler) LoginWithLdap(ctx context.Context, c *app.RequestContext) {
	h.platform.HandleLdapLogin(ctx, c)
}

// StartOidcLogin begins the authorization-code flow and redirects to the IdP.
func (h *Handler) StartOidcLogin(ctx context.Context, c *app.RequestContext) {
	h.platform.HandleOidcStart(ctx, c)
}

// FinishOidcLogin completes the authorization-code flow.
func (h *Handler) FinishOidcLogin(ctx context.Context, c *app.RequestContext) {
	h.platform.HandleOidcCallback(ctx, c)
}

// Logout revokes the current session and clears the cookies.
func (h *Handler) Logout(ctx context.Context, c *app.RequestContext) {
	h.platform.HandleLogout(ctx, c)
}
