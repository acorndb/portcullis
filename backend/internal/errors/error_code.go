// Package errors is the single source of truth for business error codes: the
// numeric code, the frozen contract name, the canonical English message, the
// retryability and the owning domain. Segments are frozen because the frontend
// contract (error-codes.json) and the public docs depend on them; append new
// codes inside the owning segment instead of renumbering.
package errors

// Code constants, grouped by segment.
const (
	// 10xx Common validation, concurrency, idempotency and quotas.
	CodeValidationFailed        = 1001
	CodeResourceNotFound        = 1002
	CodeVersionConflict         = 1003
	CodeConcurrentModification  = 1004
	CodeResourceAlreadyExists   = 1005
	CodeResourceReferenced      = 1006
	CodeIdempotencyKeyReused    = 1007
	CodeIdempotencyInProgress   = 1008
	CodeCursorExpired           = 1009
	CodeInvalidStateTransition  = 1010
	CodePreconditionRequired    = 1011
	CodeSystemCapacityExhausted = 1012

	// 11xx Identity and reference guards.
	CodeInvalidCredentials              = 1101
	CodeAdminPasswordLocked             = 1102
	CodeAdminImmutable                  = 1103
	CodeUserHasActiveOrders             = 1104
	CodeUserReferencedByTemplate        = 1105
	CodeFlowReferenced                  = 1106
	CodeDatabaseReferenced              = 1107
	CodeFlowActorNodeEmpty              = 1108
	CodePasswordManagedByIdentitySource = 1109

	// 20xx AI precheck, budget and submission gate.
	CodeReviewOutdated           = 2001
	CodeSQLBatchTooLarge         = 2002
	CodeSQLParseFailed           = 2003
	CodeSQLFingerprintFailed     = 2004
	CodeSQLAnonymizationFailed   = 2005
	CodeTooManyFingerprints      = 2006
	CodeReviewCoverageIncomplete = 2007
	CodeReviewBlockedByRisk      = 2008
	CodeReviewSchemaInvalid      = 2009
	CodeAIDailyBudgetExhausted   = 2010
	CodeAIProviderFailed         = 2011
	CodeReviewToolFailed         = 2012
	CodeSubmissionGateFailed     = 2013
	CodeFlowGrantRevoked         = 2014

	// 30xx Approval, execution and gh-ost.
	CodeNotFrozenActor                     = 3001
	CodeApprovalAlreadyDecided             = 3002
	CodeExecutionAlreadyStarted            = 3003
	CodeExecutionRetryForbidden            = 3004
	CodeExecutionResultUnknown             = 3005
	CodeExecutionPreflightFailed           = 3006
	CodeScheduleOutOfRange                 = 3007
	CodeOutsideExecutionWindow             = 3008
	CodeMissedSchedule                     = 3009
	CodeDatabaseUnavailable                = 3010
	CodeGhOstUnsupported                   = 3011
	CodeManualVerificationEvidenceRequired = 3012

	// 40xx Query workspace and grants.
	CodeQueryGrantRequired      = 4001
	CodeQueryDatabaseNotGranted = 4002
	CodeQueryExportNotGranted   = 4003
	CodeQueryGrantRevoked       = 4004
	CodeQueryGrantExpired       = 4005
	CodeQuerySessionClosed      = 4006
	CodeQueryOnlySingleSelect   = 4007
	CodeQueryTimeoutOutOfRange  = 4008
	CodeQueryTimeout            = 4009
	CodeQueryCursorInvalid      = 4010
	CodeQueryStatementRejected  = 4011

	// 50xx Legacy v3 to v4 migration.
	CodeMigrationActiveWorkExists   = 5001
	CodeMigrationDryRunRequired     = 5002
	CodeMigrationMappingUnconfirmed = 5003
	CodeMigrationSourceUnsupported  = 5004
	CodeMigrationInvariantFailed    = 5005

	// 60xx Database AI assistant.
	CodeAssistantOutOfScope            = 6001
	CodeAssistantDatabaseForbidden     = 6002
	CodeAssistantAnonymizationFailed   = 6003
	CodeAssistantSQLRestorationInvalid = 6004
	CodeAssistantDraftRevisionStale    = 6005
	CodeAssistantContextBudgetExceeded = 6006
	CodeAssistantStreamInProgress      = 6007

	// 70xx SQL performance diagnostics.
	CodeDiagnosticsDatabaseForbidden        = 7001
	CodeDiagnosticsNotEnabled               = 7002
	CodeDiagnosticsEngineUnsupported        = 7003
	CodeDiagnosticsStatsExtensionDisabled   = 7004
	CodeDiagnosticsInsufficientDBPrivileges = 7005
	CodeDiagnosticsSnapshotRateLimited      = 7006
	CodeDiagnosticsCircuitBreakerOpen       = 7007
	CodeDiagnosticsAITemplateUnavailable    = 7008
)

// catalog holds every contract code. Keep entries sorted by code.
var catalog = map[int]Entry{
	1001: {Code: 1001, Name: "VALIDATION_FAILED", Message: "Invalid request parameters", Retryability: "never", Domain: "common"},
	1002: {Code: 1002, Name: "RESOURCE_NOT_FOUND", Message: "Resource not found", Retryability: "never", Domain: "common"},
	1003: {Code: 1003, Name: "VERSION_CONFLICT", Message: "Resource version conflict; please refresh and retry", Retryability: "never", Domain: "common"},
	1004: {Code: 1004, Name: "CONCURRENT_MODIFICATION", Message: "Concurrent modification conflict; please retry", Retryability: "never", Domain: "common"},
	1005: {Code: 1005, Name: "RESOURCE_ALREADY_EXISTS", Message: "Resource already exists", Retryability: "never", Domain: "common"},
	1006: {Code: 1006, Name: "RESOURCE_REFERENCED", Message: "Resource is referenced and cannot be deleted", Retryability: "never", Domain: "common"},
	1007: {Code: 1007, Name: "IDEMPOTENCY_KEY_REUSED", Message: "Idempotency key was reused with a different request payload", Retryability: "never", Domain: "common"},
	1008: {Code: 1008, Name: "IDEMPOTENCY_IN_PROGRESS", Message: "An identical idempotent request is still in progress", Retryability: "safe", Domain: "common"},
	1009: {Code: 1009, Name: "CURSOR_EXPIRED", Message: "Pagination cursor has expired; start again from the first page", Retryability: "never", Domain: "common"},
	1010: {Code: 1010, Name: "INVALID_STATE_TRANSITION", Message: "Operation is not allowed in the current state", Retryability: "never", Domain: "common"},
	1011: {Code: 1011, Name: "PRECONDITION_REQUIRED", Message: "Impact confirmation token is invalid or expired; please re-evaluate", Retryability: "never", Domain: "common"},
	1012: {Code: 1012, Name: "SYSTEM_CAPACITY_EXHAUSTED", Message: "System capacity exhausted; please try again later", Retryability: "safe", Domain: "common"},
	1101: {Code: 1101, Name: "INVALID_CREDENTIALS", Message: "Invalid username or password", Retryability: "never", Domain: "identity"},
	1102: {Code: 1102, Name: "ADMIN_PASSWORD_LOCKED", Message: "Superuser admin is locked; run ./portcullis --reset-admin-password on the server", Retryability: "never", Domain: "identity"},
	1103: {Code: 1103, Name: "ADMIN_IMMUTABLE", Message: "Built-in admin cannot be deleted, renamed, or demoted", Retryability: "never", Domain: "identity"},
	1104: {Code: 1104, Name: "USER_HAS_ACTIVE_ORDERS", Message: "Cannot delete user with non-terminal submitted change orders", Retryability: "never", Domain: "identity"},
	1105: {Code: 1105, Name: "USER_REFERENCED_BY_TEMPLATE", Message: "User is referenced by notification templates and cannot be deleted", Retryability: "never", Domain: "identity"},
	1106: {Code: 1106, Name: "FLOW_REFERENCED", Message: "Flow is referenced and cannot be deleted", Retryability: "never", Domain: "management"},
	1107: {Code: 1107, Name: "DATABASE_REFERENCED", Message: "Database is referenced and cannot be deleted", Retryability: "never", Domain: "management"},
	1108: {Code: 1108, Name: "FLOW_ACTOR_NODE_EMPTY", Message: "Flow actor node cannot be empty", Retryability: "never", Domain: "workflow"},
	1109: {Code: 1109, Name: "PASSWORD_MANAGED_BY_IDENTITY_SOURCE", Message: "Account is bound to an LDAP/OIDC identity provider; password is managed externally", Retryability: "never", Domain: "identity"},
	2001: {Code: 2001, Name: "REVIEW_OUTDATED", Message: "Review result is outdated; run the precheck again", Retryability: "never", Domain: "review"},
	2002: {Code: 2002, Name: "SQL_BATCH_TOO_LARGE", Message: "SQL batch exceeds the maximum allowed size", Retryability: "never", Domain: "review"},
	2003: {Code: 2003, Name: "SQL_PARSE_FAILED", Message: "SQL parsing failed", Retryability: "never", Domain: "review"},
	2004: {Code: 2004, Name: "SQL_FINGERPRINT_FAILED", Message: "SQL fingerprinting failed", Retryability: "never", Domain: "review"},
	2005: {Code: 2005, Name: "SQL_ANONYMIZATION_FAILED", Message: "SQL anonymization failed", Retryability: "never", Domain: "review"},
	2006: {Code: 2006, Name: "TOO_MANY_FINGERPRINTS", Message: "Too many distinct SQL fingerprints in one submission", Retryability: "never", Domain: "review"},
	2007: {Code: 2007, Name: "REVIEW_COVERAGE_INCOMPLETE", Message: "Review coverage is incomplete", Retryability: "never", Domain: "review"},
	2008: {Code: 2008, Name: "REVIEW_BLOCKED_BY_RISK", Message: "Submission is blocked by a high-risk finding", Retryability: "never", Domain: "review"},
	2009: {Code: 2009, Name: "REVIEW_SCHEMA_INVALID", Message: "Review result does not match the expected schema", Retryability: "never", Domain: "review"},
	2010: {Code: 2010, Name: "AI_DAILY_BUDGET_EXHAUSTED", Message: "Daily AI budget exhausted; please try again later or contact an administrator", Retryability: "never", Domain: "review"},
	2011: {Code: 2011, Name: "AI_PROVIDER_FAILED", Message: "No usable AI provider is configured or the AI provider request failed", Retryability: "safe", Domain: "review"},
	2012: {Code: 2012, Name: "REVIEW_TOOL_FAILED", Message: "Review tool execution failed", Retryability: "contextual", Domain: "review"},
	2013: {Code: 2013, Name: "SUBMISSION_GATE_FAILED", Message: "Submission gate rejected the request", Retryability: "never", Domain: "submission"},
	2014: {Code: 2014, Name: "FLOW_GRANT_REVOKED", Message: "flow not granted to the current user", Retryability: "never", Domain: "submission"},
	3001: {Code: 3001, Name: "NOT_FROZEN_ACTOR", Message: "Actor is not the frozen submitter or executor of this order", Retryability: "never", Domain: "change_order"},
	3002: {Code: 3002, Name: "APPROVAL_ALREADY_DECIDED", Message: "Approval stage has already been decided", Retryability: "never", Domain: "change_order"},
	3003: {Code: 3003, Name: "EXECUTION_ALREADY_STARTED", Message: "Execution has already started", Retryability: "never", Domain: "execution"},
	3004: {Code: 3004, Name: "EXECUTION_RETRY_FORBIDDEN", Message: "Retry is not allowed for this attempt", Retryability: "never", Domain: "execution"},
	3005: {Code: 3005, Name: "EXECUTION_RESULT_UNKNOWN", Message: "Execution result is unknown; verify manually", Retryability: "never", Domain: "execution"},
	3006: {Code: 3006, Name: "EXECUTION_PREFLIGHT_FAILED", Message: "Execution preflight failed", Retryability: "never", Domain: "execution"},
	3007: {Code: 3007, Name: "SCHEDULE_OUT_OF_RANGE", Message: "Scheduled time is out of the allowed range", Retryability: "never", Domain: "execution"},
	3008: {Code: 3008, Name: "OUTSIDE_EXECUTION_WINDOW", Message: "Current time is outside the execution window", Retryability: "never", Domain: "execution"},
	3009: {Code: 3009, Name: "MISSED_SCHEDULE", Message: "Scheduled execution window was missed", Retryability: "never", Domain: "execution"},
	3010: {Code: 3010, Name: "DATABASE_UNAVAILABLE", Message: "Database is unavailable", Retryability: "contextual", Domain: "database"},
	3011: {Code: 3011, Name: "GH_OST_UNSUPPORTED", Message: "gh-ost is not supported for this statement or database", Retryability: "never", Domain: "execution"},
	3012: {Code: 3012, Name: "MANUAL_VERIFICATION_EVIDENCE_REQUIRED", Message: "Manual verification evidence is required", Retryability: "never", Domain: "execution"},
	4001: {Code: 4001, Name: "QUERY_GRANT_REQUIRED", Message: "Query requires an approved grant", Retryability: "never", Domain: "query"},
	4002: {Code: 4002, Name: "QUERY_DATABASE_NOT_GRANTED", Message: "Database is not granted for this query", Retryability: "never", Domain: "query"},
	4003: {Code: 4003, Name: "QUERY_EXPORT_NOT_GRANTED", Message: "Export is not granted for this query", Retryability: "never", Domain: "query"},
	4004: {Code: 4004, Name: "QUERY_GRANT_REVOKED", Message: "Query grant has been revoked", Retryability: "never", Domain: "query"},
	4005: {Code: 4005, Name: "QUERY_GRANT_EXPIRED", Message: "Query grant has expired", Retryability: "never", Domain: "query"},
	4006: {Code: 4006, Name: "QUERY_SESSION_CLOSED", Message: "Query session is closed", Retryability: "never", Domain: "query"},
	4007: {Code: 4007, Name: "QUERY_ONLY_SINGLE_SELECT", Message: "Only single SELECT statements are allowed", Retryability: "never", Domain: "query"},
	4008: {Code: 4008, Name: "QUERY_TIMEOUT_OUT_OF_RANGE", Message: "Query timeout is out of the allowed range", Retryability: "never", Domain: "query"},
	4009: {Code: 4009, Name: "QUERY_TIMEOUT", Message: "Query timed out", Retryability: "never", Domain: "query"},
	4010: {Code: 4010, Name: "QUERY_CURSOR_INVALID", Message: "Query cursor is invalid", Retryability: "never", Domain: "query"},
	4011: {Code: 4011, Name: "QUERY_STATEMENT_REJECTED", Message: "Statement rejected by the query safety checks", Retryability: "never", Domain: "query"},
	5001: {Code: 5001, Name: "MIGRATION_ACTIVE_WORK_EXISTS", Message: "Active migration work already exists", Retryability: "never", Domain: "migration"},
	5002: {Code: 5002, Name: "MIGRATION_DRY_RUN_REQUIRED", Message: "Dry run required before approval", Retryability: "never", Domain: "migration"},
	5003: {Code: 5003, Name: "MIGRATION_MAPPING_UNCONFIRMED", Message: "Every candidate must be confirmed first", Retryability: "never", Domain: "migration"},
	5004: {Code: 5004, Name: "MIGRATION_SOURCE_UNSUPPORTED", Message: "Migration source is not supported", Retryability: "never", Domain: "migration"},
	5005: {Code: 5005, Name: "MIGRATION_INVARIANT_FAILED", Message: "Migration invariant check failed", Retryability: "never", Domain: "migration"},
	6001: {Code: 6001, Name: "ASSISTANT_OUT_OF_SCOPE", Message: "Request is outside the assistant's allowed scope", Retryability: "never", Domain: "assistant"},
	6002: {Code: 6002, Name: "ASSISTANT_DATABASE_FORBIDDEN", Message: "Current user is not authorized to access the target database or read required metadata", Retryability: "never", Domain: "assistant"},
	6003: {Code: 6003, Name: "ASSISTANT_ANONYMIZATION_FAILED", Message: "Unable to reliably anonymize SQL and context; refused to send raw text to the model", Retryability: "never", Domain: "assistant"},
	6004: {Code: 6004, Name: "ASSISTANT_SQL_RESTORATION_INVALID", Message: "Model-generated SQL draft failed dialect parsing, object boundary, or parameter binding validation", Retryability: "never", Domain: "assistant"},
	6005: {Code: 6005, Name: "ASSISTANT_DRAFT_REVISION_STALE", Message: "SQL draft revision, target, or precheck state has changed; please re-validate before submitting", Retryability: "never", Domain: "assistant"},
	6006: {Code: 6006, Name: "ASSISTANT_CONTEXT_BUDGET_EXCEEDED", Message: "Assistant context budget exceeded", Retryability: "never", Domain: "assistant"},
	6007: {Code: 6007, Name: "ASSISTANT_STREAM_IN_PROGRESS", Message: "An assistant reply is already streaming; please wait for completion or cancel it before sending another message", Retryability: "safe", Domain: "assistant"},
	7001: {Code: 7001, Name: "DIAGNOSTICS_DATABASE_FORBIDDEN", Message: "Current user is not authorized to access diagnostics for this database", Retryability: "never", Domain: "diagnostics"},
	7002: {Code: 7002, Name: "DIAGNOSTICS_NOT_ENABLED", Message: "SQL performance diagnostics is not enabled for this database; enable it in database settings first", Retryability: "never", Domain: "diagnostics"},
	7003: {Code: 7003, Name: "DIAGNOSTICS_ENGINE_UNSUPPORTED", Message: "Target database engine or version does not support native statement digest statistics collection", Retryability: "never", Domain: "diagnostics"},
	7004: {Code: 7004, Name: "DIAGNOSTICS_STATS_EXTENSION_DISABLED", Message: "Native statement statistics (performance_schema or pg_stat_statements) are not enabled on the target database", Retryability: "never", Domain: "diagnostics"},
	7005: {Code: 7005, Name: "DIAGNOSTICS_INSUFFICIENT_DB_PRIVILEGES", Message: "Read-only database credentials lack privileges to query system statement statistics views", Retryability: "never", Domain: "diagnostics"},
	7006: {Code: 7006, Name: "DIAGNOSTICS_SNAPSHOT_RATE_LIMITED", Message: "Manual snapshot triggered too frequently; at most one snapshot per 30 seconds is allowed per database", Retryability: "safe", Domain: "diagnostics"},
	7007: {Code: 7007, Name: "DIAGNOSTICS_CIRCUIT_BREAKER_OPEN", Message: "Automatic diagnostics collection is paused due to consecutive timeouts or failures; restore configuration and resume", Retryability: "safe", Domain: "diagnostics"},
	7008: {Code: 7008, Name: "DIAGNOSTICS_AI_TEMPLATE_UNAVAILABLE", Message: "Target database did not return a normalized SQL template for this fingerprint (evicted or restricted by privileges)", Retryability: "never", Domain: "diagnostics"},
}
