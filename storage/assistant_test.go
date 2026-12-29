package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func openTemp(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func exec(t *testing.T, s *Store, query string, args ...any) {
	t.Helper()
	if _, err := s.db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func TestAssistantEnvironments(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t)
	exec(t, s, `INSERT INTO environments (name, vars, created_at, updated_at) VALUES ('dev', '[]', '', '')`)
	for _, name := range []string{"dev", "Globals"} {
		if _, _, err := s.AssistantEnvironment(ctx, name, true); !errors.Is(err, ErrNotAssistants) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, _, err := s.AssistantEnvironment(ctx, "run", false); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("missing: %v", err)
	}
	env, created, err := s.AssistantEnvironment(ctx, "run", true)
	if err != nil || !created || env.Source != SourceAssistant {
		t.Fatalf("%+v %v %v", env, created, err)
	}
	if again, created, err := s.AssistantEnvironment(ctx, "run", true); err != nil || created || again.ID != env.ID {
		t.Fatalf("again: %+v %v %v", again, created, err)
	}

	// neither the user's environments nor Globals can be changed
	envs, _ := listEnvironments(ctx, s.db)
	for _, e := range envs {
		if e.ID == env.ID {
			continue
		}
		if err := s.SetAssistantVariable(ctx, e.ID, "a", "1", false, ""); !errors.Is(err, ErrNotAssistants) {
			t.Errorf("set in %s: %v", e.Name, err)
		}
		if _, err := s.RemoveAssistantVariable(ctx, e.ID, "a", nil); !errors.Is(err, ErrNotAssistants) {
			t.Errorf("remove in %s: %v", e.Name, err)
		}
		if err := s.SetAssistantHeader(ctx, e.ID, "a", "1"); !errors.Is(err, ErrNotAssistants) {
			t.Errorf("header in %s: %v", e.Name, err)
		}
	}

	for _, v := range []string{"1", "2"} {
		if err := s.SetAssistantVariable(ctx, env.ID, "token", v, v == "1", OriginMixed); err != nil {
			t.Fatal(err)
		}
		if err := s.SetAssistantHeader(ctx, env.ID, "Authorization", "Bearer {{token}}"+v); err != nil {
			t.Fatal(err)
		}
	}
	cc, err := s.CallContextIn(ctx, "x", env.ID)
	if err != nil {
		t.Fatal(err)
	}
	if e := cc.Environment; len(e.Vars) != 1 || e.Vars[0] != (Variable{"token", "2", true, true, OriginMixed}) || len(e.Headers) != 1 || e.Headers[0].Value != "Bearer {{token}}2" {
		t.Errorf("%+v", e)
	}
	if cc, _ := s.CallContext(ctx, "x"); cc.Environment != nil {
		t.Error("the environment is selected")
	}

	// not while the user has it selected, on any server
	if err := s.inTx(ctx, func(tx *sql.Tx) error { return selectEnvironment(ctx, tx, "other", env.ID) }); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAssistantVariable(ctx, env.ID, "b", "1", false, ""); !errors.Is(err, ErrEnvironmentSelected) {
		t.Errorf("selected: %v", err)
	}
	if err := s.inTx(ctx, func(tx *sql.Tx) error { return selectEnvironment(ctx, tx, "other", 0) }); err != nil {
		t.Fatal(err)
	}

	if err := s.RemoveUnusedEnvironment(ctx, env.ID); err != nil {
		t.Fatal(err)
	}
	uses := func(h string) bool { return strings.Contains(h, "{{token}}") }
	if ok, err := s.RemoveAssistantVariable(ctx, env.ID, "nope", uses); ok || err != nil {
		t.Errorf("remove nope: %v %v", ok, err)
	}
	if ok, err := s.RemoveAssistantVariable(ctx, env.ID, "token", uses); !ok || err != nil {
		t.Errorf("remove: %v %v", ok, err)
	}
	if e, _ := s.getEnvironment(ctx, env.ID); len(e.Vars) != 0 || len(e.Headers) != 0 {
		t.Errorf("%+v", e)
	}
	if err := s.RemoveUnusedEnvironment(ctx, env.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CallContextIn(ctx, "x", env.ID); !errors.Is(err, ErrEnvironmentChanged) {
		t.Errorf("removed: %v", err)
	}
}

func raws(list ...string) []json.RawMessage {
	var out []json.RawMessage
	for _, s := range list {
		out = append(out, json.RawMessage(s))
	}
	return out
}

func TestImportFlows(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t)
	pk := func(origin string) string {
		return `{"name":"key","kind":"login","flow":{"origin":"` + origin + `","begin":{"service":"a.S","method":"B"},"finish":{"service":"a.S","method":"F"},
			"map":{"challenge":{"from":"response","path":"c"}},"result":{"c":{"from":"credential","key":"$json"}}}}`
	}
	rpc := func(method string) string {
		return `{"name":"f","flow":{"steps":[{"type":"passkey","passkeyFlow":"key"},{"type":"rpc","service":"a.S","method":"` + method + `"}]}}`
	}
	do := func(in FlowImport, dry bool, expect []ImportedFlow) string {
		t.Helper()
		res, err := s.ImportFlows(ctx, in, dry, expect)
		if err != nil {
			return err.Error()
		}
		var out []string
		for _, f := range res {
			out = append(out, strings.TrimSpace(f.Type+" "+f.Stored+" "+f.Status+" "+f.Error))
		}
		return strings.Join(out, "; ")
	}
	count := func() int {
		a, b, err := s.Flows(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return len(a) + len(b)
	}
	check := func(what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s: got %q, want %q", what, got, want)
		}
	}
	one := FlowImport{PasskeyFlows: raws(pk("https://a")), RPCFlows: raws(rpc("X"))}
	check("dry run", do(one, true, nil), "passkey key added; rpc f added")
	if count() != 0 {
		t.Error("a dry run stored something")
	}
	bad := FlowImport{PasskeyFlows: one.PasskeyFlows, RPCFlows: raws(rpc("X"), `{"name":"g","flow":{"steps":[{"type":"passkey","passkeyFlow":"nope"}]}}`, `{"name":"h"}`)}
	if got := do(bad, false, nil); !strings.Contains(got, `invalid step 1: there is no passkey flow "nope"`) {
		t.Error(got)
	}
	if count() != 0 {
		t.Error("part of an invalid import was stored")
	}
	check("first", do(one, false, nil), "passkey key added; rpc f added")
	check("again", do(one, false, nil), "passkey key skipped; rpc f skipped")
	check("again, replacing", do(FlowImport{one.PasskeyFlows, one.RPCFlows, true}, false, nil), "passkey key skipped; rpc f skipped")
	two := FlowImport{RPCFlows: raws(rpc("Y"))}
	check("clash", do(two, false, nil), "rpc f (2) renamed")
	three := FlowImport{PasskeyFlows: raws(pk("https://b")), RPCFlows: raws(rpc("Z")), Replace: true}
	expect, err := s.ImportFlows(ctx, three, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	// the user edits the flow meanwhile
	exec(t, s, `UPDATE rpc_flows SET flow = '{"steps":[]}' WHERE name = 'f'`)
	check("changed", do(three, false, expect), ErrFlowsChanged.Error())
	check("replace", do(three, false, nil), "passkey key replaced; rpc f replaced")
	pks, rpcs, _ := s.Flows(ctx)
	if len(pks) != 1 || pks[0].ID != 1 || !strings.Contains(string(pks[0].Flow), "https://b") {
		t.Errorf("%+v", pks)
	}
	if len(rpcs) != 2 || !strings.Contains(string(rpcs[0].Flow), `"passkeyFlowId":1`) || !strings.Contains(string(rpcs[0].Flow), `"Z"`) {
		t.Errorf("%s", rpcs[0].Flow)
	}
}
