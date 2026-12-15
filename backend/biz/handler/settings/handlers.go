// handlers_settings.go settings domain HTTP handlers (OpenAPI admin/settings* operations).
// B12 delivered the application service without mounting serve routes; this package wires them
// following house style: RequireOperation guard + unified envelope + error catalog mapping.
package settings

import (
	"context"
	"encoding/json"

	bizerr "github.com/acorndb/portcullis/backend/internal/errors"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/biz/common/httpapi"
	"github.com/acorndb/portcullis/backend/biz/common/response"
	"github.com/acorndb/portcullis/backend/biz/service/settings"
	session "github.com/acorndb/portcullis/backend/internal/session"
	"github.com/acorndb/portcullis/backend/pkg/httpbind"
	"github.com/acorndb/portcullis/backend/pkg/httpctx"
)

// Deps settings domain HTTP dependencies.
type Deps struct {
	Settings *settings.Service
}

func settingsActor(c *app.RequestContext) (int64, string) {
	id := session.FromContext(httpctx.From(c))
	return id.UserID, id.Username
}

func (d *Deps) HandleGet(ctx context.Context, c *app.RequestContext) {
	view, err := d.Settings.Get(httpctx.From(c), c.Param("namespace"))
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	response.WriteSuccess(c, view)
}

func (d *Deps) HandleReplace(ctx context.Context, c *app.RequestContext) {
	version, ok := httpapi.ParseIfMatch(c)
	if !ok {
		return
	}
	var req struct {
		Settings    json.RawMessage `json:"settings"`
		ImpactToken string          `json:"impact_token"`
	}
	if err := httpbind.JSON(c, &req); err != nil {
		response.WriteBusinessError(c, response.BusinessErrorFromCatalog(bizerr.CodeValidationFailed))
		return
	}
	actorID, actorName := settingsActor(c)
	view, err := d.Settings.Replace(httpctx.From(c), settings.ReplaceInput{
		Namespace:     c.Param("namespace"),
		Settings:      req.Settings,
		ExpectVersion: version,
		ActorID:       actorID,
		ActorUsername: actorName,
		ImpactToken:   req.ImpactToken,
	})
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	response.WriteSuccess(c, view)
}

func (d *Deps) HandleAssess(ctx context.Context, c *app.RequestContext) {
	var req struct {
		Settings json.RawMessage `json:"settings"`
	}
	if err := httpbind.JSON(c, &req); err != nil {
		response.WriteBusinessError(c, response.BusinessErrorFromCatalog(bizerr.CodeValidationFailed))
		return
	}
	actorID, _ := settingsActor(c)
	view, err := d.Settings.Assess(httpctx.From(c), c.Param("namespace"), req.Settings, actorID)
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	response.WriteSuccess(c, view)
}

func (d *Deps) HandleSchema(ctx context.Context, c *app.RequestContext) {
	view, err := d.Settings.SchemaView(httpctx.From(c), c.Param("namespace"))
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	response.WriteSuccess(c, view)
}

func (d *Deps) HandleRevisions(ctx context.Context, c *app.RequestContext) {
	items, next, err := d.Settings.ListRevisions(httpctx.From(c),
		c.Param("namespace"), httpapi.IntQuery(c, "limit", 50), c.Query("after"))
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	httpapi.WritePage(c, items, next)
}
