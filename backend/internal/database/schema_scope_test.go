package database

import (
	"strings"
	"testing"
)

func TestListSchemasQueryScopesMySQLToConfiguredDatabase(t *testing.T) {
	query, args := listSchemasQuery("mysql", "demo_orders")
	if !strings.Contains(query, "schema_name = ?") {
		t.Fatalf("expected MySQL schema query to filter by configured database, got %q", query)
	}
	if len(args) != 1 || args[0] != "demo_orders" {
		t.Fatalf("expected configured database arg, got %#v", args)
	}
}

func TestListSchemasQueryFallsBackWithoutConfiguredMySQLDatabase(t *testing.T) {
	query, args := listSchemasQuery("mysql", "")
	if strings.Contains(query, "schema_name = ?") || len(args) != 0 {
		t.Fatalf("expected unscoped MySQL fallback without args, got %q %#v", query, args)
	}
}

func TestListSchemasQueryKeepsPostgresSchemas(t *testing.T) {
	query, args := listSchemasQuery("postgresql", "demo_reports")
	if !strings.Contains(query, "pg_namespace") || len(args) != 0 {
		t.Fatalf("expected PostgreSQL namespace query without args, got %q %#v", query, args)
	}
}
