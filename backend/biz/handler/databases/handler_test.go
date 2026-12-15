package databases

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app"

	catalogsvc "github.com/acorndb/portcullis/backend/biz/service/catalog"
	databaseapp "github.com/acorndb/portcullis/backend/biz/service/database"
	querysvc "github.com/acorndb/portcullis/backend/biz/service/query"
	"github.com/acorndb/portcullis/backend/pkg/hertzut"
)

func TestSummaryOfProjectsDatabaseView(t *testing.T) {
	dbName := "demo_shop"
	created := time.Date(2026, 10, 1, 14, 20, 0, 0, time.FixedZone("CST", 8*3600))
	view := &databaseapp.View{
		ID:                    1,
		Name:                  "demo_shop",
		Engine:                "mysql",
		CompatibilityMode:     "mysql",
		DeploymentKind:        "native",
		Host:                  "192.168.215.12",
		Port:                  3306,
		DatabaseName:          &dbName,
		Enabled:               true,
		CredentialStatus:      map[string]bool{"query": true},
		TLSVerified:           true,
		ReferencedByFlowCount: 3,
		Version:               7,
		CreatedAt:             created,
		UpdatedAt:             created,
	}

	got := summaryOf(view)
	if got == nil {
		t.Fatal("summaryOf returned nil for non-nil view")
	}
	if got.Port != 3306 || got.ReferencedByFlowCount != 3 || got.Version != 7 {
		t.Fatalf("numeric projection mismatch: %+v", got)
	}
	if got.CredentialStatus["query"] != true || !got.TLSVerified {
		t.Fatalf("credential projection mismatch: %+v", got)
	}
	// Timestamps are normalized to UTC RFC3339 so the wire format does not depend on server TZ.
	if got.CreatedAt != "2026-10-01T06:20:00Z" {
		t.Fatalf("created_at = %q, want UTC RFC3339", got.CreatedAt)
	}
	if got.DatabaseName == nil || *got.DatabaseName != dbName {
		t.Fatalf("database_name projection mismatch: %v", got.DatabaseName)
	}

	if summaryOf(nil) != nil {
		t.Fatal("summaryOf(nil) must be nil")
	}
}

func TestTableOfProjectsStatistics(t *testing.T) {
	changed := time.Date(2026, 12, 1, 9, 30, 0, 0, time.FixedZone("CST", 8*3600))
	rowCount := int64(120)
	sizeBytes := int64(4096)
	got := tableOf(&catalogsvc.TableView{Name: "orders", RowCount: &rowCount, SizeBytes: &sizeBytes, LastChangedAt: &changed})
	if got.Name != "orders" || got.RowCount == nil || *got.RowCount != 120 {
		t.Fatalf("table projection = %+v", got)
	}
	if got.LastChangedAt == nil || *got.LastChangedAt != "2026-12-01T01:30:00Z" {
		t.Fatalf("last_changed_at = %v, want UTC RFC3339", got.LastChangedAt)
	}
	if tableOf(nil) != nil {
		t.Fatal("tableOf(nil) must be nil")
	}
}

func TestMemberOfProjectsGrant(t *testing.T) {
	granted := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	got := memberOf(&catalogsvc.MemberView{
		UserID: 1, DisplayName: "林晓", Username: "lin", Source: "owner", CanQuery: true, GrantedAt: &granted,
	})
	if got.UserID != 1 || got.Source != "owner" || !got.CanQuery {
		t.Fatalf("member projection = %+v", got)
	}
	if got.GrantedAt == nil || *got.GrantedAt != "2026-12-01T10:00:00Z" {
		t.Fatalf("granted_at = %v", got.GrantedAt)
	}
	if memberOf(nil) != nil {
		t.Fatal("memberOf(nil) must be nil")
	}
}

func TestOwnerOfProjectsOwner(t *testing.T) {
	created := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	got := ownerOf(&catalogsvc.OwnerView{UserID: 1, DisplayName: "周扬", Username: "zhou", CreatedAt: created})
	if got.UserID != 1 || got.Username != "zhou" || got.CreatedAt != "2026-11-01T08:00:00Z" {
		t.Fatalf("owner projection = %+v", got)
	}
	if ownerOf(nil) != nil {
		t.Fatal("ownerOf(nil) must be nil")
	}
}

func TestProfileOfProjectsMetadata(t *testing.T) {
	level := "C"
	expires := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	got := profileOf(&catalogsvc.ProfileView{BusinessLevel: &level, ExpiresAt: &expires, Version: 2})
	if got.BusinessLevel == nil || *got.BusinessLevel != "C" || got.Version != 2 {
		t.Fatalf("profile projection = %+v", got)
	}
	if got.ExpiresAt == nil || *got.ExpiresAt != "2026-12-31T00:00:00Z" {
		t.Fatalf("expires_at = %v", got.ExpiresAt)
	}
	if profileOf(nil) != nil {
		t.Fatal("profileOf(nil) must be nil")
	}
}

// stubCatalog records the cursor the list handler forwards to the catalog.
type stubCatalog struct {
	listAfter string
	items     []databaseapp.View
}

func (s *stubCatalog) List(_ context.Context, _ int, after, _ string) ([]databaseapp.View, *string, error) {
	s.listAfter = after
	return s.items, nil, nil
}

func (s *stubCatalog) ListScoped(context.Context, []int64, string, int, string) ([]databaseapp.View, *string, error) {
	return nil, nil, nil
}

func (s *stubCatalog) Get(context.Context, int64) (*databaseapp.View, error) { return nil, nil }

func (s *stubCatalog) IDsCreatedBy(context.Context, int64) ([]int64, error) { return nil, nil }

// TestListDatabasesAcceptsNumericCursor pins the keyset cursor contract: the
// catalog service returns plain row ids, so the handler must forward them
// instead of rejecting them as UUIDs.
func TestListDatabasesAcceptsNumericCursor(t *testing.T) {
	stub := &stubCatalog{}
	h := &Handler{databases: stub}

	r := hertzut.New()
	r.GET("/databases", func(ctx context.Context, c *app.RequestContext) { h.ListDatabases(ctx, c) })

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/databases?after=42", nil))
	if code := errCodeOf(t, rec.Body.Bytes()); code != 0 {
		t.Fatalf("numeric cursor: err_code=%d body=%s", code, rec.Body.String())
	}
	if stub.listAfter != "42" {
		t.Fatalf("cursor forwarded to catalog = %q, want %q", stub.listAfter, "42")
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/databases?after=not-a-cursor", nil))
	if code := errCodeOf(t, rec.Body.Bytes()); code != 1001 {
		t.Fatalf("malformed cursor: err_code=%d, want 1001 body=%s", code, rec.Body.String())
	}
	if stub.listAfter != "42" {
		t.Fatalf("malformed cursor must not reach the catalog, got %q", stub.listAfter)
	}
}

func errCodeOf(t *testing.T, body []byte) int {
	t.Helper()
	var env struct {
		ErrCode int `json:"err_code"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("decode envelope: %v body=%s", err, body)
	}
	return env.ErrCode
}

// stubQuery implements the query surface with zero-value results for the
// endpoints the cursor regression does not exercise.
type stubQuery struct {
	historyAfter string
}

func (s *stubQuery) Schemas(context.Context, querysvc.Actor, int64) ([]querysvc.SchemaView, error) {
	return nil, nil
}

func (s *stubQuery) Tables(context.Context, querysvc.Actor, int64, string) ([]querysvc.TableView, error) {
	return nil, nil
}

func (s *stubQuery) TableDetail(context.Context, querysvc.Actor, int64, string, string) (*querysvc.TableDetailView, error) {
	return nil, nil
}

func (s *stubQuery) Execute(context.Context, querysvc.Actor, int64, string, string, int, int) (*querysvc.QueryResultPageView, error) {
	return nil, nil
}

func (s *stubQuery) FetchPage(context.Context, querysvc.Actor, int64, int64, string, string, int) (*querysvc.QueryResultPageView, error) {
	return nil, nil
}

func (s *stubQuery) Cancel(context.Context, querysvc.Actor, int64, int64) (string, error) {
	return "", nil
}

func (s *stubQuery) History(_ context.Context, _ querysvc.Actor, _ int64, _ int, after string) ([]querysvc.ExecutionSummaryView, *string, error) {
	s.historyAfter = after
	return nil, nil, nil
}

// TestListQueryExecutionsAcceptsNumericCursor pins the same contract on the
// execution-history pagination, whose cursor is also the execution row id.
func TestListQueryExecutionsAcceptsNumericCursor(t *testing.T) {
	stub := &stubQuery{}
	h := &Handler{query: stub}

	r := hertzut.New()
	r.GET("/databases/:database_id/query/executions", func(ctx context.Context, c *app.RequestContext) {
		h.ListQueryExecutions(ctx, c)
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/databases/7/query/executions?after=42", nil))
	if code := errCodeOf(t, rec.Body.Bytes()); code != 0 {
		t.Fatalf("numeric cursor: err_code=%d body=%s", code, rec.Body.String())
	}
	if stub.historyAfter != "42" {
		t.Fatalf("cursor forwarded to query service = %q, want %q", stub.historyAfter, "42")
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/databases/7/query/executions?after=not-a-cursor", nil))
	if code := errCodeOf(t, rec.Body.Bytes()); code != 1001 {
		t.Fatalf("malformed cursor: err_code=%d, want 1001 body=%s", code, rec.Body.String())
	}
	if stub.historyAfter != "42" {
		t.Fatalf("malformed cursor must not reach the query service, got %q", stub.historyAfter)
	}
}
