// Package httpbind restores gin's ShouldBindJSON semantics on Hertz.
//
// gin's ShouldBindJSON decodes the JSON body and then runs go-playground
// validation over `binding` tags. Hertz's BindJSON only decodes, so request
// structs relying on `binding:"required,..."` would silently pass empty values
// into the application layer. JSON keeps the decode-then-validate contract.
package httpbind

import (
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/go-playground/validator/v10"
)

var validate = newValidator()

func newValidator() *validator.Validate {
	v := validator.New()
	// gin's binding.Validator uses the `binding` tag name.
	v.SetTagName("binding")
	return v
}

// JSON decodes the JSON body into obj and validates `binding` tags.
func JSON(c *app.RequestContext, obj any) error {
	if err := c.BindJSON(obj); err != nil {
		return err
	}
	return validate.Struct(obj)
}

// IsUUID reports whether raw is a canonical 8-4-4-4-12 hyphenated UUID.
func IsUUID(raw string) bool {
	if len(raw) != 36 {
		return false
	}
	for i, ch := range raw {
		switch i {
		case 8, 13, 18, 23:
			if ch != '-' {
				return false
			}
		default:
			if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
				return false
			}
		}
	}
	return true
}
