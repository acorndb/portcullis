package crypto

import (
	"os"
	"path/filepath"
	"testing"
)

// TestShippedDevKeyring keeps the committed dev keyring valid for the current schema.
// The loader enforces 0400/0440; git checks files out 0644, so copy to a private mode first.
func TestShippedDevKeyring(t *testing.T) {
	src := filepath.Join("..", "..", "..", "conf", "dev", "keyring.json")
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read dev keyring: %v", err)
	}
	path := filepath.Join(t.TempDir(), "keyring.json")
	if err := os.WriteFile(path, raw, 0o400); err != nil {
		t.Fatalf("write dev keyring: %v", err)
	}
	ring, err := LoadKeyring(path)
	if err != nil {
		t.Fatalf("load dev keyring: %v", err)
	}
	if ring.DeploymentID() != "portcullis-dev" {
		t.Fatalf("deployment id = %q, want portcullis-dev", ring.DeploymentID())
	}
	if _, err := NewCrypter(ring); err != nil {
		t.Fatalf("build crypter: %v", err)
	}
}
