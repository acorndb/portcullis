package query

import (
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"github.com/acorndb/portcullis/backend/internal/authorization/auditlog"

	"github.com/acorndb/portcullis/backend/internal/idempotency"
	"github.com/acorndb/portcullis/backend/pkg/dbtx"
	"github.com/acorndb/portcullis/backend/pkg/hashutil"
)

func TestQueryApplicationUnitHelpers(t *testing.T) {
	if _, err := NewServices(nil, nil, nil); err == nil {
		t.Fatal("expected error on nil NewServices dependencies")
	}

	if dbtx.IsSerializationFailure(nil) {
		t.Fatal("expected false on nil error")
	}
	if !dbtx.IsSerializationFailure(&pgconn.PgError{Code: "40001"}) {
		t.Fatal("expected true on 40001")
	}
	if !dbtx.IsSerializationFailure(&pgconn.PgError{Code: "40P01"}) {
		t.Fatal("expected true on 40P01")
	}

	if !dbtx.IsUniqueViolation(gorm.ErrDuplicatedKey) {
		t.Fatal("expected true on gorm.ErrDuplicatedKey")
	}
	if !dbtx.IsUniqueViolation(&pgconn.PgError{Code: "23505"}) {
		t.Fatal("expected true on 23505")
	}
	if dbtx.IsUniqueViolation(&pgconn.PgError{Code: "23503"}) {
		t.Fatal("expected false on 23503")
	}

	if id1, id2 := newID(), newID(); id1 == "" || id2 == "" || id1 == id2 {
		t.Fatalf("newID returned non-unique or empty IDs: %q, %q", id1, id2)
	}
	if h := idempotency.RequestHash("a", "b", "c"); h == "" || h != idempotency.RequestHash("a", "b", "c") || h == idempotency.RequestHash("c", "b", "a") {
		t.Fatalf("idempotency.RequestHash determinism/order check failed: %q", h)
	}
	if h := hashutil.SHA256Hex([]byte("select 1")); len(h) != 64 {
		t.Fatalf("SHA256Hex expected 64-char hex, got %q", h)
	}
	if l := dbtx.ForUpdate(); l.Strength != "UPDATE" {
		t.Fatalf("dbtx.ForUpdate strength = %q, want UPDATE", l.Strength)
	}
	act := auditlog.UserActor(1, "alice")
	if act.Kind != "user" || act.UserID != "1" || act.Username != "alice" {
		t.Fatalf("auditlog.UserActor mismatch: %+v", act)
	}
	in := auditInput(Actor{UserID: 1, Username: "alice"}, "ev", "res", 1, "act", "succeeded")
	if in.EventType != "ev" || in.ResourceType != "res" || *in.ResourceID != 1 || in.Outcome != "succeeded" {
		t.Fatalf("auditInput mismatch: %+v", in)
	}

}
