// keyhealth.go Readiness health probe for the mounted payload_keyring Secret volume.
//
// Health reuses LoadKeyring's file permission checks and full semantic validation (including
// active current keys per purpose), sharing the exact same validation path between startup and
// Readiness probes. Key material never enters logs or responses.
package crypto

import (
	"context"
	"errors"
	"fmt"
)

// errKeyringUnhealthy marks the probe failure; callers report only the check name without leaking internal details.
var errKeyringUnhealthy = errors.New("keyring unhealthy")

// FileKeyHealth probes a keyring file mounted from a Kubernetes Secret volume.
type FileKeyHealth struct {
	path string
}

// NewFileKeyHealth constructs a file-backed health probe; an empty path is rejected immediately.
func NewFileKeyHealth(path string) (*FileKeyHealth, error) {
	if path == "" {
		return nil, fmt.Errorf("keyring path is empty")
	}
	return &FileKeyHealth{path: path}, nil
}

// Health performs full validation on every call: file attributes (mode <= 0400, controlled symlinks,
// parent directory not writable by group/others -- SEC-0017) + keyring semantic parsing (valid JSON, 32-byte key material,
// no cross-purpose key reuse) + presence of an active encrypt_decrypt current key for the payload purpose
// (SEC-0020/SEC-0046). Shares the exact validation path with startup (LoadKeyring)
// and never writes file contents into error messages or logs.
func (h *FileKeyHealth) Health(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	ring, err := LoadKeyring(h.path)
	if err != nil {
		return fmt.Errorf("%w: keyring invalid", errKeyringUnhealthy)
	}
	if !ring.HasCurrentKey(PurposePayload) {
		return fmt.Errorf("%w: no encrypt_decrypt key for purpose payload", errKeyringUnhealthy)
	}
	return nil
}
