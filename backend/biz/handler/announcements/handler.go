// Package announcements implements the /api/v1 announcement HTTP surface.
package announcements

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/biz/common/httpapi"
	"github.com/acorndb/portcullis/backend/biz/common/response"
	model "github.com/acorndb/portcullis/backend/biz/model/announcements"
	announcementsvc "github.com/acorndb/portcullis/backend/biz/service/announcements"
	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	announcementmodel "github.com/acorndb/portcullis/backend/internal/models/announcement"
	session "github.com/acorndb/portcullis/backend/internal/session"
	"github.com/acorndb/portcullis/backend/pkg/httpbind"
	"github.com/acorndb/portcullis/backend/pkg/httpctx"
)

// Handler serves the /api/v1 announcement endpoints. Dependencies are injected at wiring time.
type Handler struct {
	announcements *announcementsvc.Service
}

// NewHandler binds the announcement service used by the generated routes.
func NewHandler(announcements *announcementsvc.Service) *Handler {
	return &Handler{announcements: announcements}
}

// GetCurrentAnnouncement returns the published announcement; data.announcement is null when unpublished.
func (h *Handler) GetCurrentAnnouncement(ctx context.Context, c *app.RequestContext) {
	view, err := h.announcements.Current(httpctx.From(c))
	if err != nil {
		respondErr(c, err)
		return
	}
	resp := &model.GetCurrentAnnouncementResponse{}
	if view != nil {
		resp.Announcement = publicationOf(view)
	}
	response.WriteSuccess(c, resp)
}

// ListAnnouncements returns one page of revision history, newest first.
func (h *Handler) ListAnnouncements(ctx context.Context, c *app.RequestContext) {
	after, ok := parseRevisionCursor(c.Query("after"))
	if !ok {
		response.WriteCodedMessage(c, bizerr.CodeValidationFailed, "Invalid pagination cursor", nil)
		return
	}
	items, next, err := h.announcements.ListRevisions(httpctx.From(c), httpapi.IntQuery(c, "limit", 50), after)
	if err != nil {
		respondErr(c, err)
		return
	}
	resp := &model.ListAnnouncementsResponse{
		Items: make([]*model.AnnouncementRevision, 0, len(items)),
		Page:  &model.PageInfo{HasMore: next != nil},
	}
	if next != nil {
		resp.Page.NextCursor = next
	}
	for i := range items {
		resp.Items = append(resp.Items, revisionOf(&items[i]))
	}
	response.WriteSuccess(c, resp)
}

// CreateAnnouncement appends a new revision; existing revisions are never mutated.
func (h *Handler) CreateAnnouncement(ctx context.Context, c *app.RequestContext) {
	id, ok := requireUser(c)
	if !ok {
		return
	}
	var req model.CreateAnnouncementRequest
	if err := httpbind.JSON(c, &req); err != nil {
		response.WriteCodedMessage(c, bizerr.CodeValidationFailed, "Invalid request parameters", nil)
		return
	}
	view, err := h.announcements.CreateRevision(httpctx.From(c), announcementsvc.CreateInput{
		Title:          req.Title,
		Category:       req.Category,
		Pinned:         req.Pinned,
		MarkdownSource: req.MarkdownSource,
		ActorID:        id.UserID,
		ActorUsername:  id.Username,
	})
	if err != nil {
		respondErr(c, err)
		return
	}
	response.WriteSuccess(c, &model.CreateAnnouncementResponse{Revision: revisionOf(view)})
}

// PublishAnnouncement moves the publication pointer under the If-Match version.
func (h *Handler) PublishAnnouncement(ctx context.Context, c *app.RequestContext) {
	id, ok := requireUser(c)
	if !ok {
		return
	}
	var req model.PublishAnnouncementRequest
	if err := httpbind.JSON(c, &req); err != nil || req.AnnouncementRevisionID <= 0 {
		response.WriteCodedMessage(c, bizerr.CodeValidationFailed, "Invalid request parameters", nil)
		return
	}
	expectVersion, ok := httpapi.ParseIfMatch(c)
	if !ok {
		return
	}
	view, err := h.announcements.Publish(httpctx.From(c), req.AnnouncementRevisionID,
		id.UserID, id.Username, expectVersion)
	if err != nil {
		respondErr(c, err)
		return
	}
	response.WriteSuccess(c, &model.PublishAnnouncementResponse{Publication: publicationOf(view)})
}

// requireUser returns the authenticated session identity. The route guard already
// enforces authentication; this is the actor lookup for audit snapshots.
func requireUser(c *app.RequestContext) (*session.Identity, bool) {
	id := session.FromContext(httpctx.From(c))
	if id == nil {
		response.WriteProblem(c, http.StatusUnauthorized, "authentication required")
		c.Abort()
		return nil, false
	}
	return id, true
}

// respondErr maps announcement domain errors onto the shared business error catalog.
func respondErr(c *app.RequestContext, err error) {
	var validation *announcementsvc.ValidationError
	switch {
	case errors.As(err, &validation):
		response.WriteCodedMessage(c, bizerr.CodeValidationFailed, validation.Reason, nil)
	case errors.Is(err, announcementmodel.ErrNotFound):
		response.WriteCodedError(c, bizerr.NotFound())
	case errors.Is(err, announcementmodel.ErrConflict):
		response.WriteCodedError(c, bizerr.VersionConflict())
	default:
		response.RespondErr(c, err)
	}
}

// parseRevisionCursor accepts the decimal revision_number emitted in page.next_cursor;
// empty means the first page.
func parseRevisionCursor(raw string) (after int64, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, true
	}
	after, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || after < 1 {
		return 0, false
	}
	return after, true
}

// revisionOf projects a service revision view onto the generated wire type.
func revisionOf(v *announcementsvc.RevisionView) *model.AnnouncementRevision {
	if v == nil {
		return nil
	}
	return &model.AnnouncementRevision{
		ID:                     v.ID,
		RevisionNumber:         v.RevisionNumber,
		Title:                  v.Title,
		Category:               v.Category,
		Pinned:                 v.Pinned,
		SanitizedHTML:          v.SanitizedHTML,
		ContentSha256:          v.ContentSHA256,
		SanitizerPolicyVersion: v.SanitizerPolicy,
		CreatedByUsername:      v.CreatedByUsername,
		CreatedAt:              v.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// publicationOf projects a service publication view onto the generated wire type.
func publicationOf(v *announcementsvc.PublicationView) *model.AnnouncementPublication {
	if v == nil {
		return nil
	}
	return &model.AnnouncementPublication{
		Revision:            revisionOf(&v.Revision),
		PublishedByUsername: v.PublishedByUsername,
		PublishedAt:         v.PublishedAt.UTC().Format(time.RFC3339),
		Version:             v.Version,
	}
}
