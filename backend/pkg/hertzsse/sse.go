// sse.go wires Server-Sent Events onto Hertz's chunked hijack writer.
//
// Hertz has no per-response Flush outside hijack mode: a plain handler writing
// to the response body buffer is only sent when the handler returns, which is
// unusable for an endless event stream. NewChunkedBodyWriter + HijackWriter is
// the same mechanism hertz-contrib/sse uses, and it keeps raw comment frames
// (": connected", ": keepalive") that the sse package cannot encode.
package hertzsse

import (
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/network"
	resp "github.com/cloudwego/hertz/pkg/protocol/http1/resp"
)

// Stream writes SSE frames directly to the hijacked response writer.
type Stream struct {
	w network.ExtWriter
}

// NewStream prepares the response for text/event-stream and returns a
// stream that flushes every frame. It also clears the connection write
// deadline for this request, matching the previous
// http.ResponseController.SetWriteDeadline(time.Time{}) behaviour on gin.
func NewStream(c *app.RequestContext) *Stream {
	if conn := c.GetConn(); conn != nil {
		_ = conn.SetWriteDeadline(time.Time{})
	}
	w := resp.NewChunkedBodyWriter(&c.Response, c.GetWriter())
	c.Response.Header.Set("Content-Type", "text/event-stream; charset=utf-8")
	c.Response.Header.Set("Cache-Control", "no-store")
	c.Response.Header.Set("Connection", "keep-alive")
	c.Response.Header.Set("X-Accel-Buffering", "no")
	c.SetStatusCode(200)
	c.Response.HijackWriter(w)
	return &Stream{w: w}
}

// WriteRaw writes an already-formatted SSE frame (including comments).
func (s *Stream) WriteRaw(frame string) error {
	if _, err := s.w.Write([]byte(frame)); err != nil {
		return err
	}
	return s.w.Flush()
}
