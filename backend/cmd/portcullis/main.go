// Command portcullis is the v4 backend composition root.
//
// Subcommands:
//
//	portcullis serve              Production mode: connect to MySQL and Key Provider, expose probes
//	portcullis version            Print build version and commit (injected via -ldflags in release builds)
//
// Configuration precedence: defaults < YAML file (--config) < PORTCULLIS_* environment variables.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/acorndb/portcullis/backend/biz/common/httpmiddleware"
	"net"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	hertzserver "github.com/cloudwego/hertz/pkg/app/server"
	hertzconfig "github.com/cloudwego/hertz/pkg/common/config"
	"go.uber.org/zap"
	"gorm.io/gorm"

	app "github.com/acorndb/portcullis/backend/app"
	"github.com/acorndb/portcullis/backend/app/httpserver"
	"github.com/acorndb/portcullis/backend/biz/handler/health"
	identityapi "github.com/acorndb/portcullis/backend/biz/handler/identity"
	databasesvc "github.com/acorndb/portcullis/backend/biz/service/database"
	"github.com/acorndb/portcullis/backend/biz/service/identity"
	"github.com/acorndb/portcullis/backend/internal/addrguard"
	"github.com/acorndb/portcullis/backend/internal/authorization/auditlog"
	"github.com/acorndb/portcullis/backend/internal/buildinfo"
	"github.com/acorndb/portcullis/backend/internal/config"
	"github.com/acorndb/portcullis/backend/internal/crypto"
	"github.com/acorndb/portcullis/backend/internal/logging"
	"github.com/acorndb/portcullis/backend/internal/metadatadb"
	databasemodel "github.com/acorndb/portcullis/backend/internal/models/database"
	identitymodel "github.com/acorndb/portcullis/backend/internal/models/identity"
	"github.com/acorndb/portcullis/backend/internal/realtime"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "portcullis: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if promptForReset(args) {
		return runResetAdminPassword(context.Background(), flagArgsAfterReset(args))
	}
	if len(args) == 0 {
		return errors.New("missing subcommand: usage: portcullis serve|reset-admin-password|version")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch args[0] {
	case "serve":
		return runServe(ctx, args[1:])
	case "reset-admin-password":
		return runResetAdminPassword(ctx, args[1:])
	case "version":
		// Build facts come solely from buildinfo injection (release build -ldflags); never guess release status.
		s := buildinfo.Summary()
		fmt.Printf("portcullis %s (commit %s, %s/%s, %s)\n",
			s["version"], s["commit"], runtime.GOOS, runtime.GOARCH, s["go_version"])
		return nil
	default:
		return fmt.Errorf("unknown subcommand %q: usage: portcullis serve|reset-admin-password|version", args[0])
	}
}

func runServe(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	configPath := flags.String("config", "", "Path to YAML configuration file (optional)")
	listen := flags.String("listen", "", "Override listen address (same precedence as env var)")
	bootstrapAdminPasswordFile := flags.String("bootstrap-admin-password-file", "", "Path to bootstrap admin password file when users table is empty")
	if err := flags.Parse(args); err != nil {
		return err
	}
	cfg, err := config.Load(ctx, config.ModeServe, *configPath)
	if err != nil {
		return err
	}
	if *listen != "" {
		cfg.Server.ListenAddress = *listen
	}
	// SEC-0018: Must re-validate after --listen override; non-loopback listen requires explicit
	// environment (preventing default development mode from silently exposing production surfaces).
	if lerr := config.RequireExplicitEnvironmentForListen(cfg); lerr != nil {
		return lerr
	}
	applyInstanceDefaults(&cfg)
	addrguard.SetAllowLoopbackDatabase(cfg.Outbound.AllowLoopbackDatabase)
	if host, port, dbName, ok := metadatadb.MetadataEndpoint(cfg.MetadataMySQL.DSN); ok {
		addrguard.RegisterMetadataStore(ctx, host, port, dbName)
	}
	addrguard.RegisterClusterInfraFromEnv()
	addrguard.RegisterSelfListener(cfg.Server.ListenAddress)
	logger := logging.New(cfg.Logging, cfg.Observability)
	// #3 (effective 2026-11-01 fix): zap.L() inside workers/goroutines (structured logs for
	// review policy compile failure, provider failure, transient Run terminal state, etc.) was previously a no-op —
	// serve never replaced the global logger. See RCP-20261101 diagnostic record.
	zap.ReplaceGlobals(logger)
	defer func() { _ = logger.Sync() }()

	// MySQL metadata store: the only store. A missing DSN is a startup failure —
	// the identity and database domains must never half-wire.
	var metadataMySQL *gorm.DB
	if strings.TrimSpace(cfg.MetadataMySQL.DSN) == "" {
		return errors.New("metadata storage requires the MySQL store (PORTCULLIS_META_MYSQL_DSN)")
	}
	metadataMySQL, err = metadatadb.OpenMySQL(ctx, cfg.MetadataMySQL)
	if err != nil {
		logger.Error("metadata mysql init failed", zap.Error(err))
		return err
	}
	defer func() {
		if sqlDB, dbErr := metadataMySQL.DB(); dbErr == nil {
			if err := sqlDB.Close(); err != nil {
				logger.Warn("metadata mysql close failed", zap.Error(err))
			}
		}
	}()

	platform, err := wireServePlatform(ctx, &cfg, metadataMySQL, logger)
	if err != nil {
		return err
	}
	// Bootstrap built-in admin: only when users table is empty and a password file is provided (initial install).
	if err := bootstrapBuiltinAdmin(ctx, platform.identitySvc, *bootstrapAdminPasswordFile, logger); err != nil {
		return err
	}

	checks := []health.Check{
		{Name: "key_provider", Check: platform.keyring.Health},
	}
	readiness := health.NewReadiness(logger, checks...)

	wiredDeps, err := app.BuildServeDeps(ctx, app.ServeDeps{
		Logger:           logger,
		Readiness:        readiness,
		SessionStore:     platform.sessionStore,
		MetadataMySQL:    metadataMySQL,
		MetadataRecorder: platform.recorder,
		SessionOption: httpmiddleware.SessionOptions{
			CookieName:       httpmiddleware.SessionCookieName,
			Secure:           cfg.Session.Secure,
			AnonymousAllowed: true,
		},
		// ADR-0001 modular monolith: start scheduler, notification worker and other cheap
		// periodic loops in-process within serve (BLK-20261017 ruling A).
		StartBackgroundLoops: true,
		// RCP-20261020: release snapshot source (config release_feed.upstream_url).
		ReleaseFeedURL:   cfg.ReleaseFeed.UpstreamURL,
		ReleaseFeedProxy: cfg.Outbound.ReleaseFeedProxy,
		// NEW-AUTH-01: trusted proxy CIDRs (empty/nil = trust no proxies, direct-connection semantics).
		TrustedProxies:   cfg.TrustedProxies,
		DevViewAsEnabled: cfg.Environment == "development",
		RealtimeHub:      platform.hub,
		Platform: &identityapi.PlatformDeps{
			Identity:     platform.identitySvc,
			Sessions:     platform.sessionStore,
			Databases:    platform.datasourceSvc,
			Recorder:     platform.recorder,
			CoreDeps:     identity.CoreDeps{DB: metadataMySQL, Crypter: platform.crypter},
			SecureCookie: cfg.Session.Secure,
		},
	})
	if err != nil {
		return err
	}
	router := func(opts ...hertzconfig.Option) *hertzserver.Hertz {
		return app.NewServeRouter(wiredDeps, opts...)
	}

	logger.Info("serve starting",
		zap.String("listen", cfg.Server.ListenAddress),
		zap.String("environment", cfg.Environment),
	)
	server := httpserver.New(cfg.Server, router)
	server.OnListen = func(a net.Addr) {
		addrguard.RegisterSelfListener(a.String())
	}
	err = server.Run(ctx)
	logger.Info("serve stopped")
	return err
}

// servePlatform holds the keyring, crypter, event recorder and core domain services wired for serve mode.
type servePlatform struct {
	keyring       *crypto.FileKeyHealth
	crypter       *crypto.Crypter
	recorder      *auditlog.Recorder
	hub           *realtime.Hub
	sessionStore  *identity.SessionStore
	identitySvc   *identity.Service
	datasourceSvc *databasesvc.Service
}

// wireServePlatform builds the key/crypto/keyring, recorder, realtime hub and identity/datasource services.
func wireServePlatform(ctx context.Context, cfg *config.Config, metadataMySQL *gorm.DB, logger *zap.Logger) (servePlatform, error) {
	keyring, err := crypto.NewFileKeyHealth(cfg.KeyProvider.Path)
	if err != nil {
		return servePlatform{}, err
	}

	// Platform: Parse keyring into crypter and wire identity/flow/datasource services.
	ring, err := crypto.LoadKeyring(cfg.KeyProvider.Path)
	if err != nil {
		logger.Error("keyring load failed", zap.Error(err))
		return servePlatform{}, err
	}
	crypter, err := crypto.NewCrypter(ring)
	if err != nil {
		return servePlatform{}, err
	}
	// Identity storage lives in the MySQL metadata store.
	metadataRecorder, err := auditlog.NewRecorder(metadataMySQL)
	if err != nil {
		return servePlatform{}, err
	}
	hub := realtime.NewHub()
	metadataRecorder.SetRealtimeHub(hub)
	// Domain events persist to t_domain_events; the poller fans them out to every replica.
	go realtime.StartMySQLPoller(ctx, metadataMySQL, hub, logger, time.Second)
	identityRepo := identitymodel.NewRepository(metadataMySQL)
	sessionStore, err := identity.NewSessionStore(identityRepo, identity.DefaultSessionTTL)
	if err != nil {
		return servePlatform{}, err
	}
	identitySvc, err := identity.NewService(identityRepo, sessionStore, crypter, metadataRecorder)
	if err != nil {
		return servePlatform{}, err
	}
	dsFactory, err := databasesvc.NewFactory(crypter)
	if err != nil {
		return servePlatform{}, err
	}
	datasourceSvc, err := databasesvc.NewService(databasemodel.NewRepository(metadataMySQL), dsFactory, crypter, metadataRecorder)
	if err != nil {
		return servePlatform{}, err
	}
	return servePlatform{
		keyring:       keyring,
		crypter:       crypter,
		recorder:      metadataRecorder,
		hub:           hub,
		sessionStore:  sessionStore,
		identitySvc:   identitySvc,
		datasourceSvc: datasourceSvc,
	}, nil
}

// bootstrapBuiltinAdmin seeds the built-in admin from passwordFile when the users table is empty.
func bootstrapBuiltinAdmin(ctx context.Context, svc *identity.Service, passwordFile string, logger *zap.Logger) error {
	if passwordFile == "" {
		return nil
	}
	pw, readErr := os.ReadFile(passwordFile)
	if readErr != nil {
		return readErr
	}
	if err := svc.BootstrapAdmin(ctx, strings.TrimSpace(string(pw))); err != nil {
		logger.Warn("builtin admin bootstrap skipped", zap.Error(err))
	} else {
		logger.Info("builtin admin bootstrapped")
	}
	return nil
}

// applyInstanceDefaults populates observability field defaults: instance_id uses hostname+PID,
// deployment_id defaults to local. Introduces no global mutable state.
func applyInstanceDefaults(cfg *config.Config) {
	// SEC-0018: An undeclared environment is materialized as development after passing
	// the listen check (only loopback listen can reach here; non-loopback was rejected earlier).
	if cfg.Environment == "" {
		cfg.Environment = "development"
	}
	if cfg.Observability.InstanceID == "" {
		hostname, err := os.Hostname()
		if err != nil {
			hostname = "unknown-host"
		}
		cfg.Observability.InstanceID = fmt.Sprintf("%s-%d", hostname, os.Getpid())
	}
	if cfg.Observability.DeploymentID == "" {
		cfg.Observability.DeploymentID = "local"
	}
}
