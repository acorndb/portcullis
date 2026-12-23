package events

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/biz/common/response"
	"github.com/acorndb/portcullis/backend/internal/realtime"
	session "github.com/acorndb/portcullis/backend/internal/session"
	"github.com/acorndb/portcullis/backend/pkg/hertzsse"
	"github.com/acorndb/portcullis/backend/pkg/httpctx"
)

const sseKeepaliveInterval = 25 * time.Second

// HandleStreamDomainEvents serves GET /api/v4/events/stream.
// Non-SSE callers receive an EventStreamHandshake JSON envelope; SSE clients receive
// a persistent user-scoped text/event-stream with 25-second keepalive pings.
func HandleStreamDomainEvents(hub *realtime.Hub) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		id := session.FromContext(httpctx.From(c))
		if id == nil {
			response.WriteProblem(c, http.StatusUnauthorized, "authentication required")
			return
		}
		if !strings.Contains(strings.ToLower(string(c.GetHeader("Accept"))), "text/event-stream") {
			response.WriteSuccess(c, map[string]string{"status": "ready", "transport": "sse"})
			return
		}
		if hub == nil {
			response.WriteProblem(c, http.StatusServiceUnavailable, "realtime hub unavailable")
			return
		}

		stream := hertzsse.NewStream(c)

		ch, unsubscribe := hub.Subscribe(strconv.FormatInt(id.UserID, 10), id.Role, id.IsBuiltinAdmin)
		defer unsubscribe()

		if err := stream.WriteRaw(": connected\n\nevent: ready\ndata: {\"status\":\"ready\",\"transport\":\"sse\"}\n\n"); err != nil {
			return
		}

		keepalive := time.NewTicker(sseKeepaliveInterval)
		defer keepalive.Stop()

		pumpDomainEvents(ctx, stream, ch, keepalive)
	}
}

func pumpDomainEvents(ctx context.Context, stream *hertzsse.Stream, ch <-chan realtime.Delivery, keepalive *time.Ticker) {
	ctxDone := ctx.Done()
	for {
		select {
		case <-ctxDone:
			return
		case delivery, ok := <-ch:
			if !ok {
				return
			}
			if !writeDomainEvent(stream, delivery) {
				return
			}
		case <-keepalive.C:
			if err := stream.WriteRaw(": keepalive\n\n"); err != nil {
				return
			}
		}
	}
}

// writeDomainEvent writes one SSE frame; false means the stream must stop.
func writeDomainEvent(stream *hertzsse.Stream, delivery realtime.Delivery) bool {
	if delivery.Resync {
		return stream.WriteRaw("event: resync\ndata: {\"reason\":\"buffer_overflow\"}\n\n") == nil
	}
	payload, err := json.Marshal(delivery.Envelope)
	if err != nil {
		return true
	}
	frame := fmt.Sprintf("id: %s\nevent: %s\ndata: %s\n\n",
		sanitizeSSEField(delivery.Envelope.ID),
		sanitizeSSEField(delivery.Envelope.Type),
		payload,
	)
	return stream.WriteRaw(frame) == nil
}

func sanitizeSSEField(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	return strings.ReplaceAll(s, "\n", "")
}
