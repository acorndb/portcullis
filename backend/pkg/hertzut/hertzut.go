// Package hertzut adapts net/http-based test helpers onto Hertz.
//
// Production code never imports this package. It exists so the existing test
// suite can keep driving routers with httptest.NewRecorder/NewRequest while the
// server itself runs on Hertz (whose engine does not implement http.Handler).
package hertzut

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/cloudwego/hertz/pkg/network"

	"github.com/acorndb/portcullis/backend/pkg/httpctx"
)

// Engine wraps a Hertz server with a net/http-shaped ServeHTTP method.
// Route registration, Use and Group are promoted from the embedded Hertz.
type Engine struct {
	*server.Hertz
	clientIP app.ClientIP
}

// SetClientIPFunc mirrors the engine setting onto contexts created by the bridge,
// which allocates them outside Hertz's context pool.
func (e *Engine) SetClientIPFunc(f app.ClientIP) {
	e.clientIP = f
	e.Hertz.SetClientIPFunc(f)
}

// New creates a bare test engine (no debug route printing).
func New() *Engine {
	return &Engine{Hertz: server.New(
		server.WithDisablePrintRoute(true),
		server.WithHandleMethodNotAllowed(true),
	)}
}

// Wrap adapts an already-built Hertz engine.
func Wrap(h *server.Hertz) *Engine {
	return &Engine{Hertz: h}
}

// ServeHTTP executes one request against the wrapped engine and copies the
// response into w. Streaming responses are not supported by this bridge; SSE
// tests must start a real listener instead.
func (e *Engine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body []byte
	if r.Body != nil {
		body, _ = io.ReadAll(r.Body)
		_ = r.Body.Close()
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	host := r.Host
	if host == "" {
		host = "localhost"
	}
	target := scheme + "://" + host + r.URL.RequestURI()

	var headers []ut.Header
	for key, values := range r.Header {
		for _, value := range values {
			headers = append(headers, ut.Header{Key: key, Value: value})
		}
	}

	rc := ut.CreateUtRequestContext(r.Method, target,
		&ut.Body{Body: bytes.NewReader(body), Len: len(body)}, headers...)
	if r.RemoteAddr != "" {
		rc.SetConn(connWithAddr{addr: fakeAddr(r.RemoteAddr)})
	}
	if r.ContentLength > 0 {
		// Preserve the declared length: BodyLimitMiddleware and tracing read it from the
		// header, and the ut helper otherwise derives it from the buffered body.
		rc.Request.Header.SetContentLength(int(r.ContentLength))
	}
	if e.clientIP != nil {
		rc.SetClientIPFunc(e.clientIP)
	}
	httpctx.Attach(rc, context.Background())
	e.Hertz.ServeHTTP(context.Background(), rc)

	dst := w.Header()
	rc.Response.Header.VisitAll(func(key, value []byte) {
		dst.Add(string(key), string(value))
	})
	code := rc.Response.StatusCode()
	if code == 0 {
		code = http.StatusOK
	}
	w.WriteHeader(code)
	_, _ = w.Write(rc.Response.Body())
}

// SetRemoteAddr overrides the client address used by RemoteAddr/ClientIP.
func SetRemoteAddr(c *app.RequestContext, addr string) {
	c.SetConn(connWithAddr{addr: fakeAddr(addr)})
}

// connWithAddr overrides RemoteAddr on a nil network.Conn. Tests only read the
// client address; other connection methods are never called through the bridge.
type connWithAddr struct {
	network.Conn
	addr net.Addr
}

func (c connWithAddr) RemoteAddr() net.Addr { return c.addr }

type fakeAddr string

func (a fakeAddr) Network() string { return "tcp" }
func (a fakeAddr) String() string  { return string(a) }

// NewContext builds a RequestContext for tests that call handlers directly
// (the replacement for gin.CreateTestContext). The request context is attached
// so httpctx.From works inside helpers.
func NewContext(method, target string, body []byte, headers ...ut.Header) *app.RequestContext {
	uri := target
	if !strings.HasPrefix(uri, "http://") && !strings.HasPrefix(uri, "https://") {
		uri = "http://localhost" + uri
	}
	c := ut.CreateUtRequestContext(method, uri, &ut.Body{Body: bytes.NewReader(body), Len: len(body)}, headers...)
	httpctx.Attach(c, context.Background())
	return c
}

// Code returns the response status code recorded on c.
func Code(c *app.RequestContext) int {
	return c.Response.StatusCode()
}

// Body returns the response body recorded on c.
func Body(c *app.RequestContext) []byte {
	return c.Response.Body()
}

// Header returns a response header recorded on c.
func Header(c *app.RequestContext, key string) string {
	return c.Response.Header.Get(key)
}
