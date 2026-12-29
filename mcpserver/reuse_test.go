package mcpserver

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/fullstorydev/grpcui/standalone"
	"github.com/fullstorydev/grpcui/storage"
	"github.com/jhump/protoreflect/desc"
	"github.com/jhump/protoreflect/dynamic"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/structpb"
)

// replies makes the server answer with these texts by method, or with the id
// or the header it was sent.
func (e *env) replies(texts map[string]string) {
	e.setReply(func(r received, _ grpc.ServerStream, resp *dynamic.Message) error {
		text, ok := texts[r.method[strings.LastIndex(r.method, "/")+1:]]
		if !ok && len(r.msgs) > 0 {
			if _, rest, ok := strings.Cut(r.msgs[0], `"id":"`); ok {
				text = strings.ReplaceAll(rest[:strings.LastIndex(rest, `"`)], `\"`, `"`)
			}
		}
		if h := r.md.Get("cookie"); len(h) > 0 {
			text = h[0]
		}
		resp.SetFieldByName("text", text)
		return nil
	})
}

// A hidden answer with a secret of the user in it stays hidden as a whole
// after a restart, and when the user stores that secret later.
func TestHiddenAnswerAfterRestart(t *testing.T) {
	assistants := storage.Environment{ID: 2, Name: "m", Source: storage.SourceAssistant, Vars: []storage.Variable{
		{Name: "v", Value: "user=ann key=" + theSecret, Enabled: true, Secret: true},
		{Name: "guess", Value: "only: " + theSecret, Enabled: true, Secret: true, Origin: storage.OriginAssistant}}}
	globals := storage.Environment{ID: 1, Vars: []storage.Variable{{Name: "apiKey", Value: theSecret, Enabled: true, Secret: true}}}
	p := &preparer{redact: newRedactor()}
	later := &storage.CallContext{Globals: storage.Environment{ID: 1}, Environments: []storage.Environment{assistants}}
	p.newSnapshot(later)
	p.newSnapshot(&storage.CallContext{Globals: globals, Environments: []storage.Environment{assistants}})
	if s := p.redact.String("user=ann key=" + theSecret); s != "{{v}}" {
		t.Error(s)
	}
	// what the assistant made up doesn't show whether it is right
	if s := p.redact.String("only: " + theSecret); s != "only: {{apiKey}}" {
		t.Error(s)
	}
}

// All of a credential header is hidden, also what is written next to a secret
// variable.
func TestMixedHeaderIsHidden(t *testing.T) {
	e, cs := secretEnv(t, Options{AllowAll: true}, "")
	e.replies(nil)
	e.scope("global", vr{"name": "cookie", "value": "session=literal-998877; csrf={{apiKey}}", "enabled": true})
	ctx := context.Background()
	call(ctx, cs, "invoke_method", `{"method":"t.S/Get"}`).hasNot(t, "literal-998877", theSecret)
}

// Also if the assistant has a variable that the header uses.
func TestMixedHeaderWithOwnVariable(t *testing.T) {
	e, cs := secretEnv(t, Options{AllowAll: true}, "")
	e.replies(nil)
	ctx := context.Background()
	e.scope("global", vr{"name": "cookie", "value": "session=literal-998877; csrf={{apiKey}}; t={{tenant}}", "enabled": true})
	call(ctx, cs, "set_variable", `{"environment":"m","name":"tenant","value":"zz"}`)
	call(ctx, cs, "invoke_method", `{"method":"t.S/Get","environment":"m"}`).hasNot(t, "literal-998877", theSecret)
}

func TestHiddenValueInOwnList(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "")
	e.replies(map[string]string{"Other": "private-answer"})
	allow := func(c <-chan result, values bool) result {
		t.Helper()
		e.answer(e.waiting(1)[0].ID, "once", values)
		return e.finish(c)
	}
	allow(start(cs, `{"method":"t.S/Other","environment":"m","save":[{"variable":"v","path":"text"}]}`), false)
	allow(start(cs, `{"method":"t.S/Get","environment":"m","messages":[{"id":"[\"{{v}}\"]"}],"save":[{"variable":"w","path":"text"}]}`), true)
	e.addFlow("f", `{"steps":[{"type":"input","var":"z","choices":{"from":"w"}}]}`)
	allow(startTool(cs, "run_flow", `{"flow":"f","environment":"m"}`), true).hasNot(t, "private-answer")
}

func TestMixedListStaysMixed(t *testing.T) {
	e, cs := secretEnv(t, Options{AllowAll: true}, theSecret)
	e.addFlow("f", `{"steps":[{"type":"rpc","service":"t.S","method":"Get","extract":[{"var":"x","path":"text"}]},{"type":"input","var":"q"},
		{"type":"input","var":"y","choices":{"from":"[[\"{{x}}\",\"{{q}}\"]]"}},{"type":"input","var":"z","choices":{"from":"y"}}]}`)
	ctx := context.Background()
	r := call(ctx, cs, "run_flow", `{"flow":"f"}`)
	for _, answer := range []string{`"value":"hi"`, `"option":1`, `"option":1`} {
		r = call(ctx, cs, "continue_flow", `{"run_id":"`+r.run(t)+`",`+answer+`}`)
		r.hasNot(t, theSecret)
	}
	if r.status() != "success" {
		t.Error(r.text)
	}
}

func TestReplaceWithTwoOfOneName(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "")
	flow := `{"steps":[{"type":"rpc","service":"t.S","method":"Get","request":{"data":{"password":"%s"}}}]}`
	e.addFlow("login", fmt.Sprintf(flow, theSecret))
	e.addFlow("login", fmt.Sprintf(flow, "another"))
	var got []string
	for _, guess := range []string{theSecret, wrongGuess} {
		got = append(got, call(context.Background(), cs, "import_flows",
			`{"check_only":true,"replace":true,"data":{"rpcFlows":[{"name":"login","flow":`+fmt.Sprintf(flow, guess)+`}]}}`).text)
	}
	same(t, got[0], got[1])
}

// Secrets that the assistant adds while a run waits don't change what the run
// has already shown.
func TestWaitingRunShowsTheSame(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "")
	e.replies(map[string]string{"Other": "pin is 77"})
	c := start(cs, `{"method":"t.S/Other","environment":"m","save":[{"variable":"v","path":"text"}]}`)
	e.answer(e.waiting(1)[0].ID, "once", false)
	e.finish(c)
	e.addFlow("f", `{"steps":[{"type":"rpc","service":"t.S","method":"Get","request":{"data":{"id":"marker {{v}}"}},"extract":[{"var":"x","path":"text"}]},
		{"id":"q","type":"input","var":"q","branches":[{"when":{"field":"value"},"then":{"goto":"q"}}]}]}`)
	c = startTool(cs, "run_flow", `{"flow":"f","environment":"m"}`)
	e.answer(e.waiting(1)[0].ID, "once", true)
	r := e.finish(c)
	r.has(t, `"value":"marker {{v}}"`)
	ctx := context.Background()
	call(ctx, cs, "set_variable", `{"environment":"n","name":"g","value":"marker p","secret":true}`)
	call(ctx, cs, "continue_flow", `{"run_id":"`+r.run(t)+`","value":"a"}`).has(t, `"value":"marker {{v}}"`)
}

// A secret variable of the assistant says nothing about one of the user with
// the same name.
func TestSameNameAsAssistants(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "x")
	e.globals(vr{"name": "customer", "value": "1"})
	e.addFlow("f", `{"steps":[{"type":"rpc","service":"t.S","method":"Get","request":{"data":{"id":"1"},"timeout_secs":1}}]}`)
	get := func() <-chan result { return start(cs, `{"method":"t.S/Get","messages":[{"id":"{{customer}}"}]}`) }
	c := get()
	e.answer(e.waiting(1)[0].ID, "always", true)
	e.finish(c)
	call(context.Background(), cs, "set_variable", `{"environment":"m","name":"customer","value":"7","secret":true}`)
	e.finish(get()) // no card
	call(context.Background(), cs, "export_flows", `{}`).has(t, `"timeout_secs":1`, `"id":"1"`)
}

// Values that were hidden in one run can be shown in the next, and don't
// disappear from other answers.
func TestHiddenRunIsForgotten(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "Amsterdam")
	e.addFlow("f", `{"steps":[{"type":"rpc","service":"t.S","method":"Get","extract":[{"var":"city","path":"text"}]},
		{"type":"rpc","service":"t.S","method":"Other","request":{"data":{"note":"{{city}}"}}}]}`)
	c := start(cs, `{"method":"t.S/Other"}`)
	e.answer(e.waiting(1)[0].ID, "always", true)
	e.finish(c)
	run := func(values bool) result {
		c := startTool(cs, "run_flow", `{"flow":"f"}`)
		e.answer(e.waiting(1)[0].ID, "once", values)
		return e.finish(c)
	}
	run(false).hasNot(t, "Amsterdam")
	// Other is allowed with values, but the run wasn't
	h := call(context.Background(), cs, "read_history", `{"method":"t.S/Other","limit":1}`)
	h.hasNot(t, "Amsterdam")
	id := fmt.Sprint(h.v["entries"].([]any)[0].(map[string]any)["id"])
	call(context.Background(), cs, "read_history", `{"id":`+id+`}`).hasNot(t, "Amsterdam")
	run(true).has(t, `"value":"Amsterdam"`)
}

// Hiding stays fast with many known values.
func TestManyKnownValues(t *testing.T) {
	r := newRedactor()
	for i := range 20000 {
		r.addAnswer(fmt.Sprintf("value-number-%d-%d", i, i*7919), "{{v}}")
	}
	text := strings.Repeat("nothing to see here, value-number-", 3000)
	began := time.Now()
	if r.String(text) != text {
		t.Error("it changed")
	}
	if s := r.String("a value-number-5-39595 b"); s != "a {{v}} b" {
		t.Error(s)
	}
	t.Log(time.Since(began))
}

func TestInOneof(t *testing.T) {
	md, err := desc.LoadMessageDescriptorForMessage(&structpb.Value{})
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{"string_value": true, "stringValue[0]": true, "nope": false} {
		if inOneof(md, path) != want {
			t.Errorf("%s: %v", path, !want)
		}
	}
}

// Secrets that the assistant wrote don't cut a token into a hidden and a
// visible part.
func TestTypedSecretDoesntSplitToken(t *testing.T) {
	const token = "eyJhbGciOiJIUzI1NiJ9.payload-part.signature-part"
	e, cs := secretEnv(t, Options{AllowAll: true}, "")
	e.replies(map[string]string{"Get": "a " + token, "Other": token})
	ctx := context.Background()
	call(ctx, cs, "set_variable", `{"environment":"n","name":"g","value":"eyJh","secret":true}`)
	e.addFlow("one", `{"steps":[{"type":"rpc","service":"t.S","method":"Other","extract":[{"var":"x","path":"text"},{"var":"token","path":"text"}]}]}`)
	e.addFlow("two", `{"steps":[{"type":"rpc","service":"t.S","method":"Get"},{"type":"rpc","service":"t.S","method":"Other","extract":[{"var":"token","path":"text"}]}]}`)
	for _, f := range []string{"one", "two"} {
		call(ctx, cs, "run_flow", `{"flow":"`+f+`"}`).hasNot(t, "payload-part")
	}
}

// The web form doesn't send where a value is from. It stays hidden then.
func TestEditedEnvironmentStaysHidden(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "user=ann key="+theSecret)
	c := start(cs, `{"method":"t.S/Get","environment":"m","save":[{"variable":"v","path":"text"}]}`)
	e.answer(e.waiting(1)[0].ID, "once", false)
	e.finish(c)
	envs, err := e.store.CallContext(context.Background(), "target")
	if err != nil {
		t.Fatal(err)
	}
	for _, env := range envs.Environments {
		if env.Name == "m" {
			e.must("PUT", fmt.Sprintf("/api/environments/%d", env.ID), vr{"name": "m", "vars": []vr{
				{"name": "v", "value": env.Vars[0].Value, "enabled": true, "secret": true}, {"name": "more", "value": "1", "enabled": true}}})
		}
	}
	r := newRedactor() // as after a restart
	if _, err := newPreparer(standalone.MCPHost{ServerID: "target"}, Options{}, e.store, r).snapshot(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s := r.String("user=ann key=" + theSecret); s != "{{v}}" {
		t.Error(s)
	}
}

// A plain value that happens to be the same as a hidden one stays plain, so
// that an allowed call doesn't ask again.
func TestSameAsHiddenValue(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "5")
	call(context.Background(), cs, "set_variable", `{"environment":"m","name":"page","value":"5"}`)
	get := func() <-chan result {
		return start(cs, `{"method":"t.S/Get","environment":"m","messages":[{"id":"{{page}}"}],"save":[{"variable":"page","path":"text"}]}`)
	}
	c := get()
	e.answer(e.waiting(1)[0].ID, "always", true)
	e.finish(c)
	c = start(cs, `{"method":"t.S/Other","environment":"q","save":[{"variable":"n","path":"text"}]}`)
	e.answer(e.waiting(1)[0].ID, "once", false)
	e.finish(c)
	e.finish(get())
	e.finish(get()) // no card
}
