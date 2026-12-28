package standalone

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeMCP struct{ host MCPHost }

func (f *fakeMCP) Attach(host MCPHost) (mcp, ui http.Handler) {
	f.host = host
	say := func(s string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(s + r.URL.Path)) })
	}
	return say("mcp "), say("ui ")
}

func TestWithMCP(t *testing.T) {
	storage := http.HandlerFunc(http.NotFound) // like one from before "/settings"
	get := func(h http.Handler, path, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		if token != "" {
			r.AddCookie(&http.Cookie{Name: csrfCookieName, Value: "abc"})
			r.Header.Set(csrfHeaderName, token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	f := &fakeMCP{}
	h := Handler(nil, "target", nil, nil, WithStorage(storage), WithMCP(f))
	if f.host.Target != "target" || f.host.ServerID != "target" || len(f.host.Methods()) != 0 {
		t.Errorf("host %+v", f.host)
	}
	if state, _ := f.host.ServerState(); state != "unknown" {
		t.Errorf("state %q", state)
	}
	if w := get(h, "/mcp", ""); w.Body.String() != "mcp /mcp" || w.Header().Get("Set-Cookie") != "" {
		t.Errorf("/mcp: %s %v", w.Body, w.Header())
	}
	if w := get(h, "/assistant/state", ""); w.Code != 401 {
		t.Errorf("without a token: %d", w.Code)
	}
	if w := get(h, "/assistant/state", "wrong"); w.Code != 401 {
		t.Errorf("wrong token: %d", w.Code)
	}
	if w := get(h, "/assistant/state", "abc"); w.Body.String() != "ui /state" {
		t.Errorf("/assistant/state: %s", w.Body)
	}
	if w := get(h, "/", ""); !strings.Contains(w.Body.String(), `"assistantURI":"assistant"`) || w.Header().Get("Content-Security-Policy") != "frame-ancestors 'self'" {
		t.Errorf("page: %v", w.Header())
	}

	// nothing of it is there without the option
	h = Handler(nil, "target", nil, nil, WithStorage(storage), WithServerID("target (x)"))
	for _, path := range []string{"/mcp", "/assistant/state"} {
		if w := get(h, path, "abc"); w.Code != 404 {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	w := get(h, "/", "")
	if s := w.Body.String(); strings.Contains(s, "assistantURI") || !strings.Contains(s, `"serverID":"target (x)"`) || w.Header().Get("X-Frame-Options") != "" {
		t.Errorf("page without MCP: %v", w.Header())
	}

	defer func() {
		if recover() == nil {
			t.Error("WithMCP without WithStorage doesn't panic")
		}
	}()
	Handler(nil, "target", nil, nil, WithMCP(f))
}
