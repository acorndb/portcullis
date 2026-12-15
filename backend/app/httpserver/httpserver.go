// Package httpserver manages the Hertz server lifecycle: listening, timeouts, and graceful shutdown.
// Legacy Portcullis called http.ListenAndServe directly without signal handling; v4 stops accepting
// new requests on SIGTERM and waits within the grace period for in-flight requests to complete before releasing resources.
package httpserver

import (
	"context"
	"fmt"
	"net"
	"sync/atomic"
	"time"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/config"
	"github.com/cloudwego/netpoll"

	portcullisconfig "github.com/acorndb/portcullis/backend/internal/config"
)

// Builder constructs a fully wired Hertz engine. The listener and server
// options are injected by Server.Run so the caller does not need to own the
// bind/listen lifecycle.
type Builder func(opts ...config.Option) *server.Hertz

// Server wraps a Hertz server with context-driven graceful shutdown.
type Server struct {
	cfg      portcullisconfig.ServerConfig
	build    Builder
	grace    time.Duration
	actual   atomic.Value
	OnListen func(net.Addr)
}

// Addr returns the bound listener address; when configured with port :0, returns the kernel-assigned port after Run starts.
func (s *Server) Addr() string {
	if v := s.actual.Load(); v != nil {
		return v.(string)
	}
	return s.cfg.ListenAddress
}

// New constructs a Server from configuration with all timeouts explicitly set to prevent unbounded connections.
func New(cfg portcullisconfig.ServerConfig, build Builder) *Server {
	return &Server{
		cfg:   cfg,
		build: build,
		grace: cfg.ShutdownGrace(),
	}
}

// Run serves HTTP requests until ctx is cancelled or the listener fails.
// After ctx cancellation, waits within the grace window for in-flight requests to drain before forcing close on timeout.
func (s *Server) Run(ctx context.Context) error {
	// A context canceled before startup has nothing to drain; returning early also
	// avoids racing Hertz's bind step against Shutdown (which would leave the
	// freshly bound listener serving with no owner).
	if ctx.Err() != nil {
		return nil
	}
	listener, err := netpoll.CreateListener("tcp", s.cfg.ListenAddress)
	if err != nil {
		return fmt.Errorf("listen %s: %w", s.cfg.ListenAddress, err)
	}
	// Harmless double-close: guards a panic in the builder (e.g. invalid config) from
	// leaking the bound port before Hertz takes ownership.
	defer func() { _ = listener.Close() }()
	s.actual.Store(listener.Addr().String())
	if s.OnListen != nil {
		s.OnListen(listener.Addr())
	}

	hz := s.build(
		// Listener and lifecycle options are appended last so the builder's
		// defaults (body size, route flags) are already in place; duplicate
		// options are resolved in insertion order by Hertz.
		server.WithListener(listener),
		server.WithReadTimeout(time.Duration(s.cfg.ReadTimeoutSeconds)*time.Second),
		server.WithWriteTimeout(time.Duration(s.cfg.WriteTimeoutSeconds)*time.Second),
		server.WithIdleTimeout(time.Duration(s.cfg.IdleTimeoutSeconds)*time.Second),
		server.WithExitWaitTime(s.grace),
	)

	runErr := make(chan error, 1)
	started := make(chan struct{})
	hz.OnRun = append(hz.OnRun, func(context.Context) error {
		close(started)
		return nil
	})
	go func() { runErr <- hz.Run() }()

	// Shutdown is a no-op unless the engine is running; wait for Run to reach
	// the running state before serving the context-cancel path (a pre-canceled
	// context used to race the startup and hang on the runErr receive).
	select {
	case err := <-runErr:
		return err
	case <-started:
	}
	for i := 0; i < 1000 && !hz.IsRunning(); i++ {
		select {
		case err := <-runErr:
			return err
		default:
			time.Sleep(time.Millisecond)
		}
	}
	// Give ListenAndServe a moment to enter its accept loop so a shutdown that
	// arrives immediately after startup closes the listener instead of racing it.
	time.Sleep(10 * time.Millisecond)

	select {
	case err := <-runErr:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.grace)
		defer cancel()
		if err := hz.Shutdown(shutdownCtx); err != nil {
			_ = hz.Close()
			select {
			case <-runErr:
			case <-time.After(s.grace):
			}
			return fmt.Errorf("graceful shutdown within %s: %w", s.grace, err)
		}
		select {
		case err := <-runErr:
			return err
		case <-time.After(s.grace):
			return fmt.Errorf("graceful shutdown within %s: run did not stop", s.grace)
		}
	}
}
