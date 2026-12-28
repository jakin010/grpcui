package reqvars

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func readFixture(t *testing.T, name string, dest any) {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, dest); err != nil {
		t.Fatal(err)
	}
}

func compact(t *testing.T, raw []byte) string {
	t.Helper()
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	return b.String()
}

// sameJSON ignores how strings are escaped, but not the order of keys.
func sameJSON(t *testing.T, got, want []byte) bool {
	t.Helper()
	norm := func(raw []byte) string {
		var w jsonWalker
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := w.value(dec, "", false, true); err != nil {
			t.Fatalf("%v: %s", err, raw)
		}
		return w.sent.String()
	}
	return norm(got) == norm(want)
}

func fixtureVars(t *testing.T) (Vars, []struct {
	Input, Output json.RawMessage
	Missing       []string
	GoError       bool
}) {
	var f struct {
		Envs  [][]NamedVar
		Cases []struct {
			Input, Output json.RawMessage
			Missing       []string
			GoError       bool
		}
	}
	readFixture(t, "substitution.json", &f)
	return Merge(f.Envs...), f.Cases
}

func TestSubstitution(t *testing.T) {
	vars, cases := fixtureVars(t)
	for _, c := range cases {
		res, err := vars.JSON(c.Input)
		if c.GoError {
			if !errors.Is(err, ErrDuplicateKey) {
				t.Errorf("%s: error %v, want ErrDuplicateKey", c.Input, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.Input, err)
			continue
		}
		if !sameJSON(t, res.Sent, c.Output) {
			t.Errorf("%s = %s, want %s", c.Input, res.Sent, compact(t, c.Output))
		}
		if string(res.Shown) != string(res.Sent) {
			t.Errorf("%s: shown %s, sent %s", c.Input, res.Shown, res.Sent)
		}
		if strings.Join(res.Missing, "|") != strings.Join(c.Missing, "|") {
			t.Errorf("%s: missing %q, want %q", c.Input, res.Missing, c.Missing)
		}
	}
}

func TestHeaders(t *testing.T) {
	var cases []struct {
		Name              string
		Defaults, Request []Row
		Scopes            map[string][]Row
		Skip              []string
		Sent              [][2]string
	}
	readFixture(t, "headers.json", &cases)
	for _, c := range cases {
		layers := append(Chain(c.Defaults, c.Scopes, "a.b.Svc", "M"), Skip(c.Skip), Layer{"request", c.Request})
		got := [][2]string{}
		for _, h := range Resolve(layers) {
			got = append(got, [2]string{h.Name, h.Value})
		}
		if !reflect.DeepEqual(got, c.Sent) {
			t.Errorf("%s: %q, want %q", c.Name, got, c.Sent)
		}
	}
}

func TestChain(t *testing.T) {
	for svc, want := range map[string]string{
		"a.b.c.Svc": "defaults global pkg:a pkg:a.b pkg:a.b.c svc:a.b.c.Svc mtd:a.b.c.Svc.M",
		"Svc":       "defaults global svc:Svc mtd:Svc.M",
	} {
		var got []string
		for _, l := range Chain(nil, nil, svc, "M") {
			got = append(got, l.Source)
		}
		if s := strings.Join(got, " "); s != want {
			t.Errorf("%s: %s, want %s", svc, s, want)
		}
	}
}

func TestSecrets(t *testing.T) {
	vars := Vars{
		"key":  {Value: "s3cret", Secret: true},
		"obj":  {Value: `{"in":"deep"}`, Secret: true},
		"name": {Value: "bob"},
	}
	res, err := vars.JSON(json.RawMessage(`{"a":{"b.c":["{{key}}","{{key}} {{name}}"]},"{{key}}":"{{key}}","o":"{{obj}}",` +
		`"labels":{"{{key}}":1},"{key}":"{{key}}","n":9007199254740993,"f":1.0,"id":"{{$uuid}}"}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"s3cret", "deep"} {
		if strings.Contains(string(res.Shown), s) {
			t.Errorf("shown has %q: %s", s, res.Shown)
		}
		if !strings.Contains(string(res.Sent), s) {
			t.Errorf("sent lacks %q: %s", s, res.Sent)
		}
	}
	for _, s := range []string{`"{{key}} bob"`, `"o":"{{obj}}"`, `9007199254740993`, `1.0`} {
		if !strings.Contains(string(res.Shown), s) {
			t.Errorf("shown lacks %s: %s", s, res.Shown)
		}
	}
	want := []SecretUse{
		{"key", `body:a.b\.c`}, {"key", "body:{key}"}, {"key", "body:{{key}}"}, {"obj", "body:o"},
		{"key", "body:labels.{key}"}, {"key", `body:\{key}`},
	}
	if !reflect.DeepEqual(res.Secrets, want) {
		t.Errorf("secrets %q, want %q", res.Secrets, want)
	}
	if !reflect.DeepEqual(res.Used, []string{"key", "name", "obj"}) {
		t.Errorf("used %q", res.Used)
	}
	id := regexp.MustCompile(`"id":"[0-9a-f-]{36}"`)
	if a, b := id.Find(res.Sent), id.Find(res.Shown); a == nil || !bytes.Equal(a, b) {
		t.Errorf("generated value sent %s, shown %s", a, b)
	}
}

func TestDuplicateKeys(t *testing.T) {
	vars := Vars{"a": {Value: "x"}, "b": {Value: "x"}, "dup": {Value: `[{"k":1,"\u006b":2}]`, Secret: true}}
	for _, in := range []string{`{"a":1,"a":2}`, `{"{{a}}":1,"{{b}}":2}`, `{"a":1,"\u0061":2}`, `[{"n":{"a":1,"a":1}}]`, `"{{dup}}"`} {
		if _, err := vars.JSON(json.RawMessage(in)); !errors.Is(err, ErrDuplicateKey) {
			t.Errorf("%s: %v", in, err)
		}
	}
	for _, in := range []string{``, `{`, `1 2`, `{"a":1}]`, `[1,]`} {
		if _, err := vars.JSON(json.RawMessage(in)); err == nil {
			t.Errorf("%q: no error", in)
		}
	}
}

func TestSensitive(t *testing.T) {
	for _, n := range []string{"jwt", "sessionCookie", "userPin", "db_pass", "PIN", "accessToken", "x-api-key", "Authorization", "pin2"} {
		if !Sensitive(n) {
			t.Errorf("%s is not sensitive", n)
		}
	}
	for _, n := range []string{"shipping", "passenger", "spinner", "email", "opinion", "compass"} {
		if Sensitive(n) {
			t.Errorf("%s is sensitive", n)
		}
	}
}

func TestBuiltins(t *testing.T) {
	patterns := map[string]string{
		"$uuid":  `[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}`,
		"$email": `[a-z]+\.[a-z]+\.[0-9a-f]{4}@example\.com`, "$username": `[a-z]+_[a-z]+_[0-9a-f]{4}`,
		"$firstName": `[A-Z][a-z]+`, "$lastName": `[A-Z][a-z]+`, "$fullName": `[A-Z][a-z]+ [A-Z][a-z]+`,
		"$phone": `\+1555\d{7}`, "$password": `[A-Z][a-z]+-[a-z]+-[1-9]\d\d!`, "$randomInt": `[1-9]\d{0,5}|1000000`,
		"$randomString": `[0-9a-f]{12}`, "$word": `[a-z]+`, "$timestamp": `\d{10}`, "$timestampMs": `\d{13}`,
		"$isoTimestamp": `\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ`, "$date": `\d{4}-\d\d-\d\d`,
	}
	if len(Builtins()) != len(patterns) {
		t.Fatalf("%d built-ins, want %d", len(Builtins()), len(patterns))
	}
	for _, n := range Builtins() {
		re := regexp.MustCompile(`^(` + patterns[n] + `)$`)
		for range 1000 {
			if s := (Vars{}).Text("{{" + n + "}}").Sent; !re.MatchString(s) {
				t.Fatalf("%s made %q", n, s)
			}
		}
	}
}
