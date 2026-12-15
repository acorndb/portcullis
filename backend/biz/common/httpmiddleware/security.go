// security.go HTTP boundary security middleware:
//   - RequireSameOrigin: same-origin validation for anonymous auth entry points (SEC-0004);
//   - SecurityHeaders: unified CSP/nosniff/XFO/Referrer-Policy/HSTS
//     security response headers (SEC-0012/SEC-0033);
//   - APINoStore: Cache-Control: no-store for /api/* responses (SEC-0034);
//   - BodyLimit: unified request body size limit (SEC-0023).
package httpmiddleware

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/biz/common/response"
)

// RequireSameOrigin validates request origin on anonymous auth entry points (SEC-0004;
// api-conventions S8 "state-changing requests must pass same-origin checks").
// Login CSRF relies on cross-site forms / top-level POSTs planting an attacker session into a victim browser:
// browser cross-site requests carrying an Origin/Referer mismatching Host or
// Sec-Fetch-Site: cross-site are rejected with 403; non-browser clients omitting all three
// headers (CLI, probes, httptest cases) are allowed through.
//
// Not applicable to IdP redirect navigation endpoints (e.g. OIDC callback, Review R2 [High]): those
// requests are cross-site top-level GET navigations initiated by IdP 302 redirects -- real browsers
// send Sec-Fetch-Site: cross-site and an IdP-domain Referer, both of which this middleware would reject
// with 403. Browser-side defense for such endpoints is provided by one-time credential binding: OIDC
// callback verifies the HttpOnly+SameSite=Lax state cookie set during start (403 state mismatch) and PKCE.
// Mount only on site-initiated anonymous write entry points (login/register/ldap login/oidc start).
func RequireSameOrigin() app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		if !sameOriginRequest(c) {
			response.WriteProblem(c, http.StatusForbidden, "cross-site request rejected")
			c.Abort()
			return
		}
		c.Next(ctx)
	}
}

// SameOriginRequest exposes the same-origin predicate for guards that combine
// it with another check in one handler without advancing the chain first.
func SameOriginRequest(c *app.RequestContext) bool {
	return sameOriginRequest(c)
}

// sameOriginRequest reports whether the request origin is acceptable:
//   - Sec-Fetch-Site present and equal to cross-site: reject (set by browser,
//     cannot be forged as same-origin in cross-site contexts);
//   - Origin present: must be a valid URL other than "null" with host matching request Host;
//   - Origin absent but Referer present: parsed host must match request Host;
//   - All three absent: treated as non-browser client and allowed.
func sameOriginRequest(c *app.RequestContext) bool {
	host := string(c.Host())
	if site := strings.TrimSpace(string(c.GetHeader("Sec-Fetch-Site"))); site != "" {
		if strings.EqualFold(site, "cross-site") {
			return false
		}
	}
	origin := strings.TrimSpace(string(c.GetHeader("Origin")))
	if origin != "" {
		if strings.EqualFold(origin, "null") {
			return false
		}
		u, err := url.Parse(origin)
		if err != nil || u.Host == "" || !equalHost(u.Host, host) {
			return false
		}
		return true
	}
	if referrer := strings.TrimSpace(string(c.GetHeader("Referer"))); referrer != "" {
		u, err := url.Parse(referrer)
		if err != nil || u.Host == "" || !equalHost(u.Host, host) {
			return false
		}
	}
	return true
}

// equalHost compares hosts (including port) case-insensitively.
func equalHost(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

// ContentSecurityPolicy unified CSP for SPA and API responses (SEC-0012). CSP directives are verified
// against frontend/dist artifacts: index.html has no inline scripts; Monaco workers load from same origin
// via new Worker(new URL('/assets/*.worker-*.js')); SQL editor CSS uses inline data:image/png and
// data:image/svg+xml images; fonts are self-hosted woff2/ttf (/fonts and /assets). Thus script/worker/font/connect
// are restricted to 'self', style retains 'unsafe-inline' (for runtime style tags injected by UI libraries),
// and img allows data:.
const ContentSecurityPolicy = "default-src 'self'; script-src 'self'; " +
	"style-src 'self' 'unsafe-inline'; img-src 'self' data:; " +
	"font-src 'self'; connect-src 'self'; worker-src 'self'; " +
	"frame-ancestors 'none'; object-src 'none'; base-uri 'self'; " +
	"form-action 'self'"

// HSTSHeaderValue HSTS is emitted only on TLS requests (SEC-0033). Under RFC 6797 user agents
// ignore HSTS over plaintext HTTP, so we emit it only over TLS for semantic accuracy; deployments terminating
// TLS at a load balancer take effect once trusted proxy detection is wired (see SEC-0005 fix notes).
const HSTSHeaderValue = "max-age=31536000"

// SecurityHeaders attaches security response headers to all responses (API and SPA).
// Must be registered before Recovery so panic fallback responses also carry security headers.
func SecurityHeaders() app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		h := &c.Response.Header
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", ContentSecurityPolicy)
		if string(c.Request.Scheme()) == "https" {
			h.Set("Strict-Transport-Security", HSTSHeaderValue)
		}
		c.Next(ctx)
	}
}

// APINoStore sets Cache-Control: no-store on all /api and /api/* responses
// (SEC-0034): sensitive GETs such as query result pages, Evidence, change order details, and Reveals
// must never be cached by browsers or shared proxies; SPA static assets (content-hashed filenames)
// are unaffected and retain the assets handler caching policy.
func APINoStore() app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		if p := string(c.Path()); p == "/api" || strings.HasPrefix(p, "/api/") {
			c.Response.Header.Set("Cache-Control", "no-store")
		}
		c.Next(ctx)
	}
}

// DefaultMaxRequestBodyBytes default unified request body size limit (SEC-0023): maximum
// business payload boundary is a 32MiB SQL batch, so the global default uses a 2x margin of 64MiB.
// Deployments requiring a tighter cap can override via ServeDeps.MaxRequestBodyBytes.
const DefaultMaxRequestBodyBytes int64 = 64 << 20

// BodyLimit rejects requests whose declared Content-Length exceeds the limit with
// 413 Problem Details (SEC-0023). The hard cap for chunked/unknown-length bodies is enforced by
// the Hertz engine option server.WithMaxRequestBodySize at wiring time; Hertz rejects those at the
// protocol layer before the handler runs.
func BodyLimit(limit int64) app.HandlerFunc {
	if limit <= 0 {
		limit = DefaultMaxRequestBodyBytes
	}
	return func(ctx context.Context, c *app.RequestContext) {
		length := c.Request.Header.ContentLength()
		// Hertz buffers the request body before dispatching (unless stream mode is
		// enabled), so the buffered size also covers chunked/unknown-length bodies.
		if (length >= 0 && int64(length) > limit) || int64(len(c.Request.Body())) > limit {
			response.WriteProblem(c, http.StatusRequestEntityTooLarge, "request body too large")
			c.Abort()
			return
		}
		c.Next(ctx)
	}
}
