package diagnostics

import (
	"strings"
	"testing"

	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
)

func TestErrors_ConstructorsAndFormatting(t *testing.T) {
	var nilErr *bizerr.CodedError
	if got := nilErr.Error(); got != "" {
		t.Fatalf("expected empty string for nil Error, got %q", got)
	}

	emptyMsgErr := &bizerr.CodedError{Code: bizerr.CodeValidationFailed, Name: "VALIDATION_FAILED"}
	if got := emptyMsgErr.Error(); got != "VALIDATION_FAILED" {
		t.Fatalf("unexpected error string without message: %q", got)
	}

	withMsgErr := bizerr.Validation("custom validation message")
	if !strings.Contains(withMsgErr.Error(), "custom validation message") {
		t.Fatalf("expected custom message in error string, got %q", withMsgErr.Error())
	}

	defaultValErr := bizerr.Validation("")
	if defaultValErr.Code != bizerr.CodeValidationFailed || defaultValErr.Message == "" {
		t.Fatalf("unexpected default validation error: %+v", defaultValErr)
	}

	if err := bizerr.NotFound(); err.Code != bizerr.CodeResourceNotFound {
		t.Fatalf("unexpected not found error: %+v", err)
	}
	if err := bizerr.VersionConflict(); err.Code != bizerr.CodeVersionConflict {
		t.Fatalf("unexpected version conflict error: %+v", err)
	}

	if err := bizerr.InvalidState(""); err.Code != bizerr.CodeInvalidStateTransition || err.Message == "" {
		t.Fatalf("unexpected default invalid state error: %+v", err)
	}
	if err := bizerr.InvalidState("custom state"); err.Message != "custom state" {
		t.Fatalf("unexpected custom invalid state error: %+v", err)
	}

	if bizerr.CodeIdempotencyKeyReused != 1007 {
		t.Fatalf("bizerr.CodeIdempotencyKeyReused = %d, want 1007 (IDEMPOTENCY_KEY_REUSED_WITH_DIFFERENT_PAYLOAD)", bizerr.CodeIdempotencyKeyReused)
	}
	if bizerr.CodeIdempotencyKeyReused == 1011 {
		t.Fatal("bizerr.CodeIdempotencyKeyReused must not collide with 1011 (PRECONDITION_REQUIRED)")
	}
	if err := bizerr.IdempotencyKeyReused(""); err.Code != bizerr.CodeIdempotencyKeyReused || err.Message == "" {
		t.Fatalf("unexpected default idempotency conflict error: %+v", err)
	}
	if err := bizerr.IdempotencyKeyReused("custom conflict"); err.Message != "custom conflict" {
		t.Fatalf("unexpected custom idempotency conflict error: %+v", err)
	}

	if err := bizerr.DiagnosticsDatabaseForbidden(""); err.Code != bizerr.CodeDiagnosticsDatabaseForbidden || err.Message == "" {
		t.Fatalf("unexpected default datasource forbidden error: %+v", err)
	}
	if err := bizerr.DiagnosticsDatabaseForbidden("custom forbidden"); err.Message != "custom forbidden" {
		t.Fatalf("unexpected custom datasource forbidden error: %+v", err)
	}

	if err := bizerr.AssistantAnonymizationFailed(""); err.Code != bizerr.CodeAssistantAnonymizationFailed || len(err.Meta) != 0 {
		t.Fatalf("unexpected empty reason anonymization error: %+v", err)
	}
	if err := bizerr.AssistantAnonymizationFailed("token mismatch"); err.Meta["reason"] != "token mismatch" {
		t.Fatalf("unexpected reason in anonymization error: %+v", err)
	}

	if err := bizerr.DiagnosticsNotEnabled(); err.Code != bizerr.CodeDiagnosticsNotEnabled {
		t.Fatalf("unexpected datasource disabled error: %+v", err)
	}

	if err := bizerr.DiagnosticsStatsExtensionDisabled(""); err.Code != bizerr.CodeDiagnosticsStatsExtensionDisabled || len(err.Meta) != 0 {
		t.Fatalf("unexpected empty detail stats not enabled error: %+v", err)
	}
	if err := bizerr.DiagnosticsStatsExtensionDisabled("pg_stat_statements missing"); err.Meta["detail"] != "pg_stat_statements missing" {
		t.Fatalf("unexpected detail in stats not enabled error: %+v", err)
	}

	if err := bizerr.DiagnosticsInsufficientDBPrivileges(""); err.Code != bizerr.CodeDiagnosticsInsufficientDBPrivileges || len(err.Meta) != 0 {
		t.Fatalf("unexpected empty detail insufficient privilege error: %+v", err)
	}
	if err := bizerr.DiagnosticsInsufficientDBPrivileges("permission denied"); err.Meta["detail"] != "permission denied" {
		t.Fatalf("unexpected detail in insufficient privilege error: %+v", err)
	}

	if err := bizerr.DiagnosticsEngineUnsupported(""); err.Code != bizerr.CodeDiagnosticsEngineUnsupported || len(err.Meta) != 0 {
		t.Fatalf("unexpected empty detail engine unsupported error: %+v", err)
	}
	if err := bizerr.DiagnosticsEngineUnsupported("sqlite"); err.Meta["detail"] != "sqlite" {
		t.Fatalf("unexpected detail in engine unsupported error: %+v", err)
	}

	if err := bizerr.DiagnosticsAITemplateUnavailable(); err.Code != bizerr.CodeDiagnosticsAITemplateUnavailable {
		t.Fatalf("unexpected template unavailable error: %+v", err)
	}

	if err := bizerr.DiagnosticsSnapshotRateLimited(15); err.Code != bizerr.CodeDiagnosticsSnapshotRateLimited || err.Meta["retry_after_seconds"] != 15 {
		t.Fatalf("unexpected snapshot rate limited error: %+v", err)
	}

	if err := bizerr.DiagnosticsCircuitBreakerOpen(""); err.Code != bizerr.CodeDiagnosticsCircuitBreakerOpen || len(err.Meta) != 0 {
		t.Fatalf("unexpected empty reason circuit paused error: %+v", err)
	}
	if err := bizerr.DiagnosticsCircuitBreakerOpen("timeout threshold exceeded"); err.Meta["paused_reason"] != "timeout threshold exceeded" {
		t.Fatalf("unexpected paused_reason in circuit paused error: %+v", err)
	}
}
