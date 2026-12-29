package mcpserver

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const wrongGuess = "super-secret-value-2"

// same fails if the assistant can tell a right guess of a secret from a wrong
// one by the answers, apart from the guess itself.
func same(t *testing.T, right, wrong string) {
	t.Helper()
	if a, b := strings.ReplaceAll(right, theSecret, "GUESS"), strings.ReplaceAll(wrong, wrongGuess, "GUESS"); a != b {
		t.Errorf("a right guess gives\n%s\nand a wrong one\n%s", a, b)
	}
}

// The number of places a secret is in doesn't show that a variable has one.
func TestPlacesDontConfirmGuess(t *testing.T) {
	e := newEnv(t, Options{}) // no page is open
	e.globals(vr{"name": "apiKey", "value": theSecret, "secret": true})
	cs := e.connect()
	ctx := context.Background()
	var fields []string
	for i := range 101 {
		fields = append(fields, fmt.Sprintf(`"%d":"{{v}}"`, i))
	}
	for _, body := range []string{`{"byNum":{` + strings.Join(fields, ",") + `}}`, `{"byNum":{` + strings.Join(fields, ",") + `},"nope":1}`} {
		var got []string
		for _, guess := range []string{theSecret, wrongGuess} {
			call(ctx, cs, "set_variable", `{"environment":"m","name":"v","value":"`+guess+`"}`)
			got = append(got, call(ctx, cs, "invoke_method", `{"method":"t.S/Get","environment":"m","messages":[`+body+`]}`).text)
		}
		same(t, got[0], got[1])
	}
}

// A variable of the assistant that overlaps a secret doesn't change how text
// with that secret is shown.
func TestOwnVariablesDontShowSecrets(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "x")
	e.must("POST", "/api/saved", vr{"name": "r", "description": "staging server only: " + theSecret, "service": "t.S", "method": "Get", "request": vr{"data": vr{"id": "only: " + theSecret}}})
	ctx := context.Background()
	before := call(ctx, cs, "list_saved", `{}`).text
	for _, name := range []string{"token", "other"} {
		for _, guess := range []string{"ly: s", "ly: supe", "only: " + theSecret, theSecret} {
			call(ctx, cs, "set_variable", `{"environment":"m","name":"`+name+`","value":"`+guess+`","secret":true}`)
			if after := call(ctx, cs, "list_saved", `{}`).text; after != before {
				t.Errorf("%q changes it to %s", guess, after)
			}
		}
	}

	r := newRedactor()
	r.addSecret(theSecret, "{{apiKey}}")
	r.addAnswer("ly: supe", "{{token}}")
	if s := r.String("only: " + theSecret); s != "only: {{apiKey}}" {
		t.Error(s)
	}
	// an answer with a secret in it stays hidden as a whole
	r.addResponse("name=ann key="+theSecret, "{{v}}")
	if s := r.String("got name=ann key=" + theSecret + "!"); s != "got {{v}}!" {
		t.Error(s)
	}
}

// What a flow says about text of the assistant doesn't depend on whether that
// is a secret.
func TestFlowDoesntConfirmGuess(t *testing.T) {
	ctx := context.Background()
	for name, flow := range map[string]string{
		"typed":        `{"steps":[{"type":"input","var":"q","saveTo":"env"}]}`,
		"in label":     `{"steps":[{"type":"input","var":"q"},{"type":"input","var":"r","label":"You typed {{q}}"}]}`,
		"own label":    `{"steps":[{"type":"input","var":"r","label":"It is {{v}}"}]}`,
		"generated":    `{"generate":[{"var":"g","value":"{{v}}"}],"steps":[{"type":"input","var":"q"}]}`,
		"mixed":        `{"generate":[{"var":"g","value":"a {{v}}","saveTo":"env"}],"steps":[{"type":"input","var":"q"}]}`,
		"not JSON":     `{"steps":[{"type":"input","var":"x","choices":{"from":"v"}}]}`,
		"chosen":       `{"steps":[{"type":"input","var":"x","saveTo":"env","choices":{"from":"list"}}]}`,
		"mixed choice": `{"steps":[{"type":"input","var":"x","choices":{"from":"[\"a {{v}}\"]"}}]}`,
		"detail":       `{"steps":[{"type":"input","var":"q","branches":[{"when":{"field":"value"},"then":{"end":"outcome","detailPath":"value"}}]}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			var got [2]string
			for i, guess := range []string{theSecret, wrongGuess} {
				e, cs := secretEnv(t, Options{AllowAll: true}, "x")
				e.addFlow("f", flow)
				call(ctx, cs, "set_variable", `{"environment":"m","name":"v","value":"`+guess+`"}`)
				call(ctx, cs, "set_variable", `{"environment":"m","name":"list","value":"[\"`+guess+`\"]"}`)
				r := call(ctx, cs, "run_flow", `{"flow":"f","environment":"m"}`)
				for r.status() == "waiting" {
					id := r.run(t)
					got[i] += strings.ReplaceAll(r.text, id, "ID")
					answer := `"value":"` + guess + `"`
					if strings.Contains(r.text, `"options"`) {
						answer = `"option":1`
					}
					r = call(ctx, cs, "continue_flow", `{"run_id":"`+id+`",`+answer+`}`)
				}
				got[i] += r.text + call(ctx, cs, "list_methods", `{"environment":"m"}`).text
			}
			same(t, got[0], got[1])
		})
	}
}

// Importing or saving the same thing again doesn't show that a hidden
// credential in it is right, not before the user has allowed it.
func TestImportDoesntConfirmGuess(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "x")
	ctx := context.Background()
	flow := func(password string) string {
		return `{"steps":[{"type":"rpc","service":"t.S","method":"Get","request":{"data":{"password":"` + password + `"}}}]}`
	}
	e.addFlow("login", flow(theSecret))
	e.addFlow("plain", `{"steps":[{"type":"rpc","service":"t.S","method":"Get"}]}`)
	e.must("POST", "/api/saved", vr{"name": "r", "service": "t.S", "method": "Get", "request": vr{"data": vr{"password": theSecret}}})
	data := func(guess string) string { return `"data":{"rpcFlows":[{"name":"login","flow":` + flow(guess) + `}]}` }
	for _, more := range []string{`"check_only":true,`, `"check_only":true,"replace":true,`} {
		right := call(ctx, cs, "import_flows", `{`+more+data(theSecret)+`}`)
		right.has(t, `"exists"`)
		same(t, right.text, call(ctx, cs, "import_flows", `{`+more+data(wrongGuess)+`}`).text)
	}
	// both ask, and the real result comes after that
	for tool, args := range map[string]string{
		"import_flows": `{` + data(theSecret) + `}`,
		"save_request": `{"name":"r","method":"t.S/Get","messages":[{"password":"` + theSecret + `"}]}`,
	} {
		c := startTool(cs, tool, args)
		ask := e.waiting(1)[0]
		if len(ask.Import) != 1 || ask.Import[0].Status != "skipped" {
			t.Errorf("%s: %+v", tool, ask.Import)
		}
		e.answer(ask.ID, "once", false)
		e.finish(c).has(t, `"skipped"`)
	}
	// nothing is hidden in this one
	call(ctx, cs, "import_flows", `{"data":{"rpcFlows":[{"name":"plain","flow":{"steps":[{"type":"rpc","service":"t.S","method":"Get"}]}}]}}`).has(t, `"skipped"`)
}

// Names through generated variables count, and those that the flow has
// certainly set before don't.
func TestNamesInFlows(t *testing.T) {
	ctx := context.Background()
	get := `"type":"rpc","service":"t.S","method":"Get"`
	for name, x := range map[string]struct {
		flow string
		asks bool // again, after k changes
	}{
		"through generated": {`{"generate":[{"var":"g","value":"{{k}}"}],"steps":[{` + get + `,"request":{"data":{"{{g}}":"{{apiKey}}"}}}]}`, true},
		"set later":         {`{"steps":[{` + get + `,"request":{"data":{"{{k}}":"{{apiKey}}"}},"extract":[{"var":"k","path":"text"}]}]}`, true},
		"maybe set":         {`{"steps":[{` + get + `,"extract":[{"var":"k","path":"nope"}],"onError":"continue"},{` + get + `,"request":{"data":{"{{k}}":"{{apiKey}}"}}}]}`, true},
		"generated":         {`{"generate":[{"var":"k","value":"{{$randomInt}}","saveTo":"env"}],"steps":[{` + get + `,"request":{"data":{"byNum":{"{{k}}":"a"}}}}]}`, false},
		"set before":        {`{"steps":[{` + get + `,"extract":[{"var":"k","path":"text","saveTo":"env"}]},{` + get + `,"request":{"data":{"{{k}}":"{{apiKey}}"}}}]}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			e, cs := secretEnv(t, Options{}, "id")
			e.addFlow("f", x.flow)
			call(ctx, cs, "set_variable", `{"environment":"m","name":"k","value":"id"}`)
			run := func() <-chan result { return startTool(cs, "run_flow", `{"flow":"f","environment":"m"}`) }
			c := run()
			e.answer(e.waiting(1)[0].ID, "always", true)
			e.finish(c)
			e.finish(run()) // no card
			call(ctx, cs, "set_variable", `{"environment":"m","name":"k","value":"note"}`)
			c = run()
			if x.asks {
				e.answer(e.waiting(1)[0].ID, "deny", false)
			}
			e.finish(c)
		})
	}
}

// A credential that is written in a header of the user is theirs too.
func TestEchoedHeaderIsTracked(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "literal-token-998877")
	e.scope("global", vr{"name": "authorization", "value": "Bearer literal-token-998877", "enabled": true})
	ctx := context.Background()
	other := func() <-chan result {
		return start(cs, `{"method":"t.S/Other","environment":"m","messages":[{"id":"{{note}}"}]}`)
	}
	call(ctx, cs, "set_variable", `{"environment":"m","name":"note","value":"harmless","secret":true}`)
	c := other()
	e.answer(e.waiting(1)[0].ID, "always", true)
	e.finish(c)
	c = start(cs, `{"method":"t.S/Get","environment":"m","save":[{"variable":"note","path":"text"}]}`)
	e.answer(e.waiting(1)[0].ID, "once", true)
	e.finish(c).hasNot(t, "998877")
	c = other()
	ask := e.waiting(1)[0]
	if !slices.Contains(ask.NewUses, "secret:[authorization]@body:id") {
		t.Error(ask.NewUses)
	}
	e.answer(ask.ID, "deny", false)
	e.finish(c)
}

// A plain variable of the user in the prefix of a saved token header doesn't
// become a secret by that.
func TestPrefixWithPlainVariable(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "x")
	e.addFlow("f", `{"steps":[{"type":"rpc","service":"t.S","method":"Get","request":{"data":{"id":"{{tenant}}"}},
		"extract":[{"var":"tok","path":"text","saveTo":"env","header":"authorization","prefix":"Token {{tenant}}:"}]}]}`)
	c := startTool(cs, "run_flow", `{"flow":"f","environment":"m"}`)
	e.answer(e.waiting(1)[0].ID, "always", true)
	e.finish(c)
	for range 2 {
		e.finish(startTool(cs, "run_flow", `{"flow":"f","environment":"m"}`))
	}
}

func TestCardSaysAnswersArePassedOn(t *testing.T) {
	e, cs := secretEnv(t, Options{}, "x")
	get := `{"type":"rpc","service":"t.S","method":"Get","extract":[{"var":"x","path":"text"}]}`
	e.addFlow("passes", `{"steps":[`+get+`,{"type":"rpc","service":"t.S","method":"Other","request":{"data":{"note":"{{x}}"}}}]}`)
	e.addFlow("keeps", `{"steps":[`+get+`]}`)
	for flow, want := range map[string]bool{"passes": true, "keeps": false} {
		c := startTool(cs, "run_flow", `{"flow":"`+flow+`"}`)
		ask := e.waiting(1)[0]
		if ask.Flow.Passes != want {
			t.Errorf("%s: %v", flow, ask.Flow.Passes)
		}
		e.answer(ask.ID, "deny", false)
		e.finish(c)
	}
}
