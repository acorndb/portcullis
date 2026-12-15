// Package httpctx carries the request-scoped context.Context on a Hertz
// RequestContext.
//
// Hertz's protocol.Request intentionally has no Context()/WithContext() (unlike
// net/http.Request), so middleware and helpers that need the request context
// (cancellation, request id, authenticated identity) read it from here. The
// first middleware in the chain attaches the inbound context; middleware that
// enriches the context (session, dev view-as) re-attaches before calling
// Next(enriched).
package httpctx

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
)

// key is the RequestContext key storing the request context. It is private to
// this package so callers always go through Attach/From.
const key = "portcullis.request_context"

// Attach stores ctx on c. A nil context is ignored so From never returns nil.
func Attach(c *app.RequestContext, ctx context.Context) {
	if c == nil || ctx == nil {
		return
	}
	c.Set(key, ctx)
}

// From returns the context attached by Attach, or context.Background when the
// request did not pass through the attaching middleware (direct handler tests).
func From(c *app.RequestContext) context.Context {
	if c != nil {
		if v, ok := c.Get(key); ok {
			if ctx, ok := v.(context.Context); ok && ctx != nil {
				return ctx
			}
		}
	}
	return context.Background()
}
