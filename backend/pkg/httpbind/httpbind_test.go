package httpbind

import (
	"net/http"
	"testing"

	"github.com/acorndb/portcullis/backend/pkg/hertzut"
)

func TestJSONDecodesAndValidatesBindingTags(t *testing.T) {
	type input struct {
		FlowID string `json:"flow_id" binding:"required,uuid"`
		Title  string `json:"title" binding:"required,min=1,max=8"`
	}

	ok := hertzut.NewContext(http.MethodPost, "/", []byte(`{"flow_id":"0198da00-0000-7000-8000-000000000001","title":"ok"}`))
	var in input
	if err := JSON(ok, &in); err != nil {
		t.Fatalf("valid payload rejected: %v", err)
	}
	if in.Title != "ok" {
		t.Fatalf("decoded title = %q", in.Title)
	}

	for name, body := range map[string]string{
		"missing required": `{"title":"ok"}`,
		"bad uuid":         `{"flow_id":"x","title":"ok"}`,
		"too long":         `{"flow_id":"0198da00-0000-7000-8000-000000000001","title":"way-too-long"}`,
		"malformed json":   `{bad`,
	} {
		t.Run(name, func(t *testing.T) {
			c := hertzut.NewContext(http.MethodPost, "/", []byte(body))
			var v input
			if err := JSON(c, &v); err == nil {
				t.Fatalf("payload %q must fail validation", body)
			}
		})
	}
}
