package response

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/acorndb/portcullis/backend/pkg/hertzut"
)

func TestEnvelopeAndProblemDetails(t *testing.T) {
	// 1. WriteSuccess includes err_code=0, message=ok, data, request_id.
	c := hertzut.NewContext(http.MethodGet, "/", nil)
	SetRequestID(c, "req-ok-1")
	WriteSuccess(c, map[string]any{"k": "v"})
	if code := c.Response.StatusCode(); code != http.StatusOK {
		t.Fatalf("WriteSuccess status = %d, want 200", code)
	}
	var okEnv map[string]any
	if err := json.Unmarshal(c.Response.Body(), &okEnv); err != nil {
		t.Fatalf("decode WriteSuccess: %v", err)
	}
	if okEnv["err_code"] != float64(0) || okEnv["request_id"] != "req-ok-1" {
		t.Fatalf("unexpected WriteSuccess envelope: %+v", okEnv)
	}

	// 2. WriteCodedMessage auto-marks 1012 as retryable with retry_after_ms=1000.
	c1012 := hertzut.NewContext(http.MethodGet, "/", nil)
	SetRequestID(c1012, "req-1012")
	WriteCodedMessage(c1012, 1012, "busy", nil)
	var errEnv struct {
		ErrCode   int            `json:"err_code"`
		Retryable bool           `json:"retryable"`
		RequestID string         `json:"request_id"`
		Meta      map[string]any `json:"meta"`
	}
	if err := json.Unmarshal(c1012.Response.Body(), &errEnv); err != nil {
		t.Fatalf("decode 1012: %v", err)
	}
	if errEnv.ErrCode != 1012 || !errEnv.Retryable || errEnv.RequestID != "req-1012" || errEnv.Meta["retry_after_ms"] != float64(1000) {
		t.Fatalf("unexpected 1012 envelope: %+v", errEnv)
	}

	// 3. WriteProblem emits RFC 9457 application/problem+json without err_code.
	cp := hertzut.NewContext(http.MethodGet, "/", nil)
	SetRequestID(cp, "req-prob-500")
	WriteProblem(cp, http.StatusInternalServerError, "authorization guard not configured")
	if code := cp.Response.StatusCode(); code != http.StatusInternalServerError {
		t.Fatalf("WriteProblem status = %d, want 500", code)
	}
	if ct := cp.Response.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("WriteProblem Content-Type = %q, want application/problem+json", ct)
	}
	var prob ProblemDetails
	if err := json.Unmarshal(cp.Response.Body(), &prob); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if prob.Type != "about:blank" || prob.Status != 500 || prob.RequestID != "req-prob-500" || prob.Detail != "authorization guard not configured" {
		t.Fatalf("unexpected ProblemDetails: %+v", prob)
	}
}

func TestWriteSuccessNullData(t *testing.T) {
	c := hertzut.NewContext(http.MethodGet, "/ok", nil)
	WriteSuccess(c, nil)
	var body map[string]any
	if err := json.Unmarshal(c.Response.Body(), &body); err != nil {
		t.Fatal(err)
	}
	if body["data"] != nil {
		t.Errorf("data = %v, want null", body["data"])
	}
}

func TestWriteBusinessErrorShape(t *testing.T) {
	c := hertzut.NewContext(http.MethodPost, "/submit", nil)
	WriteBusinessError(c, &BusinessError{
		Code:      1003,
		Name:      "VERSION_CONFLICT",
		Message:   "The order has been updated by another operation; please refresh and retry.",
		Retryable: false,
		Meta:      map[string]any{"current_version": 8},
	})

	if code := c.Response.StatusCode(); code != http.StatusOK {
		t.Fatalf("business error must stay HTTP 200, got %d", code)
	}
	var body map[string]any
	if err := json.Unmarshal(c.Response.Body(), &body); err != nil {
		t.Fatal(err)
	}
	if body["err_code"].(float64) != 1003 {
		t.Errorf("err_code = %v", body["err_code"])
	}
	if body["retryable"] != false {
		t.Errorf("retryable = %v", body["retryable"])
	}
	meta := body["meta"].(map[string]any)
	if meta["current_version"].(float64) != 8 {
		t.Errorf("meta.current_version = %v", meta["current_version"])
	}
	if _, exists := body["name"]; exists {
		t.Error("symbolic name must not leak into responses")
	}
}
