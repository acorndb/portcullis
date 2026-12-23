// Package config implements configuration loading for the Portcullis v4 backend.
//
// Precedence is fixed: built-in defaults < YAML config file < PORTCULLIS_* environment variables.
// Unknown fields in the config file cause an immediate error; environment variables override individual leaf fields.
// Serve mode requires the MySQL metadata DSN and Key Provider; mock mode requires no external dependencies.
package config

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/acorndb/portcullis/backend/internal/addrguard"
)

// Mode represents the process runtime mode, determined by the subcommand rather than the config file.
type Mode string

const (
	ModeServe Mode = "serve"
	ModeMock  Mode = "mock"
)

const EnvPrefix = "PORTCULLIS"

type Config struct {
	Environment    string              `yaml:"environment"`
	Server         ServerConfig        `yaml:"server"`
	MetadataMySQL  MetadataMySQLConfig `yaml:"metadata_mysql"`
	Logging        LoggingConfig       `yaml:"logging"`
	Observability  ObservabilityConfig `yaml:"observability"`
	Session        SessionConfig       `yaml:"session"`
	KeyProvider    KeyProviderConfig   `yaml:"key_provider"`
	ReleaseFeed    ReleaseFeedConfig   `yaml:"release_feed"`
	Outbound       OutboundConfig      `yaml:"outbound"`
	TrustedProxies []string            `yaml:"trusted_proxies"`
	Redis          RedisConfig         `yaml:"redis"`
}

// RedisConfig configures the Redis Streams task dispatch store.
type RedisConfig struct {
	// DSN is a redis:// or rediss:// URL (password and db may be embedded).
	DSN string `yaml:"dsn"`
	// KeyPrefix namespaces stream and group keys per deployment.
	KeyPrefix  string `yaml:"key_prefix"`
	MaxRetries int    `yaml:"max_retries"`
}

// OutboundConfig configures intranet-first SSRF and explicit egress proxy controls.
type OutboundConfig struct {
	AllowLoopbackDatabase bool   `yaml:"allow_loopback_datasource"`
	ReleaseFeedProxy      string `yaml:"release_feed_proxy"`
}

// ReleaseFeedConfig configures the upstream release snapshot source (RCP-20261020): fetched once at
// serve startup and daily on a timer; the frontend reads only this instance endpoint and never contacts GitHub directly.
type ReleaseFeedConfig struct {
	UpstreamURL string `yaml:"upstream_url"`
}

type ServerConfig struct {
	ListenAddress        string `yaml:"listen_address"`
	ShutdownGraceSeconds int    `yaml:"shutdown_grace_seconds"`
	ReadHeaderTimeoutSec int    `yaml:"read_header_timeout_seconds"`
	ReadTimeoutSeconds   int    `yaml:"read_timeout_seconds"`
	WriteTimeoutSeconds  int    `yaml:"write_timeout_seconds"`
	IdleTimeoutSeconds   int    `yaml:"idle_timeout_seconds"`
}

// MetadataMySQLConfig configures the MySQL metadata store: database identity,
// credentials, identity rows, work orders and every other domain table.
type MetadataMySQLConfig struct {
	// DSN is a go-sql-driver/mysql DSN, e.g.
	// portcullis:secret@tcp(mysql:3306)/portcullis?parseTime=true&multiStatements=true
	DSN          string `yaml:"dsn"`
	MaxOpenConns int    `yaml:"max_open_conns"`
	MaxIdleConns int    `yaml:"max_idle_conns"`
}

type LoggingConfig struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}

type ObservabilityConfig struct {
	ServiceName  string `yaml:"service_name"`
	DeploymentID string `yaml:"deployment_id"`
	InstanceID   string `yaml:"instance_id"`
}

type SessionConfig struct {
	CookieName string `yaml:"cookie_name"`
	Secure     bool   `yaml:"secure"`
}

type KeyProviderConfig struct {
	Kind string `yaml:"kind"`
	Path string `yaml:"path"`
}

// Error aggregates field names and reasons for configuration validation failures so startup can report them all at once.
type Error struct {
	Problems []string
}

func (e *Error) Error() string {
	return "invalid configuration: " + strings.Join(e.Problems, "; ")
}

// Defaults returns the built-in default configuration; both validation and overrides start from this value.
// SEC-0018: environment defaults to empty (= undeclared; equivalent to development in loopback dev setups).
// When listening on a non-loopback address, RequireExplicitEnvironmentForListen requires an explicit setting —
// preventing default development mode from silently exposing production surfaces.
func Defaults() Config {
	return Config{
		Environment: "",
		Server: ServerConfig{
			ListenAddress:        "0.0.0.0:8080",
			ShutdownGraceSeconds: 20,
			ReadHeaderTimeoutSec: 10,
			ReadTimeoutSeconds:   60,
			WriteTimeoutSeconds:  120,
			IdleTimeoutSeconds:   120,
		},
		MetadataMySQL: MetadataMySQLConfig{
			MaxOpenConns: 20,
			MaxIdleConns: 5,
		},
		Logging:       LoggingConfig{Level: "info", Format: "json"},
		Observability: ObservabilityConfig{ServiceName: "portcullis"},
		Session:       SessionConfig{CookieName: "portcullis_session", Secure: true},
		KeyProvider:   KeyProviderConfig{Kind: "file"},
		ReleaseFeed:   ReleaseFeedConfig{UpstreamURL: "https://api.github.com/repos/acorndb/portcullis/releases/latest"},
		Redis:         RedisConfig{KeyPrefix: "portcullis", MaxRetries: 3},
	}
}

// Load assembles configuration in defaults -> file -> environment order and validates it for the given mode.
// Skips the file layer when path is empty.
func Load(ctx context.Context, mode Mode, path string) (Config, error) {
	_ = ctx
	cfg := Defaults()
	if path != "" {
		if err := applyFile(&cfg, path); err != nil {
			return Config{}, err
		}
	}
	if err := applyEnv(&cfg); err != nil {
		return Config{}, err
	}
	if err := Validate(mode, cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func applyFile(cfg *Config, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config file %s: %w", path, err)
	}
	decoder := yaml.NewDecoder(strings.NewReader(string(data)))
	decoder.KnownFields(true)
	if err := decoder.Decode(cfg); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return err
		}
		return fmt.Errorf("decode config file %s: %w", path, err)
	}
	return nil
}

// Validate checks enums, ranges, and mode-required fields, returning a configuration error containing all issues.
func Validate(mode Mode, cfg Config) error {
	v := &configValidator{e: &Error{}}
	v.validateEnvironment(&cfg)
	v.validateServer(&cfg.Server)
	v.validateLogging(&cfg.Logging)
	v.validateObservability(&cfg.Observability)
	v.validateSession(&cfg)
	v.validateProductionLoopbackBypass(&cfg)
	v.validateOutbound(&cfg.Outbound)
	v.validateKeyProvider(&cfg.KeyProvider)
	validateMetadataMySQL(cfg, v.add)
	if mode == ModeServe {
		v.validateServeRequirements(mode, &cfg)
	}
	if len(v.e.Problems) == 0 {
		return nil
	}
	return v.e
}

type configValidator struct {
	e *Error
}

func (v *configValidator) add(format string, args ...any) {
	v.e.Problems = append(v.e.Problems, fmt.Sprintf(format, args...))
}

func (v *configValidator) validateEnvironment(cfg *Config) {
	switch cfg.Environment {
	case "", "development", "production":
	default:
		v.add("environment must be development or production")
	}
}

func (v *configValidator) validateServer(s *ServerConfig) {
	if s.ListenAddress == "" {
		v.add("server.listen_address must not be empty")
	}
	if s.ShutdownGraceSeconds <= 0 || s.ShutdownGraceSeconds > 300 {
		v.add("server.shutdown_grace_seconds must be in [1,300]")
	}
	for _, timeout := range []struct {
		name  string
		value int
	}{
		{"read_header_timeout_seconds", s.ReadHeaderTimeoutSec},
		{"read_timeout_seconds", s.ReadTimeoutSeconds},
		{"write_timeout_seconds", s.WriteTimeoutSeconds},
		{"idle_timeout_seconds", s.IdleTimeoutSeconds},
	} {
		if timeout.value <= 0 {
			v.add("server.%s must be positive", timeout.name)
		}
	}
}

func (v *configValidator) validateLogging(l *LoggingConfig) {
	switch l.Level {
	case "debug", "info", "warn", "error":
	default:
		v.add("logging.level must be one of debug/info/warn/error")
	}
	if l.Format != "json" {
		v.add("logging.format must be json")
	}
}

func (v *configValidator) validateObservability(o *ObservabilityConfig) {
	if o.ServiceName == "" {
		v.add("observability.service_name must not be empty")
	}
}

func (v *configValidator) validateSession(cfg *Config) {
	if cfg.Session.CookieName == "" {
		v.add("session.cookie_name must not be empty")
	}
	if cfg.Environment == "production" && !cfg.Session.Secure {
		v.add("session.secure must be true when environment is production")
	}
}

// validateProductionLoopbackBypass enforces SEC-0009: the addrguard development bypass
// (PORTCULLIS_ALLOW_LOOPBACK_TARGETS) must be disabled in production. Truthiness matches
// internal/addrguard semantics (1|true, case- and whitespace-insensitive).
func (v *configValidator) validateProductionLoopbackBypass(cfg *Config) {
	if cfg.Environment != "production" {
		return
	}
	if bypass := strings.ToLower(strings.TrimSpace(os.Getenv(addrguard.LoopbackBypassEnv))); bypass == "1" || bypass == "true" {
		v.add("environment production must not enable %s (addrguard loopback bypass is development-only)", addrguard.LoopbackBypassEnv)
	}
}

func (v *configValidator) validateOutbound(o *OutboundConfig) {
	rawProxy := strings.TrimSpace(o.ReleaseFeedProxy)
	if rawProxy == "" {
		return
	}
	u, perr := url.Parse(rawProxy)
	scheme := ""
	if u != nil {
		scheme = strings.ToLower(u.Scheme)
	}
	if perr != nil || (scheme != "http" && scheme != "https") || u.Hostname() == "" {
		v.add("outbound.release_feed_proxy must be an http or https URL with a non-empty host")
		return
	}
	if portStr := u.Port(); portStr != "" {
		if port, convErr := strconv.Atoi(portStr); convErr != nil || port < 1 || port > 65535 {
			v.add("outbound.release_feed_proxy port out of range")
		}
	}
	if verr := addrguard.ValidateHostFormFor(addrguard.PurposeReleaseFeed, u.Hostname()); verr != nil {
		v.add("outbound.release_feed_proxy host forbidden: %v", verr)
	}
}

func (v *configValidator) validateKeyProvider(k *KeyProviderConfig) {
	switch k.Kind {
	case "file":
	default:
		v.add("key_provider.kind must be file")
	}
}

func (v *configValidator) validateServeRequirements(mode Mode, cfg *Config) {
	if strings.TrimSpace(cfg.MetadataMySQL.DSN) == "" {
		v.add("metadata_mysql.dsn is required (PORTCULLIS_META_MYSQL_DSN)")
	}
	if cfg.KeyProvider.Kind == "file" && cfg.KeyProvider.Path == "" {
		v.add("%s mode requires key_provider.path", mode)
	}
}

// ShutdownGrace returns the graceful shutdown wait window.
func (c ServerConfig) ShutdownGrace() time.Duration {
	return time.Duration(c.ShutdownGraceSeconds) * time.Second
}

// RequireExplicitEnvironmentForListen SEC-0018: non-loopback listen addresses require
// environment to be explicitly set (development|production). Empty host (":8080"),
// 0.0.0.0, and [::] are all treated as externally exposed surfaces; only 127.0.0.1/::1/localhost
// loopback addresses are exempt (no explicit declaration needed for local dev). Invoked again
// by the caller (serve wiring) after --listen overrides — the final listen address is not yet visible during config file validation.
func RequireExplicitEnvironmentForListen(cfg Config) error {
	if cfg.Environment != "" {
		return nil
	}
	host := cfg.Server.ListenAddress
	if i := strings.LastIndex(host, ":"); i >= 0 {
		host = strings.Trim(host[:i], "[]")
	}
	switch strings.ToLower(host) {
	case "", "0.0.0.0", "[::]", "::":
		return fmt.Errorf("config: environment must be set explicitly (development|production) when listening on non-loopback %q", cfg.Server.ListenAddress)
	case "127.0.0.1", "localhost", "::1":
		return nil
	}
	if strings.HasPrefix(strings.ToLower(host), "127.") {
		return nil
	}
	return fmt.Errorf("config: environment must be set explicitly (development|production) when listening on non-loopback %q", cfg.Server.ListenAddress)
}
