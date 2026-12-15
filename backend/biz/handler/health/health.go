package health

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/acorndb/portcullis/backend/biz/common/response"
	"github.com/acorndb/portcullis/backend/pkg/httpctx"
	"github.com/cloudwego/hertz/pkg/app"
	"go.uber.org/zap"
)

// Check is a named health check. Name uses only stable identifiers;
// failure details are written only to logs and never enter external responses.
type Check struct {
	Name  string
	Check func(ctx context.Context) error
}

// readinessCacheTTL bounds readiness check execution frequency (SEC-0044): /health/ready
// is anonymously reachable, and without caching high-frequency probes would amplify DB pings and keyring
// file reads per request. Repeated requests within TTL return cached conclusions; default k8s probe period (10s)
// is much larger than TTL, keeping traffic draining (503) and recovery semantics intact. Check failures never panic.
const readinessCacheTTL = 2 * time.Second

// Readiness aggregates all readiness checks (key provider and any domain probes).
type Readiness struct {
	checks []Check
	logger *zap.Logger

	cacheMu    sync.Mutex
	cachedAt   time.Time
	cachedOK   bool
	cachedFail []string
}

func NewReadiness(logger *zap.Logger, checks ...Check) *Readiness {
	return &Readiness{checks: checks, logger: logger}
}

// HandleLive reflects only that the process event loop is responsive, without touching external dependencies.
// Implemented per api-conventions and kubernetes contracts: only liveness failure restarts the process.
func (r *Readiness) HandleLive(ctx context.Context, c *app.RequestContext) {
	c.JSON(http.StatusOK, map[string]any{"status": "live"})
}

// HandleReady executes checks sequentially (with readinessCacheTTL result caching):
// returns 200 when all pass; returns 503 Problem Details if any fails, disclosing only
// the set of failed check names externally.
func (r *Readiness) HandleReady(ctx context.Context, c *app.RequestContext) {
	ok, failed := r.evaluate(httpctx.From(c))
	if ok {
		c.JSON(http.StatusOK, map[string]any{"status": "ready"})
		return
	}
	response.WriteProblem(c, http.StatusServiceUnavailable,
		"failing checks: "+strings.Join(failed, ", "))
}

// evaluate runs checks and caches the conclusion for TTL (SEC-0044 hardening).
func (r *Readiness) evaluate(ctx context.Context) (bool, []string) {
	r.cacheMu.Lock()
	defer r.cacheMu.Unlock()
	if !r.cachedAt.IsZero() && time.Since(r.cachedAt) < readinessCacheTTL {
		return r.cachedOK, r.cachedFail
	}
	failed := []string{}
	for _, check := range r.checks {
		if err := check.Check(ctx); err != nil {
			failed = append(failed, check.Name)
			if r.logger != nil {
				r.logger.Warn("readiness check failed",
					zap.String("check", check.Name),
					zap.Error(err),
				)
			}
		}
	}
	r.cachedAt = time.Now()
	r.cachedOK = len(failed) == 0
	r.cachedFail = failed
	return r.cachedOK, r.cachedFail
}
