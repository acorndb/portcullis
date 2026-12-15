package config

import (
	"strings"

	"github.com/go-sql-driver/mysql"
)

// validateMetadataMySQL checks the MySQL metadata store: a parseable DSN with a
// database name, and certificate-verifying TLS in production.
func validateMetadataMySQL(cfg Config, add func(string, ...any)) {
	dsn := strings.TrimSpace(cfg.MetadataMySQL.DSN)
	if dsn == "" {
		return
	}
	if cfg.MetadataMySQL.MaxOpenConns <= 0 || cfg.MetadataMySQL.MaxIdleConns <= 0 {
		add("metadata_mysql.max_open_conns and max_idle_conns must be positive")
	}
	if cfg.MetadataMySQL.MaxIdleConns > cfg.MetadataMySQL.MaxOpenConns {
		add("metadata_mysql.max_idle_conns must not exceed max_open_conns")
	}
	parsed, err := mysql.ParseDSN(dsn)
	if err != nil {
		// The driver error names the malformed variant, never the credentials;
		// still, do not echo the DSN itself.
		add("metadata_mysql.dsn is not a valid MySQL DSN")
		return
	}
	if strings.TrimSpace(parsed.DBName) == "" {
		add("metadata_mysql.dsn must include a database name")
	}
	if cfg.Environment != "production" {
		return
	}
	// SEC: production metadata traffic must be encrypted and the server certificate verified.
	// tls=false/preferred/skip-verify all fail that bar.
	switch parsed.TLSConfig {
	case "", "false", "preferred", "skip-verify":
		add("metadata_mysql.dsn must enable verified TLS (tls=true or a registered CA config) when environment is production")
	}
}
