package httpmiddleware

import (
	"context"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"go.uber.org/zap"

	"github.com/acorndb/portcullis/backend/biz/common/response"
	"github.com/acorndb/portcullis/backend/internal/logging"
)

// AccessLog emits access logs: operation uses route template to bound label cardinality,
// and field set follows required_log_fields in the observability contract.
func AccessLog(logger *zap.Logger) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		start := time.Now()
		c.Next(ctx)
		operation := c.FullPath()
		if operation == "" {
			operation = "unmatched"
		}
		status := c.Response.StatusCode()
		outcome := "success"
		switch {
		case status >= 500:
			outcome = "server_error"
		case status >= 400:
			outcome = "client_error"
		}
		requestID := response.RequestID(c)
		logging.Access(logger, requestID, requestID, operation, string(c.Method()), outcome, time.Since(start), status)
		// S18.75-B: c.Errors attached by handlers (whether mapped to business error or 500 fallback) are
		// logged as a separate warn-level detail line -- kept out of access log fields while preserving probe root causes.
		if len(c.Errors) > 0 {
			logger.Warn("handled_error_detail",
				zap.String("request_id", requestID),
				zap.String("operation", operation),
				zap.String("errors", c.Errors.String()))
		}
	}
}

// Recovery catches panics: stack traces go only to logs (unexpected_internal_error_only),
// while the HTTP response returns a Problem Details payload free of internal details.
func Recovery(logger *zap.Logger) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		defer func() {
			if rec := recover(); rec != nil && rec != http.ErrAbortHandler {
				logger.Error("unexpected_internal_error",
					zap.String("request_id", response.RequestID(c)),
					zap.Any("panic", rec),
					zap.String("stack", string(debug.Stack())),
				)
				c.Abort()
				response.WriteProblem(c, http.StatusInternalServerError, "internal error")
			}
		}()
		c.Next(ctx)
	}
}

// NotFound returns 404 Problem Details for unmatched routes.
func NotFound(ctx context.Context, c *app.RequestContext) {
	response.WriteProblem(c, http.StatusNotFound, "route not found")
}

// MethodNotAllowed returns 405 Problem Details for unsupported methods on known paths.
func MethodNotAllowed(ctx context.Context, c *app.RequestContext) {
	response.WriteProblem(c, http.StatusMethodNotAllowed, "method not allowed")
}
