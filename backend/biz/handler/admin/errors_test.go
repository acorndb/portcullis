package admin

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	databasesvc "github.com/acorndb/portcullis/backend/biz/service/database"
	"github.com/acorndb/portcullis/backend/internal/addrguard"
	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	"github.com/acorndb/portcullis/backend/pkg/hertzut"
)

func TestWriteDatabaseErrorEndpointForbidden(t *testing.T) {
	err := databasesvc.ErrEndpointForbidden{Err: addrguard.ErrCloudMetadataForbidden}
	if !errors.Is(err, bizerr.ErrValidationFailed) {
		t.Fatalf("ErrEndpointForbidden must unwrap to bizerr.ErrValidationFailed")
	}
	if !errors.Is(err, addrguard.ErrCloudMetadataForbidden) || !errors.Is(err, addrguard.ErrAddressForbidden) {
		t.Fatalf("ErrEndpointForbidden must unwrap to addrguard sentinels")
	}

	c := hertzut.NewContext(http.MethodPost, "/api/v1/admin/databases", nil)
	if !writeDatabaseError(c, err, 0) {
		t.Fatal("writeDatabaseError returned false; want true")
	}
	if c.Response.StatusCode() != http.StatusOK {
		t.Fatalf("HTTP status = %d; want 200", c.Response.StatusCode())
	}
	var env struct {
		ErrCode int            `json:"err_code"`
		Message string         `json:"message"`
		Meta    map[string]any `json:"meta"`
	}
	if uerr := json.Unmarshal(c.Response.Body(), &env); uerr != nil {
		t.Fatalf("unmarshal response: %v (body=%s)", uerr, string(c.Response.Body()))
	}
	if env.ErrCode != bizerr.CodeValidationFailed {
		t.Fatalf("err_code = %d; want %d (VALIDATION_FAILED)", env.ErrCode, bizerr.CodeValidationFailed)
	}
	detail, _ := env.Meta["detail"].(string)
	if !strings.Contains(detail, "cloud metadata") {
		t.Fatalf("meta.detail = %q; want cloud metadata reason", detail)
	}
	fields, _ := env.Meta["fields"].(map[string]any)
	hostMsgs, _ := fields["host"].([]any)
	if len(hostMsgs) == 0 {
		t.Fatalf("meta.fields.host = %v; want non-empty host field error", fields)
	}
}
