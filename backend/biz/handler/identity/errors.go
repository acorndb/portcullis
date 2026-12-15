package identity

import (
	"errors"
	"net/http"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/biz/common/response"
	identitysvc "github.com/acorndb/portcullis/backend/biz/service/identity"
	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
)

// registerRejectedMessage is the uniform registration rejection copy (SEC-0061):
// reserved names, invalid parameters, and taken usernames share this envelope so
// username existence is never disclosed.
const registerRejectedMessage = "Unable to complete registration; check your input or try a different username"

// writeDomainError maps identity transport-level outcomes (rate limits, registration
// guards) before falling back to coded business errors.
func writeDomainError(c *app.RequestContext, err error) bool {
	switch {
	case errors.Is(err, identitysvc.ErrRateLimited), errors.Is(err, identitysvc.ErrPasswordHashBusy):
		c.Header("Retry-After", "1")
		response.WriteProblem(c, http.StatusTooManyRequests, "rate limited")
		return true
	case errors.Is(err, identitysvc.ErrRegistrationDisabled):
		response.WriteProblem(c, http.StatusForbidden, "registration disabled")
		return true
	case errors.Is(err, identitysvc.ErrRegistrationRejected):
		response.WriteBusinessError(c, &response.BusinessError{
			Code: bizerr.CodeValidationFailed, Name: "VALIDATION_FAILED", Message: registerRejectedMessage,
		})
		return true
	}
	return response.WriteCodedError(c, err)
}
