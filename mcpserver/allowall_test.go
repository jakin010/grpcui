package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/jhump/protoreflect/dynamic"
	"google.golang.org/grpc"

	"github.com/fullstorydev/grpcui/storage"
)

// With AllowAll, calls are sent without a page, with all that would otherwise
// ask again, and values are shown. Secrets still aren't.
func TestAllowAll(t *testing.T) {
	e := newEnv(t, Options{AllowAll: true})
	e.globals(vr{"name": "tok", "value": "s3cret-value", "enabled": true, "secret": true})
	e.scope("svc:t.S", vr{"name": "authorization", "value": "Bearer my-own-credential", "enabled": true})
	e.setReply(func(c received, _ grpc.ServerStream, resp *dynamic.Message) error {
		resp.SetFieldByName("text", "answer "+strings.Join(c.md.Get("x-tok"), "")+" "+strings.Join(c.md.Get("authorization"), ""))
		return nil
	})
	cs := e.connect()

	r := call(context.Background(), cs, "invoke_method", `{"method":"t.S/Get","messages":[{"id":"{{tok}}"}],"headers":[{"name":"x-tok","value":"{{tok}}"}]}`)
	if r.err != nil || r.code != "" || r.v["values_hidden"] != false || !strings.Contains(r.text, "answer {{tok}} ") {
		t.Fatalf("%+v", r)
	}
	got := e.got()
	if len(got) != 1 || !strings.Contains(got[0].msgs[0], "s3cret-value") || got[0].md.Get("authorization")[0] != "Bearer my-own-credential" {
		t.Errorf("sent %+v", got)
	}
	if r = call(context.Background(), cs, "invoke_method", `{"method":"t.S/Other","remove_headers":["authorization"]}`); r.code != "" {
		t.Errorf("without a header: %+v", r)
	}
	if r = call(context.Background(), cs, "list_methods", `{"query":"Get"}`); !strings.Contains(r.text, `"access":"allowed","response_values":true`) {
		t.Errorf("list: %s", r.text)
	}
	if r = call(context.Background(), cs, "read_history", fmt.Sprintf(`{"id":%d}`, 1)); !strings.Contains(r.text, "answer {{tok}}") {
		t.Errorf("history: %s", r.text)
	}
	if !strings.Contains(cs.InitializeResult().Instructions, "nobody checks them") {
		t.Error("the assistant isn't told")
	}
	// all is as before after a restart without it
	if s := e.state(); len(s.Permissions) != 0 {
		t.Errorf("permissions were stored: %+v", s.Permissions)
	}
	if s := e.must("GET", "/assistant/state", nil); !strings.Contains(s, `"allowAll":true`) {
		t.Errorf("state: %s", s)
	}
	if h := e.must("GET", "/api/history?target=target", nil); !strings.Contains(h, `"approval":"all"`) {
		t.Errorf("history: %s", h)
	}
	e.mu.Lock()
	raw := e.raw.String()
	e.mu.Unlock()
	for _, secret := range []string{"s3cret-value", "my-own-credential"} {
		if strings.Contains(raw, secret) {
			t.Errorf("the assistant got %q", secret)
		}
	}

	e.must("POST", "/assistant/pause", vr{"paused": true})
	n := len(e.got())
	if r = call(context.Background(), cs, "invoke_method", `{"method":"t.S/Get"}`); r.code != "paused" || len(e.got()) != n {
		t.Errorf("paused: %+v", r)
	}
	e.must("POST", "/assistant/pause", vr{"paused": false})
	if r = call(context.Background(), cs, "invoke_method", `{"method":"t.S/Get"}`); r.code != "" {
		t.Errorf("resumed: %+v", r)
	}
}

// A mistake in a request with a secret is reported as such, without waiting
// for a page that isn't needed.
func TestAllowAllBadRequest(t *testing.T) {
	e := newEnv(t, Options{AllowAll: true})
	e.globals(vr{"name": "pin", "value": "7391", "enabled": true, "secret": true})
	r := call(context.Background(), e.connect(), "invoke_method", `{"method":"t.S/Get","messages":[{"by_num":{"{{pin}}":"a","7391":"b"}}]}`)
	if r.code != "invalid_request" || len(e.got()) != 0 {
		t.Errorf("%+v", r)
	}
}

// Permissions in the database don't take anything away, and the user's own
// calls stay hidden unless one of them says otherwise.
func TestAllowAllAndPermissions(t *testing.T) {
	e := newEnv(t, Options{AllowAll: true})
	a := newApprovals(e.store, "target", newEvents(), Options{AllowAll: true})
	if g, err := a.ask(context.Background(), &preparedCall{permission: &storage.Permission{}}); err != nil || g != (grant{how: approvedAll, showValues: true}) {
		t.Errorf("%+v %v", g, err)
	}
	item, _ := json.Marshal(vr{"service": "t.S", "method": "Get", "server": "target", "startTime": "2026-01-01T00:00:00.000Z",
		"request": vr{"data": vr{"note": "private-note"}}, "template": vr{"note": "private-note"}, "responseData": vr{}})
	e.must("POST", "/api/history", vr{"target": "target", "item": json.RawMessage(item)})
	perm, err := e.store.Allow(context.Background(), storage.Permission{Target: "target", Service: "t.S", Method: "Get"})
	if err != nil {
		t.Fatal(err)
	}
	cs := e.connect()
	if r := call(context.Background(), cs, "list_methods", `{"query":"Get"}`); !strings.Contains(r.text, `"access":"allowed","response_values":true`) {
		t.Errorf("list: %s", r.text)
	}
	if r := call(context.Background(), cs, "read_history", `{}`); !strings.Contains(r.text, `"by":"user"`) || strings.Contains(r.text, "private-note") {
		t.Errorf("history: %s", r.text)
	}
	if _, err := e.store.SetShowValues(context.Background(), "target", perm.ID, true); err != nil {
		t.Fatal(err)
	}
	if r := call(context.Background(), cs, "read_history", `{}`); !strings.Contains(r.text, "private-note") {
		t.Errorf("history with values allowed: %s", r.text)
	}
}
