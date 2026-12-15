package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// withEnv sets environment variables for the duration of a test and restores them afterward.
func withEnv(t *testing.T, values map[string]string) {
	t.Helper()
	for key, value := range values {
		t.Setenv(key, value)
	}
}

func TestLoadDefaultsMockMode(t *testing.T) {
	cfg, err := Load(nil, ModeMock, "")
	if err != nil {
		t.Fatalf("mock mode with defaults must load: %v", err)
	}
	if cfg.Server.ListenAddress != "0.0.0.0:8080" {
		t.Fatalf("unexpected default listen address: %s", cfg.Server.ListenAddress)
	}
	if cfg.Session.Secure != true {
		t.Fatal("session cookie must default to secure")
	}
}

func TestServeModeRequiresMySQLMetadataAndKeyProvider(t *testing.T) {
	_, err := Load(nil, ModeServe, "")
	if err == nil {
		t.Fatal("serve mode without metadata DSN must fail")
	}
	var cfgErr *Error
	if !errorsAs(err, &cfgErr) {
		t.Fatalf("expected config.Error, got %T", err)
	}
	joined := strings.Join(cfgErr.Problems, "; ")
	for _, required := range []string{"metadata_mysql.dsn", "key_provider.path"} {
		if !strings.Contains(joined, required) {
			t.Errorf("missing required field %s in problems: %s", required, joined)
		}
	}
}

func TestPrecedenceFileOverriddenByEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := `
environment: development
server:
  listen_address: 127.0.0.1:9000
metadata_mysql:
  dsn: "u:p@tcp(file:3306)/d"
key_provider:
  path: /tmp/keyring
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	withEnv(t, map[string]string{
		"PORTCULLIS_META_MYSQL_DSN": "u:p@tcp(env:3306)/d",
	})
	cfg, err := Load(nil, ModeServe, path)
	if err != nil {
		t.Fatalf("load with file+env: %v", err)
	}
	if cfg.MetadataMySQL.DSN != "u:p@tcp(env:3306)/d" {
		t.Fatalf("env must override file: dsn=%s", cfg.MetadataMySQL.DSN)
	}
	if cfg.Server.ListenAddress != "127.0.0.1:9000" {
		t.Fatalf("file listen address must apply: %s", cfg.Server.ListenAddress)
	}
}

func TestUnknownYAMLFieldRejected(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("unknown_field: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(nil, ModeMock, path)
	if err == nil {
		t.Fatal("unknown yaml field must be rejected")
	}
	if !strings.Contains(err.Error(), "unknown_field") {
		t.Fatalf("error should name the unknown field: %v", err)
	}
}

// TestProductionRejectsInsecureCookie SEC-0018 tiering: production requires secure session cookies.
func TestProductionRejectsInsecureCookie(t *testing.T) {
	withEnv(t, map[string]string{
		"PORTCULLIS_ENVIRONMENT":       "production",
		"PORTCULLIS_META_MYSQL_DSN":    "u:p@tcp(db:3306)/d?tls=true",
		"PORTCULLIS_KEY_PROVIDER_PATH": "/keyring",
		"PORTCULLIS_SESSION_SECURE":    "false",
	})
	_, err := Load(nil, ModeServe, "")
	if err == nil {
		t.Fatal("production with secure=false must fail")
	}
	if !strings.Contains(err.Error(), "session.secure") {
		t.Errorf("session.secure problem missing: %v", err)
	}
}

// TestRequireExplicitEnvironmentForListen SEC-0018 regression: when environment is empty,
// only loopback listen addresses are allowed; non-loopback addresses (default 0.0.0.0, empty host,
// [::], external IPs, hostnames) require an explicit environment — preventing default development mode from silently exposing production surfaces.
func TestRequireExplicitEnvironmentForListen(t *testing.T) {
	loopback := []string{
		"127.0.0.1:8080",
		"127.0.0.2:9100",
		"localhost:8080",
		"LOCALHOST:9000",
		"[::1]:8080",
		"::1:8080",
	}
	for _, addr := range loopback {
		cfg := Defaults()
		cfg.Server.ListenAddress = addr
		if err := RequireExplicitEnvironmentForListen(cfg); err != nil {
			t.Errorf("loopback %q with empty environment must be allowed: %v", addr, err)
		}
	}
	exposed := []string{
		"0.0.0.0:8080",
		":8080",
		"[::]:8080",
		"::",
		"192.168.1.5:8080",
		"portcullis.internal:8080",
	}
	for _, addr := range exposed {
		cfg := Defaults()
		cfg.Server.ListenAddress = addr
		err := RequireExplicitEnvironmentForListen(cfg)
		if err == nil {
			t.Errorf("non-loopback %q with empty environment must be rejected", addr)
			continue
		}
		if !strings.Contains(err.Error(), "environment") {
			t.Errorf("rejection must name environment, got: %v", err)
		}
	}
}

// TestExplicitEnvironmentAllowsNonLoopbackListen SEC-0018 regression: non-loopback listen
// is allowed when development/production is explicitly declared (intended tiering semantics).
func TestExplicitEnvironmentAllowsNonLoopbackListen(t *testing.T) {
	for _, env := range []string{"development", "production"} {
		for _, addr := range []string{"0.0.0.0:8080", ":8080", "[::]:8080", "10.0.0.7:8080"} {
			cfg := Defaults()
			cfg.Environment = env
			cfg.Server.ListenAddress = addr
			if err := RequireExplicitEnvironmentForListen(cfg); err != nil {
				t.Errorf("environment=%s listen=%q must be allowed: %v", env, addr, err)
			}
		}
	}
}

// TestProductionRejectsLoopbackBypassEnv SEC-0009 regression: when the addrguard dev bypass
// (PORTCULLIS_ALLOW_LOOPBACK_TARGETS, matching internal/addrguard truthiness: 1|true) is truthy in
// production, configuration is invalid — production manifests/process environments carrying the bypass
// fail closed on load. Allowed in development (required by local dev / f12 stack).
func TestProductionRejectsLoopbackBypassEnv(t *testing.T) {
	base := map[string]string{
		"PORTCULLIS_ENVIRONMENT":       "production",
		"PORTCULLIS_META_MYSQL_DSN":    "u:p@tcp(db:3306)/d?tls=true",
		"PORTCULLIS_KEY_PROVIDER_PATH": "/keyring",
		// Explicitly clear bypass env var so external test environment settings do not affect assertions.
		"PORTCULLIS_ALLOW_LOOPBACK_TARGETS": "",
	}
	for _, truthy := range []string{"1", "true", "TRUE", " true "} {
		withEnv(t, base)
		t.Setenv("PORTCULLIS_ALLOW_LOOPBACK_TARGETS", truthy)
		_, err := Load(nil, ModeServe, "")
		if err == nil {
			t.Fatalf("production with PORTCULLIS_ALLOW_LOOPBACK_TARGETS=%q must fail", truthy)
		}
		if !strings.Contains(err.Error(), "PORTCULLIS_ALLOW_LOOPBACK_TARGETS") {
			t.Fatalf("error must name the bypass env, got: %v", err)
		}
	}
}

func TestLoopbackBypassAllowedOutsideProduction(t *testing.T) {
	for _, env := range []string{"", "development"} {
		withEnv(t, map[string]string{
			"PORTCULLIS_ALLOW_LOOPBACK_TARGETS": "true",
		})
		if env != "" {
			t.Setenv("PORTCULLIS_ENVIRONMENT", env)
		}
		if _, err := Load(nil, ModeMock, ""); err != nil {
			t.Fatalf("environment=%q with loopback bypass must load: %v", env, err)
		}
	}
}

// TestProductionCleanLoadServes positive baseline: production loads cleanly when all gates
// (secure cookie by default, explicit metadata DSN, bypass disabled) are satisfied.
func TestProductionEnvironmentCleanLoadServes(t *testing.T) {
	withEnv(t, map[string]string{
		"PORTCULLIS_ENVIRONMENT":            "production",
		"PORTCULLIS_META_MYSQL_DSN":         "u:p@tcp(db:3306)/d?tls=true",
		"PORTCULLIS_KEY_PROVIDER_PATH":      "/keyring",
		"PORTCULLIS_ALLOW_LOOPBACK_TARGETS": "",
	})
	cfg, err := Load(nil, ModeServe, "")
	if err != nil {
		t.Fatalf("clean production config must load: %v", err)
	}
	if cfg.Session.Secure != true {
		t.Fatal("production session must stay secure")
	}
}

func TestInvalidIntegerEnvFails(t *testing.T) {
	withEnv(t, map[string]string{
		"PORTCULLIS_SERVER_SHUTDOWN_GRACE_SECONDS": "abc",
	})
	_, err := Load(nil, ModeMock, "")
	if err == nil {
		t.Fatal("non-integer env override must fail")
	}
	if !strings.Contains(err.Error(), "SHUTDOWN_GRACE_SECONDS") {
		t.Fatalf("error should name the env key: %v", err)
	}
}

func TestTrustedProxiesCSV(t *testing.T) {
	withEnv(t, map[string]string{
		"PORTCULLIS_TRUSTED_PROXIES": "10.0.0.0/8, 192.168.0.0/16 ,,",
	})
	cfg, err := Load(nil, ModeMock, "")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"10.0.0.0/8", "192.168.0.0/16"}
	if len(cfg.TrustedProxies) != len(want) {
		t.Fatalf("unexpected proxies: %v", cfg.TrustedProxies)
	}
	for i := range want {
		if cfg.TrustedProxies[i] != want[i] {
			t.Fatalf("proxy %d = %s, want %s", i, cfg.TrustedProxies[i], want[i])
		}
	}
}

func errorsAs(err error, target **Error) bool {
	if e, ok := err.(*Error); ok {
		*target = e
		return true
	}
	return false
}
