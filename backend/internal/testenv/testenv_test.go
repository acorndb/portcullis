package testenv

import (
	"fmt"
	"strings"
	"testing"
)

type spyReporter struct {
	skipped string
	fataled string
}

func (s *spyReporter) Helper() {}

func (s *spyReporter) Skipf(format string, args ...any) {
	s.skipped = fmt.Sprintf(format, args...)
}

func (s *spyReporter) Fatalf(format string, args ...any) {
	s.fataled = fmt.Sprintf(format, args...)
}

func TestSkipOrFatalRespectsRequireIntegration(t *testing.T) {
	skipSpy := &spyReporter{}
	skipOrFatalWith(false, skipSpy, "missing db %s", "meta")
	if skipSpy.skipped != "missing db meta" || skipSpy.fataled != "" {
		t.Fatalf("expected Skipf only when require=false, got %+v", skipSpy)
	}

	failSpy := &spyReporter{}
	skipOrFatalWith(true, failSpy, "missing db %s", "meta")
	if !strings.Contains(failSpy.fataled, "PORTCULLIS_REQUIRE_INTEGRATION=1") || !strings.Contains(failSpy.fataled, "missing db meta") || failSpy.skipped != "" {
		t.Fatalf("expected Fatalf with marker when require=true, got %+v", failSpy)
	}

	t.Setenv("PORTCULLIS_REQUIRE_INTEGRATION", "")
	if RequireIntegration() {
		t.Fatal("expected RequireIntegration()=false when unset")
	}
	t.Setenv("PORTCULLIS_REQUIRE_INTEGRATION", "1")
	if !RequireIntegration() {
		t.Fatal("expected RequireIntegration()=true for 1")
	}
	t.Setenv("PORTCULLIS_REQUIRE_INTEGRATION", "TRUE")
	if !RequireIntegration() {
		t.Fatal("expected RequireIntegration()=true for TRUE")
	}
}

func TestResolveTargetPGAndMySQL(t *testing.T) {
	t.Setenv("PORTCULLIS_TEST_TARGET_PG_HOST", "127.0.0.1")
	t.Setenv("PORTCULLIS_TEST_TARGET_PG_PORT", "54338")
	t.Setenv("PORTCULLIS_TEST_TARGET_PG_USER", "portcullis")
	t.Setenv("PORTCULLIS_TEST_TARGET_PG_PASSWORD", "pg-pw")
	t.Setenv("PORTCULLIS_TEST_TARGET_PG_DBNAME", "portcullis")

	pg, ok := ResolveTargetPG()
	if !ok || pg.Port != 54338 || pg.Password != "pg-pw" {
		t.Fatalf("unexpected target PG config: ok=%v cfg=%+v", ok, pg)
	}

	t.Setenv("PORTCULLIS_TEST_TARGET_MYSQL_HOST", "127.0.0.1")
	t.Setenv("PORTCULLIS_TEST_TARGET_MYSQL_PORT", "33309")
	t.Setenv("PORTCULLIS_TEST_TARGET_MYSQL_USER", "root")
	t.Setenv("PORTCULLIS_TEST_TARGET_MYSQL_PASSWORD", "mysql-pw")
	t.Setenv("PORTCULLIS_TEST_TARGET_MYSQL_DBNAME", "portcullis")

	my, ok := ResolveTargetMySQL()
	if !ok || my.Port != 33309 || my.Password != "mysql-pw" {
		t.Fatalf("unexpected target MySQL config: ok=%v cfg=%+v", ok, my)
	}
}
