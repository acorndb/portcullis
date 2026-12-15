// Package httpapi provides request-side helpers bound to the v4 HTTP contract:
// query/path parameter parsing, list filters, idempotency and If-Match validation.
// Helpers write the 1001 validation envelope on invalid input and report ok=false,
// so handlers keep their parse-or-return shape without duplicating the protocol.
package httpapi

import (
	"strconv"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/google/uuid"

	"github.com/acorndb/portcullis/backend/biz/common/response"
	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	session "github.com/acorndb/portcullis/backend/internal/session"
	"github.com/acorndb/portcullis/backend/pkg/httpctx"
	"github.com/acorndb/portcullis/backend/pkg/pagecursor"
)

// Identity returns the authenticated session identity, or nil when no session
// was attached to the request.
func Identity(c *app.RequestContext) *session.Identity {
	return session.FromContext(httpctx.From(c))
}

// Validation writes the 1001 VALIDATION_FAILED envelope with msg; an empty msg
// falls back to the catalog message.
func Validation(c *app.RequestContext, msg string) {
	response.WriteCodedMessage(c, bizerr.CodeValidationFailed, msg, nil)
}

// RCP-20261105-ADMIN-LIST-FIELD-FILTERS: per-column filter parameters for the four admin list endpoints.
// Uniform parsing rules: empty string = omitted; enums accept only contract values; booleans accept only true/false;
// UUIDs must parse cleanly. Invalid values always return 1001 without silent fallback.

func FilterEnumQuery(c *app.RequestContext, name string, allowed ...string) (string, bool) {
	raw := strings.TrimSpace(c.Query(name))
	if raw == "" {
		return "", true
	}
	for _, candidate := range allowed {
		if raw == candidate {
			return raw, true
		}
	}
	Validation(c, "")
	return "", false
}

func FilterBoolQuery(c *app.RequestContext, name string) (*bool, bool) {
	raw := strings.TrimSpace(c.Query(name))
	if raw == "" {
		return nil, true
	}
	value := raw == "true"
	if !value && raw != "false" {
		Validation(c, "")
		return nil, false
	}
	return &value, true
}

func FilterUUIDQuery(c *app.RequestContext, name string) (string, bool) {
	raw := strings.TrimSpace(c.Query(name))
	if raw == "" {
		return "", true
	}
	if _, err := uuid.Parse(raw); err != nil {
		Validation(c, "Invalid resource identifier")
		return "", false
	}
	return raw, true
}

func IntQuery(c *app.RequestContext, name string, def int) int {
	raw := c.Query(name)
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return v
}

func WritePage(c *app.RequestContext, items any, next *string) {
	var nextVal any
	if next != nil {
		nextVal = *next
	}
	response.WriteSuccess(c, map[string]any{
		"items": items,
		"page":  map[string]any{"next_cursor": nextVal, "has_more": next != nil},
	})
}

// IDParam parses a bigint path parameter, writing a 1001 envelope on failure.
func IDParam(c *app.RequestContext, name string) (int64, bool) {
	raw := strings.TrimSpace(c.Param(name))
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		Validation(c, "Invalid resource identifier")
		return 0, false
	}
	return id, true
}

// IDQuery parses an optional bigint query parameter (empty -> 0).
func IDQuery(c *app.RequestContext, name string) (int64, bool) {
	raw := strings.TrimSpace(c.Query(name))
	if raw == "" {
		return 0, true
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		Validation(c, "Invalid resource identifier")
		return 0, false
	}
	return id, true
}

// UUIDParam validates a path parameter as a UUID, writing a 1001 envelope on failure.
func UUIDParam(c *app.RequestContext, name string) (string, bool) {
	raw := c.Param(name)
	if _, err := uuid.Parse(raw); err != nil {
		Validation(c, "Invalid resource identifier")
		return "", false
	}
	return raw, true
}

// RequireCursor validates the optional "after" pagination cursor.
func RequireCursor(c *app.RequestContext) (string, bool) {
	raw := c.Query("after")
	if raw != "" {
		if _, _, err := pagecursor.Decode(raw); err != nil {
			Validation(c, "Invalid pagination cursor")
			return "", false
		}
	}
	return raw, true
}

// RequireIDCursor validates the optional "after" keyset cursor, a positive row id.
func RequireIDCursor(c *app.RequestContext) (string, bool) {
	raw := strings.TrimSpace(string(c.Query("after")))
	if raw == "" {
		return "", true
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		Validation(c, "Invalid pagination cursor")
		return "", false
	}
	return raw, true
}

// IdemKey validates the required Idempotency-Key header.
func IdemKey(c *app.RequestContext) (string, bool) {
	key := strings.TrimSpace(string(c.GetHeader("Idempotency-Key")))
	if key == "" || len(key) > 128 {
		Validation(c, "Invalid Idempotency-Key")
		return "", false
	}
	return key, true
}

// ParseIfMatch strictly parses the If-Match optimistic concurrency version (quoted positive integer "N").
// Missing, unquoted, or non-positive values write a 1001 VALIDATION_FAILED business error and return false.
func ParseIfMatch(c *app.RequestContext) (int64, bool) {
	raw := strings.TrimSpace(string(c.GetHeader("If-Match")))
	if len(raw) < 3 || raw[0] != '"' || raw[len(raw)-1] != '"' {
		Validation(c, "If-Match header must be a quoted version number")
		return 0, false
	}
	v, err := strconv.ParseInt(raw[1:len(raw)-1], 10, 64)
	if err != nil || v < 1 {
		Validation(c, "Invalid If-Match version")
		return 0, false
	}
	return v, true
}
