package testenv

import (
	"context"
	"os"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/acorndb/portcullis/backend/internal/config"
	"github.com/acorndb/portcullis/backend/internal/metadatadb"
)

// OpenTestMySQL opens the disposable MySQL integration database configured by
// PORTCULLIS_TEST_MYSQL_DSN and applies the given DDL statements. A missing DSN
// follows the package's fail-closed SkipOrFatal policy. The database must be
// disposable: tests own its rows and clean up after themselves.
func OpenTestMySQL(t testing.TB, ddl ...string) *gorm.DB {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("PORTCULLIS_TEST_MYSQL_DSN"))
	if dsn == "" {
		SkipOrFatal(t, "PORTCULLIS_TEST_MYSQL_DSN is not set")
		return nil
	}
	db, err := metadatadb.OpenMySQL(context.Background(), config.MetadataMySQLConfig{
		DSN: dsn, MaxOpenConns: 5, MaxIdleConns: 2,
	})
	if err != nil {
		t.Fatalf("open metadata mysql: %v", err)
	}
	for _, stmt := range ddl {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("apply test schema: %v", err)
		}
	}
	return db
}
