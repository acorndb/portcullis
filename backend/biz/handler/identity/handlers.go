// handlers_identity.go identity domain HTTP handlers: authentication, local/LDAP/OIDC login,
// current user profile, user management, and identity Providers. Responses follow OpenAPI envelopes;
// Secrets are write-only (view layer contains no credential fields).
package identity

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/acorndb/portcullis/backend/biz/common/httpmiddleware"
	"net/http"
	"strings"
	"time"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/biz/common/httpapi"
	"github.com/acorndb/portcullis/backend/biz/common/response"
	"github.com/acorndb/portcullis/backend/biz/service/database"
	identitysvc "github.com/acorndb/portcullis/backend/biz/service/identity"
	settingssvc "github.com/acorndb/portcullis/backend/biz/service/settings"
	"github.com/acorndb/portcullis/backend/internal/authorization/auditlog"
	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	session "github.com/acorndb/portcullis/backend/internal/session"
	"github.com/acorndb/portcullis/backend/pkg/clientip"
	"github.com/acorndb/portcullis/backend/pkg/httpbind"
	"github.com/acorndb/portcullis/backend/pkg/httpctx"
)

// CoreDeps is the narrow platform slice consumed by other domains
// (DB/Crypter/Recorder/Sessions). Cross-domain builders take CoreDeps so they do
// not depend on the whole identity HTTP dependency bundle.
type CoreDeps = identitysvc.CoreDeps

// Core returns the narrow platform slice used by other domains' builders.
func (d *PlatformDeps) Core() *CoreDeps {
	return &d.CoreDeps
}

// PlatformDeps aggregates platform domain services and HTTP dependencies.
type PlatformDeps struct {
	identitysvc.CoreDeps
	Identity     *identitysvc.Service
	Sessions     *identitysvc.SessionStore
	Databases    *database.Service
	Recorder     *auditlog.Recorder
	Settings     *settingssvc.Service
	SecureCookie bool
	// TrustedProxies trusted proxy CIDRs (NEW-AUTH-01, shared with ServeDeps and wired by
	// NewServeRouter): X-Forwarded-Proto is trusted only when RemoteAddr falls within these CIDRs.
	// Empty = trust no proxies (direct connection semantics, XFP never trusted).
	TrustedProxies []string
}

// issueSession issues session credentials for an authenticated user.
func (d *PlatformDeps) issueSession(c *app.RequestContext, userID int64) (*identitysvc.IssuedSession, error) {
	_, token, csrf, expiresAt, err := d.Sessions.IssueSession(httpctx.From(c), userID)
	if err != nil {
		return nil, err
	}
	return &identitysvc.IssuedSession{Token: token, CSRFToken: csrf, ExpiresAt: expiresAt}, nil
}

// ---- Authentication ----

type loginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func (d *PlatformDeps) HandleLogin(ctx context.Context, c *app.RequestContext) {
	var req loginRequest
	if err := httpbind.JSON(c, &req); err != nil {
		response.WriteBusinessError(c, response.BusinessErrorFromCatalog(bizerr.CodeValidationFailed))
		return
	}
	issued, err := d.Identity.LoginLocal(httpctx.From(c), req.Username, req.Password, RequestMeta(c))
	if err != nil {
		if !writeDomainError(c, err) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	IssueSessionCookies(c, issued, d.SecureCookie)
	response.WriteSuccess(c, nil)
}

func (d *PlatformDeps) HandleLogout(ctx context.Context, c *app.RequestContext) {
	raw := string(c.Cookie(httpmiddleware.SessionCookieName))
	if raw != "" {
		_ = d.Sessions.RevokeByToken(httpctx.From(c), raw, "logout")
	}
	ClearSessionCookies(c, d.SecureCookie)
	response.WriteSuccess(c, nil)
}

type registerRequest struct {
	Username    string  `json:"username" binding:"required"`
	DisplayName string  `json:"display_name" binding:"required"`
	Email       *string `json:"email"`
	Password    string  `json:"password" binding:"required"`
}

func (d *PlatformDeps) HandleRegister(ctx context.Context, c *app.RequestContext) {
	var req registerRequest
	if err := httpbind.JSON(c, &req); err != nil {
		response.WriteBusinessError(c, response.BusinessErrorFromCatalog(bizerr.CodeValidationFailed))
		return
	}
	email := ""
	if req.Email != nil {
		email = *req.Email
	}
	user, err := d.Identity.Register(httpctx.From(c), req.Username, req.DisplayName, email, req.Password, RequestMeta(c))
	if err != nil {
		if !writeDomainError(c, err) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	view := identitysvc.UserViewOf(user)
	response.WriteSuccess(c, &view)
}

func (d *PlatformDeps) HandleLdapLogin(ctx context.Context, c *app.RequestContext) {
	var req loginRequest
	if err := httpbind.JSON(c, &req); err != nil {
		response.WriteBusinessError(c, response.BusinessErrorFromCatalog(bizerr.CodeValidationFailed))
		return
	}
	row, cfg, secret, err := d.Identity.LDAPProvider(ctx)
	if err != nil {
		if !writeDomainError(c, err) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	// SEC-0006: LDAP login uses failure rate limiting isomorphic to LoginLocal
	// (by provider + username + source IP) to prevent online brute-force attacks against enterprise directories.
	rateKey := "ext:ldap:" + row.ProviderKey + "|" + strings.ToLower(req.Username) + "|" + RequestMeta(c).SourceIP
	if !d.Identity.AllowLoginAttempt(rateKey) {
		d.Identity.AuditExternalLogin(ctx, "login_ldap", req.Username, "denied", nil, RequestMeta(c))
		response.WriteProblem(c, http.StatusTooManyRequests, "login rate limited")
		return
	}
	result, err := identitysvc.LDAPAuthenticate(cfg, string(secret), req.Username, req.Password)
	if err != nil || result == nil {
		// External authentication failures use a uniform message without disclosing account or configuration details.
		d.Identity.AuditExternalLogin(ctx, "login_ldap", req.Username, "failed", nil, RequestMeta(c))
		response.WriteBusinessError(c, response.BusinessErrorFromCatalog(bizerr.CodeInvalidCredentials))
		return
	}
	user, err := d.Identity.UpsertExternalUser(ctx, "ldap", row.ProviderKey, result.Username,
		result.Username, result.DisplayName, result.Email, RequestMeta(c))
	if err != nil {
		d.Identity.AuditExternalLogin(ctx, "login_ldap", result.Username, "failed", nil, RequestMeta(c))
		if !writeDomainError(c, err) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	d.Identity.RecordLoginSuccess(rateKey)
	d.Identity.AuditExternalLogin(ctx, "login_ldap", result.Username, "succeeded", user, RequestMeta(c))
	issued, err := d.issueSession(c, user.ID)
	if err != nil {
		response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		return
	}
	IssueSessionCookies(c, issued, d.SecureCookie)
	response.WriteSuccess(c, nil)
}

// oidcStateCookieTTL TTL for state-binding cookie: covers stateTTL (5 minutes)
// plus redirect latency margin; state expiry is enforced by VerifyState while cookie expires on its own.
const oidcStateCookieTTL = 10 * time.Minute

// clearOidcStateCookie clears the state-binding cookie upon callback completion (success or failure),
// preventing residual cookies from being reused in subsequent flows.
func clearOidcStateCookie(c *app.RequestContext, secure bool) {
	AddCookie(c, &http.Cookie{
		Name: OIDCStateCookieName, Value: "", Path: "/api/v1/auth/oidc",
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode,
		MaxAge: -1,
	})
}

func (d *PlatformDeps) HandleOidcStart(ctx context.Context, c *app.RequestContext) {
	providerKey := c.Param("provider_key")
	// SEC-0006: start entry rate limiting precedes all business checks (provider lookup, IdP
	// discovery) -- isomorphic to LoginLocal SEC-0058, preventing rate-limit behavior from becoming
	// a provider existence oracle; key is built from path parameters so unauthenticated callers cannot
	// drive outbound IdP discovery at arbitrary rates. Bucket is isolated from callback key (ext:oidc:).
	rateKey := "ext:oidc-start:" + providerKey + "|" + RequestMeta(c).SourceIP
	if !d.Identity.AllowLoginAttempt(rateKey) {
		d.Identity.AuditExternalLogin(ctx, "login_oidc", "", "denied", nil, RequestMeta(c))
		response.WriteProblem(c, http.StatusTooManyRequests, "login rate limited")
		return
	}
	_, cfg, secret, err := d.Identity.OIDCProviderByKey(ctx, providerKey)
	if err != nil {
		response.WriteProblem(c, http.StatusUnauthorized, "provider unavailable")
		return
	}
	// Discovery metadata is cached in-process with TTL (identitysvc.NewOIDCProviderClient),
	// so repeated starts within TTL do not amplify traffic to the IdP.
	client, err := identitysvc.NewOIDCProviderClient(ctx, cfg, string(secret))
	if err != nil {
		response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		return
	}
	scheme := d.RequestScheme(c)
	redirect := scheme + "://" + string(c.Host()) + "/api/v1/auth/oidc/" + providerKey + "/callback"
	authURL, state, err := client.StartLogin(d.Crypter, providerKey, redirect)
	if err != nil {
		response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		return
	}
	// SEC-0004: bind state to initiating browser -- short-lived HttpOnly+SameSite=Lax cookie;
	// callback must carry the matching state to proceed, blocking login CSRF / session swapping where
	// an attacker hands a callback URL to a victim. Lax cookie is sent on top-level GET redirect back to callback.
	AddCookie(c, &http.Cookie{
		Name: OIDCStateCookieName, Value: state, Path: "/api/v1/auth/oidc",
		MaxAge:   int(oidcStateCookieTTL.Seconds()),
		HttpOnly: true, Secure: d.SecureCookie, SameSite: http.SameSiteLaxMode,
	})
	c.Redirect(http.StatusFound, []byte(authURL))
}

func (d *PlatformDeps) HandleOidcCallback(ctx context.Context, c *app.RequestContext) {
	providerKey := c.Param("provider_key")
	code := c.Query("code")
	state := c.Query("state")
	// SEC-0004: callback state must match the HttpOnly cookie set during start,
	// otherwise treat as a forwarded callback URL (login CSRF / session swap), reject with 403, and clear cookie.
	cookieState := string(c.Cookie(OIDCStateCookieName))
	if cookieState == "" || cookieState != state {
		clearOidcStateCookie(c, d.SecureCookie)
		response.WriteProblem(c, http.StatusForbidden, "oidc state mismatch")
		return
	}
	clearOidcStateCookie(c, d.SecureCookie)
	// SEC-0006: OIDC callback applies failure rate limiting (by provider + source IP)
	// to prevent high-frequency callbacks from amplifying IdP load or brute-forcing the callback surface.
	rateKey := "ext:oidc:" + providerKey + "|" + RequestMeta(c).SourceIP
	if !d.Identity.AllowLoginAttempt(rateKey) {
		d.Identity.AuditExternalLogin(ctx, "login_oidc", "", "denied", nil, RequestMeta(c))
		response.WriteProblem(c, http.StatusTooManyRequests, "login rate limited")
		return
	}
	_, cfg, secret, err := d.Identity.OIDCProviderByKey(ctx, providerKey)
	if err != nil {
		// SEC-0006: record audit log when provider is missing or disabled (previously 401 wrote no audit,
		// leaving a blind spot on callback surface); external message remains sanitized without distinguishing missing vs disabled.
		d.Identity.AuditExternalLogin(ctx, "login_oidc", "", "failed", nil, RequestMeta(c))
		response.WriteProblem(c, http.StatusUnauthorized, "provider unavailable")
		return
	}
	client, err := identitysvc.NewOIDCProviderClient(ctx, cfg, string(secret))
	if err != nil {
		// SEC-0006: client construction failure (discovery/config issue, 500 fallback) also
		// records an audit event without exposing failure details externally.
		d.Identity.AuditExternalLogin(ctx, "login_oidc", "", "failed", nil, RequestMeta(c))
		response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		return
	}
	ident, err := client.FinishLogin(ctx, d.Crypter, providerKey, code, state)
	if err != nil {
		d.Identity.AuditExternalLogin(ctx, "login_oidc", identUsername(ident), "failed", nil, RequestMeta(c))
		response.WriteProblem(c, http.StatusUnauthorized, "oidc login failed")
		return
	}
	user, err := d.Identity.UpsertExternalUser(ctx, "oidc", providerKey, ident.Subject,
		ident.Username, ident.DisplayName, ident.Email, RequestMeta(c))
	if err != nil {
		// Uniform failure exit: does not distinguish failures other than binding conflicts and external admin collision.
		d.Identity.AuditExternalLogin(ctx, "login_oidc", ident.Username, "failed", nil, RequestMeta(c))
		response.WriteProblem(c, http.StatusUnauthorized, "oidc login failed")
		return
	}
	d.Identity.RecordLoginSuccess(rateKey)
	d.Identity.AuditExternalLogin(ctx, "login_oidc", ident.Username, "succeeded", user, RequestMeta(c))
	issued, err := d.issueSession(c, user.ID)
	if err != nil {
		response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		return
	}
	IssueSessionCookies(c, issued, d.SecureCookie)
	c.Redirect(http.StatusFound, []byte("/"))
}

// identUsername falls back to empty string for audit snapshot when ident is nil on FinishLogin failure.
func identUsername(ident *identitysvc.OIDCIdentity) string {
	if ident == nil {
		return ""
	}
	return ident.Username
}

// ---- Current user ----

func (d *PlatformDeps) HandleCurrentUser(ctx context.Context, c *app.RequestContext) {
	id := session.FromContext(httpctx.From(c))
	if id == nil {
		response.WriteProblem(c, http.StatusUnauthorized, "authentication required")
		return
	}
	user, err := d.Identity.UserByID(httpctx.From(c), id.UserID)
	if err != nil {
		if errors.Is(err, identitysvc.ErrUserNotFound) {
			response.WriteProblem(c, http.StatusUnauthorized, "authentication required")
			return
		}
		response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		return
	}
	view := identitysvc.UserViewOf(user)
	provider, err := d.Identity.AuthProviderOf(httpctx.From(c), user.ID)
	if err != nil {
		response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		return
	}
	systemTimezone := d.Settings.TimezoneName(httpctx.From(c))
	isBuiltinAdmin, role, canAccessAdmin := currentUserRoleClaims(id)
	response.WriteSuccess(c, map[string]any{
		"id": view.ID, "username": view.Username, "display_name": view.DisplayName,
		"email": view.Email, "is_builtin_admin": isBuiltinAdmin, "role": role,
		"version": view.Version, "created_at": view.CreatedAt, "updated_at": view.UpdatedAt,
		"can_access_admin": canAccessAdmin, "auth_provider": provider, "system_timezone": systemTimezone,
	})
}

// HandleChangeMyPassword self-service password change (changeMyPassword). Revokes all sessions
// for the user upon success; client should redirect to the login page.
func (d *PlatformDeps) HandleChangeMyPassword(ctx context.Context, c *app.RequestContext) {
	id := session.FromContext(httpctx.From(c))
	if id == nil {
		response.WriteProblem(c, http.StatusUnauthorized, "authentication required")
		return
	}
	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if err := httpbind.JSON(c, &req); err != nil {
		response.WriteBusinessError(c, &response.BusinessError{
			Code: bizerr.CodeValidationFailed, Name: "VALIDATION_FAILED",
			Message: "Invalid request parameters",
		})
		return
	}
	if err := d.Identity.ChangeMyPassword(httpctx.From(c), id.UserID,
		req.OldPassword, req.NewPassword, RequestMeta(c)); err != nil {
		if !writeDomainError(c, err) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	response.WriteSuccess(c, nil)
}

// ---- Management surface: Users ----

func (d *PlatformDeps) HandleListUsers(ctx context.Context, c *app.RequestContext) {
	kind, ok := httpapi.FilterEnumQuery(c, "kind", "builtin_admin", "local_user")
	if !ok {
		return
	}
	items, next, err := d.Identity.ListUsers(httpctx.From(c), httpapi.IntQuery(c, "limit", 50), c.Query("after"), c.Query("q"), kind)
	if err != nil {
		if !writeDomainError(c, err) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	httpapi.WritePage(c, items, next)
}

func (d *PlatformDeps) HandleCreateUser(ctx context.Context, c *app.RequestContext) {
	var req struct {
		Username    string  `json:"username" binding:"required"`
		DisplayName string  `json:"display_name" binding:"required"`
		Email       *string `json:"email"`
		Password    string  `json:"password" binding:"required"`
		Role        *string `json:"role"`
	}
	if err := httpbind.JSON(c, &req); err != nil {
		response.WriteBusinessError(c, response.BusinessErrorFromCatalog(bizerr.CodeValidationFailed))
		return
	}
	email := ""
	if req.Email != nil {
		email = *req.Email
	}
	role := "user"
	if req.Role != nil && *req.Role != "" {
		role = *req.Role
	}
	view, err := d.Identity.CreateUser(httpctx.From(c), ActorOf(c), req.Username, req.DisplayName, email, req.Password, RequestMeta(c), role)
	if err != nil {
		if !writeDomainError(c, err) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	response.WriteSuccess(c, view)
}

func (d *PlatformDeps) HandleUpdateUser(ctx context.Context, c *app.RequestContext) {
	version, ok := httpapi.ParseIfMatch(c)
	if !ok {
		return
	}
	var req struct {
		DisplayName *string `json:"display_name"`
		Email       *string `json:"email"`
		Role        *string `json:"role"`
	}
	if err := httpbind.JSON(c, &req); err != nil {
		response.WriteBusinessError(c, response.BusinessErrorFromCatalog(bizerr.CodeValidationFailed))
		return
	}
	userID, ok := httpapi.IDParam(c, "user_id")
	if !ok {
		return
	}
	view, err := d.Identity.UpdateUser(httpctx.From(c), ActorOf(c), userID, version, req.DisplayName, req.Email, RequestMeta(c), req.Role)
	if err != nil {
		if !writeDomainError(c, err) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	response.WriteSuccess(c, view)
}

// HandleResetUserPassword resets a local non-builtin user's password as an administrator (resetUserPassword).
func (d *PlatformDeps) HandleResetUserPassword(ctx context.Context, c *app.RequestContext) {
	var req struct {
		NewPassword string `json:"new_password"`
	}
	if err := httpbind.JSON(c, &req); err != nil {
		response.WriteBusinessError(c, response.BusinessErrorFromCatalog(bizerr.CodeValidationFailed))
		return
	}
	userID, ok := httpapi.IDParam(c, "user_id")
	if !ok {
		return
	}
	if err := d.Identity.ResetUserPassword(httpctx.From(c), ActorOf(c), userID, req.NewPassword, RequestMeta(c)); err != nil {
		if !writeDomainError(c, err) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	response.WriteSuccess(c, nil)
}

func (d *PlatformDeps) HandleDeleteUser(ctx context.Context, c *app.RequestContext) {
	version, ok := httpapi.ParseIfMatch(c)
	if !ok {
		return
	}
	userID, ok := httpapi.IDParam(c, "user_id")
	if !ok {
		return
	}
	err := d.Identity.DeleteUser(httpctx.From(c), ActorOf(c), userID, version, RequestMeta(c))
	if err != nil {
		if !writeDomainError(c, err) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	response.WriteSuccess(c, nil)
}

func (d *PlatformDeps) HandleUserDeletionImpact(ctx context.Context, c *app.RequestContext) {
	userID, ok := httpapi.IDParam(c, "user_id")
	if !ok {
		return
	}
	impact, err := d.Identity.GetDeletionImpact(httpctx.From(c), ActorOf(c), userID)
	if err != nil {
		if !writeDomainError(c, err) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	response.WriteSuccess(c, impact)
}

// ---- Management surface: Identity Providers ----

type providerWriteRequest struct {
	ProviderKey   string          `json:"provider_key"`
	ProviderKind  string          `json:"provider_kind"`
	DisplayName   string          `json:"display_name"`
	Enabled       bool            `json:"enabled"`
	Configuration json.RawMessage `json:"configuration"`
	BindPassword  *secretInput    `json:"bind_password"`
	ClientSecret  *secretInput    `json:"client_secret"`
}

type secretInput struct {
	Value string `json:"value"`
}

func (r *providerWriteRequest) secret() []byte {
	for _, s := range []*secretInput{r.BindPassword, r.ClientSecret} {
		if s != nil && s.Value != "" {
			return []byte(s.Value)
		}
	}
	return nil
}

func (d *PlatformDeps) HandleListIdentityProviders(ctx context.Context, c *app.RequestContext) {
	items, next, err := d.Identity.ListProviders(httpctx.From(c), httpapi.IntQuery(c, "limit", 50), c.Query("after"))
	if err != nil {
		if !writeDomainError(c, err) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	httpapi.WritePage(c, items, next)
}

func (d *PlatformDeps) HandleCreateIdentityProvider(ctx context.Context, c *app.RequestContext) {
	var req providerWriteRequest
	if err := httpbind.JSON(c, &req); err != nil {
		response.WriteBusinessError(c, response.BusinessErrorFromCatalog(bizerr.CodeValidationFailed))
		return
	}
	view, err := d.Identity.CreateProvider(httpctx.From(c), ActorOf(c), req.ProviderKey, req.ProviderKind, req.DisplayName, req.Enabled, req.Configuration, req.secret(), RequestMeta(c))
	if err != nil {
		if !writeDomainError(c, err) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	response.WriteSuccess(c, view)
}

func (d *PlatformDeps) HandleGetIdentityProvider(ctx context.Context, c *app.RequestContext) {
	providerID, ok := httpapi.IDParam(c, "identity_provider_id")
	if !ok {
		return
	}
	view, err := d.Identity.GetProvider(httpctx.From(c), providerID)
	if err != nil {
		if !writeDomainError(c, err) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	response.WriteSuccess(c, view)
}

func (d *PlatformDeps) HandleReplaceIdentityProvider(ctx context.Context, c *app.RequestContext) {
	version, ok := httpapi.ParseIfMatch(c)
	if !ok {
		return
	}
	var req providerWriteRequest
	if err := httpbind.JSON(c, &req); err != nil {
		response.WriteBusinessError(c, response.BusinessErrorFromCatalog(bizerr.CodeValidationFailed))
		return
	}
	providerID, ok := httpapi.IDParam(c, "identity_provider_id")
	if !ok {
		return
	}
	view, err := d.Identity.ReplaceProvider(httpctx.From(c), ActorOf(c), providerID, version, req.DisplayName, req.Enabled, req.Configuration, req.secret(), RequestMeta(c))
	if err != nil {
		if !writeDomainError(c, err) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	response.WriteSuccess(c, view)
}

func (d *PlatformDeps) HandleDeleteIdentityProvider(ctx context.Context, c *app.RequestContext) {
	version, ok := httpapi.ParseIfMatch(c)
	if !ok {
		return
	}
	providerID, ok := httpapi.IDParam(c, "identity_provider_id")
	if !ok {
		return
	}
	err := d.Identity.DeleteProvider(httpctx.From(c), ActorOf(c), providerID, version, RequestMeta(c))
	if err != nil {
		if !writeDomainError(c, err) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	response.WriteSuccess(c, nil)
}

// HandleTestIdentityProviderConnection runs a connectivity test using saved configuration and Secret;
// result contains only stage and outcome, omitting bind password, Client Secret, or claims.
func (d *PlatformDeps) HandleTestIdentityProviderConnection(ctx context.Context, c *app.RequestContext) {
	providerID, ok := httpapi.IDParam(c, "identity_provider_id")
	if !ok {
		return
	}
	view, err := d.Identity.GetProvider(ctx, providerID)
	if err != nil {
		if !writeDomainError(c, err) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	stages := []string{"load_secret"}
	switch view.ProviderKind {
	case "ldap":
		_, cfg, secret, err := d.Identity.LDAPProviderByID(ctx, view.ID)
		if err != nil {
			// F12 #013: configuration/secret load failures use domain error mapping (1002, etc.)
			// instead of always returning 500.
			if !writeDomainError(c, err) {
				response.WriteProblem(c, http.StatusInternalServerError, "internal error")
			}
			return
		}
		stages = append(stages, "connect", "bind", "search")
		if err := identitysvc.LDAPConnectionTest(cfg, string(secret)); err != nil {
			response.WriteBusinessError(c, &response.BusinessError{Code: bizerr.CodeDatabaseUnavailable, Name: "DATABASE_UNAVAILABLE", Message: "LDAP connection test failed"})
			return
		}
	default:
		// Load by ID (symmetric with LDAP): disabled Providers can also run connectivity tests.
		_, cfg, secret, err := d.Identity.OIDCProviderByID(ctx, view.ID)
		if err != nil {
			if !writeDomainError(c, err) {
				response.WriteProblem(c, http.StatusInternalServerError, "internal error")
			}
			return
		}
		stages = append(stages, "discovery", "jwks")
		if _, err := identitysvc.NewOIDCProviderClient(ctx, cfg, string(secret)); err != nil {
			response.WriteBusinessError(c, &response.BusinessError{Code: bizerr.CodeDatabaseUnavailable, Name: "DATABASE_UNAVAILABLE", Message: "OIDC discovery failed"})
			return
		}
	}
	response.WriteSuccess(c, map[string]any{"stages": stages, "outcome": "succeeded"})
}

// ---- Trusted proxy & scheme helpers ----

// RequestScheme infers the externally visible request scheme (for building OIDC redirect_uri):
// trusts X-Forwarded-Proto only when connection comes from a trusted proxy CIDR and XFP is http or https,
// otherwise infers from request TLS state (NEW-AUTH-01: previously trusted XFP unconditionally,
// allowing untrusted sources to tamper with redirect_uri scheme; empty trusted list falls back to direct semantics).
func (d *PlatformDeps) RequestScheme(c *app.RequestContext) string {
	proto := string(c.GetHeader("X-Forwarded-Proto"))
	if (proto == "http" || proto == "https") &&
		clientip.RemoteInCIDRs(c.RemoteAddr().String(), clientip.Parse(d.TrustedProxies)) {
		return proto
	}
	if string(c.Request.Scheme()) == "https" {
		return "https"
	}
	return "http"
}

// currentUserRoleClaims computes the effective CurrentUser role flags from the
// request-scoped identity, which the dev view-as middleware may have downgraded.
func currentUserRoleClaims(id *session.Identity) (isBuiltinAdmin bool, role string, canAccessAdmin bool) {
	if id == nil {
		return false, "user", false
	}
	return id.IsBuiltinAdmin, id.Role, id.HasAdminAccess()
}
