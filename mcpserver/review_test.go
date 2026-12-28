package mcpserver

import (
	"context"
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jhump/protoreflect/dynamic"
	"google.golang.org/grpc"
)

// allow starts a call, allows it once and returns its answer.
func (e *env) allow(args string, decision string, show bool) result {
	e.t.Helper()
	c := start(e.connect(), args)
	e.answer(e.waiting(1)[0].ID, decision, show)
	return e.finish(c)
}

// A header's name must mean the same to the check and to what is sent.
func TestRemovedHeaders(t *testing.T) {
	e := newEnv(t, Options{})
	e.openPage()
	e.scope("global", vr{"name": "x-dry-run", "value": "true", "enabled": true})
	e.allow(`{"method":"t.S/Get"}`, "always", false)
	cs := e.connect()
	for _, name := range []string{`\ufeffx-dry-run`, `X-Dry-Run\u3000`} {
		c := start(cs, `{"method":"t.S/Get","remove_headers":["`+name+`","`+name+`"]}`)
		ap := e.waiting(1)[0]
		if fmt.Sprint(ap.RemovedHeaders, ap.NewUses) != "[x-dry-run] [skip:x-dry-run]" {
			t.Errorf("%s: %+v", name, ap)
		}
		e.answer(ap.ID, "deny", false)
		e.finish(c)
	}
	// trimmed by Go, but not by the web form: names no header
	if r := call(context.Background(), cs, "invoke_method", `{"method":"t.S/Get","remove_headers":["\u0085x-dry-run"]}`); r.code != "" {
		t.Errorf("%+v", r)
	}
	if got := e.got(); len(got) != 2 || got[1].md.Get("x-dry-run")[0] != "true" {
		t.Errorf("sent %+v", got)
	}
}

func TestShortTimeout(t *testing.T) {
	e := newEnv(t, Options{MaxCallTime: time.Second})
	e.openPage()
	e.setReply(func(_ received, str grpc.ServerStream, _ *dynamic.Message) error { <-str.Context().Done(); return nil })
	before := time.Now()
	e.allow(`{"method":"t.S/Get","timeout_seconds":1e-10}`, "once", false)
	if d := time.Since(before); d > 900*time.Millisecond {
		t.Errorf("took %v", d)
	}
}

// Nothing the assistant gets without the user noticing may depend on whether
// it guessed a secret.
func TestNoGuessing(t *testing.T) {
	e := newEnv(t, Options{})
	e.globals(vr{"name": "pin", "value": "7391", "enabled": true, "secret": true})
	cs := e.connect()
	ask := func(tool, args string) string {
		r := call(context.Background(), cs, tool, args)
		if r.err != nil {
			t.Error(r.err)
		}
		return r.text
	}
	for name, try := range map[string]func(guess string) string{
		"describe": func(g string) string { return ask("describe_method", `{"method":"`+g+`"}`) },
		"history":  func(g string) string { return ask("read_history", `{"method":"a.`+g+`x"}`) },
		"bad name": func(g string) string { return ask("read_history", `{"method":"`+g+`"}`) },
		"environment": func(g string) string {
			return ask("invoke_method", `{"method":"t.S/Get","expect_environment":"`+g+`"}`)
		},
		"unknown variable": func(g string) string {
			return ask("invoke_method", `{"method":"t.S/Get","messages":[{"note":"{{`+g+`}}"}]}`)
		},
		"same key, unknown variable": func(g string) string {
			return ask("invoke_method", `{"method":"t.S/Get","messages":[{"note":"{{nope}}","by_num":{"{{pin}}":"a","`+g+`":"b"}}]}`)
		},
		"same key, bad header": func(g string) string {
			return ask("invoke_method", `{"method":"t.S/Get","messages":[{"by_num":{"{{pin}}":"a","`+g+`":"b"}}],"headers":[{"name":"grpc-x","value":"1"}]}`)
		},
		"no page": func(g string) string {
			return ask("invoke_method", `{"method":"t.S/Get","messages":[{"by_num":{"{{pin}}":"a","`+g+`":"b"}}]}`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			other := make(chan string, 1)
			go func() { other <- try("1111") }()
			right, wrong := try("7391"), <-other
			if strings.ReplaceAll(right, "7391", "1111") != wrong {
				t.Errorf("a right guess gives\n%s\na wrong one\n%s", right, wrong)
			}
		})
	}
	if s := ask("describe_method", `{"method":"`+strings.Repeat("0123 ", 5000)+`"}`); len(s) > 600 {
		t.Errorf("%d bytes were sent back", len(s))
	}

	// with a page open, the user sees the valid ones, and the errors help
	e.openPage()
	if s := ask("invoke_method", `{"method":"t.S/Get","messages":[{"by_num":{"{{pin}}":"a","7391":"b"}}]}`); !strings.Contains(s, "invalid_request") {
		t.Error(s)
	}
	for range maxWaiting {
		start(cs, `{"method":"t.S/Get"}`)
	}
	e.waiting(maxWaiting)
	if s := ask("invoke_method", `{"method":"t.S/Get","messages":[{"by_num":{"{{pin}}":"a","7391":"b"}}]}`); !strings.Contains(s, `"busy"`) {
		t.Error(s)
	}
	e.must("POST", "/assistant/pause", vr{"paused": true}) // ends them
}

// Calls that aren't sent leave nothing behind, and the assistant's own
// header values don't hide the user's.
func TestRefusedCallsAreForgotten(t *testing.T) {
	e := newEnv(t, Options{})
	e.openPage()
	e.scope("global", vr{"name": "x-tenant", "value": "prod", "enabled": true})
	cs := e.connect()
	call(context.Background(), cs, "invoke_method", `{"method":"t.S/Get","messages":[{"id":"{{nope}}"}],"headers":[{"name":"x-token","value":"prod"}]}`)
	e.allow(`{"method":"t.S/Get","headers":[{"name":"x-token","value":"prod"}]}`, "once", true)
	c := start(cs, `{"method":"t.S/Get"}`)
	ap := e.waiting(1)[0]
	if len(ap.Headers) != 1 || ap.Headers[0].Value != "prod" || ap.Headers[0].Hidden {
		t.Errorf("headers %+v", ap.Headers)
	}
	e.answer(ap.ID, "deny", false)
	e.finish(c)
}

// A token that the user saves from an answer is a secret from then on.
func TestOldAnswersAreRedacted(t *testing.T) {
	const token = "fresh-token-abcdef123456"
	e := newEnv(t, Options{})
	e.openPage()
	e.setReply(func(_ received, _ grpc.ServerStream, resp *dynamic.Message) error {
		resp.SetFieldByName("text", token)
		return nil
	})
	e.allow(`{"method":"t.S/Get"}`, "once", false)
	e.globals(vr{"name": "accessToken", "value": token, "enabled": true, "secret": true})
	e.must("PUT", "/assistant/calls/1", vr{"shared": true})
	r := call(context.Background(), e.connect(), "read_history", `{"id":1}`)
	if strings.Contains(r.text, token) || !strings.Contains(r.text, `"text":"{{accessToken}}"`) {
		t.Error(r.text)
	}
}

func TestShortSecretsInEncodedText(t *testing.T) {
	r := newRedactor()
	r.addSecret("s3cr3t", "{{pw}}")
	for _, before := range []string{"", "u", "us", "user:"} {
		for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawURLEncoding} {
			s := enc.EncodeToString([]byte(before + "s3cr3t" + "??>"))
			if got := r.String("a " + s + " b"); got != "a {{pw}} b" {
				t.Errorf("%s: %s", s, got)
			}
		}
	}
	if got := r.String("x 00733363723374 y"); got != "x {{pw}} y" {
		t.Error(got)
	}
	const plain = "nothing to hide in dXNlcjpub3RoaW5n or 00ff00ff"
	if got := r.String(plain); got != plain {
		t.Error(got)
	}
}

func TestOtherAuthSchemes(t *testing.T) {
	r := newRedactor()
	addSensitiveHeader(r, "Authorization", "Token abcdef123456")
	if got := r.String("your token is abcdef123456"); got != "your token is [hidden: authorization]" {
		t.Error(got)
	}
}

func TestManyVariables(t *testing.T) {
	e := newEnv(t, Options{})
	e.globals(vr{"name": "tok", "value": "abcdefgh", "enabled": true, "secret": true})
	cs := e.connect()
	var missing, uses strings.Builder
	for i := range 80000 {
		fmt.Fprintf(&missing, `{{v%d}}`, i)
		if i < 200 {
			fmt.Fprintf(&uses, `"k%d":"{{tok}}",`, i)
		}
	}
	before := time.Now()
	r := call(context.Background(), cs, "invoke_method", `{"method":"t.S/Get","messages":[{"id":"`+missing.String()+`"}]}`)
	if d := time.Since(before); r.code != "unknown_variable" || !strings.Contains(r.text, "and 79990 more") || d > 8*time.Second {
		t.Errorf("after %v: %s", d, r.text[:min(len(r.text), 500)])
	}
	r = call(context.Background(), cs, "invoke_method", `{"method":"t.S/Get","messages":[{"extra":{`+strings.TrimSuffix(uses.String(), ",")+`}}]}`)
	if r.code != "invalid_request" || !strings.Contains(r.text, "200 places") {
		t.Error(r.text)
	}
}

// Headers that gRPC ignores can't be shown as if they were sent.
func TestReservedHeaders(t *testing.T) {
	e := newEnv(t, Options{})
	e.openPage()
	e.scope("global", vr{"name": "User-Agent", "value": "mine", "enabled": true}, vr{"name": "x-a", "value": "1", "enabled": true})
	cs := e.connect()
	for _, name := range []string{"user-agent", "Content-Type", "te"} {
		if r := call(context.Background(), cs, "invoke_method", `{"method":"t.S/Get","headers":[{"name":"`+name+`","value":"x"}]}`); r.code != "invalid_request" {
			t.Errorf("%s: %+v", name, r)
		}
	}
	c := start(cs, `{"method":"t.S/Get"}`)
	ap := e.waiting(1)[0]
	if len(ap.Headers) != 1 || ap.Headers[0].Name != "x-a" {
		t.Errorf("headers %+v", ap.Headers)
	}
	e.answer(ap.ID, "deny", false)
	e.finish(c)
}

// The user's OK isn't lost because other calls are running.
func TestAllowedCallWaitsForOthers(t *testing.T) {
	e := newEnv(t, Options{})
	e.openPage()
	e.allow(`{"method":"t.S/Get"}`, "always", false)
	block := make(chan struct{})
	e.setReply(func(c received, str grpc.ServerStream, _ *dynamic.Message) error {
		if c.method == "Get" {
			select {
			case <-block:
			case <-str.Context().Done():
			}
		}
		return nil
	})
	cs := e.connect()
	var running []<-chan result
	for range maxRunning {
		running = append(running, start(cs, `{"method":"t.S/Get"}`))
	}
	for end := time.Now().Add(5 * time.Second); len(e.got()) < 1+maxRunning && time.Now().Before(end); {
		time.Sleep(time.Millisecond)
	}
	c := start(cs, `{"method":"t.S/Other"}`)
	e.answer(e.waiting(1)[0].ID, "once", false)
	time.Sleep(50 * time.Millisecond)
	if slices.ContainsFunc(e.got(), func(r received) bool { return r.method == "Other" }) {
		t.Error("more calls run than are allowed")
	}
	close(block)
	if r := e.finish(c); r.code != "" {
		t.Errorf("%+v", r)
	}
	for _, c := range running {
		e.finish(c)
	}
}
