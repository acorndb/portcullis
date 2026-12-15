//go:build integration

// fixture_test.go provides test environment helpers.
package settings

import (
	"testing"

	"github.com/acorndb/portcullis/backend/internal/testkit"
)

func writeKeyring(t *testing.T) string {
	t.Helper()
	return testkit.WriteKeyring(t)
}
