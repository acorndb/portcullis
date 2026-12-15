package errors

import std "errors"

func withMessage(e *CodedError, msg []string) *CodedError {
	if len(msg) > 0 && msg[0] != "" {
		e.Message = msg[0]
	}
	return e
}

func withReason(e *CodedError, reason string) *CodedError {
	if reason != "" {
		e.Meta = map[string]any{"reason": reason}
	}
	return e
}

func withDetailMeta(e *CodedError, detail string) *CodedError {
	if detail != "" {
		e.Meta = map[string]any{"detail": detail}
	}
	return e
}

// ---- Shared business constructors ----

// Validation reports a request validation failure; msg overrides the catalog message.
func Validation(msg ...string) *CodedError { return withMessage(New(CodeValidationFailed), msg) }

// NotFound reports a missing resource.
func NotFound() *CodedError { return New(CodeResourceNotFound) }

// VersionConflict reports an optimistic-lock version conflict.
func VersionConflict() *CodedError { return New(CodeVersionConflict) }

// Concurrent reports a concurrent modification conflict.
func Concurrent() *CodedError { return New(CodeConcurrentModification) }

// InvalidState reports an operation disallowed in the current state; msg overrides the catalog message.
func InvalidState(msg ...string) *CodedError {
	return withMessage(New(CodeInvalidStateTransition), msg)
}

// IdempotencyKeyReused reports a reused idempotency key; msg overrides the catalog message.
func IdempotencyKeyReused(msg ...string) *CodedError {
	return withMessage(New(CodeIdempotencyKeyReused), msg)
}

// IdempotencyInProgress reports an identical idempotent request still running.
func IdempotencyInProgress() *CodedError { return New(CodeIdempotencyInProgress) }

// SystemCapacityExhausted reports an exhausted quota; msg overrides the catalog message.
func SystemCapacityExhausted(msg ...string) *CodedError {
	return withMessage(New(CodeSystemCapacityExhausted), msg)
}

// CursorExpired reports an expired pagination cursor.
func CursorExpired() *CodedError { return New(CodeCursorExpired) }

// ---- Assistant ----

// AIBudgetExhausted reports an exhausted daily AI budget.
func AIBudgetExhausted() *CodedError { return New(CodeAIDailyBudgetExhausted) }

// AIProviderFailed reports an unusable AI provider; msg overrides the catalog message.
func AIProviderFailed(msg ...string) *CodedError { return withMessage(New(CodeAIProviderFailed), msg) }

// AssistantOutOfScope reports a request outside the assistant scope; msg overrides the catalog message.
func AssistantOutOfScope(msg ...string) *CodedError {
	return withMessage(New(CodeAssistantOutOfScope), msg)
}

// AssistantDatabaseForbidden reports an inaccessible datasource without disclosing existence.
func AssistantDatabaseForbidden() *CodedError { return New(CodeAssistantDatabaseForbidden) }

// AssistantAnonymizationFailed reports an anonymization failure; reason is exposed in meta.
func AssistantAnonymizationFailed(reason string) *CodedError {
	return withReason(New(CodeAssistantAnonymizationFailed), reason)
}

// AssistantSQLRestorationInvalid reports an invalid model-generated SQL draft; reason is exposed in meta.
func AssistantSQLRestorationInvalid(reason string) *CodedError {
	return withReason(New(CodeAssistantSQLRestorationInvalid), reason)
}

// AssistantDraftRevisionStale reports a stale draft revision; reason is exposed in meta.
func AssistantDraftRevisionStale(reason string) *CodedError {
	return withReason(New(CodeAssistantDraftRevisionStale), reason)
}

// AssistantContextBudgetExceeded reports an exceeded assistant context budget; msg overrides the catalog message.
func AssistantContextBudgetExceeded(msg ...string) *CodedError {
	return withMessage(New(CodeAssistantContextBudgetExceeded), msg)
}

// AssistantStreamInProgress reports an already streaming assistant reply.
func AssistantStreamInProgress() *CodedError { return New(CodeAssistantStreamInProgress) }

// ---- Diagnostics ----

// DiagnosticsDatabaseForbidden reports an inaccessible datasource; msg overrides the catalog message.
func DiagnosticsDatabaseForbidden(msg ...string) *CodedError {
	return withMessage(New(CodeDiagnosticsDatabaseForbidden), msg)
}

// DiagnosticsNotEnabled reports that diagnostics are disabled for the datasource.
func DiagnosticsNotEnabled() *CodedError { return New(CodeDiagnosticsNotEnabled) }

// DiagnosticsStatsExtensionDisabled reports missing native statistics; detail is exposed in meta.
func DiagnosticsStatsExtensionDisabled(detail string) *CodedError {
	return withDetailMeta(New(CodeDiagnosticsStatsExtensionDisabled), detail)
}

// DiagnosticsInsufficientDBPrivileges reports insufficient read-only privileges; detail is exposed in meta.
func DiagnosticsInsufficientDBPrivileges(detail string) *CodedError {
	return withDetailMeta(New(CodeDiagnosticsInsufficientDBPrivileges), detail)
}

// DiagnosticsEngineUnsupported reports an unsupported engine/version; detail is exposed in meta.
func DiagnosticsEngineUnsupported(detail string) *CodedError {
	return withDetailMeta(New(CodeDiagnosticsEngineUnsupported), detail)
}

// DiagnosticsAITemplateUnavailable reports a missing normalized SQL template.
func DiagnosticsAITemplateUnavailable() *CodedError {
	return New(CodeDiagnosticsAITemplateUnavailable)
}

// DiagnosticsSnapshotRateLimited reports snapshot throttling with a retry hint in meta.
func DiagnosticsSnapshotRateLimited(retryAfterSeconds int) *CodedError {
	e := New(CodeDiagnosticsSnapshotRateLimited)
	e.Meta = map[string]any{"retry_after_seconds": retryAfterSeconds}
	return e
}

// DiagnosticsCircuitBreakerOpen reports a paused collector with the paused reason in meta.
func DiagnosticsCircuitBreakerOpen(reason string) *CodedError {
	e := New(CodeDiagnosticsCircuitBreakerOpen)
	if reason != "" {
		e.Meta = map[string]any{"paused_reason": reason}
	}
	return e
}

// AIProviderFailedWithDetail reports an AI provider failure with operator detail in meta.
func AIProviderFailedWithDetail(detail string) *CodedError {
	return withDetailMeta(New(CodeAIProviderFailed), detail)
}

// ---- Change order ----

// ReviewOutdated reports a stale precheck result (function form for change-order callers).
func ReviewOutdatedErr() *CodedError { return New(CodeReviewOutdated) }

// SubmissionGateFailed reports a submission gate rejection; reason is exposed in meta.
func SubmissionGateFailed(reason string) *CodedError {
	e := withReason(New(CodeSubmissionGateFailed), reason)
	if reason != "" {
		e.Name = e.Name + ":" + reason
	}
	return e
}

// FlowGrantRevoked reports a revoked flow grant.
func FlowGrantRevoked() *CodedError { return New(CodeFlowGrantRevoked) }

// NotFrozenActor reports an actor that is not the frozen submitter/executor.
func NotFrozenActor() *CodedError { return New(CodeNotFrozenActor) }

// ApprovalAlreadyDecided reports an already decided approval stage.
func ApprovalAlreadyDecided() *CodedError { return New(CodeApprovalAlreadyDecided) }

// ---- Execution ----

// ExecutionAlreadyStarted reports an already started execution.
func ExecutionAlreadyStarted() *CodedError { return New(CodeExecutionAlreadyStarted) }

// ExecutionRetryForbidden reports a forbidden retry.
func ExecutionRetryForbidden() *CodedError { return New(CodeExecutionRetryForbidden) }

// ExecutionResultUnknown reports an unknown execution result.
func ExecutionResultUnknown() *CodedError { return New(CodeExecutionResultUnknown) }

// ExecutionPreflightFailed reports a preflight failure; reason is exposed as meta.reason and meta.detail.
func ExecutionPreflightFailed(reason string) *CodedError {
	e := New(CodeExecutionPreflightFailed)
	if reason != "" {
		e.Meta = map[string]any{"reason": reason, "detail": reason}
		e.Name = e.Name + ":" + reason
	}
	return e
}

// ScheduleOutOfRange reports a scheduled time outside the allowed range.
func ScheduleOutOfRange() *CodedError { return New(CodeScheduleOutOfRange) }

// OutsideExecutionWindow reports a moment outside the execution window.
func OutsideExecutionWindow() *CodedError { return New(CodeOutsideExecutionWindow) }

// MissedSchedule reports a missed scheduled window.
func MissedSchedule() *CodedError { return New(CodeMissedSchedule) }

// DatabaseUnavailable reports an unavailable database.
func DatabaseUnavailable() *CodedError { return New(CodeDatabaseUnavailable) }

// GhOstUnsupported reports an unsupported gh-ost execution.
func GhOstUnsupported() *CodedError { return New(CodeGhOstUnsupported) }

// ManualVerificationEvidenceRequired reports a missing manual verification evidence.
func ManualVerificationEvidenceRequired() *CodedError {
	return New(CodeManualVerificationEvidenceRequired)
}

// ---- Query ----

// QueryGrantRequired reports a missing query grant.
func QueryGrantRequired() *CodedError { return New(CodeQueryGrantRequired) }

// QueryDatabaseNotGranted reports an ungranted datasource.
func QueryDatabaseNotGranted() *CodedError { return New(CodeQueryDatabaseNotGranted) }

// QueryExportNotGranted reports an ungranted export.
func QueryExportNotGranted() *CodedError { return New(CodeQueryExportNotGranted) }

// QueryGrantRevoked reports a revoked query grant.
func QueryGrantRevoked() *CodedError { return New(CodeQueryGrantRevoked) }

// QueryGrantExpired reports an expired query grant.
func QueryGrantExpired() *CodedError { return New(CodeQueryGrantExpired) }

// QuerySessionClosed reports a closed query session.
func QuerySessionClosed() *CodedError { return New(CodeQuerySessionClosed) }

// QueryOnlySingleSelect reports a non-SELECT statement.
func QueryOnlySingleSelect() *CodedError { return New(CodeQueryOnlySingleSelect) }

// QueryTimeoutOutOfRange reports a timeout outside the allowed range.
func QueryTimeoutOutOfRange() *CodedError { return New(CodeQueryTimeoutOutOfRange) }

// QueryTimeout reports a timed-out query.
func QueryTimeout() *CodedError { return New(CodeQueryTimeout) }

// QueryCursorInvalid reports an invalid query cursor.
func QueryCursorInvalid() *CodedError { return New(CodeQueryCursorInvalid) }

// ---- Review sentinels ----

var (
	ReviewOutdated           = New(CodeReviewOutdated)
	SQLBatchTooLarge         = New(CodeSQLBatchTooLarge)
	SQLParseFailed           = New(CodeSQLParseFailed)
	SQLFingerprintFailed     = New(CodeSQLFingerprintFailed)
	SQLAnonymizationFailed   = New(CodeSQLAnonymizationFailed)
	TooManyFingerprints      = New(CodeTooManyFingerprints)
	ReviewCoverageIncomplete = New(CodeReviewCoverageIncomplete)
	ReviewBlockedByRisk      = New(CodeReviewBlockedByRisk)
	ReviewSchemaInvalid      = New(CodeReviewSchemaInvalid)
	ReviewToolFailed         = New(CodeReviewToolFailed)
)

// IsCode reports whether err unwraps to a coded error with the given numeric code.
func IsCode(err error, code int) bool {
	var coded *CodedError
	if std.As(err, &coded) {
		return coded.Code == code
	}
	return false
}

// FailureFromFingerprintCode maps a fingerprint failure identifier to the corresponding coded error.
func FailureFromFingerprintCode(name string) *CodedError {
	switch name {
	case "SQL_BATCH_TOO_LARGE":
		return SQLBatchTooLarge
	case "SQL_PARSE_FAILED":
		return SQLParseFailed
	case "SQL_ANONYMIZATION_FAILED":
		return SQLAnonymizationFailed
	case "TOO_MANY_FINGERPRINTS":
		return TooManyFingerprints
	default:
		return SQLFingerprintFailed
	}
}
