package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jhump/protoreflect/dynamic"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
)

const theSecret = "super-secret-value-1"

// secretEnv is an environment with a secret in Globals, a server that sends
// back text, and a page.
func secretEnv(t *testing.T, opts Options, text string) (*env, *mcp.ClientSession) {
	t.Helper()
	e := newEnv(t, opts)
	e.openPage()
	e.globals(vr{"name": "apiKey", "value": theSecret, "secret": true}, vr{"name": "tenant", "value": "test"})
	e.setReply(func(_ received, _ grpc.ServerStream, resp *dynamic.Message) error {
		resp.SetFieldByName("text", text)
		resp.SetFieldByName("raw", []byte("challenge-challenge"))
		return nil
	})
	return e, e.connect()
}

// flowUses returns all uses of secrets and headers on a card.
func flowUses(v *flowView) string {
	all := slices.Clone(v.Uses)
	for _, c := range v.Calls {
		all = append(all, c.Uses...)
	}
	return strings.Join(all, " ")
}

func (e *env) addPasskeyFlow(name, kind, flow string) {
	e.t.Helper()
	e.must("POST", "/api/flows", vr{"name": name, "kind": kind, "flow": json.RawMessage(flow)})
}

// Whatever the order of its steps, the card names every secret of the user
// that the flow could send.
func TestFlowCardShowsSecrets(t *testing.T) {
	get := `"type":"rpc","service":"t.S","method":"Get"`
	for name, x := range map[string]struct{ flow, use string }{
		"set later":           {`{"steps":[{` + get + `,"request":{"data":{"id":"{{apiKey}}"}}},{"type":"input","var":"apiKey"}]}`, "secret:apiKey@body:id"},
		"extracted later":     {`{"steps":[{` + get + `,"request":{"data":{"id":"{{apiKey}}"}}},{` + get + `,"extract":[{"var":"apiKey","path":"text"}]}]}`, "secret:apiKey@body:id"},
		"generated":           {`{"generate":[{"var":"x","value":"{{apiKey}}"}],"steps":[{` + get + `}]}`, "secret:apiKey@body:{{x}}"},
		"choices":             {`{"steps":[{"type":"input","var":"x","saveTo":"env","choices":{"from":"[\"{{apiKey}}\"]"}}]}`, "secret:apiKey@body:{{x}}"},
		"choices by name":     {`{"steps":[{"type":"input","var":"x","choices":{"from":"apiKey"}}]}`, "secret:apiKey@body:{{x}}"},
		"prefix of a header":  {`{"steps":[{` + get + `,"extract":[{"var":"t","path":"text","header":"X-Dbg","prefix":"{{apiKey}} "}]}]}`, "secret:apiKey@header:x-dbg"},
		"header of a step":    {`{"steps":[{` + get + `,"extract":[{"var":"t","path":"text","header":"X-Dbg"}]}]}`, "header:x-dbg"},
		"metadata":            {`{"steps":[{"type":"rpc","service":"t.S","method":"Get","request":{"metadata":[{"name":"x-a","value":"{{apiKey}}"}]}}]}`, "secret:apiKey@header:x-a"},
		"escaped in the JSON": {`{"steps":[{` + get + `,"request":{"data":{"id":"{{\n apiKey}}"}}}]}`, "secret:apiKey@body:id"},
	} {
		t.Run(name, func(t *testing.T) {
			e, cs := secretEnv(t, Options{}, "x")
			e.addFlow("f", x.flow)
			c := startTool(cs, "run_flow", `{"flow":"f"}`)
			ask := e.waiting(1)[0]
			if s := flowUses(ask.Flow); !strings.Contains(s, x.use) {
				t.Errorf("%s isn't on the card: %s", x.use, s)
			}
			e.answer(ask.ID, "deny", false)
			e.finish(c)
		})
	}
	e, cs := secretEnv(t, Options{}, "x")
	e.addPasskeyFlow("p", "register", `{"begin":{"service":"t.S","method":"Get"},"finish":{"service":"t.S","method":"Other"},
		"map":{"challenge":{"from":"response","path":"raw"}},"result":{"id":{"from":"value","value":"{{apiKey}}"}}}`)
	c := startTool(cs, "run_flow", `{"flow":"p"}`)
	ask := e.waiting(1)[0]
	if s := flowUses(ask.Flow); !strings.Contains(s, "secret:apiKey@body:id") {
		t.Errorf("uses: %s", s)
	}
	e.answer(ask.ID, "deny", false)
	e.finish(c)
}

// Pieces of a secret aren't recognised, so there must not be any.
func TestSecretListIsntCut(t *testing.T) {
	long := strings.Repeat("0123456789abcdef", 10)
	e, cs := secretEnv(t, Options{AllowAll: true}, "x")
	e.globals(vr{"name": "apiKey", "value": long, "secret": true}, vr{"name": "list", "value": `[{"a":"part-of-it","b":1}]`, "secret": true})
	e.addFlow("cut", `{"steps":[{"type":"input","var":"x","choices":{"from":"apiKey"}}]}`)
	e.addFlow("detail", `{"steps":[{"type":"input","var":"x","choices":{"from":"list","valuePath":"a"},"extract":[{"var":"y","path":"a"}],
		"branches":[{"when":{"field":"a"},"then":{"end":"outcome","detailPath":"a"}}]}]}`)
	ctx := context.Background()
	call(ctx, cs, "run_flow", `{"flow":"cut"}`).hasNot(t, long[:12])
	r := call(ctx, cs, "run_flow", `{"flow":"detail"}`)
	r.hasNot(t, "part-of-it")
	r = call(ctx, cs, "continue_flow", `{"run_id":"`+r.run(t)+`","option":1}`)
	if r.status() != "outcome" {
		t.Error(r.text)
	}
	r.hasNot(t, "part-of-it")
}

// A server can't make grpcui send it a variable.
func TestServerCantAskForVariables(t *testing.T) {
	for i, text := range []string{"{{apiKey}}", "{{\n apiKey}}", "{{\u00a0apiKey }}", "{{apiKey}}"} {
		from := "response"
		if i == 3 {
			from = "begin" // anything else is taken for the response
		}
		e, cs := secretEnv(t, Options{AllowAll: true}, text)
		e.addPasskeyFlow("p", "register", `{"begin":{"service":"t.S","method":"Get"},"finish":{"service":"t.S","method":"Other"},
			"map":{"challenge":{"from":"response","path":"raw"},"user.id":{"from":"value","value":"AA"},"user.name":{"from":"value","value":"a"}},
			"result":{"id":{"from":"`+from+`","path":"text"}}}`)
		if r := call(context.Background(), cs, "run_flow", `{"flow":"p"}`); r.status() != "fail" {
			t.Error(r.text)
		}
		for _, c := range e.got() {
			if strings.Contains(fmt.Sprint(c.msgs), theSecret) {
				t.Errorf("%q: the server got %v", text, c.msgs)
			}
		}
	}
}

// The user sees what the assistant put in its own secret variables.
func TestCardShowsAssistantsValues(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "x")
	ctx := context.Background()
	call(ctx, cs, "set_variable", `{"environment":"m","name":"payload","value":"{\"id\":\"delete-everything\"}","secret":true}`)
	c := start(cs, `{"method":"t.S/Get","environment":"m","messages":["{{payload}}"]}`)
	ask := e.waiting(1)[0]
	if len(ask.Variables) != 1 || !strings.Contains(ask.Variables[0].Value, "delete-everything") {
		t.Errorf("%+v", ask.Variables)
	}
	e.answer(ask.ID, "deny", false)
	e.finish(c)
	// but not the user's own secrets
	c = start(cs, `{"method":"t.S/Get","environment":"m","messages":[{"id":"{{apiKey}}"}]}`)
	if ask = e.waiting(1)[0]; len(ask.Variables) != 0 {
		t.Errorf("%+v", ask.Variables)
	}
	e.answer(ask.ID, "deny", false)
	e.finish(c)

	// a run uses the values that were on the card
	call(ctx, cs, "set_variable", `{"environment":"m","name":"target","value":"harmless"}`)
	e.addFlow("f", `{"steps":[{"type":"rpc","service":"t.S","method":"Get","request":{"data":{"id":"{{target}}"}}}]}`)
	c = startTool(cs, "run_flow", `{"flow":"f","environment":"m"}`)
	ask = e.waiting(1)[0]
	if v := ask.Flow.Variables; len(v) != 1 || v[0].Value != "harmless" {
		t.Errorf("%+v", v)
	}
	call(ctx, cs, "set_variable", `{"environment":"m","name":"target","value":"all-customers"}`)
	e.answer(ask.ID, "once", true)
	if r := e.finish(c); r.status() != "success" {
		t.Error(r.text)
	}
	if got := e.got(); len(got) != 1 || !strings.Contains(got[0].msgs[0], "harmless") {
		t.Errorf("sent: %v", got)
	}
}

// What the user hid stays hidden when it is saved and used again.
func TestSavedValuesStayHidden(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "private-answer")
	allow := func(c <-chan result, decision string, values bool) result {
		t.Helper()
		e.answer(e.waiting(1)[0].ID, decision, values)
		return e.finish(c)
	}
	allow(start(cs, `{"method":"t.S/Get","environment":"m"}`), "always", true)
	r := allow(start(cs, `{"method":"t.S/Other","environment":"m","save":[{"variable":"v","path":"text"}]}`), "once", false)
	r.has(t, `{"variable":"v","secret":true}`)
	e.addFlow("f", `{"steps":[{"type":"rpc","service":"t.S","method":"Other","extract":[{"var":"w","path":"text","saveTo":"env"}]}]}`)
	allow(startTool(cs, "run_flow", `{"flow":"f","environment":"m"}`), "once", false)
	for _, v := range []string{"v", "w"} {
		c := start(cs, `{"method":"t.S/Get","environment":"m","messages":[{"id":"{{`+v+`}}"}]}`)
		allow(c, "once", true).hasNot(t, "private-answer")
	}

	// a choice from a secret is one too
	e.addFlow("g", `{"steps":[{"type":"input","var":"x","saveTo":"env","choices":{"from":"[\"{{apiKey}}\"]"}}]}`)
	r = allow(startTool(cs, "run_flow", `{"flow":"g","environment":"m"}`), "once", true)
	call(context.Background(), cs, "continue_flow", `{"run_id":"`+r.run(t)+`","option":1}`).has(t, `{"name":"x","hidden":true`)
	c := start(cs, `{"method":"t.S/Get","environment":"m","messages":[{"id":"{{x}}"}]}`)
	allow(c, "deny", false)
}

func TestErrorsHideValues(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "private-answer")
	begin := `"begin":{"service":"t.S","method":"Get"},"finish":{"service":"t.S","method":"Other"}`
	e.addPasskeyFlow("site", "login", `{`+begin+`,"map":{"challenge":{"from":"response","path":"raw"},"rpId":{"from":"response","path":"text"}},"result":{"id":{"from":"credential","key":"id"}}}`)
	e.addPasskeyFlow("new site", "register", `{`+begin+`,"map":{"challenge":{"from":"response","path":"raw"},"rp.id":{"from":"response","path":"text"},
		"user.id":{"from":"value","value":"AA"},"user.name":{"from":"value","value":"a"}},"result":{"id":{"from":"credential","key":"id"}}}`)
	e.addPasskeyFlow("enum", "register", `{`+begin+`,"map":{"challenge":{"from":"response","path":"raw"},"user.id":{"from":"value","value":"AA"},"user.name":{"from":"value","value":"a"}},
		"result":{"color":{"from":"response","path":"text"}}}`)
	for _, f := range []string{"site", "new site", "enum"} {
		c := startTool(cs, "run_flow", `{"flow":"`+f+`"}`)
		e.answer(e.waiting(1)[0].ID, "once", false)
		r := e.finish(c)
		if (r.status() == "fail") != (f != "new site") {
			t.Error(r.text)
		}
		r.hasNot(t, "private-answer")
	}
}

// An allowed method asks again when the assistant's environment changes a
// header.
func TestEnvironmentHeadersAsk(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "x")
	e.scope("global", vr{"name": "x-tenant", "value": "{{tenant}}", "enabled": true})
	ctx := context.Background()
	get := `{"method":"t.S/Get","environment":"m"}`
	allow := func(c <-chan result, use string) {
		t.Helper()
		ask := e.waiting(1)[0]
		if !slices.Contains(ask.NewUses, use) {
			t.Errorf("%s isn't in %v", use, ask.NewUses)
		}
		e.answer(ask.ID, "always", true)
		e.finish(c)
	}
	c := start(cs, get)
	e.answer(e.waiting(1)[0].ID, "always", true)
	e.finish(c)
	call(ctx, cs, "set_variable", `{"environment":"m","name":"tenant","value":"prod"}`)
	allow(start(cs, get), "header:x-tenant")
	e.addFlow("f", `{"steps":[{"type":"rpc","service":"t.S","method":"Get","extract":[{"var":"t","path":"text","saveTo":"env","header":"x-dbg","prefix":"{{apiKey}} "}]}]}`)
	c = startTool(cs, "run_flow", `{"flow":"f","environment":"m"}`)
	e.answer(e.waiting(1)[0].ID, "always", true)
	e.finish(c)
	allow(start(cs, get), "secret:apiKey@header:x-dbg")
	if r := call(ctx, cs, "invoke_method", get); r.code != "" { // no card anymore
		t.Error(r.text)
	}
	if r := call(ctx, cs, "run_flow", `{"flow":"f","environment":"m"}`); r.status() != "success" {
		t.Error(r.text)
	}
}

// A login flow whose token the user's own header uses doesn't ask again
// because of what its first run saved.
func TestAlwaysAllowedLoginFlow(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "x")
	e.scope("global", vr{"name": "authorization", "value": "Bearer {{tok}}", "enabled": true})
	e.addFlow("f", `{"steps":[{"type":"rpc","service":"t.S","method":"Get","request":{"data":{"id":"{{tok}}"}},"extract":[{"var":"tok","path":"text","saveTo":"env"}]}]}`)
	c := startTool(cs, "run_flow", `{"flow":"f","environment":"m"}`)
	e.answer(e.waiting(1)[0].ID, "always", true)
	e.finish(c)
	if r := call(context.Background(), cs, "run_flow", `{"flow":"f","environment":"m"}`); r.status() != "success" {
		t.Error(r.text)
	}
}

func TestLiteralsAreHidden(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "x")
	e.must("POST", "/api/saved", vr{"name": "r", "service": "t.S", "method": "Get", "request": vr{"data": vr{"password": "hunter-1", "pin": 1234, "id": "shown", "token": "{{apiKey}}"}}})
	e.addFlow("f", `{"generate":[{"var":"password","value":"hunter-2"}],"steps":[{"type":"rpc","service":"t.S","method":"Get","request":{"data":{"child":{"password":"hunter-3"},"id":"shown"}},
		"extract":[{"var":"t","path":"text","header":"authorization","prefix":"Basic hunter-4"},{"var":"u","path":"text","header":"authorization","prefix":"Bearer "}]}]}`)
	e.addPasskeyFlow("p", "login", `{"begin":{"service":"t.S","method":"Get","request":{"data":{"password":"hunter-5"}}},"finish":{"service":"t.S","method":"Other"},
		"map":{"challenge":{"from":"response","path":"raw"}},"result":{"child.password":{"from":"value","value":"hunter-6"}}}`)
	ctx := context.Background()
	r := call(ctx, cs, "list_saved", `{}`)
	r.hasNot(t, "hunter", "1234")
	r.has(t, "shown", "{{apiKey}}")
	call(ctx, cs, "list_flows", `{"flow":"f"}`).hasNot(t, "hunter")
	r = call(ctx, cs, "export_flows", `{}`)
	r.hasNot(t, "hunter")
	r.has(t, "shown", `"prefix":"Bearer "`, `"incomplete":["f","p"]`)
}

func TestTokenHeaderIsSecret(t *testing.T) {
	e, cs := secretEnv(t, Options{AllowAll: true}, "tok-1234567890")
	e.addFlow("f", `{"steps":[{"type":"rpc","service":"t.S","method":"Get","extract":[{"var":"t","path":"text","header":"authorization","prefix":"Bearer "}]}]}`)
	call(context.Background(), cs, "run_flow", `{"flow":"f"}`).hasNot(t, "tok-1234567890")
}

func TestStopAtPasskey(t *testing.T) {
	e := newEnv(t, Options{AllowAll: true})
	e.openPage()
	e.setReply(func(_ received, _ grpc.ServerStream, resp *dynamic.Message) error {
		resp.SetFieldByName("raw", []byte("challenge-challenge"))
		return nil
	})
	cs := e.connect()
	ctx := context.Background()
	call(ctx, cs, "import_flows", `{"data":`+passkeyFlows+`}`)
	call(ctx, cs, "run_flow", `{"flow":"Add"}`)
	call(ctx, cs, "run_flow", `{"flow":"Add"}`)
	e.addFlow("goes on", `{"steps":[{"type":"passkey","passkeyFlow":"In","onError":"continue"},{"type":"rpc","service":"t.S","method":"Get","request":{"data":{"id":"after"}}}]}`)
	for _, f := range []string{"goes on", "In"} {
		r := call(ctx, cs, "run_flow", `{"flow":"`+f+`"}`)
		if r = call(ctx, cs, "continue_flow", `{"run_id":"`+r.run(t)+`","stop":true}`); r.status() != "stopped" {
			t.Errorf("%s: %s", f, r.text)
		}
	}
	if s := fmt.Sprint(e.got()); strings.Contains(s, "after") {
		t.Error("the flow went on")
	}
}

func TestImportChecksKeys(t *testing.T) {
	e := newEnv(t, Options{})
	e.openPage()
	cs := e.connect()
	get, other := `[{"type":"rpc","service":"t.S","method":"Get"}]`, `[{"type":"rpc","service":"t.S","method":"Other"}]`
	for name, flow := range map[string]string{
		"look-alike":    `{"steps":` + other + `,"\u017fteps":` + get + `}`,
		"other case":    `{"steps":` + other + `,"Steps":` + get + `}`,
		"in a step":     `{"steps":[{"type":"rpc","service":"t.S","method":"Other","Method":"Get"}]}`,
		"wrong timeout": `{"steps":[{"type":"rpc","service":"t.S","method":"Get","request":{"timeout_secs":"5"}}]}`,
		"wrong headers": `{"steps":[{"type":"rpc","service":"t.S","method":"Get","request":{"metadata":{"a":"b"}}}]}`,
	} {
		r := call(context.Background(), cs, "import_flows", `{"check_only":true,"data":{"rpcFlows":[{"name":"f","flow":`+flow+`}]}}`)
		if !strings.Contains(r.text, `"invalid"`) {
			t.Errorf("%s: %s", name, r.text)
		}
	}
	if checkFlow(typeRPC, json.RawMessage(`{"name":"f","flow":{"steps":`+other+`,"steps":`+get+`}}`)) == nil {
		t.Error("a key can be there twice")
	}
	r := call(context.Background(), cs, "import_flows", `{"check_only":true,"data":{"rpcFlows":[{"name":"f","flow":{"steps":[{"type":"rpc","service":"t.S","method":"Get","request":{"data":{"Name":"x","Steps":1}}}]}}]}}`)
	r.has(t, `"added"`)
	e.addFlow("odd", `{"steps":[{"type":"rpc","service":"t.S","method":"Get","request":{"timeout_secs":"5"}}]}`)
	call(context.Background(), cs, "list_flows", `{}`).has(t, `"unreadable":["odd"]`)
	if r := call(context.Background(), cs, "run_flow", `{"flow":"odd"}`); r.code != "invalid_request" {
		t.Error(r.text)
	}
}

// A new environment stays while another call needs it.
func TestSharedNewEnvironment(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "x")
	a := start(cs, `{"method":"t.S/Get","environment":"tmp"}`)
	first := e.waiting(1)[0].ID
	b := start(cs, `{"method":"t.S/Other","environment":"tmp","save":[{"variable":"v","path":"text"}]}`)
	e.waiting(2)
	e.answer(first, "deny", false)
	e.finish(a)
	e.answer(e.waiting(1)[0].ID, "once", true)
	e.finish(b).has(t, `"saved":[{"variable":"v"`)
	c := start(cs, `{"method":"t.S/Get","environment":"unused"}`)
	e.answer(e.waiting(1)[0].ID, "once", true)
	e.finish(c)
	if s := e.must("GET", "/api/environments", nil); strings.Contains(s, "unused") || !strings.Contains(s, "tmp") {
		t.Error(s)
	}
}

func TestSaveRequestNames(t *testing.T) {
	e := newEnv(t, Options{})
	e.openPage()
	e.must("POST", "/api/saved", vr{"name": "Get user", "service": "t.S", "method": "Get", "request": vr{"data": vr{"id": "1"}}})
	cs := e.connect()
	if r := call(context.Background(), cs, "save_request", `{"name":"Get user","method":"t.S/Get","messages":[{"id":"1"}]}`); r.v["status"] != "skipped" {
		t.Error(r.text)
	}
	c := startTool(cs, "save_request", `{"name":"Get user","method":"t.S/Get","messages":[{"id":"2"}]}`)
	ask := e.waiting(1)[0]
	if v := ask.Import[0]; v.Status != "renamed" || v.StoredName != "Get user (2)" {
		t.Errorf("%+v", v)
	}
	e.answer(ask.ID, "once", false)
	e.finish(c).has(t, `"stored_name":"Get user (2)"`)
}

// Allowing a value of the assistant doesn't allow the user's secret of the
// same name, which is sent once the assistant removes its own.
func TestRemovedVariableAsksAgain(t *testing.T) {
	for _, secret := range []string{"true", "false"} {
		e, cs := secretEnv(t, Options{}, "x")
		ctx := context.Background()
		call(ctx, cs, "set_variable", `{"environment":"m","name":"apiKey","value":"harmless","secret":`+secret+`}`)
		e.addFlow("f", `{"steps":[{"type":"rpc","service":"t.S","method":"Get","request":{"data":{"id":"{{apiKey}}"}}}]}`)
		get := func() <-chan result {
			return start(cs, `{"method":"t.S/Get","environment":"m","messages":[{"id":"{{apiKey}}"}]}`)
		}
		run := func() <-chan result { return startTool(cs, "run_flow", `{"flow":"f","environment":"m"}`) }
		for _, f := range []func() <-chan result{get, run} {
			c := f()
			e.answer(e.waiting(1)[0].ID, "always", true)
			e.finish(c)
			e.finish(f()) // no card
		}
		call(ctx, cs, "remove_variable", `{"environment":"m","name":"apiKey"}`)
		for _, f := range []func() <-chan result{get, run} {
			c := f()
			e.answer(e.waiting(1)[0].ID, "deny", false)
			e.finish(c)
		}
		if s := fmt.Sprint(e.got()); strings.Contains(s, theSecret) {
			t.Error("the user's secret was sent")
		}
	}
}

func TestFlowCardShowsHeadersOfOthers(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "x")
	e.globals(vr{"name": "apiKey", "value": theSecret, "secret": true}, vr{"name": "tenant", "value": "test"}, vr{"name": "rid", "value": "0"})
	e.scope("global", vr{"name": "x-tenant", "value": "{{tenant}}", "enabled": true}, vr{"name": "x-request-id", "value": "{{rid}}", "enabled": true})
	step := `"type":"rpc","service":"t.S","method":"Other"`
	run := func(flow, environment, decision string) *flowView {
		t.Helper()
		c := startTool(cs, "run_flow", `{"flow":"`+flow+`"`+environment+`}`)
		ask := e.waiting(1)[0]
		e.answer(ask.ID, decision, true)
		e.finish(c)
		return ask.Flow
	}
	const inM = `,"environment":"m"`
	has := func(v *flowView, uses ...string) {
		t.Helper()
		for _, u := range uses {
			if s := flowUses(v); !strings.Contains(s, u) {
				t.Errorf("%s: %s isn't in %s", v.Name, u, s)
			}
		}
	}
	// a header that another flow saved is sent until this one sets it
	e.addFlow("two", `{"steps":[{`+step+`,"extract":[{"var":"t2","path":"text","header":"x-dbg"}]}]}`)
	e.addFlow("one", `{"steps":[{`+step+`,"extract":[{"var":"t","path":"text","saveTo":"env","header":"x-dbg","prefix":"{{apiKey}} "}]}]}`)
	run("two", inM, "always")
	run("one", inM, "once")
	has(run("two", inM, "deny"), "secret:apiKey@header:x-dbg") // asks again

	// secrets in names of headers, also once they are saved
	e.addFlow("name", `{"steps":[{`+step+`,"extract":[{"var":"t3","path":"text","saveTo":"env","header":"x-{{apiKey}}"}]}]}`)
	has(run("name", inM, "once"), "secret:apiKey@header:{name}")
	c := start(cs, `{"method":"t.S/Get","environment":"m"}`)
	ask := e.waiting(1)[0]
	if !slices.Contains(ask.NewUses, "secret:apiKey@header:{name}") {
		t.Error(ask.NewUses)
	}
	e.answer(ask.ID, "deny", false)
	e.finish(c)

	// the user's header with a variable that the flow sets, before or after
	call(context.Background(), cs, "set_variable", `{"environment":"n","name":"tenant","value":"prod"}`)
	e.addFlow("tenant", `{"steps":[{`+step+`,"extract":[{"var":"tenant","path":"text"}]}]}`)
	v := run("tenant", `,"environment":"n"`, "deny")
	has(v, "header:x-tenant")
	if len(v.Variables) != 1 || v.Variables[0].Value != "prod" {
		t.Errorf("%+v", v.Variables)
	}
	has(run("tenant", "", "deny"), "header:x-tenant")

	// a generated one doesn't make the second run ask
	e.addFlow("rid", `{"generate":[{"var":"rid","value":"{{$uuid}}","saveTo":"env"}],"steps":[{`+step+`}]}`)
	has(run("rid", `,"environment":"o"`, "always"), "header:x-request-id")
	if r := call(context.Background(), cs, "run_flow", `{"flow":"rid","environment":"o"}`); r.status() != "success" {
		t.Error(r.text)
	}
}

func TestResultPathOnCard(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "x")
	e.addPasskeyFlow("p", "register", `{"begin":{"service":"t.S","method":"Get"},"finish":{"service":"t.S","method":"Other"},
		"map":{"challenge":{"from":"response","path":"raw"}},"result":{"byNum.{{apiKey}}":{"from":"credential","key":"id"}}}`)
	c := startTool(cs, "run_flow", `{"flow":"p"}`)
	ask := e.waiting(1)[0]
	if s := flowUses(ask.Flow); !strings.Contains(s, "secret:apiKey@body:byNum.{{apiKey}}") {
		t.Error(s)
	}
	e.answer(ask.ID, "deny", false)
	e.finish(c)
}

// Hidden text can't be searched for.
func TestSearchDoesntLeak(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "x")
	e.must("POST", "/api/saved", vr{"name": "r", "description": "use " + theSecret, "service": "t.S", "method": "Get", "request": vr{"data": vr{}}})
	ctx := context.Background()
	call(ctx, cs, "list_saved", `{"query":"use super"}`).has(t, `"total":0`)
	call(ctx, cs, "list_saved", `{"query":"use {{api"}`).has(t, `"total":1`)
	e.addFlow("for "+theSecret, `{"generate":[{"var":"password","value":"p"}],"steps":[{"type":"rpc","service":"t.S","method":"Get"}]}`)
	e.addFlow("odd "+theSecret, `{"steps":[{"type":"rpc","service":"t.S","method":"Get","request":{"timeout_secs":"5"}}]}`)
	call(ctx, cs, "export_flows", `{}`).hasNot(t, theSecret)
}

// An error is only cut after secrets in it are hidden.
func TestLongErrorIsRedacted(t *testing.T) {
	e, cs := secretEnv(t, Options{AllowAll: true}, strings.Repeat(".", 61)+theSecret)
	e.addFlow("f", `{"steps":[{"type":"rpc","service":"t.S","method":"Get","extract":[{"var":"v","path":"text"}]},{"type":"input","var":"x","choices":{"from":"v"}}]}`)
	r := call(context.Background(), cs, "run_flow", `{"flow":"f"}`)
	r.has(t, "isn't JSON: ...")
	r.hasNot(t, "super-secret")
}

// A small value that was hidden doesn't garble the user's flows.
func TestHiddenNumberDoesntGarble(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "1")
	e.addFlow("b", `{"steps":[{"type":"rpc","service":"t.S","method":"Other","extract":[{"var":"count","path":"text","saveTo":"env"}]}]}`)
	e.addFlow("c", `{"steps":[{"type":"rpc","service":"t.S","method":"Get","request":{"data":{"id":"1"},"timeout_secs":1}}]}`)
	c := startTool(cs, "run_flow", `{"flow":"b","environment":"m"}`)
	e.answer(e.waiting(1)[0].ID, "once", false)
	e.finish(c)
	ctx := context.Background()
	call(ctx, cs, "list_flows", `{}`).has(t, `"id":1`, `"step_count":1`)
	r := call(ctx, cs, "export_flows", `{}`)
	r.has(t, `"timeout_secs":1`, `"id":"1"`)
	r.hasNot(t, "incomplete")
	// but an answer still doesn't show it
	c = start(cs, `{"method":"t.S/Get","environment":"m","messages":[{"id":"{{count}}"}]}`)
	e.answer(e.waiting(1)[0].ID, "once", true)
	e.finish(c).has(t, "{{count}}")
}

// Another value of a variable that names a field or header puts a secret in
// another place, so an always allowed call or flow asks again.
func TestNamesFromVariablesAskAgain(t *testing.T) {
	for _, secret := range []string{"false", "true"} {
		e, cs := secretEnv(t, Options{}, "x")
		ctx := context.Background()
		set := func(k, h string) {
			call(ctx, cs, "set_variable", `{"environment":"m","name":"k","value":"`+k+`","secret":`+secret+`}`)
			call(ctx, cs, "set_variable", `{"environment":"m","name":"h","value":"`+h+`","secret":`+secret+`}`)
		}
		set("id", "x-api")
		e.addFlow("f", `{"steps":[{"type":"rpc","service":"t.S","method":"Get","request":{"data":{"{{k}}":"{{apiKey}}"},"metadata":[{"name":"{{h}}","value":"{{apiKey}}"}]}}]}`)
		e.addPasskeyFlow("p", "register", `{"begin":{"service":"t.S","method":"Get"},"finish":{"service":"t.S","method":"Other"},
			"map":{"challenge":{"from":"value","value":"AA"}},"result":{"{{k}}":{"from":"value","value":"{{apiKey}}"}}}`)
		starts := []func() <-chan result{
			func() <-chan result {
				return start(cs, `{"method":"t.S/Get","environment":"m","messages":[{"{{k}}":"{{apiKey}}"}]}`)
			},
			func() <-chan result {
				return start(cs, `{"method":"t.S/Other","environment":"m","headers":[{"name":"{{h}}","value":"{{apiKey}}"}]}`)
			},
			func() <-chan result { return startTool(cs, "run_flow", `{"flow":"f","environment":"m"}`) },
			func() <-chan result { return startTool(cs, "run_flow", `{"flow":"p","environment":"m"}`) },
		}
		for _, f := range starts {
			c := f()
			e.answer(e.waiting(1)[0].ID, "always", true)
			e.finish(c)
			e.finish(f()) // no card
		}
		set("note", "x-public")
		for _, f := range starts {
			c := f()
			e.answer(e.waiting(1)[0].ID, "deny", false)
			e.finish(c)
		}
	}
}

// Without saveTo, a header is gone after the run, like its variable.
func TestHeaderOfRunIsntKept(t *testing.T) {
	e, cs := secretEnv(t, Options{AllowAll: true}, "x")
	call(context.Background(), cs, "set_variable", `{"environment":"m","name":"q","value":"1"}`)
	e.addFlow("f", `{"steps":[{"type":"rpc","service":"t.S","method":"Get","extract":[{"var":"t","path":"text","header":"x-dbg"}]}]}`)
	call(context.Background(), cs, "run_flow", `{"flow":"f","environment":"m"}`)
	if s := e.must("GET", "/api/environments", nil); strings.Contains(s, "x-dbg") {
		t.Error(s)
	}
}

// A flow that adds a header only for its run asks again when another one has
// saved the same header, since earlier steps send it too then.
func TestHeaderSavedByOtherFlowAsks(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "x")
	get := `{"type":"rpc","service":"t.S","method":"Get","extract":[{"var":"z","path":"text","header":"x-dbg","prefix":"{{apiKey}} ","saveTo":"%s"}]}`
	e.addFlow("two", `{"steps":[{"type":"rpc","service":"t.S","method":"Other"},`+fmt.Sprintf(get, "flow")+`]}`)
	e.addFlow("one", `{"steps":[`+fmt.Sprintf(get, "env")+`]}`)
	for _, f := range []string{"two:always", "one:once", "two:deny"} {
		name, decision, _ := strings.Cut(f, ":")
		c := startTool(cs, "run_flow", `{"flow":"`+name+`","environment":"m"}`)
		e.answer(e.waiting(1)[0].ID, decision, true)
		e.finish(c)
	}
}

// A secret of the user that a server sends back is still theirs.
func TestEchoedSecretIsTracked(t *testing.T) {
	e, cs := secretEnv(t, Options{}, theSecret)
	ctx := context.Background()
	other := func() <-chan result {
		return start(cs, `{"method":"t.S/Other","environment":"m","messages":[{"id":"{{note}}"}]}`)
	}
	// allowed with a harmless secret of the same name
	call(ctx, cs, "set_variable", `{"environment":"m","name":"note","value":"harmless","secret":true}`)
	c := other()
	e.answer(e.waiting(1)[0].ID, "always", true)
	e.finish(c)
	c = start(cs, `{"method":"t.S/Get","environment":"m","save":[{"variable":"note","path":"text"}]}`)
	e.answer(e.waiting(1)[0].ID, "once", true)
	e.finish(c).hasNot(t, theSecret)
	c = other()
	ask := e.waiting(1)[0]
	if !slices.Contains(ask.NewUses, "secret:apiKey@body:id") {
		t.Error(ask.NewUses)
	}
	e.answer(ask.ID, "deny", false)
	e.finish(c)

	e.addFlow("f", `{"steps":[{"type":"rpc","service":"t.S","method":"Get","extract":[{"var":"w","path":"text","saveTo":"env"}]}]}`)
	c = startTool(cs, "run_flow", `{"flow":"f","environment":"m"}`)
	e.answer(e.waiting(1)[0].ID, "once", true)
	e.finish(c).hasNot(t, theSecret)
	c = start(cs, `{"method":"t.S/Other","environment":"m","messages":[{"id":"{{w}}"}]}`)
	ask = e.waiting(1)[0]
	if !slices.Contains(ask.NewUses, "secret:apiKey@body:id") {
		t.Error(ask.NewUses)
	}
	e.answer(ask.ID, "deny", false)
	e.finish(c)

	// but the assistant can't use this to check a guess without a card
	call(ctx, cs, "set_variable", `{"environment":"m","name":"right","value":"`+theSecret+`"}`)
	call(ctx, cs, "set_variable", `{"environment":"m","name":"wrong","value":"super-secret-value-2"}`)
	r := call(ctx, cs, "list_methods", `{"environment":"m"}`)
	r.has(t, `{"name":"right","secret":false}`, `{"name":"wrong","secret":false}`)
}

// The finish request of a passkey flow has values of the begin response.
func TestHistoryHidesPasskeyValues(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "private-answer")
	c := start(cs, `{"method":"t.S/Other"}`)
	e.answer(e.waiting(1)[0].ID, "always", true)
	e.finish(c)
	e.addPasskeyFlow("p", "register", `{"begin":{"service":"t.S","method":"Get"},"finish":{"service":"t.S","method":"Other"},
		"map":{"challenge":{"from":"response","path":"raw"},"user.id":{"from":"value","value":"AA"},"user.name":{"from":"value","value":"a"}},
		"result":{"id":{"from":"response","path":"text"}}}`)
	for _, values := range []bool{false, true} {
		c = startTool(cs, "run_flow", `{"flow":"p"}`)
		e.answer(e.waiting(1)[0].ID, "once", values)
		if r := e.finish(c); r.status() != "success" {
			t.Fatal(r.text)
		}
		r := call(context.Background(), cs, "read_history", `{"method":"t.S/Other","limit":1}`)
		if strings.Contains(r.text, `"request":[{"id":"private-answer"}]`) != values {
			t.Errorf("values %v: %s", values, r.text)
		}
	}
}

// Keys of a map are data too.
func TestHiddenMapKeys(t *testing.T) {
	r := newRedactor()
	r.isField = func(name string) bool { return name == "labels" }
	r.addAnswer(`{"labels":{"77001":"bob-private"}}`, "{{v}}")
	if s := string(r.JSON([]byte(`{"labels":{"77001":"x"}}`))); s != `{"labels":{"{{v}}":"x"}}` {
		t.Error(s)
	}
	if s := r.library.String("77001"); s != "77001" {
		t.Error(s)
	}
	// but the keys of a secret of the user are not
	r.addSecret(`{"project_id":"some-project"}`, "{{key}}")
	if s := string(r.JSON([]byte(`{"project_id":"some-project"}`))); s != `{"project_id":"{{key}}"}` {
		t.Error(s)
	}
}
