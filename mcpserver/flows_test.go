package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jhump/protoreflect/dynamic"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func startTool(cs *mcp.ClientSession, tool, args string) <-chan result {
	c := make(chan result, 1)
	go func() {
		// a limit, or a test that fails while a call waits would hang
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		c <- call(ctx, cs, tool, args)
	}()
	return c
}

// addFlow stores an RPC flow like the web UI does.
func (e *env) addFlow(name, flow string) int64 {
	e.t.Helper()
	var f struct{ ID int64 }
	_ = json.Unmarshal([]byte(e.must("POST", "/api/rpcflows", map[string]any{"name": name, "flow": json.RawMessage(flow)})), &f)
	if f.ID == 0 {
		e.t.Fatal("no id")
	}
	return f.ID
}

func (r result) status() string { s, _ := r.v["status"].(string); return s }

// run returns the id of a run that waits.
func (r result) run(t *testing.T) string {
	t.Helper()
	id, _ := r.v["run_id"].(string)
	if id == "" {
		t.Fatalf("no run id: %s", r.text)
	}
	return id
}

func (r result) has(t *testing.T, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(r.text, p) {
			t.Errorf("%q isn't in %s", p, r.text)
		}
	}
}

func (r result) hasNot(t *testing.T, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if strings.Contains(r.text, p) {
			t.Errorf("%q is in %s", p, r.text)
		}
	}
}

const loginFlow = `{"generate":[{"var":"device","value":"dev-{{$uuid}}"}],"steps":[
	{"id":"start","type":"rpc","service":"t.S","method":"Get","request":{"data":{"id":"{{user}}","note":"{{device}}"}}},
	{"id":"code","type":"input","var":"otp","label":"Code from the mail"},
	{"type":"rpc","service":"t.S","method":"Other","request":{"data":{"id":"{{otp}}"}},
	 "extract":[{"var":"access","path":"access_token","saveTo":"env","header":"authorization","prefix":"Bearer "}],
	 "branches":[{"when":{"code":"NOT_FOUND"},"then":{"goto":"code"}}]},
	{"type":"rpc","service":"t.S","method":"Get","request":{"data":{"id":"last"}}}]}`

func loginServer(e *env) {
	e.setReply(func(c received, str grpc.ServerStream, resp *dynamic.Message) error {
		if c.method == "Other" {
			if strings.Contains(c.msgs[0], "bad") {
				return status.Error(codes.NotFound, "no such code: private-text")
			}
			resp.SetFieldByName("access_token", "tok-12345678")
		}
		resp.SetFieldByName("text", "answer-text")
		return nil
	})
}

func TestRunFlow(t *testing.T) {
	e := newEnv(t, Options{})
	e.openPage()
	loginServer(e)
	e.selectEnv(e.addEnvironment("dev", vr{"name": "user", "value": "ann"}))
	e.globals(vr{"name": "g", "value": "1"})
	e.addFlow("Log in", loginFlow)
	cs := e.connect()

	c := startTool(cs, "run_flow", `{"flow":"Log in"}`)
	ask := e.waiting(1)[0]
	if ask.Kind != "flow" || ask.Flow == nil || len(ask.Flow.Calls) != 2 || ask.Environment != "dev" || ask.Flow.Keeps || len(ask.Flow.Asks) != 1 {
		t.Fatalf("card: %+v %+v", ask, ask.Flow)
	}
	if len(e.got()) != 0 {
		t.Fatal("called before it was allowed")
	}
	e.answer(ask.ID, "once", true)
	r := e.finish(c)
	if r.status() != "waiting" {
		t.Fatal(r.text)
	}
	r.has(t, `"answer_with":"value"`, "Code from the mail", "answer-text", `"value":"dev-`)
	id := r.run(t)
	if r := call(context.Background(), cs, "continue_flow", `{"run_id":"`+id+`","option":1}`); r.code != "invalid_request" {
		t.Error(r.text)
	}
	r = call(context.Background(), cs, "continue_flow", `{"run_id":"`+id+`","value":"bad"}`)
	if r.status() != "waiting" {
		t.Fatal(r.text)
	}
	r.has(t, "NOT_FOUND", "it went to step 2", "private-text")
	r = call(context.Background(), cs, "continue_flow", `{"run_id":"`+id+`","value":"good"}`)
	if r.status() != "success" {
		t.Fatal(r.text)
	}
	r.has(t, `{"name":"access","hidden":true}`)
	r.hasNot(t, "tok-12345678", "run_id")
	calls := e.got()
	if last := calls[len(calls)-1]; len(calls) != 4 || last.md.Get("authorization")[0] != "Bearer tok-12345678" {
		t.Fatalf("calls: %v", calls)
	}
	if !strings.Contains(calls[0].msgs[0], `"id":"ann"`) || !strings.Contains(calls[0].msgs[0], "dev-") {
		t.Errorf("first call: %v", calls[0].msgs)
	}
	// nothing of the user's changed, and the header is gone with the run
	settings := e.must("GET", "/api/environments", nil) + e.must("GET", "/api/settings?target=target", nil)
	if strings.Contains(settings, "tok-12345678") || strings.Contains(settings, "access") {
		t.Errorf("settings: %s", settings)
	}
	if r := call(context.Background(), cs, "continue_flow", `{"run_id":"`+id+`","value":"x"}`); r.code != "unknown_run" {
		t.Error(r.text)
	}
	h := call(context.Background(), cs, "read_history", `{}`)
	h.has(t, `"flow":"Log in"`)
	h.hasNot(t, "tok-12345678")
}

func TestFlowHidesValues(t *testing.T) {
	e := newEnv(t, Options{})
	e.openPage()
	loginServer(e)
	e.addFlow("Log in", loginFlow)
	e.addFlow("Choose", `{"steps":[
		{"type":"rpc","service":"t.S","method":"Get","extract":[{"var":"all","path":""}]},
		{"type":"input","var":"x","label":"Is it {{all}}?"},
		{"type":"rpc","service":"t.S","method":"Get","branches":[{"when":{"field":"text"},"then":{"end":"outcome","label":"Got {{all}}","detailPath":"text"}}]}]}`)
	cs := e.connect()
	c := startTool(cs, "run_flow", `{"flow":"Log in"}`)
	e.answer(e.waiting(1)[0].ID, "once", false)
	r := e.finish(c)
	id := r.run(t)
	for _, v := range []string{"bad", "good"} {
		r = call(context.Background(), cs, "continue_flow", `{"run_id":"`+id+`","value":"`+v+`"}`)
	}
	if r.status() != "success" || r.v["values_hidden"] != true {
		t.Fatal(r.text)
	}
	c = startTool(cs, "run_flow", `{"flow":"Choose"}`)
	e.answer(e.waiting(1)[0].ID, "once", false)
	r = e.finish(c)
	r = call(context.Background(), cs, "continue_flow", `{"run_id":"`+r.run(t)+`","value":"1"}`)
	if r.status() != "outcome" {
		t.Fatal(r.text)
	}
	call(context.Background(), cs, "read_history", `{}`)
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, secret := range []string{"answer-text", "private-text", "tok-12345678"} {
		if strings.Contains(e.raw.String(), secret) {
			t.Errorf("the assistant saw %s: %s", secret, e.raw.String())
		}
	}
}

func TestFlowEnvironment(t *testing.T) {
	e := newEnv(t, Options{})
	e.openPage()
	loginServer(e)
	e.addEnvironment("mine", vr{"name": "user", "value": "ann"})
	e.addFlow("Log in", loginFlow)
	cs := e.connect()
	ctx := context.Background()
	if r := call(ctx, cs, "run_flow", `{"flow":"Log in","environment":"mine"}`); r.code != "not_your_environment" {
		t.Error(r.text)
	}
	// a denied run leaves nothing
	c := startTool(cs, "run_flow", `{"flow":"Log in","environment":"run 1"}`)
	e.answer(e.waiting(1)[0].ID, "deny", false)
	if r := e.finish(c); r.code != "denied" {
		t.Error(r.text)
	}
	if s := e.must("GET", "/api/environments", nil); strings.Contains(s, "run 1") {
		t.Error(s)
	}
	c = startTool(cs, "run_flow", `{"flow":"Log in","environment":"run 1"}`)
	ask := e.waiting(1)[0]
	if !ask.Flow.Keeps || strings.Join(ask.Flow.Saves, " ") != "access" {
		t.Errorf("card: %+v", ask.Flow)
	}
	e.answer(ask.ID, "always", true)
	r := e.finish(c)
	r = call(ctx, cs, "continue_flow", `{"run_id":"`+r.run(t)+`","value":"good"}`)
	r.has(t, `"saved_in":"run 1"`)
	// a call can use what the flow saved, header included
	c = startTool(cs, "invoke_method", `{"method":"t.S/Get","environment":"run 1","messages":[{"id":"x"}]}`)
	e.answer(e.waiting(1)[0].ID, "once", true)
	e.finish(c)
	calls := e.got()
	if a := calls[len(calls)-1].md.Get("authorization"); len(a) != 1 || a[0] != "Bearer tok-12345678" {
		t.Errorf("authorization: %v", a)
	}
	// and one in the user's environment doesn't
	c = startTool(cs, "invoke_method", `{"method":"t.S/Get"}`)
	e.answer(e.waiting(1)[0].ID, "once", true)
	e.finish(c)
	calls = e.got()
	if a := calls[len(calls)-1].md.Get("authorization"); len(a) != 0 {
		t.Errorf("authorization: %v", a)
	}

	// always allowed, until the flow changes
	r = call(ctx, cs, "run_flow", `{"flow":"Log in","environment":"run 1"}`)
	if r.status() != "waiting" {
		t.Fatal(r.text)
	}
	r = call(ctx, cs, "continue_flow", `{"run_id":"`+r.run(t)+`","stop":true}`)
	if r.status() != "stopped" {
		t.Error(r.text)
	}
	c = startTool(cs, "import_flows", `{"replace":true,"data":{"rpcFlows":[{"name":"Log in","flow":{"steps":[{"type":"rpc","service":"t.S","method":"Other"}]}}]}}`)
	ask = e.waiting(1)[0]
	if ask.Kind != "import" || len(ask.Import) != 1 || ask.Import[0].Status != "replaced" || !strings.Contains(ask.Import[0].Before, "Code from the mail") {
		t.Fatalf("card: %+v", ask.Import)
	}
	if code, _ := e.answer(ask.ID, "always", false); code < 400 {
		t.Error("an import was always allowed")
	}
	e.answer(ask.ID, "once", false)
	if r := e.finish(c); r.v["imported"] != true {
		t.Fatal(r.text)
	}
	c = startTool(cs, "run_flow", `{"flow":"Log in","environment":"run 1"}`)
	ask = e.waiting(1)[0]
	if !ask.Flow.Changed {
		t.Error("the card doesn't say that the flow changed")
	}
	e.answer(ask.ID, "deny", false)
	e.finish(c)
}

func TestFlowPauseAndLimits(t *testing.T) {
	e := newEnv(t, Options{AllowAll: true})
	e.openPage()
	e.addFlow("Ask", `{"steps":[{"type":"input","var":"x"}]}`)
	cs := e.connect()
	ctx := context.Background()
	ids := []string{}
	for range maxFlowRuns {
		r := call(ctx, cs, "run_flow", `{"flow":"Ask"}`)
		if r.status() != "waiting" {
			t.Fatal(r.text)
		}
		ids = append(ids, r.run(t))
	}
	if r := call(ctx, cs, "run_flow", `{"flow":"Ask"}`); r.code != "busy" {
		t.Error(r.text)
	}
	e.must("POST", "/assistant/pause", map[string]any{"paused": true})
	if r := call(ctx, cs, "continue_flow", `{"run_id":"`+ids[0]+`","value":"1"}`); r.code != "paused" {
		t.Error(r.text)
	}
	for _, x := range []string{`run_flow {"flow":"Ask"}`, `set_variable {"environment":"a","name":"b","value":"c"}`, `remove_variable {"environment":"a","name":"b"}`,
		`import_flows {"data":{}}`, `save_request {"name":"a","method":"t.S/Get"}`} {
		tool, args, _ := strings.Cut(x, " ")
		if r := call(ctx, cs, tool, args); r.code != "paused" {
			t.Errorf("%s: %s", tool, r.text)
		}
	}
	e.must("POST", "/assistant/pause", map[string]any{"paused": false})
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		r := call(ctx, cs, "continue_flow", `{"run_id":"`+ids[0]+`","value":"1"}`)
		if r.code == "unknown_run" {
			break
		} else if time.Now().After(end) {
			t.Fatal(r.text)
		}
	}
	if r := call(ctx, cs, "run_flow", `{"flow":"Ask"}`); r.status() != "waiting" {
		t.Error(r.text)
	}
}

// Two answers at the same time: one counts.
func TestFlowAnsweredTwice(t *testing.T) {
	e := newEnv(t, Options{AllowAll: true})
	e.openPage()
	e.addFlow("Ask", `{"steps":[{"type":"input","var":"x"},{"type":"rpc","service":"t.S","method":"Get","request":{"data":{"id":"{{x}}"}}}]}`)
	cs := e.connect()
	for i := range 20 {
		r := call(context.Background(), cs, "run_flow", `{"flow":"Ask"}`)
		args := `{"run_id":"` + r.run(t) + `","value":"1"}`
		a, b := startTool(cs, "continue_flow", args), startTool(cs, "continue_flow", args)
		x, y := e.finish(a), e.finish(b)
		if (x.status() == "success") == (y.status() == "success") {
			t.Fatalf("%s\n%s", x.text, y.text)
		}
		if n := len(e.got()); n != i+1 {
			t.Fatalf("%d calls", n)
		}
	}
}

func TestFlowClientGone(t *testing.T) {
	e := newEnv(t, Options{AllowAll: true})
	e.openPage()
	arrived, gone := make(chan bool, 1), make(chan bool, 1)
	e.setReply(func(_ received, str grpc.ServerStream, _ *dynamic.Message) error {
		arrived <- true
		<-str.Context().Done()
		gone <- true
		return str.Context().Err()
	})
	e.addFlow("Slow", `{"steps":[{"type":"rpc","service":"t.S","method":"Get","onError":"continue"},{"type":"rpc","service":"t.S","method":"Other"}]}`)
	cs := e.connect()
	ctx, cancel := context.WithCancel(context.Background())
	go call(ctx, cs, "run_flow", `{"flow":"Slow"}`)
	<-arrived
	cancel()
	select {
	case <-gone:
	case <-time.After(5 * time.Second):
		t.Fatal("the call goes on")
	}
	time.Sleep(50 * time.Millisecond)
	if n := len(e.got()); n != 1 {
		t.Errorf("%d calls", n)
	}
}

const passkeyFlows = `{"grpcui":1,"passkeyFlows":[
	{"name":"Add","kind":"register","flow":{"origin":"https://a.example","begin":{"service":"t.S","method":"Get"},"finish":{"service":"t.S","method":"Other"},
	 "map":{"challenge":{"from":"response","path":"raw"},"rp.id":{"from":"value","value":"a.example"},"user.id":{"from":"value","value":"dTE"},"user.name":{"from":"value","value":"ann"}},
	 "result":{"id":{"from":"credential","key":"id"},"raw":{"from":"credential","key":"response.clientDataJSON"}}}},
	{"name":"In","kind":"login","flow":{"origin":"https://a.example","begin":{"service":"t.S","method":"Get"},"finish":{"service":"t.S","method":"Other"},
	 "map":{"challenge":{"from":"response","path":"raw"},"rpId":{"from":"value","value":"a.example"}},
	 "result":{"id":{"from":"credential","key":"id"},"raw":{"from":"credential","key":"response.signature"}}}},
	{"name":"Device","kind":"login","flow":{"authenticator":"device","begin":{"service":"t.S","method":"Get"},"finish":{"service":"t.S","method":"Other"},
	 "map":{"challenge":{"from":"response","path":"raw"}},"result":{"id":{"from":"credential","key":"id"}}}}],
	"rpcFlows":[{"name":"Both","flow":{"steps":[{"type":"passkey","passkeyFlow":"Add"},{"type":"passkey","passkeyFlow":"In","extract":[{"var":"t","path":"text"}]}]}},
	{"name":"On device","flow":{"steps":[{"type":"passkey","passkeyFlow":"Device"}]}}]}`

func TestPasskeyFlows(t *testing.T) {
	e := newEnv(t, Options{AllowAll: true})
	e.openPage()
	e.setReply(func(c received, _ grpc.ServerStream, resp *dynamic.Message) error {
		if c.method == "Get" {
			resp.SetFieldByName("raw", []byte("challenge-challenge"))
		}
		resp.SetFieldByName("text", "ok")
		return nil
	})
	cs := e.connect()
	ctx := context.Background()
	r := call(ctx, cs, "import_flows", `{"data":`+passkeyFlows+`}`)
	if r.v["imported"] != true {
		t.Fatal(r.text)
	}
	if r := call(ctx, cs, "import_flows", `{"data":`+passkeyFlows+`}`); r.v["imported"] != false || strings.Count(r.text, `"skipped"`) != 5 {
		t.Error(r.text)
	}
	for _, f := range []string{"Device", "On device"} {
		if r := call(ctx, cs, "run_flow", `{"flow":"`+f+`"}`); r.code != "needs_browser" {
			t.Error(r.text)
		}
	}
	if r := call(ctx, cs, "run_flow", `{"flow":"Both"}`); r.status() != "success" {
		t.Fatal(r.text)
	} else {
		r.has(t, `"rp_id":"a.example"`, `"user":"ann"`)
	}
	if r := call(ctx, cs, "run_flow", `{"flow":"Add"}`); r.status() != "success" {
		t.Fatal(r.text)
	}
	r = call(ctx, cs, "list_passkeys", `{"rp_id":"a.example","user":"AN"}`)
	list := r.v["passkeys"].([]any)
	if len(list) != 2 || strings.Contains(strings.ToLower(r.text), "private") {
		t.Fatal(r.text)
	}
	if r := call(ctx, cs, "list_passkeys", `{"rp_id":"b.example"}`); len(r.v["passkeys"].([]any)) != 0 {
		t.Error(r.text)
	}
	// two fit
	r = call(ctx, cs, "run_flow", `{"flow":"In"}`)
	if r.status() != "waiting" {
		t.Fatal(r.text)
	}
	r.has(t, `"answer_with":"passkey_id"`)
	id := list[1].(map[string]any)["id"].(float64)
	run := r.run(t)
	if r := call(ctx, cs, "continue_flow", `{"run_id":"`+run+`","passkey_id":999}`); r.code != "invalid_request" {
		t.Error(r.text)
	}
	if r := call(ctx, cs, "continue_flow", fmt.Sprintf(`{"run_id":"%s","passkey_id":%d}`, run, int(id))); r.status() != "success" {
		t.Error(r.text)
	}
	if r := call(ctx, cs, "run_flow", fmt.Sprintf(`{"flow":"In","passkey_id":%d}`, int(id))); r.status() != "success" {
		t.Error(r.text)
	}
	if r := call(ctx, cs, "run_flow", `{"flow":"In","passkey_id":999}`); r.status() != "fail" {
		t.Error(r.text)
	}

	// what is exported can be imported elsewhere
	r = call(ctx, cs, "export_flows", `{"flows":["Both"]}`)
	r.hasNot(t, "passkeyFlowId", "Device")
	data, _ := json.Marshal(r.v["data"])
	e2 := newEnv(t, Options{AllowAll: true})
	e2.openPage()
	if r := call(ctx, e2.connect(), "import_flows", `{"data":`+string(data)+`}`); r.v["imported"] != true || strings.Count(r.text, `"added"`) != 3 {
		t.Error(r.text)
	}
	if r := call(ctx, cs, "import_flows", `{"check_only":true,"data":`+string(data)+`}`); strings.Count(r.text, `"skipped"`) != 3 {
		t.Error(r.text)
	}
}

func TestImportFlows(t *testing.T) {
	e := newEnv(t, Options{})
	e.openPage()
	cs := e.connect()
	ctx := context.Background()
	r := call(ctx, cs, "import_flows", `{"data":{"rpcFlows":[{"name":"ok","flow":{"steps":[{"type":"input","var":"a"}]}},{"name":"bad","flow":{"steps":"x"}}]}}`)
	if r.v["imported"] != false {
		t.Error(r.text)
	}
	r.has(t, `"invalid"`)
	r = call(ctx, cs, "import_flows", `{"check_only":true,"data":{"environments":[],"rpcFlows":[{"name":"ok","flow":{"steps":[{"type":"rpc","service":"no.Such","method":"M"}]}}]}}`)
	r.has(t, `"ignored":["environments"]`, `"methods_not_on_server":["no.Such/M"]`, `"added"`)
	for _, bad := range []string{`{"data":{}}`, `{"data":{"grpcui":2,"rpcFlows":[]}}`, `{"data":{"rpcFlows":{}}}`} {
		if r := call(ctx, cs, "import_flows", bad); r.code != "invalid_request" {
			t.Error(r.text)
		}
	}
	// the user's flows change while the card waits
	data := `{"data":{"rpcFlows":[{"name":"ok","flow":{"steps":[{"type":"input","var":"a"}]}}]}}`
	c := startTool(cs, "import_flows", data)
	ask := e.waiting(1)[0]
	e.addFlow("ok", `{"steps":[{"type":"input","var":"other"}]}`)
	e.answer(ask.ID, "once", false)
	if r := e.finish(c); r.code != "flows_changed" {
		t.Error(r.text)
	}
	c = startTool(cs, "import_flows", data)
	ask = e.waiting(1)[0]
	if v := ask.Import[0]; v.Status != "renamed" || v.StoredName != "ok (2)" {
		t.Errorf("%+v", v)
	}
	e.answer(ask.ID, "once", false)
	e.finish(c)
	if r := call(ctx, cs, "list_flows", `{}`); strings.Count(r.text, `"type":"rpc"`) != 2 {
		t.Error(r.text)
	}
}

func TestExportHidesCredentials(t *testing.T) {
	e := newEnv(t, Options{})
	e.openPage()
	e.globals(vr{"name": "pw", "value": "hunter2222", "secret": true})
	e.addFlow("f", `{"steps":[{"type":"rpc","service":"t.S","method":"Get","request":{"data":{"note":"hunter2222"},
		"metadata":[{"name":"authorization","value":"Bearer literal-tok"},{"name":"x-api-key","value":"{{pw}}"}]}}]}`)
	r := call(context.Background(), e.connect(), "export_flows", `{}`)
	r.hasNot(t, "hunter2222", "literal-tok")
	r.has(t, "{{pw}}", `"incomplete":["f"]`)
}

func TestVariables(t *testing.T) {
	e := newEnv(t, Options{})
	e.openPage()
	mine := e.addEnvironment("mine", vr{"name": "a", "value": "1"})
	e.selectEnv(mine)
	cs := e.connect()
	ctx := context.Background()
	for _, tool := range []string{"set_variable", "remove_variable"} {
		args := `{"environment":"%s","name":"a"}`
		if tool == "set_variable" {
			args = `{"environment":"%s","name":"a","value":"2"}`
		}
		for name, code := range map[string]string{"mine": "not_your_environment", "": "invalid_request", "Globals": ""} {
			r := call(ctx, cs, tool, fmt.Sprintf(args, name))
			if code != "" && r.code != code && !(tool == "remove_variable" && r.code != "") {
				t.Errorf("%s %q: %s", tool, name, r.text)
			}
		}
	}
	if s := e.must("GET", "/api/environments", nil); strings.Count(s, `"value":"2"`) > 1 || !strings.Contains(s, `"value":"1"`) {
		t.Error(s)
	}
	if r := call(ctx, cs, "set_variable", `{"environment":"run","name":"api_token","value":"s3cr3t-value"}`); r.v["secret"] != true {
		t.Error(r.text)
	}
	call(ctx, cs, "set_variable", `{"environment":"run","name":"id","value":"77"}`)
	call(ctx, cs, "list_methods", `{"environment":"run"}`).has(t, `"api_token"`, `"your_environments"`)
	c := start(cs, `{"method":"t.S/Get","environment":"run","messages":[{"id":"{{id}}"}]}`)
	e.answer(e.waiting(1)[0].ID, "once", true)
	e.finish(c)
	if got := e.got(); !strings.Contains(got[0].msgs[0], `"77"`) {
		t.Error(got)
	}
	if r := call(ctx, cs, "remove_variable", `{"environment":"run","name":"id"}`); r.code != "" {
		t.Error(r.text)
	}
	if r := call(ctx, cs, "remove_variable", `{"environment":"run","name":"id"}`); r.code != "unknown_variable" {
		t.Error(r.text)
	}
	if r := call(ctx, cs, "invoke_method", `{"method":"t.S/Get","environment":"run","messages":[{"id":"{{id}}"}]}`); r.code != "unknown_variable" {
		t.Error(r.text)
	}
}

func TestSaveFromAnswer(t *testing.T) {
	e := newEnv(t, Options{})
	e.openPage()
	e.setReply(func(_ received, str grpc.ServerStream, resp *dynamic.Message) error {
		resp.SetFieldByName("access_token", "tok-12345678")
		resp.SetFieldByName("text", "plain-session-id")
		resp.SetFieldByName("n", int64(5))
		return str.SetHeader(metadata.Pairs("x-req", "r1"))
	})
	cs := e.connect()
	if r := call(context.Background(), cs, "invoke_method", `{"method":"t.S/Get","save":[{"variable":"a"}]}`); r.code != "invalid_request" {
		t.Error(r.text)
	}
	c := start(cs, `{"method":"t.S/Get","environment":"run","save":[{"variable":"access","path":"access_token"},{"variable":"sid","path":"text","secret":true},
		{"variable":"n","path":"n"},{"variable":"req","from":"header","path":"X-Req"},{"variable":"none","path":"items[0]"}]}`)
	ask := e.waiting(1)[0]
	if len(ask.Saves) != 5 || ask.Saves[0].Variable != "access" {
		t.Errorf("card: %+v", ask.Saves)
	}
	e.answer(ask.ID, "once", true)
	r := e.finish(c)
	r.hasNot(t, "tok-12345678", "plain-session-id")
	r.has(t, `{"variable":"access","secret":true}`, `{"variable":"n","secret":false}`, `"req"`, `"not_saved":[{"variable":"none"`)
	c = start(cs, `{"method":"t.S/Other","environment":"run","messages":[{"id":"{{sid}}","note":"{{access}} {{n}} {{req}}"}]}`)
	e.answer(e.waiting(1)[0].ID, "once", false)
	e.finish(c)
	if got := e.got()[1].msgs[0]; !strings.Contains(got, "plain-session-id") || !strings.Contains(got, "tok-12345678 5 r1") {
		t.Error(got)
	}
	call(context.Background(), cs, "read_history", `{}`).hasNot(t, "tok-12345678", "plain-session-id")
}

func TestSavedRequests(t *testing.T) {
	e := newEnv(t, Options{})
	e.openPage()
	cs := e.connect()
	ctx := context.Background()
	if r := call(ctx, cs, "save_request", `{"name":"  ","method":"t.S/Get"}`); r.code != "invalid_request" {
		t.Error(r.text)
	}
	args := `{"name":"Mine","description":"d","method":"t.S/Get","messages":[{"id":"{{x}}"}],"headers":[{"name":"authorization","value":"Bearer literal-tok"}],"timeout_seconds":3}`
	c := startTool(cs, "save_request", args)
	ask := e.waiting(1)[0]
	if ask.Kind != "import" || ask.Import[0].Type != "saved" {
		t.Errorf("%+v", ask)
	}
	e.answer(ask.ID, "once", false)
	if r := e.finish(c); r.code != "" {
		t.Fatal(r.text)
	}
	r := call(ctx, cs, "list_saved", `{"method":"t.S.Get","query":"MIN"}`)
	r.has(t, `"messages":[{"id":"{{x}}"}]`, `"timeout_seconds":3`, `"total":1`)
	r.hasNot(t, "literal-tok")
	if r := call(ctx, cs, "list_saved", `{"method":"t.S/Other"}`); r.v["total"] != 0.0 {
		t.Error(r.text)
	}
	if len(e.got()) != 0 {
		t.Error("saving sent a call")
	}
}

func TestListFlows(t *testing.T) {
	e := newEnv(t, Options{})
	a := e.addFlow("Log in", loginFlow)
	b := e.addFlow("Log in", `{"steps":[]}`)
	cs := e.connect()
	ctx := context.Background()
	if r := call(ctx, cs, "list_flows", `{"flow":"Log in"}`); r.code != "ambiguous_flow" {
		t.Error(r.text)
	}
	r := call(ctx, cs, "list_flows", fmt.Sprintf(`{"flow":"Log in","id":%d}`, a))
	r.has(t, `"label":"Code from the mail"`, "if it fails with NOT_FOUND, go to step 2", `"variable":"device"`, `"saves":["access"]`)
	if r := call(ctx, cs, "run_flow", fmt.Sprintf(`{"flow":"Log in","id":%d}`, b)); r.code != "invalid_request" {
		t.Error(r.text)
	}
	if r := call(ctx, cs, "run_flow", `{"flow":"none"}`); r.code != "unknown_flow" {
		t.Error(r.text)
	}
}
