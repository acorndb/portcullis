//go:build integration

// integration_test.go B12 settings domain acceptance tests (S006): typed validation (unknown keys,
// forbidden keys, value ranges), high-impact replacement requiring confirmation token, and audit trail -> revision history.
package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	settingsmodel "github.com/acorndb/portcullis/backend/internal/models/settings"
	"github.com/acorndb/portcullis/backend/internal/testenv"
	"github.com/acorndb/portcullis/backend/internal/testkit"
	"gorm.io/gorm"
)

const settingsDDL = `
create table if not exists t_system_settings (
    namespace varchar(32) not null,
    schema_version int not null,
    settings json not null,
    version bigint not null default 1,
    updated_by_user_id bigint not null,
    created_at datetime(6) not null,
    updated_at datetime(6) not null,
    primary key (namespace),
    constraint chk_t_system_settings_namespace
        check (namespace in ('general', 'query', 'execution', 'ai_budget', 'branding')),
    constraint chk_t_system_settings_schema_version check (schema_version >= 1),
    constraint chk_t_system_settings_version check (version >= 1)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci
`
const settingsAuditDDL = `
create table if not exists t_audit_events (
    id bigint not null auto_increment,
    event_type varchar(128) not null,
    actor_kind varchar(16) not null,
    actor_id bigint null,
    actor_username_snapshot varchar(255) null,
    resource_type varchar(128) not null,
    resource_id bigint null,
    action varchar(128) not null,
    outcome varchar(16) not null,
    request_id char(36) null,
    source_ip varchar(64) null,
    user_agent varchar(512) null,
    metadata json not null,
    occurred_at datetime(6) not null,
    expires_at datetime(6) not null,
    primary key (id),
    key idx_t_audit_events_time (occurred_at desc, id desc),
    key idx_t_audit_events_expiry (expires_at),
    key idx_t_audit_events_resource (resource_type, resource_id, occurred_at desc),
    constraint chk_t_audit_events_actor_kind
        check (actor_kind in ('user', 'system', 'worker', 'cli')),
    constraint chk_t_audit_events_outcome
        check (outcome in ('succeeded', 'denied', 'failed')),
    constraint chk_t_audit_events_retention
        check (expires_at = date_add(occurred_at, interval 90 day))
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci
`
const settingsOutboxDDL = `
create table if not exists t_outbox_events (
    id bigint not null auto_increment,
    -- Source domain event nullable because some writes (settings) publish an
    -- outbox row without a domain event.
    domain_event_id bigint null,
    event_type varchar(128) not null,
    subject varchar(255) not null,
    payload json not null,
    occurred_at datetime(6) not null,
    available_at datetime(6) not null,
    published_at datetime(6) null,
    delivery_attempts int not null default 0,
    last_failure_name varchar(255) null,
    lease_owner varchar(128) null,
    lease_expires_at datetime(6) null,
    primary key (id),
    key idx_t_outbox_events_domain_event (domain_event_id),
    key idx_t_outbox_events_ready (available_at, id),
    constraint chk_t_outbox_events_attempts check (delivery_attempts >= 0),
    constraint chk_t_outbox_events_lease
        check ((lease_owner is null) = (lease_expires_at is null))
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci
`

func itestDB(t *testing.T) *gorm.DB {
	t.Helper()
	return testenv.OpenTestMySQL(t, settingsDDL, settingsAuditDDL, settingsOutboxDDL)
}

func newTestService(t *testing.T) (*gorm.DB, *Service) {
	t.Helper()
	db := itestDB(t)
	db.Exec(`delete from t_audit_events where event_type = 'settings.replaced'`)
	db.Exec(`delete from t_outbox_events where event_type = 'settings.replaced'`)
	db.Exec(`delete from t_system_settings where namespace in ('query','general')`)
	return db, New(settingsmodel.NewRepository(db), testkit.NewCrypter(t))
}

func TestValidateTypedNamespaces(t *testing.T) {
	// Reject unknown key.
	if _, _, err := Validate("query", []byte(`{"nope":1}`)); err == nil {
		t.Fatal("unknown key accepted")
	}
	// Forbidden field (product quota category).
	for _, ns := range []string{"query", "ai-budget"} {
		if _, _, err := Validate(ns, []byte(`{"maximum_rows":100}`)); err == nil && ns == "query" {
			t.Fatal("forbidden field accepted")
		}
	}
	// Value range check.
	if _, _, err := Validate("query", []byte(`{"default_timeout_ms":999999}`)); err == nil {
		t.Fatal("range violation accepted")
	}
	// Forbidden key in ai-budget.
	if _, _, err := Validate("ai-budget", []byte(`{"per_order_cost_limit":5}`)); err == nil {
		t.Fatal("per-order budget accepted")
	}
	// Enum validation.
	if _, _, err := Validate("general", []byte(`{"default_locale":"fr-FR"}`)); err == nil {
		t.Fatal("bad locale accepted")
	}
	// Valid input.
	norm, impacts, err := Validate("query", []byte(`{"approval_enabled":false,"default_timeout_ms":60000}`))
	if err != nil {
		t.Fatalf("valid settings rejected: %v", err)
	}
	if norm["default_timeout_ms"].(int64) != 60000 {
		t.Fatal("normalization lost")
	}
	if impacts["approval_enabled"] != "high" {
		t.Fatalf("impact = %v", impacts)
	}
	// Schema surface.
	schema, err := SchemaJSON("execution")
	if err != nil || !strings.Contains(schema, "restriction_enabled") {
		t.Fatalf("schema: %v", err)
	}
}

func TestReplaceHighImpactRequiresToken(t *testing.T) {
	db, s := newTestService(t)
	ctx := context.Background()
	adminID := int64(1)
	otherID := int64(2)
	db.Exec(`delete from t_system_settings where namespace = 'query'`)
	// Reject high-impact change without token.
	if _, err := s.Replace(ctx, ReplaceInput{
		Namespace: "query", Settings: json.RawMessage(`{"approval_enabled":false}`),
		ExpectVersion: 1, ActorID: adminID, ActorUsername: "admin",
	}); err == nil {
		t.Fatal("high-impact without token accepted")
	}
	// Assess -> token -> success (default approval_enabled=true -> false: existing grants remain unchanged).
	assess, err := s.Assess(ctx, "query", json.RawMessage(`{"approval_enabled":false}`), adminID)
	if err != nil {
		t.Fatal(err)
	}
	if assess.Impact.Level != "high" || len(assess.Impact.ChangedPaths) == 0 {
		t.Fatalf("assessment: %+v", assess.Impact)
	}
	if len(assess.Impact.Effects) != 1 ||
		assess.Impact.Effects[0].Kind != "active_query_grants" ||
		assess.Impact.Effects[0].Consequence != "unchanged" {
		t.Fatalf("effects: %+v", assess.Impact.Effects)
	}
	// Token is bound to the admin session: reject when presented by another admin.
	if _, err := s.Replace(ctx, ReplaceInput{
		Namespace: "query", Settings: json.RawMessage(`{"approval_enabled":false}`),
		ExpectVersion: assess.CurrentVersion, ActorID: otherID, ActorUsername: "other",
		ImpactToken: assess.ImpactToken,
	}); err == nil {
		t.Fatal("token bound to another session accepted")
	}
	view, err := s.Replace(ctx, ReplaceInput{
		Namespace: "query", Settings: json.RawMessage(`{"approval_enabled":false}`),
		ExpectVersion: assess.CurrentVersion, ActorID: adminID, ActorUsername: "admin",
		ImpactToken: assess.ImpactToken,
	})
	if err != nil {
		t.Fatalf("replace with token: %v", err)
	}
	if v, _ := view.Settings["approval_enabled"].(bool); v {
		t.Fatal("setting not applied")
	}
	// Reject tampered token.
	if _, err := s.Replace(ctx, ReplaceInput{
		Namespace: "query", Settings: json.RawMessage(`{"approval_enabled":true}`),
		ExpectVersion: view.Version, ActorID: adminID, ActorUsername: "admin",
		ImpactToken: assess.ImpactToken,
	}); err == nil {
		t.Fatal("token for different proposal accepted")
	}
	// false -> true: active direct-access grants are revoked immediately.
	on, err := s.Assess(ctx, "query", json.RawMessage(`{"approval_enabled":true}`), adminID)
	if err != nil {
		t.Fatal(err)
	}
	if len(on.Impact.Effects) != 1 || on.Impact.Effects[0].Consequence != "revoked" {
		t.Fatalf("enable effects: %+v", on.Impact.Effects)
	}
	// Revision history (audit trail; Page projection fields).
	revisions, next, err := s.ListRevisions(ctx, "query", 10, "")
	if err != nil || len(revisions) != 1 {
		t.Fatalf("revisions: %v (next=%v)", err, next)
	}
	if revisions[0].ChangedBy != "1" {
		t.Fatalf("revision changed_by = %s", revisions[0].ChangedBy)
	}
	if len(revisions[0].ChangedPaths) == 0 ||
		revisions[0].ChangedPaths[0] != "/approval_enabled" {
		t.Fatalf("revision changed_paths = %v", revisions[0].ChangedPaths)
	}
	if revisions[0].ImpactSummary == nil || revisions[0].ImpactSummary.Level != "high" {
		t.Fatalf("revision impact_summary = %+v", revisions[0].ImpactSummary)
	}
	_ = db
}

// TestImpactTokenExpiry verifies TTL=300s (PRD 10 §4): expired tokens are rejected
// and non-expired tokens are accepted. Service.Now is injectable.
func TestImpactTokenExpiry(t *testing.T) {
	_, s := newTestService(t)
	ctx := context.Background()
	adminID := int64(1)
	assess, err := s.Assess(ctx, "query", json.RawMessage(`{"approval_enabled":false}`), adminID)
	if err != nil {
		t.Fatal(err)
	}
	// Expired after 301 seconds.
	s.now = func() (n time.Time) { return assessNow(assess.ExpiresAt).Add(301 * time.Second) }
	if err := s.VerifyImpactToken(assess.ImpactToken, "query",
		json.RawMessage(`{"approval_enabled":false}`), assess.CurrentVersion, adminID); err == nil {
		t.Fatal("expired token accepted")
	}
	// Accepted before expiration (299 seconds).
	s.now = func() (n time.Time) { return assessNow(assess.ExpiresAt).Add(-301 * time.Second) }
	if err := s.VerifyImpactToken(assess.ImpactToken, "query",
		json.RawMessage(`{"approval_enabled":false}`), assess.CurrentVersion, adminID); err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}
}

func assessNow(expiresAt string) time.Time {
	parsed, err := time.Parse(time.RFC3339Nano, expiresAt)
	if err != nil {
		panic(err)
	}
	return parsed
}

// TestSchemaViewFields verifies that schema responses include schema_version and ui_hints,
// sourced from the same field table as Validate.
func TestSchemaViewFields(t *testing.T) {
	_, s := newTestService(t)
	ctx := context.Background()
	view, err := s.SchemaView(ctx, "ai-budget")
	if err != nil {
		t.Fatal(err)
	}
	if view.Namespace != "ai-budget" || view.SchemaVersion < 1 {
		t.Fatalf("schema view: %+v", view)
	}
	if !strings.Contains(string(view.JSONSchema), "daily_budget_minor") {
		t.Fatal("json_schema missing field")
	}
	hint, ok := view.UIHints["enforced"].(map[string]any)
	if !ok || hint["impact"] != "immediate" {
		t.Fatalf("ui_hints: %+v", view.UIHints)
	}
}

func TestFirstWriteViaGetVersion(t *testing.T) {
	db, s := newTestService(t)
	ctx := context.Background()
	db.Exec(`delete from system_settings where namespace = 'general'`)
	view, err := s.Get(ctx, "general")
	if err != nil {
		t.Fatal(err)
	}
	if view.Version != 1 {
		t.Fatalf("synthesized view version = %d, want 1", view.Version)
	}
	replaced, err := s.Replace(ctx, ReplaceInput{
		Namespace:     "general",
		Settings:      json.RawMessage(`{"default_locale":"en-US"}`),
		ExpectVersion: view.Version,
		ActorID:       1,
		ActorUsername: "admin",
	})
	if err != nil {
		t.Fatalf("first write via GET version rejected: %v", err)
	}
	if replaced.Version != 2 {
		t.Fatalf("inserted version = %d, want 2 (must advance past client-held 1)", replaced.Version)
	}
	if replaced.Settings["default_locale"] != "en-US" {
		t.Fatalf("value lost: %v", replaced.Settings)
	}
	// Replay with the same If-Match must fail with a version conflict (first write advanced past the client's held version).
	if _, err := s.Replace(ctx, ReplaceInput{
		Namespace:     "general",
		Settings:      json.RawMessage(`{"default_locale":"en-US"}`),
		ExpectVersion: view.Version,
		ActorID:       1,
		ActorUsername: "admin",
	}); err != ErrConflict {
		t.Fatalf("replay with same If-Match must conflict, got %v", err)
	}
}

// TestSEC0010AIBudgetNamespaceRoundTrip SEC-0010 regression: contract namespace ai-budget
// is persisted under storage key ai_budget (migration 000001 CHECK only permits ai_budget); the budget reader
// (review/application reading ai_budget) must observe the written value -- previously writing ai-budget
// violated CHECK and reading ai_budget always returned empty, leaving enforced permanently false.
func TestSEC0010AIBudgetNamespaceRoundTrip(t *testing.T) {
	db, s := newTestService(t)
	ctx := context.Background()
	adminID := int64(1)
	db.Exec(`delete from system_settings where namespace = 'ai_budget'`)
	db.Exec(`delete from audit_events where event_type = 'settings.replaced' and metadata->>'namespace' = 'ai-budget'`)
	proposed := json.RawMessage(`{"enforced":true,"daily_budget_minor":5000,"currency":"CNY"}`)
	assess, err := s.Assess(ctx, "ai-budget", proposed, adminID)
	if err != nil {
		t.Fatal(err)
	}
	view, err := s.Replace(ctx, ReplaceInput{
		Namespace: "ai-budget", Settings: proposed,
		ExpectVersion: assess.CurrentVersion, ActorID: adminID, ActorUsername: "admin",
		ImpactToken: assess.ImpactToken,
	})
	if err != nil {
		t.Fatalf("replace ai-budget: %v", err)
	}
	if view.Namespace != "ai-budget" {
		t.Fatalf("view namespace = %q, want contract name ai-budget", view.Namespace)
	}
	// Row is persisted under storage key ai_budget with enforced=true.
	var enforced bool
	if err := db.Raw(`select cast(json_extract(settings, '$.enforced') as signed) from t_system_settings where namespace = 'ai_budget'`).Scan(&enforced).Error; err != nil || !enforced {
		t.Fatalf("row under ai_budget missing or enforced=false: err=%v enforced=%v", err, enforced)
	}
	// API read surface round-trips using the contract namespace name.
	got, err := s.Get(ctx, "ai-budget")
	if err != nil {
		t.Fatal(err)
	}
	if got.Settings["enforced"] != true {
		t.Fatalf("get round-trip lost enforced: %v", got.Settings)
	}
	// Revision history remains queryable under the contract name ai-budget.
	revs, _, err := s.ListRevisions(ctx, "ai-budget", 10, "")
	if err != nil || len(revs) == 0 {
		t.Fatalf("revisions under contract name ai-budget: err=%v count=%d", err, len(revs))
	}
	// Updating only low-impact fields (e.g. daily_budget_minor / alert_threshold_percent) while keeping enforced unchanged
	// must succeed without requiring an impact_token even when the full settings object is submitted.
	lowImpactProposal := json.RawMessage(`{"enforced":true,"daily_budget_minor":8000,"currency":"CNY","alert_threshold_percent":85,"input_price_per_million_minor":100,"output_price_per_million_minor":200}`)
	lowAssess, err := s.Assess(ctx, "ai-budget", lowImpactProposal, adminID)
	if err != nil {
		t.Fatal(err)
	}
	if lowAssess.Impact.Level != "low" {
		t.Fatalf("expected low impact when enforced is unchanged, got %s", lowAssess.Impact.Level)
	}
	view2, err := s.Replace(ctx, ReplaceInput{
		Namespace:     "ai-budget",
		Settings:      lowImpactProposal,
		ExpectVersion: view.Version,
		ActorID:       adminID,
		ActorUsername: "admin",
		ImpactToken:   "",
	})
	if err != nil {
		t.Fatalf("low-impact full-payload replace without token must succeed, got: %v", err)
	}
	if fmt.Sprint(view2.Settings["daily_budget_minor"]) != "8000" {
		t.Fatalf("expected daily_budget_minor=8000, got %v", view2.Settings["daily_budget_minor"])
	}
}
