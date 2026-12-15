package identity

import (
	"net/http"
	"strings"
	"testing"

	identitysvc "github.com/acorndb/portcullis/backend/biz/service/identity"
	"github.com/acorndb/portcullis/backend/pkg/hertzut"
)

func TestWriteDomainErrorRateLimited(t *testing.T) {
	for _, err := range []error{identitysvc.ErrRateLimited, identitysvc.ErrPasswordHashBusy} {
		c := hertzut.NewContext(http.MethodPost, "/api/v1/auth/login", nil)
		if !writeDomainError(c, err) {
			t.Fatalf("%v: expected handled", err)
		}
		if c.Response.StatusCode() != http.StatusTooManyRequests {
			t.Fatalf("%v: status = %d, want 429", err, c.Response.StatusCode())
		}
		if got := c.Response.Header.Get("Retry-After"); got != "1" {
			t.Fatalf("%v: Retry-After = %q, want 1", err, got)
		}
	}
}

func TestWriteDomainErrorRegistrationGuards(t *testing.T) {
	t.Run("registration disabled", func(t *testing.T) {
		c := hertzut.NewContext(http.MethodPost, "/api/v1/auth/register", nil)
		if !writeDomainError(c, identitysvc.ErrRegistrationDisabled) {
			t.Fatal("expected handled")
		}
		if c.Response.StatusCode() != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", c.Response.StatusCode())
		}
	})

	t.Run("registration rejected uses uniform message", func(t *testing.T) {
		c := hertzut.NewContext(http.MethodPost, "/api/v1/auth/register", nil)
		if !writeDomainError(c, identitysvc.ErrRegistrationRejected) {
			t.Fatal("expected handled")
		}
		if c.Response.StatusCode() != http.StatusOK {
			t.Fatalf("status = %d, want 200", c.Response.StatusCode())
		}
		if !strings.Contains(string(c.Response.Body()), registerRejectedMessage) {
			t.Fatalf("body does not carry uniform rejection message: %s", c.Response.Body())
		}
	})
}
