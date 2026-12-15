package httpmiddleware

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/google/uuid"

	"github.com/acorndb/portcullis/backend/biz/common/response"
	"github.com/acorndb/portcullis/backend/pkg/httpctx"
)

// HeaderRequestID is the sole ingress header accepted for an external Request ID.
const HeaderRequestID = "X-Request-ID"

type ctxRequestIDKey struct{}

// RequestID generates or adopts a Request ID at ingress (preferring UUIDv7),
// echoes it in the response header, and injects it into both the Hertz context and the
// request context.
//
// Adoption rule: accepted only when provided by upstream as a valid UUID (assuming trusted gateway);
// otherwise generated server-side, never trusting or echoing malformed values.
func RequestID() app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		id := newRequestID(string(c.GetHeader(HeaderRequestID)))
		response.SetRequestID(c, id)
		c.Response.Header.Set(HeaderRequestID, id)
		ctx = context.WithValue(ctx, ctxRequestIDKey{}, id)
		httpctx.Attach(c, ctx)
		c.Next(ctx)
	}
}

// RequestIDFromContext reads the Request ID for non-HTTP callers (workers, background tasks).
func RequestIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(ctxRequestIDKey{}).(string)
	return id
}

func newRequestID(incoming string) string {
	if incoming != "" {
		if _, err := uuid.Parse(incoming); err == nil {
			return incoming
		}
	}
	if id, err := uuid.NewV7(); err == nil {
		return id.String()
	}
	return uuid.NewString()
}
