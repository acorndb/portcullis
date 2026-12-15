// Package metadatadb opens the application's MySQL metadata store.
package metadatadb

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/acorndb/portcullis/backend/internal/config"
)

// connectTimeout bounds the startup connectivity probe.
const connectTimeout = 5 * time.Second

// OpenMySQL connects the MySQL metadata store, applies the configured pool limits,
// and verifies connectivity so a domain that depends on the store fails fast at
// startup instead of serving a half-wired surface. An empty DSN is a
// configuration error: callers must only call OpenMySQL when the store is enabled.
func OpenMySQL(ctx context.Context, cfg config.MetadataMySQLConfig) (*gorm.DB, error) {
	dsn := strings.TrimSpace(cfg.DSN)
	if dsn == "" {
		return nil, fmt.Errorf("metadatadb: dsn is required")
	}
	// DATETIME columns are scanned into time.Time, which the driver only
	// decodes when parseTime is on; enforce it rather than relying on every
	// deployment spelling it in the DSN.
	parsed, err := mysql.ParseDSN(dsn)
	if err != nil {
		return nil, fmt.Errorf("metadatadb: parse dsn: %w", err)
	}
	parsed.ParseTime = true
	sqlDB, err := sql.Open("mysql", parsed.FormatDSN())
	if err != nil {
		return nil, fmt.Errorf("metadatadb: open: %w", err)
	}
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)

	// TranslateError maps driver duplicate-key/foreign-key errors onto
	// gorm.ErrDuplicatedKey/gorm.ErrForeignKeyViolated, so repositories never
	// match numeric driver codes.
	db, err := gorm.Open(gormmysql.New(gormmysql.Config{Conn: sqlDB}), &gorm.Config{
		Logger:                 gormlogger.Discard,
		SkipDefaultTransaction: true,
		DisableAutomaticPing:   true,
		TranslateError:         true,
	})
	if err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("metadatadb: open gorm: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	if err := sqlDB.PingContext(pingCtx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("metadatadb: ping: %w", err)
	}
	return db, nil
}

// MetadataEndpoint extracts the host, port and database name from a MySQL DSN so
// the outbound self-guard can reject datasource targets that point at the
// metadata store. Unix-socket DSNs report ok=false.
func MetadataEndpoint(dsn string) (host string, port int, dbName string, ok bool) {
	parsed, err := mysql.ParseDSN(dsn)
	if err != nil {
		return "", 0, "", false
	}
	host, portStr, err := net.SplitHostPort(parsed.Addr)
	if err != nil {
		return "", 0, "", false
	}
	p, err := strconv.Atoi(portStr)
	if err != nil || p < 1 || p > 65535 {
		return "", 0, "", false
	}
	dbName = strings.TrimSpace(parsed.DBName)
	return host, p, dbName, dbName != ""
}
