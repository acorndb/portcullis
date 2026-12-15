package config

import "testing"

func collectMetadataMySQLProblems(cfg Config) []string {
	var problems []string
	validateMetadataMySQL(cfg, func(format string, args ...any) {
		problems = append(problems, format)
	})
	return problems
}

func metadataMySQLConfig(environment, dsn string) Config {
	cfg := Defaults()
	cfg.Environment = environment
	cfg.MetadataMySQL.DSN = dsn
	return cfg
}

func TestMetadataMySQLDisabledWhenDSNEmpty(t *testing.T) {
	if problems := collectMetadataMySQLProblems(metadataMySQLConfig("", "")); len(problems) != 0 {
		t.Fatalf("empty dsn must disable the store, got %v", problems)
	}
}

func TestMetadataMySQLAcceptsDevelopmentDSN(t *testing.T) {
	dsn := "portcullis:secret@tcp(127.0.0.1:3306)/metadata?parseTime=true&multiStatements=true"
	if problems := collectMetadataMySQLProblems(metadataMySQLConfig("development", dsn)); len(problems) != 0 {
		t.Fatalf("valid development dsn rejected: %v", problems)
	}
}

func TestMetadataMySQLRejectsMalformedDSN(t *testing.T) {
	if problems := collectMetadataMySQLProblems(metadataMySQLConfig("development", "not a dsn")); len(problems) == 0 {
		t.Fatal("malformed dsn must be rejected")
	}
}

func TestMetadataMySQLRequiresDatabaseName(t *testing.T) {
	dsn := "portcullis:secret@tcp(127.0.0.1:3306)/?parseTime=true"
	if problems := collectMetadataMySQLProblems(metadataMySQLConfig("development", dsn)); len(problems) == 0 {
		t.Fatal("dsn without a database name must be rejected")
	}
}

func TestMetadataMySQLProductionRequiresVerifiedTLS(t *testing.T) {
	plaintext := "portcullis:secret@tcp(127.0.0.1:3306)/metadata?parseTime=true"
	if problems := collectMetadataMySQLProblems(metadataMySQLConfig("production", plaintext)); len(problems) == 0 {
		t.Fatal("production dsn without verified TLS must be rejected")
	}
	verified := plaintext + "&tls=true"
	if problems := collectMetadataMySQLProblems(metadataMySQLConfig("production", verified)); len(problems) != 0 {
		t.Fatalf("production dsn with TLS rejected: %v", problems)
	}
}

func TestMetadataMySQLRejectsInconsistentPoolSizes(t *testing.T) {
	cfg := metadataMySQLConfig("development", "portcullis:secret@tcp(127.0.0.1:3306)/metadata")
	cfg.MetadataMySQL.MaxOpenConns = 2
	cfg.MetadataMySQL.MaxIdleConns = 5
	if problems := collectMetadataMySQLProblems(cfg); len(problems) == 0 {
		t.Fatal("max_idle_conns > max_open_conns must be rejected")
	}
}
