package assistant

import (
	"strings"
	"testing"

	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
)

func TestErrorsAndTypesCoverage(t *testing.T) {
	var nilErr *bizerr.CodedError
	if nilErr.Error() != "" {
		t.Fatalf("expected empty string for nil error, got %q", nilErr.Error())
	}

	emptyMsgErr := &bizerr.CodedError{Code: bizerr.CodeValidationFailed, Name: "VALIDATION_FAILED", Message: ""}
	if !strings.Contains(emptyMsgErr.Error(), "VALIDATION_FAILED") {
		t.Fatalf("unexpected error string: %q", emptyMsgErr.Error())
	}

	nonEmptyMsgErr := bizerr.Validation("custom validation error")
	if !strings.Contains(nonEmptyMsgErr.Error(), "custom validation error") {
		t.Fatalf("unexpected error string: %q", nonEmptyMsgErr.Error())
	}
	if bizerr.Validation("").Message == "" {
		t.Fatal("expected default validation message")
	}

	if bizerr.NotFound().Code != bizerr.CodeResourceNotFound {
		t.Fatal("unexpected code for bizerr.NotFound")
	}
	if bizerr.Concurrent().Code != bizerr.CodeConcurrentModification {
		t.Fatal("unexpected code for bizerr.Concurrent")
	}
	if bizerr.InvalidState("").Code != bizerr.CodeInvalidStateTransition || bizerr.InvalidState("custom").Message != "custom" {
		t.Fatal("unexpected bizerr.InvalidState behavior")
	}
	if bizerr.CodeIdempotencyKeyReused != 1007 {
		t.Fatalf("bizerr.CodeIdempotencyKeyReused = %d, want 1007 (IDEMPOTENCY_KEY_REUSED_WITH_DIFFERENT_PAYLOAD)", bizerr.CodeIdempotencyKeyReused)
	}
	if bizerr.CodeIdempotencyKeyReused == 1011 {
		t.Fatal("bizerr.CodeIdempotencyKeyReused must not collide with 1011 (PRECONDITION_REQUIRED)")
	}
	if bizerr.IdempotencyKeyReused("").Code != bizerr.CodeIdempotencyKeyReused || bizerr.IdempotencyKeyReused("custom").Message != "custom" {
		t.Fatal("unexpected bizerr.IdempotencyKeyReused behavior")
	}
	if bizerr.SystemCapacityExhausted("").Code != bizerr.CodeSystemCapacityExhausted || bizerr.SystemCapacityExhausted("custom").Message != "custom" {
		t.Fatal("unexpected bizerr.SystemCapacityExhausted behavior")
	}
	if bizerr.AIBudgetExhausted().Code != bizerr.CodeAIDailyBudgetExhausted {
		t.Fatal("unexpected bizerr.AIBudgetExhausted code")
	}
	if bizerr.AIProviderFailed("").Code != bizerr.CodeAIProviderFailed || bizerr.AIProviderFailed("custom").Message != "custom" {
		t.Fatal("unexpected bizerr.AIProviderFailed behavior")
	}
	if bizerr.AssistantOutOfScope("").Code != bizerr.CodeAssistantOutOfScope || bizerr.AssistantOutOfScope("custom").Message != "custom" {
		t.Fatal("unexpected bizerr.AssistantOutOfScope behavior")
	}
	if bizerr.AssistantDatabaseForbidden().Code != bizerr.CodeAssistantDatabaseForbidden {
		t.Fatal("unexpected bizerr.AssistantDatabaseForbidden code")
	}
	if bizerr.AssistantAnonymizationFailed("").Code != bizerr.CodeAssistantAnonymizationFailed || bizerr.AssistantAnonymizationFailed("r1").Meta["reason"] != "r1" {
		t.Fatal("unexpected bizerr.AssistantAnonymizationFailed behavior")
	}
	if bizerr.AssistantSQLRestorationInvalid("").Code != bizerr.CodeAssistantSQLRestorationInvalid || bizerr.AssistantSQLRestorationInvalid("r2").Meta["reason"] != "r2" {
		t.Fatal("unexpected bizerr.AssistantSQLRestorationInvalid behavior")
	}
	if bizerr.AssistantDraftRevisionStale("").Code != bizerr.CodeAssistantDraftRevisionStale || bizerr.AssistantDraftRevisionStale("r3").Meta["reason"] != "r3" {
		t.Fatal("unexpected bizerr.AssistantDraftRevisionStale behavior")
	}
	if bizerr.AssistantContextBudgetExceeded("").Code != bizerr.CodeAssistantContextBudgetExceeded || bizerr.AssistantContextBudgetExceeded("custom").Message != "custom" {
		t.Fatal("unexpected bizerr.AssistantContextBudgetExceeded behavior")
	}
	if bizerr.AssistantStreamInProgress().Code != bizerr.CodeAssistantStreamInProgress {
		t.Fatal("unexpected bizerr.AssistantStreamInProgress code")
	}

	for _, c := range []Capability{CapabilityPlatformHelp, CapabilitySQLGenerate, CapabilitySQLOptimize, CapabilityOutOfScope} {
		if !ValidCapability(string(c)) {
			t.Fatalf("expected valid capability %q", c)
		}
	}
	if ValidCapability("unknown_capability") {
		t.Fatal("expected invalid capability for unknown_capability")
	}

	if cat, ok := RiskCategoryOf(StmtSelect); !ok || cat != RiskReadOnly {
		t.Fatalf("expected read_only for select, got %q %v", cat, ok)
	}
	for _, k := range []StatementKind{StmtInsert, StmtUpdate, StmtDelete} {
		if cat, ok := RiskCategoryOf(k); !ok || cat != RiskDML {
			t.Fatalf("expected dml for %q, got %q %v", k, cat, ok)
		}
	}
	for _, k := range []StatementKind{StmtCreateTable, StmtAlterTable, StmtCreateIndex, StmtDropIndex} {
		if cat, ok := RiskCategoryOf(k); !ok || cat != RiskDDL {
			t.Fatalf("expected ddl for %q, got %q %v", k, cat, ok)
		}
	}
	if cat, ok := RiskCategoryOf("drop_table"); ok || cat != "" {
		t.Fatalf("expected false for unsupported statement kind, got %q %v", cat, ok)
	}
}
