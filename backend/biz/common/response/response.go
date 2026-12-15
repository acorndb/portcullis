// Package response writes the v4 HTTP response protocol (H001): success and
// business-error envelopes plus RFC 9457 Problem Details. It owns response
// serialization only; request parsing lives in biz/common/httpapi and
// middleware in biz/common/httpmiddleware.
package response

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/cloudwego/hertz/pkg/app"

	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
)

// requestIDKey is the Hertz request-context key storing the correlation ID.
const requestIDKey = "request_id"

// BusinessError is the typed representation of a business-layer conclusion.
// The transport layer maps it without altering semantics.
type BusinessError struct {
	Code      int
	Name      string // Symbolic name, used only for log indexing and omitted from HTTP responses
	Message   string // Localizable message
	Retryable bool
	Meta      map[string]any // Key set stabilized per error catalog
}

func (e *BusinessError) Error() string {
	return fmt.Sprintf("business error %d(%s): %s", e.Code, e.Name, e.Message)
}

// ProblemDetails follows RFC 9457; type is fixed to about:blank and title uses the standard HTTP status phrase.
type ProblemDetails struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Detail    string `json:"detail,omitempty"`
	RequestID string `json:"request_id"`
}

// RequestID returns the Request ID of the current request, or empty string if the middleware is absent.
func RequestID(c *app.RequestContext) string {
	return c.GetString(requestIDKey)
}

// SetRequestID stores the request correlation ID for envelope and Problem Details writers.
func SetRequestID(c *app.RequestContext, id string) {
	c.Set(requestIDKey, id)
}

// WriteSuccess writes an HTTP 200 success envelope; data may be nil.
func WriteSuccess(c *app.RequestContext, data any) {
	c.JSON(http.StatusOK, map[string]any{
		"err_code":   0,
		"message":    "ok",
		"data":       data,
		"request_id": RequestID(c),
	})
}

// WriteBusinessError writes an HTTP 200 business error envelope.
// Sensitive SQL, credentials, raw Provider responses, and internal stack traces must never enter Message or Meta.
func WriteBusinessError(c *app.RequestContext, e *BusinessError) {
	envelope := map[string]any{
		"err_code":   e.Code,
		"message":    e.Message,
		"data":       nil,
		"request_id": RequestID(c),
		"retryable":  e.Retryable,
	}
	if e.Meta != nil {
		envelope["meta"] = e.Meta
	}
	c.JSON(http.StatusOK, envelope)
}

// BusinessErrorFromCatalog returns a business error whose name and message come from the central catalog.
func BusinessErrorFromCatalog(code int) *BusinessError {
	entry, _ := bizerr.Lookup(code)
	return &BusinessError{Code: code, Name: entry.Name, Message: entry.Message}
}

// WriteCoded writes a canonical HTTP 200 business error envelope using the catalog
// name and message, and marks 1012 SYSTEM_CAPACITY_EXHAUSTED retryable with retry_after_ms=1000.
func WriteCoded(c *app.RequestContext, code int, meta map[string]any) {
	WriteCodedMessage(c, code, "", meta)
}

// WriteCodedMessage writes a catalog-coded business error with a caller-provided
// user-facing message; an empty message falls back to the catalog entry.
func WriteCodedMessage(c *app.RequestContext, code int, message string, meta map[string]any) {
	be := BusinessErrorFromCatalog(code)
	if message != "" {
		be.Message = message
	}
	if code == bizerr.CodeSystemCapacityExhausted {
		be.Retryable = true
		cloned := make(map[string]any, len(meta)+1)
		for k, v := range meta {
			cloned[k] = v
		}
		if _, ok := cloned["retry_after_ms"]; !ok {
			cloned["retry_after_ms"] = 1000
		}
		meta = cloned
	}
	be.Meta = meta
	WriteBusinessError(c, be)
}

// WriteCodedError writes err as a business error envelope when it carries a Coded
// conclusion (code, name, message, meta); it returns false otherwise so callers can
// fall back to a transport Problem Details response.
func WriteCodedError(c *app.RequestContext, err error) bool {
	if err == nil {
		return true
	}
	coded, ok := bizerr.Resolve(err)
	if !ok {
		return false
	}
	WriteCodedMessage(c, coded.BizCode(), coded.BizMessage(), coded.BizMeta())
	return true
}

// RespondErr writes a coded error envelope, falling back to an RFC 9457 500 Problem.
func RespondErr(c *app.RequestContext, err error) {
	if !WriteCodedError(c, err) {
		WriteProblem(c, http.StatusInternalServerError, "internal error")
	}
}

// WriteProblem writes an RFC 9457 Problem Details response with a real HTTP error status.
// Media type is fixed to application/problem+json and carries no business err_code.
func WriteProblem(c *app.RequestContext, status int, detail string) {
	body, err := json.Marshal(ProblemDetails{
		Type:      "about:blank",
		Title:     http.StatusText(status),
		Status:    status,
		Detail:    detail,
		RequestID: RequestID(c),
	})
	if err != nil {
		c.Data(status, "application/problem+json; charset=utf-8", fmt.Appendf(nil, `{"type":"about:blank","status":%d}`, status))
		return
	}
	c.Data(status, "application/problem+json; charset=utf-8", body)
}
