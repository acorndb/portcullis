package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/biz/common/response"
	"github.com/acorndb/portcullis/backend/pkg/hertzut"
)

func TestRequireCursorRejectsMalformedCursorsWith1001(t *testing.T) {

	badCursors := []string{
		"no-pipe",
		"|only-id",
		"not-a-timestamp|550e8400-e29b-41d4-a716-446655440000",
		"2026-11-25T10:00:00Z|",
		"2026-11-25T10:00:00Z|bad id",
	}

	r := hertzut.New()
	r.GET("/probe", func(ctx context.Context, c *app.RequestContext) {
		after, ok := RequireCursor(c)
		if !ok {
			return
		}
		response.WriteSuccess(c, map[string]any{"after": after})
	})

	for _, raw := range badCursors {
		req := httptest.NewRequest(http.MethodGet, "/probe?after="+url.QueryEscape(raw), nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("cursor %q: expected HTTP 200 business envelope, got %d body=%s", raw, rec.Code, rec.Body.String())
		}
		var env struct {
			ErrCode int    `json:"err_code"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("cursor %q: decode envelope: %v", raw, err)
		}
		if env.ErrCode != 1001 || env.Message == "" {
			t.Fatalf("cursor %q: got err_code=%d message=%q, want 1001", raw, env.ErrCode, env.Message)
		}
	}

	// Valid canonical microsecond and legacy RFC3339Nano cursors must pass.
	goodCursors := []string{
		"2026-11-25T10:00:00.123456Z|550e8400-e29b-41d4-a716-446655440000",
		"2026-11-25T10:00:00.123456789Z|550e8400-e29b-41d4-a716-446655440000",
		"2026-11-25T10:00:00Z|550e8400-e29b-41d4-a716-446655440000",
	}
	for _, raw := range goodCursors {
		req := httptest.NewRequest(http.MethodGet, "/probe?after="+url.QueryEscape(raw), nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("good cursor %q: HTTP %d body=%s", raw, rec.Code, rec.Body.String())
		}
		var env struct {
			ErrCode int `json:"err_code"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("good cursor %q: decode: %v", raw, err)
		}
		if env.ErrCode != 0 {
			t.Fatalf("good cursor %q: unexpected err_code=%d body=%s", raw, env.ErrCode, rec.Body.String())
		}
	}
}

func TestRequireIDCursor(t *testing.T) {
	badCursors := []string{"abc", "0", "-1", "1.5", "550e8400-e29b-41d4-a716-446655440000"}
	goodCursors := []string{"1", "42", "9223372036854775807"}

	r := hertzut.New()
	r.GET("/probe", func(ctx context.Context, c *app.RequestContext) {
		after, ok := RequireIDCursor(c)
		if !ok {
			return
		}
		response.WriteSuccess(c, map[string]any{"after": after})
	})

	for _, raw := range badCursors {
		req := httptest.NewRequest(http.MethodGet, "/probe?after="+url.QueryEscape(raw), nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var env struct {
			ErrCode int `json:"err_code"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("cursor %q: decode envelope: %v", raw, err)
		}
		if env.ErrCode != 1001 {
			t.Fatalf("cursor %q: got err_code=%d, want 1001", raw, env.ErrCode)
		}
	}

	for _, raw := range goodCursors {
		req := httptest.NewRequest(http.MethodGet, "/probe?after="+url.QueryEscape(raw), nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var env struct {
			ErrCode int `json:"err_code"`
			Data    struct {
				After string `json:"after"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("good cursor %q: decode: %v", raw, err)
		}
		if env.ErrCode != 0 || env.Data.After != raw {
			t.Fatalf("good cursor %q: got err_code=%d after=%q body=%s", raw, env.ErrCode, env.Data.After, rec.Body.String())
		}
	}
}

func TestParseIfMatch(t *testing.T) {
	for _, bad := range []string{"", "1", `"0"`, `"-5"`, `"abc"`, `""`, `"1`} {
		c := hertzut.NewContext(http.MethodPut, "/", nil)
		if bad != "" {
			c.Request.Header.Set("If-Match", bad)
		}
		if v, ok := ParseIfMatch(c); ok || v != 0 {
			t.Fatalf("ParseIfMatch(%q) = (%d, %v), want (0, false)", bad, v, ok)
		}
		if code := c.Response.StatusCode(); code != http.StatusOK || !strings.Contains(string(c.Response.Body()), `"err_code":1001`) {
			t.Fatalf("ParseIfMatch(%q) body = %d %s", bad, code, c.Response.Body())
		}
	}
	c := hertzut.NewContext(http.MethodPut, "/", nil)
	c.Request.Header.Set("If-Match", `"42"`)
	if v, ok := ParseIfMatch(c); !ok || v != 42 {
		t.Fatalf("ParseIfMatch(\"42\") = (%d, %v), want (42, true)", v, ok)
	}
}
