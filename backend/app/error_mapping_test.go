package app_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/acorndb/portcullis/backend/biz/common/response"
	"github.com/acorndb/portcullis/backend/biz/service/database"
	"github.com/acorndb/portcullis/backend/biz/service/settings"
	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	"github.com/acorndb/portcullis/backend/internal/tasks"
	"github.com/acorndb/portcullis/backend/pkg/hertzut"
)

func TestRespondErrUnifiedCodedAndSentinelProfiles(t *testing.T) {

	// Load canonical error codes and operation error profiles to assert contract alignment.
	catalogRaw, err := os.ReadFile(filepath.Join("..", "..", "idl", "contracts", "error-codes.json"))
	if err != nil {
		t.Fatalf("read error-codes.json: %v", err)
	}
	var catalog struct {
		BusinessErrors []struct {
			Code         int    `json:"err_code"`
			Name         string `json:"name"`
			Retryability string `json:"retryability"`
		} `json:"business_errors"`
	}
	if err := json.Unmarshal(catalogRaw, &catalog); err != nil {
		t.Fatalf("parse error-codes.json: %v", err)
	}
	codeByName := make(map[string]int, len(catalog.BusinessErrors))
	for _, entry := range catalog.BusinessErrors {
		codeByName[entry.Name] = entry.Code
	}

	profilesRaw, err := os.ReadFile(filepath.Join("..", "..", "idl", "contracts", "operation-error-profiles.json"))
	if err != nil {
		t.Fatalf("read operation-error-profiles.json: %v", err)
	}
	var profilesDoc struct {
		Profiles map[string]struct {
			ErrCodes []int `json:"err_codes"`
		} `json:"profiles"`
	}
	if err := json.Unmarshal(profilesRaw, &profilesDoc); err != nil {
		t.Fatalf("parse operation-error-profiles.json: %v", err)
	}

	// Verify all 6 domain *Error types satisfy bizerr.Coded at compile time.
	var (
		_ bizerr.Coded = (*bizerr.CodedError)(nil)
		_ bizerr.Coded = (*bizerr.CodedError)(nil)
		_ bizerr.Coded = (*bizerr.CodedError)(nil)
		_ bizerr.Coded = (*bizerr.CodedError)(nil)
		_ bizerr.Coded = (*bizerr.CodedError)(nil)
		_ bizerr.Coded = (*bizerr.CodedError)(nil)
	)

	cases := []struct {
		name          string
		err           error
		profile       string
		contractName  string
		wantCode      int
		wantRetryable bool
		wantMetaKey   string
		wantMetaVal   string
	}{
		{
			name:         "assistant_out_of_scope",
			err:          bizerr.AssistantOutOfScope("not db"),
			profile:      "assistant_message_send",
			contractName: "ASSISTANT_OUT_OF_SCOPE",
			wantCode:     6001,
		},
		{
			name:          "assistant_capacity_retryable",
			err:           bizerr.SystemCapacityExhausted("busy"),
			contractName:  "SYSTEM_CAPACITY_EXHAUSTED",
			wantCode:      1012,
			wantRetryable: true,
			wantMetaKey:   "retry_after_ms",
		},
		{
			name:         "changeorder_submission_gate_colon_reason",
			err:          bizerr.SubmissionGateFailed("blocking_findings"),
			profile:      "draft_submit",
			contractName: "SUBMISSION_GATE_FAILED",
			wantCode:     2013,
			wantMetaKey:  "reason",
			wantMetaVal:  "blocking_findings",
		},
		{
			name:         "changeorder_not_frozen_actor",
			err:          bizerr.NotFrozenActor(),
			profile:      "order_decision",
			contractName: "NOT_FROZEN_ACTOR",
			wantCode:     3001,
		},
		{
			name:         "diagnostics_snapshot_rate_limited",
			err:          bizerr.DiagnosticsSnapshotRateLimited(30),
			contractName: "DIAGNOSTICS_SNAPSHOT_RATE_LIMITED",
			wantCode:     7006,
			wantMetaKey:  "retry_after_seconds",
		},
		{
			name:         "query_cursor_invalid_with_detail",
			err:          bizerr.QueryCursorInvalid().WithDetail("cursor_owner_mismatch"),
			contractName: "QUERY_CURSOR_INVALID",
			wantCode:     4010,
			wantMetaKey:  "detail",
			wantMetaVal:  "cursor_owner_mismatch",
		},
		{
			name:         "review_provider_failed_with_detail_and_fields",
			err:          &bizerr.CodedError{Code: bizerr.CodeAIProviderFailed, Name: "AI_PROVIDER_FAILED", Detail: "upstream_502", Fields: map[string][]string{"model": {"unsupported"}}},
			profile:      "draft_review",
			contractName: "AI_PROVIDER_FAILED",
			wantCode:     2011,
			wantMetaKey:  "detail",
			wantMetaVal:  "upstream_502",
		},
		{
			name:         "settings_sentinel_token_invalid",
			err:          settings.ErrTokenInvalid,
			profile:      "settings_replace",
			contractName: "PRECONDITION_REQUIRED",
			wantCode:     1011,
		},
		{
			name:          "tasks_queue_full_retryable",
			err:           tasks.ErrQueueFull,
			profile:       "connection_test",
			contractName:  "SYSTEM_CAPACITY_EXHAUSTED",
			wantCode:      1012,
			wantRetryable: true,
			wantMetaKey:   "retry_after_ms",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.contractName != "" {
				if gotCatalogCode, ok := codeByName[tc.contractName]; !ok {
					t.Fatalf("contract name %q missing from error-codes.json", tc.contractName)
				} else if gotCatalogCode != tc.wantCode {
					t.Fatalf("catalog code for %q = %d, want %d", tc.contractName, gotCatalogCode, tc.wantCode)
				}
			}
			if tc.profile != "" {
				profile, ok := profilesDoc.Profiles[tc.profile]
				if !ok {
					t.Fatalf("profile %q missing from operation-error-profiles.json", tc.profile)
				}
				found := false
				for _, code := range profile.ErrCodes {
					if code == tc.wantCode {
						found = true
						break
					}
				}
				if !found {
					t.Fatalf("error code %d (%s) not allowed by profile %q (%v)", tc.wantCode, tc.contractName, tc.profile, profile.ErrCodes)
				}
			}

			c := hertzut.NewContext(http.MethodGet, "/", nil)
			response.SetRequestID(c, "req-"+tc.name)
			response.RespondErr(c, tc.err)

			if c.Response.StatusCode() != http.StatusOK {
				t.Fatalf("HTTP status = %d, want 200 (body=%s)", c.Response.StatusCode(), string(c.Response.Body()))
			}
			var env struct {
				ErrCode   int            `json:"err_code"`
				Message   string         `json:"message"`
				RequestID string         `json:"request_id"`
				Retryable bool           `json:"retryable"`
				Meta      map[string]any `json:"meta"`
			}
			if err := json.Unmarshal(c.Response.Body(), &env); err != nil {
				t.Fatalf("decode envelope: %v", err)
			}
			if env.ErrCode != tc.wantCode || env.Retryable != tc.wantRetryable || env.RequestID != "req-"+tc.name || env.Message == "" {
				t.Fatalf("unexpected envelope: %+v (want code=%d retryable=%v)", env, tc.wantCode, tc.wantRetryable)
			}
			if tc.wantMetaKey != "" {
				val, ok := env.Meta[tc.wantMetaKey]
				if !ok {
					t.Fatalf("expected meta[%q] in %+v", tc.wantMetaKey, env.Meta)
				}
				if tc.wantMetaVal != "" && val != tc.wantMetaVal {
					t.Fatalf("meta[%q] = %v, want %q", tc.wantMetaKey, val, tc.wantMetaVal)
				}
			}
		})
	}

	// Unrecognized internal error must emit RFC 9457 500 Problem Details without leaking error text.
	c := hertzut.NewContext(http.MethodGet, "/", nil)
	response.SetRequestID(c, "req-internal-500")
	response.RespondErr(c, errors.New("pq: secret connection string leaked"))
	if c.Response.StatusCode() != http.StatusInternalServerError {
		t.Fatalf("internal error HTTP status = %d, want 500", c.Response.StatusCode())
	}
	if ct := c.Response.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("internal error Content-Type = %q, want application/problem+json", ct)
	}
	if strings.Contains(string(c.Response.Body()), "secret connection string") {
		t.Fatalf("internal error leaked raw message: %s", string(c.Response.Body()))
	}
}

func TestWriteCodedErrorReviewCapacityRetryableAndMeta(t *testing.T) {
	c := hertzut.NewContext(http.MethodPost, "/api/v4/change-drafts/1/runs", nil)
	if !response.WriteCodedError(c, &bizerr.CodedError{
		Code:   1012,
		Name:   "SYSTEM_CAPACITY_EXHAUSTED",
		Detail: "active sql memory budget exhausted",
	}) {
		t.Fatal("expected review Coded error to be handled")
	}
	var body struct {
		ErrCode   int            `json:"err_code"`
		Retryable bool           `json:"retryable"`
		Meta      map[string]any `json:"meta"`
	}
	if err := json.Unmarshal(c.Response.Body(), &body); err != nil {
		t.Fatal(err)
	}
	if body.ErrCode != 1012 || !body.Retryable || body.Meta["retry_after_ms"] != float64(1000) {
		t.Fatalf("unexpected 1012 envelope: %+v", body)
	}
	if body.Meta["detail"] != "active sql memory budget exhausted" {
		t.Fatalf("expected detail to be preserved, got %+v", body.Meta)
	}
}

func TestWriteCodedMessage1012RetryableWithoutMutatingCallerMeta(t *testing.T) {
	t.Run("1012 populates retryable and retry_after_ms without mutating caller map", func(t *testing.T) {
		c := hertzut.NewContext(http.MethodPost, "/api/v4/query-sessions/1/execute", nil)
		callerMeta := map[string]any{"detail": "query pool slots busy"}
		response.WriteCodedMessage(c, 1012, "Query request rejected", callerMeta)
		if _, leaked := callerMeta["retry_after_ms"]; leaked {
			t.Fatalf("callerMeta was mutated: %+v", callerMeta)
		}
		var body struct {
			ErrCode   int            `json:"err_code"`
			Retryable bool           `json:"retryable"`
			Meta      map[string]any `json:"meta"`
		}
		if err := json.Unmarshal(c.Response.Body(), &body); err != nil {
			t.Fatal(err)
		}
		if body.ErrCode != 1012 || !body.Retryable || body.Meta["retry_after_ms"] != float64(1000) || body.Meta["detail"] != "query pool slots busy" {
			t.Fatalf("unexpected 1012 envelope: %+v", body)
		}
	})

	t.Run("1012 preserves caller retry_after_ms and handles nil meta", func(t *testing.T) {
		c1 := hertzut.NewContext(http.MethodGet, "/test", nil)
		response.WriteCodedMessage(c1, 1012, "", nil)
		var b1 struct {
			Retryable bool           `json:"retryable"`
			Meta      map[string]any `json:"meta"`
		}
		if err := json.Unmarshal(c1.Response.Body(), &b1); err != nil {
			t.Fatal(err)
		}
		if !b1.Retryable || b1.Meta["retry_after_ms"] != float64(1000) {
			t.Fatalf("expected default retry_after_ms=1000, got %+v", b1)
		}
		c2 := hertzut.NewContext(http.MethodGet, "/test", nil)
		response.WriteCodedMessage(c2, 1012, "busy", map[string]any{"retry_after_ms": 2500})
		var b2 struct {
			Retryable bool           `json:"retryable"`
			Meta      map[string]any `json:"meta"`
		}
		if err := json.Unmarshal(c2.Response.Body(), &b2); err != nil {
			t.Fatal(err)
		}
		if !b2.Retryable || b2.Meta["retry_after_ms"] != float64(2500) {
			t.Fatalf("expected custom retry_after_ms=2500, got %+v", b2)
		}
	})

	t.Run("non-1012 error keeps retryable false", func(t *testing.T) {
		c := hertzut.NewContext(http.MethodGet, "/test", nil)
		response.WriteCodedMessage(c, 4011, "Query request rejected", nil)
		var body struct {
			ErrCode   int            `json:"err_code"`
			Retryable bool           `json:"retryable"`
			Meta      map[string]any `json:"meta"`
		}
		if err := json.Unmarshal(c.Response.Body(), &body); err != nil {
			t.Fatal(err)
		}
		if body.ErrCode != 4011 || body.Retryable || body.Meta != nil {
			t.Fatalf("unexpected non-1012 response: %+v", body)
		}
	})
}

func TestWriteCodedErrorQueueFull(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"tasks.ErrQueueFull", tasks.ErrQueueFull},
		{"database.ErrCapacityExhausted", database.ErrCapacityExhausted},
		{"bizerr.SystemCapacityExhausted", bizerr.SystemCapacityExhausted()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := hertzut.NewContext(http.MethodPost, "/api/v1/admin/databases/1/test", nil)
			if !response.WriteCodedError(c, tc.err) {
				t.Fatal("expected coded queue-full error to be handled")
			}
			var body struct {
				ErrCode   int            `json:"err_code"`
				Retryable bool           `json:"retryable"`
				Meta      map[string]any `json:"meta"`
			}
			if err := json.Unmarshal(c.Response.Body(), &body); err != nil {
				t.Fatal(err)
			}
			if body.ErrCode != 1012 || !body.Retryable || body.Meta["retry_after_ms"] != float64(1000) {
				t.Fatalf("unexpected 1012 response: %+v", body)
			}
		})
	}
}
