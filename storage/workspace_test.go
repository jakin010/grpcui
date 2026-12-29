package storage

import (
	"database/sql"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func TestDrafts(t *testing.T) {
	s, _ := openTestStore(t)
	h := s.Handler()

	type draftList struct{ Items []draft }
	list := func(target string) draftList {
		var l draftList
		mustDo(t, h, "GET", "/drafts?target="+target, "", 200, &l)
		return l
	}
	put := func(target, method, body string) {
		mustDo(t, h, "PUT", "/drafts", fmt.Sprintf(`{"target":%q,"service":"pkg.Svc","method":%q,"draft":%s}`, target, method, body), 204, nil)
	}

	put("a", "Get", `{"data":{"x":1},"requestRows":[]}`)
	put("a", "Get", `{"data":{"x":2}}`) // replaces
	put("a", "List", `{"data":{}}`)
	put("b", "Get", `{"data":{"x":3}}`)

	l := list("a")
	if len(l.Items) != 2 || l.Items[0].Method != "Get" || string(l.Items[0].Draft) != `{"data":{"x":2}}` {
		t.Fatalf("drafts of a = %+v", l.Items)
	}
	if l := list("b"); len(l.Items) != 1 {
		t.Errorf("drafts of b = %+v", l.Items)
	}

	mustDo(t, h, "DELETE", "/drafts?target=a&service=pkg.Svc&method=Get", "", 204, nil)
	if l := list("a"); len(l.Items) != 1 || l.Items[0].Method != "List" {
		t.Errorf("after delete = %+v", l.Items)
	}

	for _, bad := range []string{
		`{"service":"s","method":"m","draft":{}}`,
		`{"target":"a","method":"m","draft":{}}`,
		`{"target":"a","service":"s","draft":{}}`,
		`{"target":"a","service":"s","method":"m","draft":[1]}`,
		`{"target":"a","service":"s","method":"m"}`,
	} {
		mustDo(t, h, "PUT", "/drafts", bad, 400, nil)
	}
	mustDo(t, h, "GET", "/drafts", "", 400, nil)
	mustDo(t, h, "DELETE", "/drafts?target=a", "", 400, nil)
}

func TestDraftsCap(t *testing.T) {
	s, _ := openTestStore(t)
	h := s.Handler()
	for i := 0; i < maxDraftsPerTarget+5; i++ {
		mustDo(t, h, "PUT", "/drafts", fmt.Sprintf(`{"target":"a","service":"s","method":"M%d","draft":{}}`, i), 204, nil)
	}
	var l struct{ Items []draft }
	mustDo(t, h, "GET", "/drafts?target=a", "", 200, &l)
	if len(l.Items) != maxDraftsPerTarget {
		t.Fatalf("%d drafts, want %d", len(l.Items), maxDraftsPerTarget)
	}
	for _, d := range l.Items {
		if d.Method == "M0" {
			t.Errorf("oldest draft was kept")
		}
	}
}

func TestEnvironments(t *testing.T) {
	s, _ := openTestStore(t)
	h := s.Handler()

	type envList struct{ Items []Environment }
	var l envList
	mustDo(t, h, "GET", "/environments", "", 200, &l)
	if len(l.Items) != 1 || !l.Items[0].Global || l.Items[0].Name != globalsName {
		t.Fatalf("initial environments = %+v", l.Items)
	}
	globals := l.Items[0]

	var dev Environment
	mustDo(t, h, "POST", "/environments", `{"name":"dev","vars":[{"name":"host","value":"localhost"},{"name":"token","value":"s3cret","secret":true,"enabled":false}]}`, 200, &dev)
	if len(dev.Vars) != 2 || !dev.Vars[0].Enabled || dev.Vars[1].Enabled || !dev.Vars[1].Secret {
		t.Errorf("dev = %+v", dev)
	}
	mustDo(t, h, "POST", "/environments", `{"name":"dev","vars":[]}`, 409, nil)
	mustDo(t, h, "POST", "/environments", `{"global":true,"vars":[]}`, 400, nil)

	// the global environment keeps its name
	var g Environment
	mustDo(t, h, "PUT", fmt.Sprintf("/environments/%d", globals.ID), `{"name":"renamed","global":true,"vars":[{"name":"a","value":"1"}]}`, 200, &g)
	if g.Name != globalsName || len(g.Vars) != 1 {
		t.Errorf("updated globals = %+v", g)
	}
	mustDo(t, h, "DELETE", fmt.Sprintf("/environments/%d", globals.ID), "", 400, nil)
	mustDo(t, h, "PUT", fmt.Sprintf("/environments/%d", dev.ID), `{"name":"Globals","vars":[]}`, 409, nil)
	mustDo(t, h, "PUT", "/environments/999", `{"name":"x","vars":[]}`, 404, nil)

	for _, bad := range []string{
		`{"name":"","vars":[]}`,
		`{"name":"x","vars":[{"name":""}]}`,
		`{"name":"x","vars":[{"name":"a{"}]}`,
		`{"name":"x","vars":[{"name":"a"},{"name":"a"}]}`,
		`{"name":"x","vars":{}}`,
	} {
		mustDo(t, h, "POST", "/environments", bad, 400, nil)
	}

	// import: globals are merged, a clashing environment is renamed and an
	// identical one skipped
	var res importResult
	body := `{"items":[
		{"name":"Globals","global":true,"vars":[{"name":"a","value":"other"},{"name":"b","value":"2"}]},
		{"name":"dev","vars":[{"name":"host","value":"localhost","enabled":true},{"name":"token","value":"s3cret","secret":true,"enabled":false}]},
		{"name":"dev","vars":[{"name":"host","value":"dev.example.com"}]},
		{"name":"prod","vars":[]}
	]}`
	mustDo(t, h, "POST", "/environments/import", body, 200, &res)
	if res.Imported != 3 || res.Skipped != 1 || res.Renamed != 1 || len(res.Items) != 4 ||
		res.Items[1].ID != dev.ID || res.Items[1].Added || res.Items[2].Name != "dev (2)" {
		t.Errorf("import = %+v", res)
	}
	mustDo(t, h, "GET", "/environments", "", 200, &l)
	if len(l.Items) != 4 {
		t.Fatalf("after import: %+v", l.Items)
	}
	g = l.Items[0]
	if len(g.Vars) != 2 || g.Vars[0].Value != "1" || g.Vars[1].Name != "b" {
		t.Errorf("merged globals = %+v", g.Vars)
	}
	// again: nothing changes
	mustDo(t, h, "POST", "/environments/import", body, 200, &res)
	if res.Imported != 0 || res.Skipped != 4 {
		t.Errorf("second import = %+v", res)
	}

	mustDo(t, h, "DELETE", fmt.Sprintf("/environments/%d", dev.ID), "", 204, nil)
	mustDo(t, h, "DELETE", fmt.Sprintf("/environments/%d", dev.ID), "", 404, nil)
}

func TestRPCFlows(t *testing.T) {
	s, _ := openTestStore(t)
	h := s.Handler()

	flowJSON := func(name, steps string) string {
		return fmt.Sprintf(`{"name":%q,"flow":{"steps":%s}}`, name, steps)
	}
	steps := `[{"type":"rpc","service":"auth.Auth","method":"Refresh","request":{"data":{"token":"{{refresh}}"}},
		"extract":[{"var":"access","from":"response","path":"accessToken","saveTo":"env"}]},
		{"type":"passkey","passkeyFlowId":3}]`
	var f RPCFlow
	mustDo(t, h, "POST", "/rpcflows", flowJSON("refresh", steps), 200, &f)
	if f.ID == 0 || f.Name != "refresh" || !strings.Contains(string(f.Flow), `"Refresh"`) {
		t.Fatalf("added = %+v", f)
	}
	mustDo(t, h, "PUT", fmt.Sprintf("/rpcflows/%d", f.ID), flowJSON("renamed", steps), 200, &f)
	if f.Name != "renamed" {
		t.Errorf("updated = %+v", f)
	}
	mustDo(t, h, "PUT", "/rpcflows/999", flowJSON("x", "[]"), 404, nil)

	// input steps and branches are kept
	var branchy RPCFlow
	mustDo(t, h, "POST", "/rpcflows", `{"name":"branchy","flow":{"steps":[`+
		`{"id":"s1","type":"rpc","service":"a.B","method":"C","branches":[{"when":{"code":"ALREADY_EXISTS"},"then":{"goto":"s2"}},{"when":{"field":"denied"},"then":{"end":"outcome","label":"Denied"}}]},`+
		`{"id":"s2","type":"input","var":"code","label":"Code","choices":{"from":"{{copies}}","labelPath":"name","valuePath":"id"},"branches":[{"when":{"error":true},"then":{"end":"fail"}}]}]}}`, 200, &branchy)
	if !strings.Contains(string(branchy.Flow), `"choices":{"from":"{{copies}}"`) || !strings.Contains(string(branchy.Flow), `"then":{"goto":"s2"}`) {
		t.Errorf("flow with branches = %s", branchy.Flow)
	}
	mustDo(t, h, "DELETE", fmt.Sprintf("/rpcflows/%d", branchy.ID), "", 204, nil)

	// generated values are kept
	var g RPCFlow
	mustDo(t, h, "POST", "/rpcflows", `{"name":"signup","flow":{"generate":[{"var":"email","value":"qa+{{$timestamp}}@example.com","saveTo":"env"}],"steps":[]}}`, 200, &g)
	if !strings.Contains(string(g.Flow), `"generate":[{"saveTo":"env","value":"qa+{{$timestamp}}@example.com","var":"email"}]`) {
		t.Errorf("flow with generated values = %s", g.Flow)
	}
	mustDo(t, h, "DELETE", fmt.Sprintf("/rpcflows/%d", g.ID), "", 204, nil)
	mustDo(t, h, "POST", "/rpcflows", `{"name":"up","flow":{"steps":[{"id":"f","type":"file"},{"type":"upload","url":"{{u}}","file":"f","method":"POST","headersFrom":"hs","headers":[{"name":"a","value":"b"}]}]}}`, 200, &g)
	mustDo(t, h, "DELETE", fmt.Sprintf("/rpcflows/%d", g.ID), "", 204, nil)

	for _, bad := range []string{
		flowJSON("", "[]"),
		`{"name":"x","flow":{}}`,
		`{"name":"x","flow":[]}`,
		flowJSON("x", `[{"type":"rpc","service":"s"}]`),
		flowJSON("x", `[{"type":"passkey"}]`),
		flowJSON("x", `[{"type":"other"}]`),
		flowJSON("x", `[{"type":"rpc","service":"s","method":"m","extract":[{"var":""}]}]`),
		flowJSON("x", `[{"type":"rpc","service":"s","method":"m","extract":[{"var":"a","from":"body"}]}]`),
		flowJSON("x", `[{"type":"rpc","service":"s","method":"m","extract":[{"var":"a","saveTo":"disk"}]}]`),
		`{"name":"x","flow":{"steps":[],"generate":[{"var":"","value":"{{$uuid}}"}]}}`,
		`{"name":"x","flow":{"steps":[],"generate":[{"var":"a b","value":"{{$uuid}}"}]}}`,
		`{"name":"x","flow":{"steps":[],"generate":[{"var":"a","value":" "}]}}`,
		`{"name":"x","flow":{"steps":[],"generate":[{"var":"a","value":"1"},{"var":"a","value":"2"}]}}`,
		`{"name":"x","flow":{"steps":[],"generate":[{"var":"a","value":"1","saveTo":"disk"}]}}`,
		`{"name":"x","flow":{"steps":[],"generate":{}}}`,
		`{"name":"x","flow":{"steps":[{"type":"input"}]}}`,
		`{"name":"x","flow":{"steps":[{"type":"file"}]}}`,
		`{"name":"x","flow":{"steps":[{"id":"f","type":"file"},{"type":"upload","file":"f"}]}}`,
		`{"name":"x","flow":{"steps":[{"id":"f","type":"file"},{"type":"upload","url":"http://x"}]}}`,
		`{"name":"x","flow":{"steps":[{"id":"f","type":"file"},{"type":"upload","url":"http://x","file":"g"}]}}`,
		`{"name":"x","flow":{"steps":[{"id":"f","type":"input","var":"a"},{"type":"upload","url":"http://x","file":"f"}]}}`,
		`{"name":"x","flow":{"steps":[{"id":"f","type":"file"},{"type":"upload","url":"http://x","file":"f","method":"GET"}]}}`,
		`{"name":"x","flow":{"steps":[{"type":"input","var":"a b"}]}}`,
		`{"name":"x","flow":{"steps":[{"type":"input","var":"a","choices":{}}]}}`,
		`{"name":"x","flow":{"steps":[{"id":"a","type":"input","var":"c"},{"id":"a","type":"input","var":"d"}]}}`,
		`{"name":"x","flow":{"steps":[{"type":"input","var":"c","branches":[{"when":{},"then":{"end":"fail"}}]}]}}`,
		`{"name":"x","flow":{"steps":[{"type":"input","var":"c","branches":[{"when":{"field":"a","error":true},"then":{"end":"fail"}}]}]}}`,
		`{"name":"x","flow":{"steps":[{"type":"input","var":"c","branches":[{"when":{"field":"a"},"then":{"goto":"nope"}}]}]}}`,
		`{"name":"x","flow":{"steps":[{"type":"input","var":"c","branches":[{"when":{"field":"a"},"then":{"end":"maybe"}}]}]}}`,
		`{"name":"x","flow":{"steps":[{"id":"s","type":"input","var":"c","branches":[{"when":{"field":"a"},"then":{"goto":"s","end":"fail"}}]}]}}`,
	} {
		mustDo(t, h, "POST", "/rpcflows", bad, 400, nil)
	}

	// exported passkey steps name their flow
	var res importResult
	body := `[` + flowJSON("renamed", steps) + `,` + flowJSON("renamed", `[{"type":"passkey","passkeyFlow":"login"}]`) + `]`
	mustDo(t, h, "POST", "/rpcflows/import", body, 200, &res)
	if res.Imported != 1 || res.Skipped != 1 || res.Renamed != 1 || res.Items[0].ID != f.ID || res.Items[1].Name != "renamed (2)" {
		t.Errorf("import = %+v", res)
	}
	var l struct{ Items []RPCFlow }
	mustDo(t, h, "GET", "/rpcflows", "", 200, &l)
	if len(l.Items) != 2 {
		t.Errorf("flows = %+v", l.Items)
	}
	mustDo(t, h, "DELETE", fmt.Sprintf("/rpcflows/%d", f.ID), "", 204, nil)
	mustDo(t, h, "DELETE", fmt.Sprintf("/rpcflows/%d", f.ID), "", 404, nil)
}

func TestImportPasskeyFlows(t *testing.T) {
	s, _ := openTestStore(t)
	h := s.Handler()
	var stored PasskeyFlow
	mustDo(t, h, "POST", "/flows", `{"name":"login","kind":"login","flow":{"origin":"https://localhost"}}`, 200, &stored)

	var res importResult
	body := `{"items":[
		{"name":"login","kind":"login","flow":{"origin":"https://localhost"}},
		{"name":"login","kind":"register","flow":{"origin":"https://localhost"}},
		{"name":"signup","kind":"register","flow":{}}
	]}`
	mustDo(t, h, "POST", "/flows/import", body, 200, &res)
	if res.Imported != 2 || res.Skipped != 1 || res.Renamed != 1 || res.Items[0].ID != stored.ID || res.Items[1].Name != "login (2)" {
		t.Errorf("import = %+v", res)
	}
	mustDo(t, h, "POST", "/flows/import", body, 200, &res)
	if res.Imported != 0 || res.Skipped != 3 {
		t.Errorf("second import = %+v", res)
	}
	// nothing is imported if any item is bad
	mustDo(t, h, "POST", "/flows/import", `[{"name":"new","kind":"login","flow":{}},{"name":"bad","kind":"x","flow":{}}]`, 400, nil)
	var l struct{ Items []PasskeyFlow }
	mustDo(t, h, "GET", "/flows", "", 200, &l)
	if len(l.Items) != 3 {
		t.Errorf("%d flows, want 3", len(l.Items))
	}
	mustDo(t, h, "POST", "/flows/import", `{}`, 400, nil)
}

func TestWorkspaceRouting(t *testing.T) {
	s, _ := openTestStore(t)
	h := s.Handler()
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{"POST", "/drafts", 405},
		{"GET", "/drafts/1", 404},
		{"GET", "/environments/1", 405},
		{"GET", "/environments/import", 405},
		{"DELETE", "/environments/0", 404},
		{"GET", "/rpcflows/1", 405},
		{"GET", "/rpcflows/import", 405},
		{"DELETE", "/rpcflows/x", 404},
		{"GET", "/flows/import", 405},
	} {
		if code, body := do(t, h, tc.method, tc.path, ""); code != tc.want {
			t.Errorf("%s %s: status %d (%s), want %d", tc.method, tc.path, code, strings.TrimSpace(body), tc.want)
		}
	}
}

// TestMigrateToWorkspace opens a database made before drafts, environments
// and RPC flows existed.
func TestMigrateToWorkspace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range migrations[:3] {
		if m.sql != "" {
			if _, err := db.Exec(m.sql); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := db.Exec(`PRAGMA user_version = 3;
		INSERT INTO passkey_flows (name, kind, flow, created_at, updated_at) VALUES ('f', 'login', '{}', 't', 't')`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = s.Close() }()
	h := s.Handler()
	var envs struct{ Items []Environment }
	mustDo(t, h, "GET", "/environments", "", 200, &envs)
	if len(envs.Items) != 1 || !envs.Items[0].Global {
		t.Errorf("environments after migration = %+v", envs.Items)
	}
	var flows struct{ Items []PasskeyFlow }
	mustDo(t, h, "GET", "/flows", "", 200, &flows)
	if len(flows.Items) != 1 {
		t.Errorf("passkey flows after migration = %+v", flows.Items)
	}
	mustDo(t, h, "PUT", "/drafts", `{"target":"a","service":"s","method":"m","draft":{}}`, 204, nil)
	mustDo(t, h, "GET", "/rpcflows", "", 200, nil)
	if code, _ := do(t, h, "GET", "/environments", ""); code != http.StatusOK {
		t.Errorf("status %d", code)
	}
}
