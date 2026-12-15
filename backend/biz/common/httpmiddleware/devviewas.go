// devviewas.go implements the development-only "View as" role downgrade middleware (D18).
//
// In development mode only, an authenticated caller may pass X-Portcullis-Dev-View-As with one of
// the presets now below its own role ("user", and "dba" for administrators) to preview the
// corresponding UI and authorization behavior without mutating the persisted session. Production
// builds unconditionally ignore the header, and privilege escalation (such as "admin") is never
// permitted in any environment.
package httpmiddleware

import (
	"context"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"

	session "github.com/acorndb/portcullis/backend/internal/session"
	"github.com/acorndb/portcullis/backend/pkg/httpctx"
)

// DevViewAsHeader specifies the development-only role downgrade preset header.
const DevViewAsHeader = "X-Portcullis-Dev-View-As"

// DevViewAs downgrades the request-scoped session Identity when enabled is true and
// X-Portcullis-Dev-View-As carries "user", or "dba" from an administrator. When enabled is
// false (production), the header is unconditionally ignored.
func DevViewAs(enabled bool) app.HandlerFunc {
	if !enabled {
		return func(ctx context.Context, c *app.RequestContext) {
			c.Next(ctx)
		}
	}
	return func(ctx context.Context, c *app.RequestContext) {
		preset := strings.ToLower(strings.TrimSpace(string(c.GetHeader(DevViewAsHeader))))
		switch preset {
		case "user", "dba":
			id := session.FromContext(httpctx.From(c))
			if id == nil {
				break
			}
			role := "user"
			if preset == "dba" {
				// dba is a broader role than user: only an actual admin may preview it.
				if !id.HasAdminAccess() {
					break
				}
				role = "dba"
			}
			downgraded := *id
			downgraded.IsBuiltinAdmin = false
			downgraded.Role = role
			ctx = session.WithIdentity(ctx, &downgraded)
			httpctx.Attach(c, ctx)
		}
		c.Next(ctx)
	}
}
