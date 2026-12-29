package flows

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jhump/protoreflect/desc"
	"github.com/jhump/protoreflect/desc/protoparse"

	"github.com/fullstorydev/grpcui"
	"github.com/fullstorydev/grpcui/internal/reqvars"
)

const testProto = `syntax = "proto3";
package t;
message Req {
  string id = 1; string note = 2; bytes raw = 3; Req child = 4; repeated string tags = 5; string json = 6; int32 n = 7;
}
message Item { string name = 1; int32 n = 2; }
message Ok { string id = 1; }
message Denied { string why = 1; }
message Resp {
  string text = 1; double score = 2; repeated Item items = 3; bytes raw = 4; repeated string tags = 5; repeated bytes blobs = 6;
  oneof result { Ok ok = 7; Denied denied = 8; }
}
service S {
  rpc Get(Req) returns (Resp);
  rpc Begin(Req) returns (Resp);
  rpc Finish(Req) returns (Resp);
}`

type scenario struct {
	Name       string                      `json:"name"`
	Vars       []reqvars.NamedVar          `json:"vars"`
	Scopes     map[string][]Header         `json:"scopes"`
	Flow       Flow                        `json:"flow"`
	Replies    map[string][]*scriptedReply `json:"replies"`
	Answers    []json.RawMessage           `json:"answers"`
	Credential json.RawMessage             `json:"credential"`
	Passkeys   []scriptedPasskey           `json:"passkeys"`
	Uploads    []struct {
		Code, Error string
		Message     json.RawMessage
		Headers     []Header
	} `json:"uploads"`
	PasskeyFlows []struct {
		ID   int64      `json:"id"`
		Name string     `json:"name"`
		Kind string     `json:"kind"`
		Flow PasskeyDef `json:"flow"`
	} `json:"passkeyFlows"`
}

type scriptedReply struct {
	Message           json.RawMessage `json:"message"`
	Headers, Trailers []Header
	Error             *struct {
		Code    int    `json:"code"`
		Name    string `json:"name"`
		Message string `json:"message"`
	} `json:"error"`
}

type scriptedPasskey struct {
	ID           int64  `json:"id"`
	RPID         string `json:"rpId"`
	CredentialID string `json:"credentialId"`
}

// scripted is a Host that answers as a scenario says, and writes down what
// it is asked, like testdata/browser.js.
type scripted struct {
	t       *testing.T
	s       *scenario
	methods map[string]*desc.MethodDescriptor
	trace   []any
	uploads bool
}

func (h *scripted) log(v map[string]any) { h.trace = append(h.trace, v) }

func (h *scripted) Vars(context.Context) (reqvars.Vars, error) { return reqvars.Merge(h.s.Vars), nil }

func (h *scripted) Method(service, method string) *desc.MethodDescriptor {
	return h.methods[service+"."+method]
}

var codeNames = map[int]string{5: "NOT_FOUND", 7: "PERMISSION_DENIED", 13: "INTERNAL"}

func (h *scripted) Call(ctx context.Context, c Call, data json.RawMessage, run reqvars.Vars, _ string) Reply {
	vars, _ := h.Vars(ctx)
	for n, v := range run {
		vars[n] = v
	}
	body, err := vars.JSON(data)
	if err != nil {
		h.t.Fatal(err)
	}
	rows := map[string][]reqvars.Row{}
	for scope, list := range h.s.Scopes {
		for _, r := range list {
			rows[scope] = append(rows[scope], reqvars.Row{Name: r.Name, Value: r.Value, Enabled: r.On()})
		}
	}
	own := reqvars.Layer{Source: "request"}
	for _, r := range c.Request.Metadata {
		own.Rows = append(own.Rows, reqvars.Row{Name: r.Name, Value: r.Value, Enabled: r.On()})
	}
	headers := [][]string{}
	for _, r := range reqvars.Resolve(append(reqvars.Chain(nil, rows, c.Service, c.Method), own)) {
		headers = append(headers, []string{vars.Text(r.Name).Sent, vars.Text(r.Value).Sent})
	}
	name := c.Service + "." + c.Method
	h.log(map[string]any{"call": name, "data": body.Sent, "headers": headers})
	list := h.s.Replies[name]
	if len(list) == 0 {
		return Reply{Message: json.RawMessage("{}")}
	}
	if len(list) > 1 {
		h.s.Replies[name] = list[1:]
	}
	r := Reply{Message: list[0].Message, Headers: list[0].Headers, Trailers: list[0].Trailers}
	if e := list[0].Error; e != nil {
		r = Reply{Code: codeNames[e.Code], Err: &Error{Text: e.Name + ": " + e.Message}}
	}
	return r
}

func (h *scripted) Upload(_ context.Context, f *File, up Upload) Reply {
	headers := [][]string{}
	for _, x := range up.Headers {
		headers = append(headers, []string{x.Name, x.Value})
	}
	method := up.Method
	if method == "" {
		method = "PUT"
	}
	h.log(map[string]any{"upload": method + " " + up.URL, "file": f.Name, "from": up.HeadersFrom, "headers": headers})
	r := h.s.Uploads[0]
	h.s.Uploads = h.s.Uploads[1:]
	rep := Reply{Code: r.Code, Message: r.Message, Headers: r.Headers}
	if r.Error != "" {
		rep.Err = &Error{Text: r.Error}
	}
	return rep
}

func (h *scripted) next(v any) bool {
	if len(h.s.Answers) == 0 {
		return false
	}
	if err := json.Unmarshal(h.s.Answers[0], v); err != nil {
		h.t.Fatal(err)
	}
	h.s.Answers = h.s.Answers[1:]
	return true
}

func (h *scripted) Ask(_ context.Context, q Question) (Answer, error) {
	var a Answer
	if q.Passkeys != nil {
		ids := []int64{}
		for _, p := range q.Passkeys {
			ids = append(ids, p.ID)
		}
		h.log(map[string]any{"choose": ids})
		a.Stop = !h.next(&a.PasskeyID)
		return a, nil
	}
	if q.File {
		h.log(map[string]any{"ask": q.Label, "options": nil, "file": true})
		f := &File{Own: true}
		if a.Stop = !h.next(&f); a.Stop || f == nil {
			return Answer{Stop: true}, nil
		}
		if q.Sums {
			f.Sums = map[string]string{"sha256": "s", "sha256_base64": "sb", "md5": "m", "md5_base64": "mb"}
		}
		return Answer{File: f}, nil
	}
	var labels []string
	for _, o := range q.Options {
		labels = append(labels, o.Label)
	}
	h.log(map[string]any{"ask": q.Label, "options": labels})
	if labels != nil {
		a.Stop = !h.next(&a.Option)
	} else {
		a.Stop = !h.next(&a.Text)
	}
	return a, nil
}

func (h *scripted) SetVariable(_ context.Context, v Variable) error {
	if v.SaveTo != "flow" {
		e := map[string]any{"set": v.Name, "value": v.Value, "to": v.SaveTo}
		if h.uploads {
			e["secret"] = v.Secret
		}
		h.log(e)
	}
	return nil
}

func (h *scripted) SetHeader(_ context.Context, name, value string, _ Variable) error {
	if h.s.Scopes == nil {
		h.s.Scopes = map[string][]Header{}
	}
	h.s.Scopes["global"] = append(h.s.Scopes["global"], Header{Name: name, Value: value})
	return nil
}

func (h *scripted) StepChanged(s StepRun) {
	if s.State != StepRunning {
		state := s.State
		if state == StepStopped {
			state = "skipped"
		}
		h.log(map[string]any{"step": s.Number, "state": state})
	}
}

func (h *scripted) Passkeys(_ context.Context, rpID string) ([]Passkey, error) {
	var out []Passkey
	for _, p := range h.s.Passkeys {
		if p.RPID == rpID {
			out = append([]Passkey{{ID: p.ID, RPID: p.RPID, CredentialID: p.CredentialID}}, out...)
		}
	}
	return out, nil
}

func (h *scripted) CreatePasskey(_ context.Context, options json.RawMessage, origin string) (Passkey, json.RawMessage, error) {
	h.log(map[string]any{"create": options, "origin": origin, "id": 0})
	return Passkey{ID: 99}, h.s.Credential, nil
}

func (h *scripted) Sign(_ context.Context, options json.RawMessage, origin string, id int64) (Passkey, json.RawMessage, error) {
	h.log(map[string]any{"sign": options, "origin": origin, "id": id})
	return Passkey{ID: id}, h.s.Credential, nil
}

func (h *scripted) ConfirmPasskey(context.Context, int64) error {
	h.log(map[string]any{"passkey": "POST /passkeys/99/confirm"})
	return nil
}

func (h *scripted) DiscardPasskey(context.Context, int64) error {
	h.log(map[string]any{"passkey": "DELETE /passkeys/99"})
	return nil
}

// generic turns v into plain JSON values, to compare it.
func generic(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestBrowser runs flows with this package and with the web form's code, and
// checks that both do the same.
func TestBrowser(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	fds, err := (protoparse.Parser{Accessor: protoparse.FileContentsFromMap(map[string]string{"t.proto": testProto})}).ParseFiles("t.proto")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/scenarios.json")
	if err != nil {
		t.Fatal(err)
	}
	var in map[string]json.RawMessage
	var scenarios []*scenario
	var checks []struct {
		Value   json.RawMessage `json:"value"`
		InError bool            `json:"inError"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(in["scenarios"], &scenarios); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(in["violations"], &checks); err != nil {
		t.Fatal(err)
	}

	methods := map[string]*desc.MethodDescriptor{}
	schemas := map[string]json.RawMessage{}
	h := grpcui.RPCMetadataHandler(fds[0].FindService("t.S").GetMethods(), fds)
	for _, md := range fds[0].FindService("t.S").GetMethods() {
		name := md.GetFullyQualifiedName()
		methods[name] = md
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/metadata?method="+name, nil))
		schemas[name] = w.Body.Bytes()
	}
	if in["schemas"], err = json.Marshal(schemas); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(in)
	file := filepath.Join(t.TempDir(), "in.json")
	if err := os.WriteFile(file, body, 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, "testdata/browser.js", "../resources/webform/webform.js", file)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v\n%s", err, stderr.String())
	}
	var browser struct {
		Traces     [][]any `json:"traces"`
		Violations []any   `json:"violations"`
		Addresses  []string
	}
	if err := json.Unmarshal(out, &browser); err != nil {
		t.Fatal(err)
	}
	if len(browser.Traces) != len(scenarios) || len(scenarios) == 0 {
		t.Fatalf("%d traces of %d scenarios", len(browser.Traces), len(scenarios))
	}

	for i, s := range scenarios {
		t.Run(s.Name, func(t *testing.T) {
			host := &scripted{t: t, s: s, methods: methods, uploads: len(s.Uploads) > 0}
			var pks []*PasskeyFlow
			for _, f := range s.PasskeyFlows {
				pks = append(pks, &PasskeyFlow{ID: f.ID, Name: f.Name, Kind: f.Kind, PasskeyDef: f.Flow})
			}
			end := Run(context.Background(), &s.Flow, pks, host, Options{})
			text := end.Label
			if end.Err != nil {
				// there it is always the user who stops a run
				text = strings.Replace(end.Err.Text, "Stopped at", "Stopped by you at", 1)
			}
			if host.uploads { // here the host does it
				text = reqvars.HideQueries(text, true)
			}
			host.log(map[string]any{"end": end.Kind, "text": text, "detail": end.Detail})
			got, _ := generic(t, host.trace).([]any)
			want := browser.Traces[i]
			if testing.Verbose() {
				for _, e := range got {
					b, _ := json.Marshal(e)
					t.Logf("%s", b)
				}
			}
			for j := range max(len(got), len(want)) {
				var g, w any
				if j < len(got) {
					g = got[j]
				}
				if j < len(want) {
					w = want[j]
				}
				if !reflect.DeepEqual(g, w) {
					gb, _ := json.Marshal(g)
					wb, _ := json.Marshal(w)
					t.Fatalf("event %d:\n   here: %s\nbrowser: %s", j+1, gb, wb)
				}
			}
		})
	}
	var addresses, hidden []string
	if err := json.Unmarshal(in["addresses"], &addresses); err != nil {
		t.Fatal(err)
	}
	for _, a := range addresses {
		hidden = append(hidden, reqvars.HideQueries(a, false), reqvars.HideQueries(a, true), reqvars.HideQuery(a))
	}
	if !reflect.DeepEqual(hidden, browser.Addresses) {
		t.Errorf("addresses:\n   here: %q\nbrowser: %q", hidden, browser.Addresses)
	}
	for i, c := range checks {
		type v struct {
			Field   string          `json:"field"`
			Reason  string          `json:"reason"`
			Params  json.RawMessage `json:"params"`
			Message string          `json:"message"`
		}
		got := []v{}
		for _, x := range violations(c.Value, c.InError) {
			got = append(got, v{x.Field, x.Reason, x.Params, x.Message})
		}
		if g, w := generic(t, got), browser.Violations[i]; !reflect.DeepEqual(g, w) {
			t.Errorf("violations %d: here %v, browser %v", i, g, w)
		}
	}
}
