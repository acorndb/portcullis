package version

import (
	"context"

	"github.com/acorndb/portcullis/backend/biz/common/response"
	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/internal/buildinfo"
	session "github.com/acorndb/portcullis/backend/internal/session"
	"github.com/acorndb/portcullis/backend/pkg/httpctx"
)

// Handle returns build metadata (SEC-0044): anonymous requests return only service name and API
// version without disclosing commit/Go version fingerprints; authenticated sessions see the full summary.
// Version facts come exclusively from build-time injection without guessing release state.
func Handle(ctx context.Context, c *app.RequestContext) {
	data := map[string]any{"service": "portcullis", "api_version": "v4"}
	if session.FromContext(httpctx.From(c)) != nil {
		for k, v := range buildinfo.Summary() {
			data[k] = v
		}
	}
	response.WriteSuccess(c, data)
}
