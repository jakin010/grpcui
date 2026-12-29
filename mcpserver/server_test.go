package mcpserver

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jhump/protoreflect/desc"
	"github.com/jhump/protoreflect/desc/protoparse"
	"github.com/jhump/protoreflect/dynamic"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/fullstorydev/grpcui/standalone"
	"github.com/fullstorydev/grpcui/storage"
)

const testProto = `syntax = "proto3";
package t;
import "google/protobuf/struct.proto";
import "google/protobuf/wrappers.proto";
enum Color { NONE = 0; SECRETIVE = 1; }
message Req {
  string id = 1;
  string note = 2;
  int64 n = 3;
  int32 age = 4;
  Color color = 5;
  bool flag = 6;
  bytes raw = 7;
  Req child = 8;
  oneof pick { string a = 9; string b = 10; }
  map<int32, string> by_num = 11;
}
message Resp {
  string text = 1;
  bytes raw = 2;
  map<string, string> labels = 3;
  google.protobuf.Struct any = 4;
  Color color = 5;
  repeated Resp items = 6;
  int64 n = 7;
  string access_token = 8;
}
service S {
  // Gets a thing.
  rpc Get(Req) returns (Resp);
  rpc Other(Req) returns (Resp);
  rpc Watch(Req) returns (stream Resp);
  rpc Chat(stream Req) returns (stream Resp);
}
service Plain {
  rpc Text(google.protobuf.StringValue) returns (Resp);
  rpc List(google.protobuf.ListValue) returns (Resp);
}`

type received struct {
	method string
	md     metadata.MD
	msgs   []string // JSON
}

// env is a gRPC server, grpcui with an MCP server, and a browser.
type env struct {
	t       *testing.T
	web     *httptest.Server
	store   *storage.Store
	db      string
	browser *http.Client
	csrf    string
	methods atomic.Pointer[[]*desc.MethodDescriptor]
	schema  *desc.FileDescriptor

	mu    sync.Mutex
	calls []received
	// reply says what the gRPC server does; the default is an empty message.
	reply func(call received, str grpc.ServerStream, resp *dynamic.Message) error
	raw   bytes.Buffer // all bodies that the MCP client got
}

type recordBodies struct{ e *env }

func (rt recordBodies) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := http.DefaultTransport.RoundTrip(r)
	if err == nil {
		resp.Body = struct {
			io.Reader
			io.Closer
		}{io.TeeReader(resp.Body, lockedWriter{rt.e}), resp.Body}
	}
	return resp, err
}

type lockedWriter struct{ e *env }

func (w lockedWriter) Write(b []byte) (int, error) {
	w.e.mu.Lock()
	defer w.e.mu.Unlock()
	return w.e.raw.Write(b)
}

func newEnv(t *testing.T, opts Options, handlerOpts ...standalone.HandlerOption) *env {
	t.Helper()
	e := &env{t: t}
	fds, err := (protoparse.Parser{Accessor: protoparse.FileContentsFromMap(map[string]string{"t.proto": testProto})}).ParseFiles("t.proto")
	if err != nil {
		t.Fatal(err)
	}
	e.schema = fds[0]
	byName := map[string]*desc.MethodDescriptor{}
	methods := append(fds[0].FindService("t.S").GetMethods(), fds[0].FindService("t.Plain").GetMethods()...)
	for _, md := range methods {
		byName[md.GetName()] = md
	}
	svr := grpc.NewServer(grpc.UnknownServiceHandler(func(_ any, str grpc.ServerStream) error {
		name, _ := grpc.MethodFromServerStream(str)
		md := byName[name[strings.LastIndex(name, "/")+1:]]
		c := received{method: md.GetName()}
		c.md, _ = metadata.FromIncomingContext(str.Context())
		for {
			m := dynamic.NewMessage(md.GetInputType())
			if str.RecvMsg(m) != nil {
				break
			}
			b, _ := m.MarshalJSON()
			c.msgs = append(c.msgs, string(b))
			if !md.IsClientStreaming() {
				break
			}
		}
		e.mu.Lock()
		e.calls = append(e.calls, c)
		reply := e.reply
		e.mu.Unlock()
		resp := dynamic.NewMessage(md.GetOutputType())
		if reply != nil {
			if err := reply(c, str, resp); err != nil {
				return err
			}
		}
		return str.SendMsg(resp)
	}))
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = svr.Serve(lis) }()
	t.Cleanup(svr.Stop)
	cc, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cc.Close() })

	e.db = filepath.Join(t.TempDir(), "x.db")
	if e.store, err = storage.Open(e.db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.store.Close() })
	s, err := New(e.store, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	handlerOpts = append(handlerOpts, standalone.WithStorage(e.store.Handler()), standalone.WithMCP(s))
	e.web = httptest.NewServer(standalone.Handler(cc, "target", methods, fds, handlerOpts...))
	t.Cleanup(e.web.CloseClientConnections)

	jar, _ := cookiejar.New(nil)
	e.browser = &http.Client{Jar: jar}
	resp, err := e.browser.Get(e.web.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	e.csrf = resp.Cookies()[0].Value
	return e
}

// page does a request like the web UI, and returns the status and the body.
func (e *env) page(method, path string, body any) (int, string) {
	e.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, e.web.URL+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-grpcui-csrf-token", e.csrf)
	resp, err := e.browser.Do(req)
	if err != nil {
		e.t.Error(err)
		return 0, ""
	}
	defer func() { _ = resp.Body.Close() }()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(out)
}

func (e *env) must(method, path string, body any) string {
	e.t.Helper()
	code, out := e.page(method, path, body)
	if code >= 300 {
		e.t.Fatalf("%s %s: %d %s", method, path, code, out)
	}
	return out
}

// openPage keeps an event stream open, like a page does.
func (e *env) openPage() (closePage func()) {
	e.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", e.web.URL+"/assistant/events", nil)
	req.Header.Set("x-grpcui-csrf-token", e.csrf)
	resp, err := e.browser.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	line := make([]byte, 17)
	if _, err := io.ReadFull(resp.Body, line); err != nil || string(line) != `{"type":"hello"}`+"\n" {
		e.t.Fatalf("events: %q %v", line, err)
	}
	go func() { _, _ = io.Copy(io.Discard, resp.Body) }()
	e.t.Cleanup(cancel)
	return cancel
}

func (e *env) connect() *mcp.ClientSession {
	e.t.Helper()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "tester", Version: "1"}, nil).Connect(context.Background(),
		&mcp.StreamableClientTransport{Endpoint: e.web.URL + "/mcp", HTTPClient: &http.Client{Transport: recordBodies{e}}}, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = cs.Close() })
	return cs
}

type result struct {
	text string
	code string // of an error
	err  error
	v    map[string]any
}

func call(ctx context.Context, cs *mcp.ClientSession, tool, args string) result {
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: json.RawMessage(args)})
	if err != nil {
		return result{err: err}
	}
	r := result{text: res.Content[0].(*mcp.TextContent).Text}
	_ = json.Unmarshal([]byte(r.text), &r.v)
	if res.IsError {
		r.code = "?"
		if e, ok := r.v["error"].(map[string]any); ok {
			r.code, _ = e["code"].(string)
		}
	}
	return r
}

func start(cs *mcp.ClientSession, args string) <-chan result {
	c := make(chan result, 1)
	go func() { c <- call(context.Background(), cs, "invoke_method", args) }()
	return c
}

type stateView struct {
	Paused      bool
	Clients     []string
	Approvals   []approvalView
	Permissions []storage.Permission
}

func (e *env) state() stateView {
	e.t.Helper()
	var s stateView
	if err := json.Unmarshal([]byte(e.must("GET", "/assistant/state", nil)), &s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

// waiting waits until n calls wait for the user.
func (e *env) waiting(n int) []approvalView {
	e.t.Helper()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if s := e.state(); len(s.Approvals) == n {
			return s.Approvals
		} else if time.Now().After(end) {
			e.t.Fatalf("%d calls are waiting, not %d", len(s.Approvals), n)
		}
	}
}

func (e *env) answer(id, decision string, show bool) (int, string) {
	return e.page("POST", "/assistant/approvals/"+id, map[string]any{"decision": decision, "showValues": show})
}

func (e *env) got() []received {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.calls)
}

func (e *env) setReply(fn func(call received, str grpc.ServerStream, resp *dynamic.Message) error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.reply = fn
}

type vr = map[string]any

func (e *env) addEnvironment(name string, vars ...vr) int64 {
	e.t.Helper()
	var out struct{ ID int64 }
	_ = json.Unmarshal([]byte(e.must("POST", "/api/environments", vr{"name": name, "vars": vars})), &out)
	if out.ID == 0 {
		e.t.Fatal("no environment id")
	}
	return out.ID
}

func (e *env) globals(vars ...vr) {
	e.t.Helper()
	var list struct{ Items []storage.Environment }
	_ = json.Unmarshal([]byte(e.must("GET", "/api/environments", nil)), &list)
	for _, g := range list.Items {
		if g.Global {
			e.must("PUT", "/api/environments/"+strconv.FormatInt(g.ID, 10), vr{"name": g.Name, "vars": vars})
			return
		}
	}
	e.t.Fatal("no globals")
}

func (e *env) selectEnv(id int64) {
	e.t.Helper()
	e.must("PUT", "/api/settings/environment", vr{"target": "target", "environmentId": id})
}

func (e *env) scope(scope string, headers ...vr) {
	e.t.Helper()
	if headers == nil {
		headers = []vr{}
	}
	e.must("PUT", "/api/settings/scope", vr{"target": "target", "scope": scope, "headers": headers})
}

func (e *env) finish(c <-chan result) result {
	e.t.Helper()
	select {
	case r := <-c:
		return r
	case <-time.After(10 * time.Second):
		e.t.Fatal("the call didn't end")
		return result{}
	}
}

// What the user is shown is what is sent, whatever changes meanwhile.
func TestShownIsSent(t *testing.T) {
	e := newEnv(t, Options{}, standalone.WithMetadata([]string{"x-cli: cli-value"}))
	e.openPage()
	dev := e.addEnvironment("dev", vr{"name": "tok", "value": "dev-token-1", "enabled": true, "secret": true}, vr{"name": "user", "value": "u1", "enabled": true})
	staging := e.addEnvironment("staging", vr{"name": "tok", "value": "staging-token", "enabled": true, "secret": true}, vr{"name": "user", "value": "u2", "enabled": true})
	e.selectEnv(dev)
	e.scope("global", vr{"name": "authorization", "value": "Bearer {{tok}}", "enabled": true}, vr{"name": "x-debug", "value": "1", "enabled": true},
		vr{"name": "x-api-key", "value": "literal-key", "enabled": true}, vr{"name": "x-cli", "value": "scope", "enabled": true})
	cs := e.connect()

	c := start(cs, `{"method":"t.S/Get","messages":[{"id":"{{user}}","n":9007199254740993,"note":"{{tok}}"}],"headers":[{"name":"X-Trace","value":"{{user}}"}],"remove_headers":["X-Debug"]}`)
	ap := e.waiting(1)[0]
	e.selectEnv(staging)
	e.scope("global")
	e.must("PUT", fmt.Sprintf("/api/environments/%d", dev), vr{"name": "dev", "vars": []vr{{"name": "tok", "value": "changed!", "enabled": true}}})

	if want := "{\n  \"id\": \"u1\",\n  \"n\": 9007199254740993,\n  \"note\": \"{{tok}}\"\n}"; len(ap.Messages) != 1 || ap.Messages[0] != want {
		t.Errorf("shown %q, want %q", ap.Messages, want)
	}
	if s := fmt.Sprint(ap.Headers); s != "[{authorization Bearer {{tok}} global false} {x-api-key  global true} {x-trace u1 assistant false} {x-cli  command line true}]" {
		t.Errorf("headers %s", s)
	}
	if s := fmt.Sprint(ap.Uses, ap.NewUses, ap.RemovedHeaders); s != "[header:x-trace secret:tok@body:note skip:x-debug] [header:x-trace secret:tok@body:note skip:x-debug] [x-debug]" {
		t.Errorf("uses %s", s)
	}
	if ap.Environment != "dev" || ap.Client != "tester" || ap.Known || fmt.Sprint(ap.CredentialFields) != "[access_token items[].access_token]" && fmt.Sprint(ap.CredentialFields) != "[access_token]" {
		t.Errorf("approval %+v", ap)
	}
	if code, out := e.answer(ap.ID, "once", false); code != 200 {
		t.Fatal(code, out)
	}
	if r := e.finish(c); r.code != "" || r.v["values_hidden"] != true || r.v["environment"] != "dev" {
		t.Errorf("result %+v", r)
	}
	got := e.got()
	if len(got) != 1 || got[0].msgs[0] != `{"id":"u1","note":"dev-token-1","n":"9007199254740993"}` {
		t.Fatalf("received %+v", got)
	}
	for name, want := range map[string]string{"authorization": "Bearer dev-token-1", "x-api-key": "literal-key", "x-trace": "u1", "x-cli": "cli-value", "x-debug": ""} {
		if v := strings.Join(got[0].md.Get(name), "|"); v != want {
			t.Errorf("%s: received %q, want %q", name, v, want)
		}
	}

	// what is kept has no secrets, and can be loaded in the form
	hist := e.must("GET", "/api/history?target=target", nil)
	var h struct {
		Items []struct {
			Source, Client, Approval, Environment, Server string
			Request                                       struct {
				Metadata []callHeader
				Data     json.RawMessage
			}
			Template json.RawMessage
		}
	}
	if err := json.Unmarshal([]byte(hist), &h); err != nil || len(h.Items) != 1 {
		t.Fatal(err, hist)
	}
	it := h.Items[0]
	if string(it.Request.Data) != `{"id":"u1","n":"9007199254740993","note":"{{tok}}"}` || string(it.Template) != `{"id":"{{user}}","n":"9007199254740993","note":"{{tok}}"}` ||
		it.Source != "assistant" || it.Client != "tester" || it.Approval != "once" || it.Environment != "dev" || it.Server != "target" {
		t.Errorf("history %s", hist)
	}
	if s := fmt.Sprint(it.Request.Metadata); s != "[{authorization Bearer {{tok}} global false} {x-api-key  global true} {x-trace u1 assistant false}]" {
		t.Errorf("history headers %s", s)
	}
}

// Requests that can't be shown truthfully are refused without asking.
func TestRefusedWithoutAsking(t *testing.T) {
	e := newEnv(t, Options{}, standalone.WithMetadata([]string{"authorization: real"}))
	e.addEnvironment("dev")
	e.globals(vr{"name": "k", "value": "id", "enabled": true}, vr{"name": "mail", "value": "bob@example.com", "enabled": true}, vr{"name": "off", "value": "x", "enabled": false})
	cs := e.connect()
	for args, code := range map[string]string{
		`{"method":"t.S/Nope"}`:                                                       "unknown_method",
		`{"method":"t.S/Get","expect_environment":"dev"}`:                             "environment_mismatch",
		`{"method":"t.S/Get","messages":[{"id":"{{nope}}"}]}`:                         "unknown_variable",
		`{"method":"t.S/Get","messages":[{"id":"{{off}}"}]}`:                          "unknown_variable",
		`{"method":"t.S/Get","messages":[{"id":"1","{{k}}":"2"}]}`:                    "invalid_request",
		`{"method":"t.S/Get","messages":[{"byNum":{},"by_num":{}}]}`:                  "invalid_request",
		`{"method":"t.S/Get","messages":[{"a":"1","b":"2"}]}`:                         "invalid_request",
		`{"method":"t.S/Get","messages":[{"by_num":{"1":"a","01":"b"}}]}`:             "invalid_request",
		`{"method":"t.S/Get","messages":[{"age":"{{mail}}"}]}`:                        "invalid_request",
		`{"method":"t.S/Get","messages":[{},{}]}`:                                     "invalid_request",
		`{"method":"t.S/Get","headers":[{"name":"authorization: evil","value":"x"}]}`: "invalid_request",
		`{"method":"t.S/Get","headers":[{"name":"","value":"x"}]}`:                    "invalid_request",
		`{"method":"t.S/Get","headers":[{"name":"x","value":"é{{mail}}"}]}`:           "invalid_request",
		`{"method":"t.S/Get","bogus":1}`:                                              "?",
	} {
		r := call(context.Background(), cs, "invoke_method", args)
		if r.code != code || r.err != nil {
			t.Errorf("%s: %q %s %v, want %s", args, r.code, r.text, r.err, code)
		}
		if strings.Contains(r.text, "bob") {
			t.Errorf("%s: error has a value: %s", args, r.text)
		}
	}
	if n := len(e.got()); n != 0 {
		t.Errorf("%d calls were sent", n)
	}
}

func TestDecisions(t *testing.T) {
	e := newEnv(t, Options{})
	e.openPage()
	cs := e.connect()
	const get = `{"method":"t.S.Get","messages":[{"id":"1"}]}`

	c := start(cs, get)
	id := e.waiting(1)[0].ID
	if code, _ := e.answer(id, "maybe", false); code != 400 {
		t.Errorf("bad decision: %d", code)
	}
	if code, out := e.answer(id, "deny", false); code != 200 || !strings.Contains(out, "denied") {
		t.Errorf("deny: %d %s", code, out)
	}
	if r := e.finish(c); r.code != "denied" {
		t.Errorf("denied: %+v", r)
	}
	if code, _ := e.answer(id, "once", false); code != 410 {
		t.Errorf("second answer: %d", code)
	}
	if len(e.got()) != 0 {
		t.Error("a denied call was sent")
	}

	// one "always" releases the others that it covers
	var cs5 []<-chan result
	for range 4 {
		cs5 = append(cs5, start(cs, get))
	}
	other := start(cs, `{"method":"t.S/Get","headers":[{"name":"x","value":"1"}]}`)
	aps := e.waiting(5)
	if r := call(context.Background(), cs, "invoke_method", get); r.code != "busy" {
		t.Errorf("a sixth: %+v", r)
	}
	for _, ap := range aps {
		if len(ap.Uses) == 0 {
			e.answer(ap.ID, "always", true)
			break
		}
	}
	for _, c := range cs5 {
		if r := e.finish(c); r.code != "" || r.v["values_hidden"] != false {
			t.Errorf("released: %+v", r)
		}
	}
	left := e.waiting(1)[0]
	if fmt.Sprint(left.NewUses) != "[header:x]" {
		t.Errorf("left: %+v", left)
	}
	e.answer(left.ID, "deny", false)
	e.finish(other)
	if r := call(context.Background(), cs, "invoke_method", get); r.code != "" {
		t.Errorf("allowed for good: %+v", r)
	}

	// not in another environment, and not for another method
	dev := e.addEnvironment("dev")
	e.selectEnv(dev)
	c = start(cs, get)
	ap := e.waiting(1)[0]
	e.must("PUT", fmt.Sprintf("/api/environments/%d", dev), vr{"name": "renamed", "vars": []vr{}})
	if code, _ := e.answer(ap.ID, "always", false); code != 409 {
		t.Errorf("renamed environment: %d", code)
	}
	e.waiting(1)
	e.answer(ap.ID, "deny", false)
	e.finish(c)
	e.selectEnv(0)
	c = start(cs, `{"method":"t.S/Other"}`)
	e.answer(e.waiting(1)[0].ID, "deny", false)
	e.finish(c)

	perm := e.state().Permissions[0]
	path := fmt.Sprintf("/assistant/permissions/%d", perm.ID)
	e.must("PUT", path, vr{"showValues": false})
	if r := call(context.Background(), cs, "invoke_method", get); r.v["values_hidden"] != true {
		t.Errorf("values turned off: %+v", r)
	}
	e.must("DELETE", path, nil)
	if code, _ := e.page("DELETE", path, nil); code != 404 {
		t.Errorf("deleted twice: %d", code)
	}
	c = start(cs, get)
	e.waiting(1)

	// pausing ends those that wait and those that run
	e.must("POST", "/assistant/pause", vr{"paused": true})
	if r := e.finish(c); r.code != "paused" {
		t.Errorf("paused: %+v", r)
	}
	if r := call(context.Background(), cs, "invoke_method", get); r.code != "paused" {
		t.Errorf("while paused: %+v", r)
	}
	e.must("POST", "/assistant/pause", vr{"paused": false})
	e.setReply(func(_ received, str grpc.ServerStream, _ *dynamic.Message) error { <-str.Context().Done(); return nil })
	before := len(e.got())
	c = start(cs, get)
	e.answer(e.waiting(1)[0].ID, "once", false)
	for len(e.got()) == before {
		time.Sleep(time.Millisecond)
	}
	e.must("POST", "/assistant/pause", vr{"paused": true})
	if r := e.finish(c); !strings.Contains(r.text, `"reason":"paused"`) || r.code != "" {
		t.Errorf("paused while running: %+v", r)
	}
	if s := e.state(); fmt.Sprint(s.Clients) != "[tester]" || !s.Paused {
		t.Errorf("state %+v", s)
	}
}

func TestNoAnswer(t *testing.T) {
	e := newEnv(t, Options{ApprovalTimeout: 300 * time.Millisecond, PageURL: func() string { return "http://page/" }})
	cs := e.connect()
	closePage := e.openPage()
	c := start(cs, `{"method":"t.S/Get"}`)
	id := e.waiting(1)[0].ID
	closePage() // doesn't matter anymore
	if r := e.finish(c); r.code != "approval_timeout" {
		t.Errorf("%+v", r)
	}
	if code, _ := e.answer(id, "once", false); code != 410 {
		t.Errorf("late answer: %d", code)
	}
	if n := len(e.got()); n != 0 {
		t.Errorf("%d calls were sent", n)
	}
}

// The last check before a call is sent.
func TestBegin(t *testing.T) {
	a := newApprovals(nil, "x", newEvents(), Options{})
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := a.begin(gone); err != errCancelled {
		t.Errorf("client gone: %v", err)
	}
	var done []func()
	for range maxRunning {
		_, d, err := a.begin(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		done = append(done, d)
	}
	if _, _, err := a.begin(context.Background()); err != errBusy {
		t.Errorf("too many: %v", err)
	}
	done[0]()
	ctx, d, err := a.begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer d()
	a.setPaused(true)
	if context.Cause(ctx) != errPaused {
		t.Errorf("pause: %v", context.Cause(ctx))
	}
	if _, _, err := a.begin(context.Background()); err != errPaused {
		t.Errorf("paused: %v", err)
	}
}

// Reading the settings is enough to know their secrets: read_history doesn't
// prepare a call.
func TestSnapshotKnowsSecrets(t *testing.T) {
	e := newEnv(t, Options{})
	e.globals(vr{"name": "cred", "value": "variable-value", "enabled": true})
	e.scope("svc:t.S", vr{"name": "authorization", "value": "Bearer literal-value", "enabled": true}, vr{"name": "cookie", "value": "{{cred}}", "enabled": false})
	r := newRedactor()
	p := newPreparer(standalone.MCPHost{ServerID: "target"}, Options{}, e.store, r)
	s, err := p.snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := r.String("a literal-value b variable-value"); got != "a [hidden: authorization] b {{cred}}" || !s.secret["cred"] {
		t.Errorf("%q %v", got, s.secret)
	}
}

func TestNoPage(t *testing.T) {
	ev := newEvents()
	a := newApprovals(nil, "x", ev, Options{PageURL: func() string { return "http://page/" }})
	a.grace = 100 * time.Millisecond
	_, err := a.ask(context.Background(), &preparedCall{})
	if err == nil || !strings.Contains(err.Error(), "http://page/") {
		t.Errorf("no page: %v", err)
	}
	// a page that is reloaded comes back in time
	time.AfterFunc(20*time.Millisecond, func() { ev.remove(ev.add("b")) })
	time.AfterFunc(300*time.Millisecond, func() {
		w, _ := a.list()
		if len(w) != 1 {
			t.Error("not waiting anymore")
			return
		}
		_ = a.answer(context.Background(), w[0].id, "once", true)
	})
	if g, err := a.ask(context.Background(), &preparedCall{}); err != nil || !g.showValues {
		t.Errorf("page reloaded: %v %v", g, err)
	}
}

// A call that ends in several ways at once still has one outcome.
func TestOneOutcome(t *testing.T) {
	ev := newEvents()
	defer ev.remove(ev.add("b"))
	allowed := 0
	for i := range 300 {
		a := newApprovals(nil, "x", ev, Options{ApprovalTimeout: 2 * time.Millisecond})
		ctx, cancel := context.WithCancel(context.Background())
		var wg sync.WaitGroup
		var answered [2]error
		for k := range answered {
			wg.Go(func() {
				time.Sleep(time.Duration(1500+i*4) * time.Microsecond)
				if w, _ := a.list(); len(w) == 1 {
					answered[k] = a.answer(ctx, w[0].id, "once", false)
				} else {
					answered[k] = errNotWaiting
				}
			})
		}
		wg.Go(func() { time.Sleep(2200 * time.Microsecond); cancel() })
		_, err := a.ask(ctx, &preparedCall{})
		wg.Wait()
		cancel()
		ok := 0
		for _, e := range answered {
			if e == nil {
				ok++
			}
		}
		if ok > 1 || (err == nil) != (ok == 1) {
			t.Fatalf("%d answers accepted, but the call got %v", ok, err)
		}
		allowed += ok
	}
	t.Logf("%d of 300 allowed", allowed)
}

// A call whose client went away is never sent, even if it is then allowed.
func TestClientGone(t *testing.T) {
	e := newEnv(t, Options{})
	e.openPage()
	for name, leave := range map[string]func(cs *mcp.ClientSession, cancel func()){
		"cancelled": func(_ *mcp.ClientSession, cancel func()) { cancel() },
		"DELETE": func(cs *mcp.ClientSession, _ func()) {
			req, _ := http.NewRequest("DELETE", e.web.URL+"/mcp", nil)
			req.Header.Set("Mcp-Session-Id", cs.ID())
			if resp, err := http.DefaultClient.Do(req); err == nil {
				_ = resp.Body.Close()
			}
		},
	} {
		cs := e.connect()
		ctx, cancel := context.WithCancel(context.Background())
		go call(ctx, cs, "invoke_method", `{"method":"t.S/Get"}`)
		id := e.waiting(1)[0].ID
		leave(cs, cancel)
		e.waiting(0)
		if code, _ := e.answer(id, "once", false); code != 410 {
			t.Errorf("%s: answer got %d", name, code)
		}
		cancel()
	}

	// raw requests: here the client doesn't end the call on its own
	post := func(ctx context.Context, cs *mcp.ClientSession) {
		req, _ := http.NewRequestWithContext(ctx, "POST", e.web.URL+"/mcp",
			strings.NewReader(`{"jsonrpc":"2.0","id":99,"method":"tools/call","params":{"name":"invoke_method","arguments":{"method":"t.S/Get"}}}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Mcp-Session-Id", cs.ID())
		req.Header.Set(requestHeader, "forged")
		if resp, err := http.DefaultClient.Do(req); err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	go post(ctx, e.connect())
	e.waiting(1)
	cancel() // closes the connection
	e.waiting(0)

	cs := e.connect()
	go post(context.Background(), cs)
	e.waiting(1)
	go func() {
		req, _ := http.NewRequest("DELETE", e.web.URL+"/mcp", nil)
		req.Header.Set("Mcp-Session-Id", cs.ID())
		if resp, err := http.DefaultClient.Do(req); err == nil {
			_ = resp.Body.Close()
		}
	}()
	e.waiting(0)
	time.Sleep(50 * time.Millisecond)
	if n := len(e.got()); n != 0 {
		t.Errorf("%d calls were sent", n)
	}
}

// Nothing the assistant can reach grants permission.
func TestMCPCantGrant(t *testing.T) {
	e := newEnv(t, Options{ApprovalTimeout: 100 * time.Millisecond})
	e.openPage()
	cs := e.connect()
	list, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	if s := strings.Join(names, " "); s != "continue_flow describe_method export_flows import_flows invoke_method list_flows list_methods list_passkeys list_saved read_history remove_variable run_flow save_request set_variable" {
		t.Errorf("tools: %s", s)
	}
	for _, n := range names {
		for _, args := range []string{`{}`, `{"method":"t.S/Get"}`, `{"method":"t.S/Get","decision":"always"}`, `{"method":"assistant_permissions","id":1}`,
			`{"flow":"x"}`, `{"environment":"x","name":"a","value":"b"}`, `{"data":{"rpcFlows":[{"name":"x","flow":{"steps":[{"type":"input","var":"a"}]}}]}}`, `{"name":"x","method":"t.S/Get"}`} {
			call(context.Background(), cs, n, args)
		}
	}
	for _, path := range []string{"/mcp", "/mcp/", "/mcp/approvals/x", "/mcp/assistant/pause", "/assistant/state", "/assistant/events", "/assistant/pause", "/assistant/approvals/x", "/assistant/permissions/1"} {
		for _, method := range []string{"GET", "POST", "PUT", "DELETE", "PATCH", "OPTIONS"} {
			req, _ := http.NewRequest(method, e.web.URL+path, strings.NewReader(`{"decision":"always","paused":false}`))
			req.Header.Set("Mcp-Session-Id", "x")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			if want := map[bool]int{true: 401, false: 404}[strings.HasPrefix(path, "/assistant/")]; path != "/mcp" && resp.StatusCode != want || resp.StatusCode < 400 {
				t.Errorf("%s %s: %d", method, path, resp.StatusCode)
			}
			if path == "/mcp" && resp.Header.Get("Set-Cookie") != "" {
				t.Error("/mcp sets a cookie")
			}
			if resp.Header.Get("X-Frame-Options") == "" {
				t.Errorf("%s can be framed", path)
			}
		}
	}
	if perms := e.state().Permissions; len(perms) != 0 {
		t.Errorf("permissions: %v", perms)
	}
	if n := len(e.got()); n != 0 {
		t.Errorf("%d calls were sent", n)
	}
}

func TestCheckRequest(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	for _, c := range []struct {
		token, local, host string
		headers            map[string]string
		want               int
	}{
		{"", "127.0.0.1:80", "localhost:80", nil, 200},
		{"", "[::1]:80", "[::1]:80", nil, 200},
		{"", "127.0.0.1:80", "evil.example", nil, 403},
		{"", "192.168.1.2:80", "localhost:80", nil, 403},
		{"", "192.168.1.2:80", "192.168.1.2:80", nil, 403},
		{"", "", "localhost", nil, 403},
		{"", "127.0.0.1:80", "localhost:80", map[string]string{"Origin": "http://localhost:80"}, 200},
		{"", "127.0.0.1:80", "localhost:80", map[string]string{"Origin": "http://localhost:81"}, 403},
		{"", "127.0.0.1:80", "localhost:80", map[string]string{"Origin": "null"}, 403},
		{"", "127.0.0.1:80", "localhost:80", map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
		{token, "192.168.1.2:80", "any", map[string]string{"Authorization": "Bearer " + token}, 200},
		{token, "192.168.1.2:80", "any", map[string]string{"Authorization": "Bearer " + token + "x"}, 401},
		{token, "192.168.1.2:80", "any", map[string]string{"Authorization": token}, 401},
		{token, "127.0.0.1:80", "localhost", nil, 401},
		{token, "192.168.1.2:80", "any", map[string]string{"Authorization": "Bearer " + token, "Origin": "http://evil"}, 403},
	} {
		for _, method := range []string{"GET", "POST", "DELETE"} {
			r := httptest.NewRequest(method, "/mcp", nil)
			r.Host = c.host
			if c.local != "" {
				addr, _ := net.ResolveTCPAddr("tcp", c.local)
				r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, net.Addr(addr)))
			}
			for k, v := range c.headers {
				r.Header.Set(k, v)
			}
			w := httptest.NewRecorder()
			checkRequest(w, r, c.token)
			if w.Code != c.want {
				t.Errorf("%s %+v: %d", method, c, w.Code)
			}
		}
	}
}

func TestEvents(t *testing.T) {
	e := newEvents()
	var all []*eventStream
	for range maxStreamsPerBrowser + 1 {
		all = append(all, e.add("a"))
	}
	b := e.add("b")
	if !isClosed(all[0].replaced) || isClosed(all[1].replaced) || isClosed(b.replaced) {
		t.Error("the wrong stream was replaced")
	}
	e.publish("x")
	e.publish("y", "x")
	if fmt.Sprint(all[1].pending) != "[x y]" {
		t.Errorf("pending %v", all[1].pending)
	}
	for _, s := range append(all, b) {
		e.remove(s)
	}
	if isClosed(e.pageOpen()) {
		t.Error("a page is still open")
	}
}

// Secrets must not reach the assistant, the page's view of answers or the
// database, in any form that redaction promises to recognize.
func TestNoLeaks(t *testing.T) {
	secrets := map[string]string{
		"secretVar": "canary-Secret+var/1", "jwt": "canary-jwt-2", "sessionCookie": "canary-cookie-3", "viaHeader": "canary-via-header-4",
		"disabled": "canary-disabled-5", "otherEnv": "canary-other-env-6", "padded": "canary-padded-7 ", "numeric": "918273645",
		"binary": base64.StdEncoding.EncodeToString([]byte("canary-binary-8")), "object": `{"deep":"canary-deep-9"}`, "overlap": "var/1canary-overlap",
	}
	hidden := []string{"canary-literal-10", "canary-cli-11", "canary-reflect-12", "canary-deep-9", "canary-binary-8", "canary-padded-7", "canary-basic-13"}
	for name, v := range secrets {
		if name != "object" {
			hidden = append(hidden, strings.TrimSpace(v))
		}
	}
	e := newEnv(t, Options{SecretHeaders: []string{"x-reflect-token: canary-reflect-12"}, ApprovalTimeout: 5 * time.Second},
		standalone.WithMetadata([]string{"x-cli-key: canary-cli-11"}))
	e.openPage()
	row := func(name string, enabled, secret bool) vr {
		return vr{"name": name, "value": secrets[name], "enabled": enabled, "secret": secret}
	}
	e.globals(row("secretVar", true, true), row("jwt", true, false), row("sessionCookie", true, false), row("viaHeader", true, false), row("disabled", false, true),
		row("padded", true, true), row("numeric", true, true), row("binary", true, true), row("object", true, true), row("overlap", true, true),
		vr{"name": "plain", "value": "not-secret-value", "enabled": true})
	e.addEnvironment("unused", row("otherEnv", true, true))
	e.scope("global", vr{"name": "authorization", "value": "Bearer {{viaHeader}}", "enabled": true}, vr{"name": "x-api-key", "value": "canary-literal-10", "enabled": true},
		vr{"name": "x-padded", "value": "{{padded}}", "enabled": true}, vr{"name": "x-data-bin", "value": "{{binary}}", "enabled": true},
		vr{"name": "x-auth-basic", "value": "Basic " + base64.StdEncoding.EncodeToString([]byte("bob:canary-basic-13")), "enabled": true})

	mix := strings.Join(hidden, " ") + " " + "canary-Secret+var/1canary-overlap" + " %63 canary-Secret%2Bvar%2F1"
	e.setReply(func(c received, str grpc.ServerStream, resp *dynamic.Message) error {
		all := mix + fmt.Sprint(c.msgs, c.md)
		_ = str.SetHeader(metadata.Pairs("x-echo", strings.ToValidUTF8(strings.ReplaceAll(mix, "\n", " "), ""), "x-e-bin", all, "set-cookie", mix))
		str.SetTrailer(metadata.Pairs("x-t", mix, "x-t-bin", all))
		if strings.Contains(fmt.Sprint(c.msgs), "fail") {
			return status.Error(codes.InvalidArgument, "bad "+all)
		}
		labels := map[any]any{}
		for i, h := range hidden {
			labels[h] = h
			labels["b"+strconv.Itoa(i)] = base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", i%3) + h + "yy"))
			labels["h"+strconv.Itoa(i)] = strings.ToUpper(hex.EncodeToString([]byte("a" + h)))
		}
		resp.SetFieldByName("text", strings.ToValidUTF8(all, "?"))
		resp.SetFieldByName("raw", []byte(all))
		resp.SetFieldByName("labels", labels)
		resp.SetFieldByName("n", int64(918273645))
		return nil
	})
	cs := e.connect()
	var ids []int64
	for _, args := range []string{
		`{"method":"t.S/Get","messages":[{"id":"{{secretVar}}","note":"{{jwt}} {{sessionCookie}}{{padded}}","n":"{{numeric}}","raw":"{{binary}}"}],"headers":[{"name":"x-note","value":"a{{overlap}}b"}]}`,
		`{"method":"t.S/Get","messages":[{"id":"fail"}]}`,
		`{"method":"t.S/Watch","messages":[{"child":{"id":"{{secretVar}}"}}]}`,
	} {
		for _, show := range []bool{true, false} {
			c := start(cs, args)
			e.answer(e.waiting(1)[0].ID, "once", show)
			r := e.finish(c)
			if r.code != "" || r.v["values_hidden"] == show {
				t.Fatalf("%s: %+v", args, r)
			}
			if show && !strings.Contains(r.text, "{{secretVar}}") {
				t.Errorf("no label: %s", r.text)
			}
			id, _ := r.v["history_id"].(float64)
			ids = append(ids, int64(id))
		}
	}
	// failures, some with a secret in a field that can't hold it
	for _, args := range []string{
		`{"method":"t.S/Get","messages":[{"age":"{{secretVar}}"}]}`, `{"method":"t.S/Get","messages":[{"n":"{{jwt}}"}]}`,
		`{"method":"t.S/Get","messages":[{"color":"{{plain}}"}]}`, `{"method":"t.S/Get","messages":[{"flag":"{{plain}}"}]}`,
		`{"method":"t.S/Get","messages":[{"raw":"{{plain}}!"}]}`, `{"method":"t.S/Get","messages":[{"age":"{{plain}}"}]}`,
		`{"method":"t.S/Get","messages":[{"{{plain}}":1}]}`, `{"method":"t.S/Get","messages":[{"child":"{{object}}"}]}`,
		`{"method":"t.S/Get","headers":[{"name":"{{plain}} x","value":"1"}]}`,
	} {
		if r := call(context.Background(), cs, "invoke_method", args); r.code != "invalid_request" {
			t.Errorf("%s: %+v", args, r)
		}
	}
	call(context.Background(), cs, "list_methods", `{}`)
	call(context.Background(), cs, "describe_method", `{"method":"t.S/Get"}`)

	// a user's entry with values filled in, some of which nobody knows
	e.must("POST", "/api/history", vr{"target": "target", "item": vr{"service": "t.S", "method": "Get", "startTime": "2026-01-01T00:00:00.000Z", "server": "target",
		"request": vr{"metadata": []vr{{"name": "authorization", "value": "Bearer canary-rotated"}}, "data": vr{"id": "canary-rotated", "note": secrets["jwt"]}}}})
	c := start(cs, `{"method":"t.S/Get"}`)
	e.answer(e.waiting(1)[0].ID, "always", true)
	e.finish(c)
	hist := call(context.Background(), cs, "read_history", `{}`)
	if !strings.Contains(hist.text, `"request_fields":["id","note"]`) {
		t.Errorf("user's entry: %s", hist.text)
	}
	var pageSaw strings.Builder
	for _, id := range ids {
		call(context.Background(), cs, "read_history", fmt.Sprintf(`{"id":%d}`, id))
		pageSaw.WriteString(e.must("GET", fmt.Sprintf("/assistant/calls/%d", id), nil))
	}
	items, err := e.store.History(context.Background(), "target", storage.HistoryQuery{})
	if err != nil {
		t.Fatal(err)
	}
	var stored strings.Builder
	for _, it := range items {
		if strings.Contains(string(it), `"assistant"`) {
			stored.Write(it)
		}
	}
	e.mu.Lock()
	raw := e.raw.String()
	e.mu.Unlock()
	if len(raw) < 10000 {
		t.Errorf("only %d bytes were recorded", len(raw))
	}
	for where, text := range map[string]string{"the assistant got": raw, "the page got": pageSaw.String(), "the database has": stored.String()} {
		for _, h := range append(hidden, "canary-rotated", "not-secret-value") {
			forms := map[string]string{"": h, "hex ": hex.EncodeToString([]byte(h)), "HEX ": strings.ToUpper(hex.EncodeToString([]byte(h)))}
			for i := range 3 {
				b := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", i) + h))
				forms["base64 "+strconv.Itoa(i)+" "] = b[2*min(i, 2) : len(b)-4]
			}
			for form, f := range forms {
				if strings.Contains(text, f) {
					i := strings.Index(text, f)
					t.Errorf("%s %s%s: ...%s...", where, form, h, text[max(0, i-80):min(len(text), i+80)])
				}
			}
		}
		if strings.Contains(text, "canary") {
			i := strings.Index(text, "canary")
			t.Errorf("%s a canary: %s", where, text[max(0, i-80):min(len(text), i+80)])
		}
	}
}

// Without permission to see values, only names from the schema are given.
func TestHiddenValues(t *testing.T) {
	e := newEnv(t, Options{})
	e.openPage()
	dev, staging := e.addEnvironment("dev"), e.addEnvironment("staging")
	e.selectEnv(dev)
	e.setReply(func(c received, str grpc.ServerStream, resp *dynamic.Message) error {
		if strings.Contains(fmt.Sprint(c.msgs), "fail") {
			return status.Error(codes.NotFound, "zebra")
		}
		str.SetTrailer(metadata.Pairs("x-t", "zebra"))
		child := dynamic.NewMessage(resp.GetMessageDescriptor())
		child.SetFieldByName("text", "zebra")
		child.SetFieldByName("color", int32(1))
		_ = resp.UnmarshalJSON([]byte(`{"labels":{"zebra":"zebra"},"any":{"zebra":[1]}}`))
		resp.SetFieldByName("items", []any{child, child})
		return nil
	})
	cs := e.connect()
	run := func(args, decision string, show bool) result {
		c := start(cs, args)
		e.answer(e.waiting(1)[0].ID, decision, show)
		return e.finish(c)
	}
	r := run(`{"method":"t.S/Get","messages":[{"id":"mine"}]}`, "once", false)
	if strings.Contains(r.text, "zebra") || strings.Contains(r.text, "SECRETIVE") || !strings.Contains(r.text, `"response_fields":["any","items[].color","items[].text","labels{}"]`) {
		t.Errorf("hidden: %s", r.text)
	}
	if f := run(`{"method":"t.S/Get","messages":[{"id":"fail"}]}`, "once", false); strings.Contains(f.text, "zebra") || !strings.Contains(f.text, `"name":"NotFound"`) {
		t.Errorf("hidden error: %s", f.text)
	}
	id := int64(r.v["history_id"].(float64))
	read := func() result {
		return call(context.Background(), cs, "read_history", fmt.Sprintf(`{"id":%d}`, id))
	}
	if h := read(); strings.Contains(h.text, "zebra") || !strings.Contains(h.text, `"request":[{"id":"mine"}]`) {
		t.Errorf("hidden in history: %s", h.text)
	}
	e.must("PUT", fmt.Sprintf("/assistant/calls/%d", id), vr{"shared": true})
	if h := read(); !strings.Contains(h.text, "zebra") {
		t.Errorf("shared: %s", h.text)
	}
	e.must("PUT", fmt.Sprintf("/assistant/calls/%d", id), vr{"shared": false})
	if h := read(); strings.Contains(h.text, "zebra") {
		t.Errorf("not shared anymore: %s", h.text)
	}

	// values are allowed in dev; entries of other environments and servers stay hidden
	run(`{"method":"t.S/Get"}`, "always", true)
	entry := func(more vr) int64 {
		item := vr{"service": "t.S", "method": "Get", "startTime": "2026-01-01T00:00:00.000Z", "template": vr{"id": "gnu"}, "request": vr{"data": vr{"id": "gnu"}}}
		for k, v := range more {
			item[k] = v
		}
		var out struct{ ID int64 }
		_ = json.Unmarshal([]byte(e.must("POST", "/api/history", vr{"target": "target", "item": item})), &out)
		return out.ID
	}
	for name, c := range map[string]struct {
		id   int64
		want bool
	}{
		"dev":          {entry(vr{"server": "target", "environmentId": dev}), true},
		"staging":      {entry(vr{"server": "target", "environmentId": staging}), false},
		"other server": {entry(vr{"server": "target (authority x)", "environmentId": dev}), false},
		"no server":    {entry(vr{"environmentId": dev}), false},
	} {
		h := call(context.Background(), cs, "read_history", fmt.Sprintf(`{"id":%d}`, c.id))
		if strings.Contains(h.text, "gnu") != c.want || strings.Contains(h.text, `"request_fields":["id"]`) == c.want {
			t.Errorf("%s: %s", name, h.text)
		}
	}
	if h := call(context.Background(), cs, "read_history", `{"id":999}`); h.code != "not_found" {
		t.Errorf("%+v", h)
	}
}

func TestStreamLimits(t *testing.T) {
	e := newEnv(t, Options{MaxCallTime: 20 * time.Second})
	e.openPage()
	e.setReply(func(c received, str grpc.ServerStream, resp *dynamic.Message) error {
		if strings.Contains(fmt.Sprint(c.msgs), "big") {
			resp.SetFieldByName("text", strings.Repeat("x", 30000))
		}
		for str.Context().Err() == nil {
			if err := str.SendMsg(resp); err != nil {
				return err
			}
			time.Sleep(time.Millisecond)
		}
		return nil
	})
	cs := e.connect()
	c := start(cs, `{"method":"t.S/Watch","messages":[{}]}`)
	e.answer(e.waiting(1)[0].ID, "always", false)
	e.finish(c)
	for args, want := range map[string]string{
		`"max_messages":3`:                          `"max_messages","message":"Stopped after 3 messages.`,
		`"timeout_seconds":0.2,"max_messages":1000`: `"max_`,
		`"messages":[{"id":"big"}]`:                 `"size"`,
		`"timeout_seconds":100,"max_messages":1`:    `"limits_note":"timeout_seconds was lowered to 20."`,
	} {
		r := call(context.Background(), cs, "invoke_method", `{"method":"t.S/Watch",`+args+`}`)
		if !strings.Contains(r.text, want) || !strings.Contains(r.text, `"name":"OK"`) {
			t.Errorf("%s: %s", args, r.text)
		}
	}
}

func TestListAndDescribe(t *testing.T) {
	e := newEnv(t, Options{}, standalone.WithMetadata([]string{"x-cli: v"}), standalone.WithDefaultMetadata([]string{"x-def: {{plain}}"}))
	e.globals(vr{"name": "plain", "value": "plain-value", "enabled": true}, vr{"name": "myToken", "value": "tok-value", "enabled": true}, vr{"name": "off", "value": "x", "enabled": false})
	cs := e.connect()
	r := call(context.Background(), cs, "list_methods", `{"query":"s/","limit":2,"offset":1}`)
	if !strings.Contains(r.text, `"methods":[{"method":"t.S/Get","streaming":"none","access":"ask","response_values":false},{"method":"t.S/Other"`) || !strings.Contains(r.text, `"total":4`) ||
		!strings.Contains(r.text, `"variables":[{"name":"myToken","secret":true},{"name":"plain","secret":false}]`) || !strings.Contains(r.text, `"environment":null`) || strings.Contains(r.text, "-value\"") {
		t.Errorf("list: %s", r.text)
	}
	r = call(context.Background(), cs, "describe_method", `{"method":"/t.S/Get"}`)
	if !strings.Contains(r.text, "Gets a thing.") && !strings.Contains(r.text, "rpc Get") || !strings.Contains(r.text, `"t.Req":"message Req {`) || !strings.Contains(r.text, `"t.Color"`) ||
		!strings.Contains(r.text, `"inherited_headers":[{"name":"x-cli","from":"command line","variables":[]},{"name":"x-def","from":"defaults","variables":["plain"]}]`) {
		t.Errorf("describe: %s", r.text)
	}
	if r = call(context.Background(), cs, "describe_method", `{"method":"t.S/Get","types":["t.Color"]}`); strings.Contains(r.text, "t.Req\"") || !strings.Contains(r.text, "SECRETIVE") {
		t.Errorf("describe a type: %s", r.text)
	}
	if r = call(context.Background(), cs, "describe_method", `{"method":"t.S/Gett"}`); r.code != "unknown_method" || !strings.Contains(r.text, "Closest: t.S/Get") {
		t.Errorf("unknown method: %s", r.text)
	}
}

// Some well-known types aren't objects in JSON.
func TestPlainMessages(t *testing.T) {
	e := newEnv(t, Options{})
	e.openPage()
	e.globals(vr{"name": "tok", "value": "canary-plain", "enabled": true, "secret": true})
	cs := e.connect()
	for i, tt := range []struct{ method, message, use, sent, history string }{
		{"Text", `"a {{tok}}"`, "secret:tok@body:", `"a canary-plain"`, `"request":["a {{tok}}"]`},
		{"List", `[1,["{{tok}}"]]`, "secret:tok@body:", `[1,["canary-plain"]]`, `"request":[[1,["{{tok}}"]]]`},
	} {
		c := start(cs, `{"method":"t.Plain/`+tt.method+`","messages":[`+tt.message+`]}`)
		ap := e.waiting(1)[0]
		if len(ap.Uses) != 1 || !strings.HasPrefix(ap.Uses[0], tt.use) || strings.Contains(fmt.Sprint(ap.Messages), "canary") {
			t.Errorf("%s: asked about %q, showing %q", tt.method, ap.Uses, ap.Messages)
		}
		e.answer(ap.ID, "once", false)
		if r := e.finish(c); r.code != "" || r.err != nil {
			t.Fatalf("%s: %+v", tt.method, r)
		}
		if got := e.got()[i].msgs[0]; got != tt.sent {
			t.Errorf("%s: sent %s", tt.method, got)
		}
		if r := call(context.Background(), cs, "read_history", fmt.Sprintf(`{"id":%d}`, i+1)); !strings.Contains(r.text, tt.history) {
			t.Errorf("%s: %s", tt.method, r.text)
		}
	}
}
