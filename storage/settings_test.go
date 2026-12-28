package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"testing"
)

type importedSettings struct {
	Imported, Skipped []string
	Settings          settings
}

func addEnvironment(t *testing.T, s *Store, name string) Environment {
	t.Helper()
	var e Environment
	mustDo(t, s.Handler(), "POST", "/environments", fmt.Sprintf(`{"name":%q,"vars":[{"name":"env","value":%q}]}`, name, name), 200, &e)
	return e
}

func TestSettings(t *testing.T) {
	s, _ := openTestStore(t)
	h := s.Handler()
	var topics []string
	s.OnChange(func(topic string) { topics = append(topics, topic) })
	dev := addEnvironment(t, s, "dev")

	get := func(target string) settings {
		t.Helper()
		var got settings
		mustDo(t, h, "GET", "/settings?target="+target, "", 200, &got)
		return got
	}
	if got := get(""); len(got.Scopes) != 0 || got.EnvironmentID != 0 {
		t.Errorf("new settings = %+v", got)
	}
	for _, target := range []string{"", "a"} {
		mustDo(t, h, "PUT", "/settings/scope", fmt.Sprintf(`{"target":%q,"scope":"global","headers":[{"name":"x","value":"1"},{"name":"y","enabled":false},{"name":""}]}`, target), 204, nil)
		mustDo(t, h, "PUT", "/settings/environment", fmt.Sprintf(`{"target":%q,"environmentId":%d}`, target, dev.ID), 204, nil)
		got := get(target)
		want := []HeaderRow{{"x", "1", true}, {"y", "", false}, {"", "", true}}
		if !reflect.DeepEqual(got.Scopes["global"], want) || got.EnvironmentID != dev.ID {
			t.Errorf("settings of %q = %+v", target, got)
		}
	}
	if got := get("b"); len(got.Scopes) != 0 || got.EnvironmentID != 0 {
		t.Errorf("settings of another target = %+v", got)
	}
	if !slices.Contains(topics, "settings") || slices.Contains(topics, "history") {
		t.Errorf("topics = %q", topics)
	}

	for _, bad := range []string{
		`{"scope":"global","headers":[]}`, `{"target":"a","scope":"global"}`, `{"target":"a","scope":"pkg:","headers":[]}`,
		`{"target":"a","scope":"x:y","headers":[]}`, `{"target":"a","headers":[]}`, `{"target":"a","scope":"global","headers":{}}`,
	} {
		mustDo(t, h, "PUT", "/settings/scope", bad, 400, nil)
	}
	for _, bad := range []string{`{"environmentId":0}`, `{"target":"a"}`, `{"target":"a","environmentId":1}`, `{"target":"a","environmentId":99}`} {
		mustDo(t, h, "PUT", "/settings/environment", bad, 400, nil)
	}
	mustDo(t, h, "GET", "/settings", "", 400, nil)

	mustDo(t, h, "DELETE", fmt.Sprintf("/environments/%d", dev.ID), "", 204, nil)
	if got := get("a"); got.EnvironmentID != 0 {
		t.Errorf("deleted environment is still selected: %+v", got)
	}
}

func TestImportSettings(t *testing.T) {
	s, _ := openTestStore(t)
	h := s.Handler()
	dev := addEnvironment(t, s, "dev")
	imp := func(body string) importedSettings {
		t.Helper()
		var got importedSettings
		mustDo(t, h, "POST", "/settings/import", body, 200, &got)
		return got
	}

	body := fmt.Sprintf(`{"target":"a","scopes":{"global":[{"name":"x","value":"1"}],"svc:s":{"a":1},"bad":[{"name":"n"}],"pkg:p":[]},"environmentId":%d}`, dev.ID)
	got := imp(body)
	if !reflect.DeepEqual(got.Imported, []string{"global"}) || len(got.Skipped) != 0 || got.Settings.EnvironmentID != dev.ID || len(got.Settings.Scopes) != 1 {
		t.Errorf("first import = %+v", got)
	}
	if got = imp(body); len(got.Imported) != 0 || len(got.Skipped) != 0 {
		t.Errorf("same import again = %+v", got)
	}
	got = imp(`{"target":"a","scopes":{"global":[{"name":"x","value":"2"}]},"environmentId":0}`)
	if !reflect.DeepEqual(got.Skipped, []string{"global"}) || got.Settings.Scopes["global"][0].Value != "1" || got.Settings.EnvironmentID != dev.ID {
		t.Errorf("import of other headers = %+v", got)
	}

	// headers that were removed don't come back
	mustDo(t, h, "PUT", "/settings/scope", `{"target":"a","scope":"global","headers":[]}`, 204, nil)
	if got = imp(body); len(got.Imported) != 0 || len(got.Settings.Scopes["global"]) != 0 {
		t.Errorf("import into an emptied scope = %+v", got)
	}

	// an import without a (valid) environment settles the selection too
	for target, id := range map[string]int64{"b": 0, "c": 99, "d": 1} {
		if got = imp(fmt.Sprintf(`{"target":%q,"environmentId":%d}`, target, id)); got.Settings.EnvironmentID != 0 {
			t.Errorf("%s: selected %d", target, got.Settings.EnvironmentID)
		}
		if got = imp(fmt.Sprintf(`{"target":%q,"environmentId":%d}`, target, dev.ID)); got.Settings.EnvironmentID != 0 {
			t.Errorf("%s: a later import selected %d", target, got.Settings.EnvironmentID)
		}
	}
	mustDo(t, h, "POST", "/settings/import", `{"scopes":{}}`, 400, nil)
}

func TestPermissions(t *testing.T) {
	s, _ := openTestStore(t)
	h, ctx := s.Handler(), context.Background()
	dev, prod := addEnvironment(t, s, "dev"), addEnvironment(t, s, "prod")
	allow := func(e Environment, uses ...string) Permission {
		t.Helper()
		p, err := s.Allow(ctx, Permission{Target: "a", EnvironmentID: e.ID, Environment: e.Name, Service: "s", Method: "M", ShowValues: len(uses) == 0, Uses: uses})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	first := allow(dev, "z", "b")
	again := allow(dev, "a", "b")
	if again.ID != first.ID || !slices.Equal(again.Uses, []string{"a", "b", "z"}) || again.Environment != "dev" {
		t.Errorf("merged permission = %+v", again)
	}
	if p := allow(dev); !p.ShowValues || len(p.Uses) != 3 {
		t.Errorf("replaced ShowValues = %+v", p)
	}
	none, other := allow(Environment{}), allow(prod)

	count := func(want ...int64) {
		t.Helper()
		all, err := s.Permissions(ctx, "a")
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for _, p := range all {
			ids = append(ids, p.ID)
		}
		slices.Sort(ids)
		if !slices.Equal(ids, want) {
			t.Errorf("permissions %v, want %v", ids, want)
		}
	}
	count(first.ID, none.ID, other.ID)

	mustDo(t, h, "PUT", "/settings/environment", fmt.Sprintf(`{"target":"a","environmentId":%d}`, prod.ID), 204, nil)
	cc, err := s.CallContext(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	if len(cc.Permissions) != 1 || cc.Permissions[0].ID != other.ID || cc.Environment == nil || cc.Environment.Name != "prod" || len(cc.Environments) != 3 || !cc.Globals.Global {
		t.Errorf("call context = %+v", cc)
	}

	// changing variables keeps the permission; a new name ends it
	mustDo(t, h, "PUT", fmt.Sprintf("/environments/%d", dev.ID), `{"name":"dev","vars":[{"name":"n","value":"v"}]}`, 200, nil)
	count(first.ID, none.ID, other.ID)
	mustDo(t, h, "PUT", fmt.Sprintf("/environments/%d", dev.ID), `{"name":"staging"}`, 200, nil)
	count(none.ID, other.ID)
	mustDo(t, h, "DELETE", fmt.Sprintf("/environments/%d", prod.ID), "", 204, nil)
	count(none.ID)

	for _, p := range []Permission{
		{EnvironmentID: dev.ID, Environment: "dev"}, {EnvironmentID: prod.ID, Environment: "prod"},
		{Environment: "dev"}, {EnvironmentID: cc.Globals.ID, Environment: globalsName},
	} {
		if _, err := s.Allow(ctx, p); !errors.Is(err, ErrEnvironmentChanged) {
			t.Errorf("Allow(%+v) = %v", p, err)
		}
	}

	if ok, err := s.SetShowValues(ctx, "b", none.ID, false); ok || err != nil {
		t.Errorf("changed another target's permission: %v, %v", ok, err)
	}
	if ok, err := s.RemovePermission(ctx, "a", none.ID); !ok || err != nil {
		t.Errorf("remove: %v, %v", ok, err)
	}
	count()
}

func TestCallContextIsConsistent(t *testing.T) {
	s, _ := openTestStore(t)
	h, ctx := s.Handler(), context.Background()
	envs := []Environment{addEnvironment(t, s, "dev"), addEnvironment(t, s, "prod")}
	set := func(i int) {
		// the scope is written first, so a mix would show as a mismatch of
		// more than one step; both belong to one transaction per reader
		err := s.inTx(ctx, func(tx *sql.Tx) error {
			if err := putScope(ctx, tx, "a", "global", []HeaderRow{{"env", envs[i%2].Name, true}}); err != nil {
				return err
			}
			return selectEnvironment(ctx, tx, "a", envs[i%2].ID)
		})
		if err != nil {
			t.Error(err)
		}
	}
	set(0)
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range 100 {
			set(i)
		}
	})
	for range 100 {
		cc, err := s.CallContext(ctx, "a")
		if err != nil {
			t.Fatal(err)
		}
		if cc.Scopes["global"][0].Value != cc.Environment.Name || cc.Environment.Vars[0].Value != cc.Environment.Name {
			t.Fatalf("mixed context: %+v", cc)
		}
	}
	wg.Wait()
	mustDo(t, h, "GET", "/settings?target=a", "", 200, nil)
}

func TestAssistantHistory(t *testing.T) {
	s, _ := openTestStore(t)
	h, ctx := s.Handler(), context.Background()
	mustDo(t, h, "POST", "/history", `{"target":"a","item":{"source":"assistant","service":"s","method":"Forged","startTime":"2026-01-01T00:00:00Z"}}`, 200, nil)
	var last int64
	for i := range maxHistoryPerTarget + 50 {
		id, err := s.AddAssistantCall(ctx, "a", []byte(historyItemJSON(fmt.Sprintf("M%d", i), fmt.Sprintf("2026-02-01T00:00:00.%03dZ", i))))
		if err != nil {
			t.Fatal(err)
		}
		last = id
	}
	var l historyList
	mustDo(t, h, "GET", historyPath("a"), "", 200, &l)
	if len(l.Items) != maxHistoryPerTarget+1 || l.Items[0]["source"] != "assistant" {
		t.Fatalf("%d entries, first %v", len(l.Items), l.Items[0])
	}
	if e := l.Items[len(l.Items)-1]; e["method"] != "Forged" || e["source"] != nil {
		t.Errorf("the user's entry = %v", e)
	}
	for _, c := range []struct {
		q    HistoryQuery
		want int
	}{{HistoryQuery{ID: last}, 1}, {HistoryQuery{Method: "Forged"}, 1}, {HistoryQuery{Service: "s"}, 1}, {HistoryQuery{Limit: 7}, 7}, {HistoryQuery{ID: 1, Service: "x"}, 0}} {
		if got, err := s.History(ctx, "a", c.q); err != nil || len(got) != c.want {
			t.Errorf("%+v: %d entries, %v; want %d", c.q, len(got), err, c.want)
		}
	}
	if got, err := s.History(ctx, "b", HistoryQuery{ID: last}); err != nil || len(got) != 0 {
		t.Errorf("found another target's entry: %s, %v", got, err)
	}
}

func TestMigrateToSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	saved := migrations
	migrations = saved[:4]
	s, err := Open(path)
	migrations = saved
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO history (target, service, method, start_time, item) VALUES ('a', 's', 'm', '2026-01-01T00:00:00.000000000Z', '{"service":"s","method":"m","startTime":"2026-01-01T00:00:00Z"}');
		INSERT INTO environments (name, vars, created_at, updated_at) VALUES ('dev', '[{"name":"n","value":"v","enabled":true}]', '', '');
		INSERT INTO drafts VALUES ('a', 's', 'm', '{}', '')`); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()

	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	cc, err := s.CallContext(context.Background(), "a")
	if err != nil || len(cc.Environments) != 2 || cc.Environments[1].Vars[0].Value != "v" {
		t.Errorf("environments after migration: %+v, %v", cc, err)
	}
	var l historyList
	mustDo(t, s.Handler(), "GET", historyPath("a"), "", 200, &l)
	if len(l.Items) != 1 || l.Items[0]["source"] != nil {
		t.Errorf("history after migration: %v", l.Items)
	}
	mustDo(t, s.Handler(), "GET", "/drafts?target=a", "", 200, nil)
}
