package mcpserver

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/jhump/protoreflect/dynamic"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/fullstorydev/grpcui/standalone"
)

const uploadFlow = `{"steps":[
	{"id":"f","type":"file","label":"The clip","extract":[{"var":"fileName","path":"name"},{"var":"fileSize","path":"size"},{"var":"sum","path":"sha256"}]},
	{"type":"rpc","service":"t.S","method":"Get","request":{"data":{"id":"{{fileName}}","n":"{{fileSize}}"}},"extract":[{"var":"where","path":"text"}]},
	{"id":"up","type":"upload","file":"f","url":"{{where}}","headers":[{"name":"x-name","value":"{{fileName}}"}],"extract":[{"var":"etag","from":"header","path":"etag"}]},
	{"type":"rpc","service":"t.S","method":"Other","request":{"data":{"id":"{{etag}}"}}}]}`

// signature is in a parameter whose name doesn't say what it is.
const signature = "Zm9vYmFyMTIzNDU2"

type stored struct {
	mu    sync.Mutex
	files []string // "name: body"
	code  int
}

// newStorage returns a server for files, whose addresses t.S/Get returns.
func newStorage(t *testing.T, e *env) (*stored, string) {
	t.Helper()
	s := &stored{code: 200}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.files = append(s.files, r.Header.Get("X-Name")+": "+string(b))
		if r.URL.Query().Get("st") != signature || r.ContentLength != int64(len(b)) || r.Header.Get("Authorization") != "" {
			t.Errorf("%s, length %d, %v", r.URL, r.ContentLength, r.Header)
		}
		w.Header().Set("ETag", "the-etag")
		w.WriteHeader(s.code)
	}))
	t.Cleanup(srv.Close)
	e.setReply(func(c received, _ grpc.ServerStream, resp *dynamic.Message) error {
		if c.method == "Get" {
			resp.SetFieldByName("text", srv.URL+"/up?st="+signature)
		}
		return nil
	})
	return s, srv.URL
}

func (s *stored) got() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.files, "|")
}

func write(t *testing.T, dir, name, text string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (e *env) decide(ap approvalView, decision string) {
	e.t.Helper()
	if code, out := e.answer(ap.ID, decision, false); code != 200 {
		e.t.Fatal(code, out)
	}
}

func TestUploadFileOutsideFolder(t *testing.T) {
	e := newEnv(t, Options{}, standalone.WithUploads("*"))
	e.openPage()
	st, host := newStorage(t, e)
	e.scope("global", vr{"name": "authorization", "value": "Bearer x", "enabled": true})
	e.addFlow("up", uploadFlow)
	cs := e.connect()
	path := write(t, t.TempDir(), "a.mp4", "hello")

	c := startTool(cs, "run_flow", `{"flow":"up"}`)
	ap := e.waiting(1)[0]
	if s := fmt.Sprint(ap.Flow.Uploads, ap.Flow.Asks); s != "[{PUT {{where}} [header:x-name]}] [a file: The clip]" {
		t.Errorf("card: %s", s)
	}
	e.decide(ap, "always")
	r := e.finish(c)
	r.has(t, `"answer_with":"file"`, `"label":"The clip"`)
	run := r.run(t)
	args := func(file string) string { return fmt.Sprintf(`{"run_id":%q,"file":%q}`, run, file) }

	if r := call(t.Context(), cs, "continue_flow", args(path+"x")); r.code != "invalid_request" {
		t.Errorf("missing file: %s", r.text)
	}
	if r := call(t.Context(), cs, "continue_flow", args(filepath.Dir(path))); r.code != "invalid_request" {
		t.Errorf("a folder: %s", r.text)
	}
	c = startTool(cs, "continue_flow", args(path))
	ap = e.waiting(1)[0]
	if ap.Kind != "file" || ap.File.Path != path || ap.File.Size != 5 || fmt.Sprint(ap.File.Addresses) != "[{{where}}]" {
		t.Errorf("card: %+v", ap.File)
	}
	if code, _ := e.answer(ap.ID, "always", false); code != 400 {
		t.Errorf("a file can be allowed for good: %d", code)
	}
	e.decide(ap, "deny")
	if r := e.finish(c); r.code != "denied" || st.got() != "" {
		t.Errorf("denied: %s", r.text)
	}

	c = startTool(cs, "continue_flow", args(path))
	e.decide(e.waiting(1)[0], "once")
	ap = e.waiting(1)[0]
	if ap.Kind != "upload" || ap.Upload.Origin != host || ap.Upload.Target != host+"/up?…" || ap.Upload.Path != path || fmt.Sprint(ap.Upload.Headers) != "[X-Name]" {
		t.Errorf("card: %+v", ap.Upload)
	}
	if st.got() != "" {
		t.Error("sent without asking")
	}
	e.decide(ap, "always")
	r = e.finish(c)
	if r.status() != "success" || st.got() != "a.mp4: hello" {
		t.Fatalf("%s\n%s", r.text, st.got())
	}
	// it knows the name and the size, but not what is in the file
	r.has(t, `{"name":"fileName","value":"a.mp4"}`, `{"name":"fileSize","value":"5"}`, `{"name":"sum","hidden":true}`, `{"name":"etag","hidden":true}`)
	if calls := e.got(); calls[len(calls)-1].msgs[0] != `{"id":"the-etag"}` {
		t.Errorf("%+v", calls)
	}

	// the server is allowed now, the file isn't
	run = call(t.Context(), cs, "run_flow", `{"flow":"up"}`).run(t)
	c = startTool(cs, "continue_flow", args(path))
	e.decide(e.waiting(1)[0], "once")
	if r := e.finish(c); r.status() != "success" {
		t.Errorf("second run: %s", r.text)
	}
	perms := e.state().Permissions
	if len(perms) != 2 {
		t.Errorf("%+v", perms)
	}
	// another server isn't
	if _, other := newStorage(t, e); other == host {
		t.Fatal("same server")
	}
	run = call(t.Context(), cs, "run_flow", `{"flow":"up"}`).run(t)
	c = startTool(cs, "continue_flow", args(path))
	e.decide(e.waiting(1)[0], "once")
	e.decide(e.waiting(1)[0], "deny")
	if r := e.finish(c); r.status() != "fail" || !strings.Contains(r.text, "denied") {
		t.Errorf("denied upload: %s", r.text)
	}
}

func TestUploadHidesAddress(t *testing.T) {
	e := newEnv(t, Options{}, standalone.WithUploads("127.0.0.1"))
	e.openPage()
	st, _ := newStorage(t, e)
	e.addFlow("up", uploadFlow)
	cs := e.connect()
	c := startTool(cs, "run_flow", `{"flow":"up"}`)
	if code, out := e.answer(e.waiting(1)[0].ID, "once", true); code != 200 {
		t.Fatal(out)
	}
	run := e.finish(c).run(t)
	c = startTool(cs, "continue_flow", fmt.Sprintf(`{"run_id":%q,"file":%q}`, run, write(t, t.TempDir(), "a", "x")))
	e.decide(e.waiting(1)[0], "once") // the file; the server was named
	r := e.finish(c)
	if r.status() != "success" || st.got() != "a: x" {
		t.Fatal(r.text)
	}
	r.has(t, `"text":"{{where}}"`, `{"name":"where","hidden":true}`, `{"name":"etag","value":"the-etag"}`)
	call(t.Context(), cs, "read_history", `{"id":1}`).has(t, "/up?…")
	e.mu.Lock()
	raw := e.raw.String()
	e.mu.Unlock()
	if strings.Contains(raw, signature) {
		t.Error("the assistant got the signature")
	}
	if h := e.must("GET", "/api/history?target=target", nil); strings.Contains(h, signature) {
		t.Errorf("history: %s", h)
	}
}

func TestUploadFromFolder(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	write(t, dir, "in.txt", "inside")
	secret := write(t, outside, "secret.txt", "outside")
	if err := os.Symlink(secret, filepath.Join(dir, "link.txt")); err != nil {
		t.Skip(err)
	}
	for _, all := range []bool{false, true} {
		t.Run(fmt.Sprint("all=", all), func(t *testing.T) {
			e := newEnv(t, Options{FilesDir: dir, AllowAll: all}, standalone.WithUploads("127.0.0.1"))
			e.openPage()
			st, _ := newStorage(t, e)
			e.addFlow("up", uploadFlow)
			cs := e.connect()
			c := startTool(cs, "run_flow", `{"flow":"up"}`)
			if !all {
				e.decide(e.waiting(1)[0], "always")
			}
			r := e.finish(c)
			r.has(t, `"files":[{"name":"in.txt","size":6}]`)
			run := r.run(t)
			bad := []string{"../" + filepath.Base(outside) + "/secret.txt", "link.txt", "nope.txt", "."}
			if all {
				bad = append(bad, secret, filepath.Join(dir, "link.txt"))
			}
			said := map[string]bool{}
			for _, f := range bad {
				r := call(t.Context(), cs, "continue_flow", fmt.Sprintf(`{"run_id":%q,"file":%q}`, run, f))
				if r.code != "invalid_request" {
					t.Errorf("%s: %s", f, r.text)
				}
				said[r.text] = true
			}
			if len(said) != 1 {
				t.Errorf("the answers differ: %v", said)
			}
			if r := call(t.Context(), cs, "continue_flow", fmt.Sprintf(`{"run_id":%q,"file":%q}`, run, filepath.Join(dir, "in.txt"))); r.status() != "success" || st.got() != "in.txt: inside" {
				t.Errorf("%s\n%s", r.text, st.got())
			}
			if all {
				return
			}
			// the user is asked about a link that leads out of it
			run = call(t.Context(), cs, "run_flow", `{"flow":"up"}`).run(t)
			c = startTool(cs, "continue_flow", fmt.Sprintf(`{"run_id":%q,"file":%q}`, run, filepath.Join(dir, "link.txt")))
			ap := e.waiting(1)[0]
			if ap.File.Path != secret {
				t.Errorf("shown as %s", ap.File.Path)
			}
			e.decide(ap, "deny")
			e.finish(c)
		})
	}
}

func TestUploadUserChooses(t *testing.T) {
	e := newEnv(t, Options{}, standalone.WithUploads("127.0.0.1"))
	e.openPage()
	st, _ := newStorage(t, e)
	e.addFlow("up", uploadFlow)
	cs := e.connect()
	c := startTool(cs, "run_flow", `{"flow":"up"}`)
	flowCard := e.waiting(1)[0]
	give := func(id, name, body string) int {
		req, _ := http.NewRequest("POST", e.web.URL+"/assistant/approvals/"+id+"/file", bytes.NewReader([]byte(body)))
		req.Header.Set("x-grpcui-csrf-token", e.csrf)
		req.Header.Set("X-File-Name", url.PathEscape(name))
		resp, err := e.browser.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	if code := give(flowCard.ID, "a", "b"); code != 410 {
		t.Errorf("a file for a flow: %d", code)
	}
	e.decide(flowCard, "always")
	run := e.finish(c).run(t)
	c = startTool(cs, "continue_flow", `{"run_id":"`+run+`","ask_user":true}`)
	ap := e.waiting(1)[0]
	if ap.File.Path != "" {
		t.Errorf("%+v", ap.File)
	}
	if code := give(ap.ID, "../my härt.txt", "from the page"); code != 200 {
		t.Fatal(code)
	}
	r := e.finish(c)
	if r.status() != "success" || st.got() != "my härt.txt: from the page" {
		t.Errorf("%s\n%s", r.text, st.got())
	}
	r.has(t, `{"name":"fileName","hidden":true}`)
	left, _ := filepath.Glob(filepath.Join(os.TempDir(), "grpcui-upload-*"))
	if len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
	if r := call(t.Context(), cs, "continue_flow", `{"run_id":"`+run+`","ask_user":true}`); r.code != "unknown_run" {
		t.Error(r.text)
	}
}

func TestUploadRefusals(t *testing.T) {
	e := newEnv(t, Options{})
	e.addFlow("up", uploadFlow)
	if r := call(t.Context(), e.connect(), "run_flow", `{"flow":"up"}`); r.code != "uploads_off" {
		t.Error(r.text)
	}
	if code, _ := e.page("POST", "/upload/check", vr{"url": "http://a/"}); code != 404 {
		t.Errorf("uploads are on: %d", code)
	}
	e = newEnv(t, Options{AllowAll: true}, standalone.WithUploads("*"))
	e.addFlow("up", uploadFlow)
	if r := call(t.Context(), e.connect(), "run_flow", `{"flow":"up"}`); r.code != "no_files" {
		t.Error(r.text)
	}
	if _, err := New(e.store, Options{FilesDir: filepath.Join(t.TempDir(), "nope")}); err == nil {
		t.Error("a missing folder is accepted")
	}
}

func TestUploadChangedFile(t *testing.T) {
	path := write(t, t.TempDir(), "a", "one")
	o, err := (*folder)(nil).open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer o.close()
	if _, err := o.start(); err != nil {
		t.Error(err)
	}
	write(t, filepath.Dir(path), "a", "longer")
	if _, err := o.start(); err == nil {
		t.Error("a changed file is sent")
	}
}

func TestUploadUsesAndExport(t *testing.T) {
	e := newEnv(t, Options{}, standalone.WithUploads("*"))
	e.openPage()
	e.globals(vr{"name": "bucketKey", "value": "sekret-key-1", "enabled": true, "secret": true})
	e.addFlow("up", `{"steps":[{"id":"f","type":"file"},{"type":"upload","method":"POST","file":"f","url":"{{host}}/x?sig=literal-sig-1&k={{bucketKey}}",
		"headers":[{"name":"authorization","value":"Bearer literal-tok-1"},{"name":"x-k","value":"{{bucketKey}}"}]}]}`)
	cs := e.connect()
	c := startTool(cs, "run_flow", `{"flow":"up"}`)
	ap := e.waiting(1)[0]
	if s := fmt.Sprint(ap.Flow.Uploads[0].Uses); s != "[header:authorization header:x-k secret:bucketKey@address: secret:bucketKey@header:x-k]" {
		t.Error(s)
	}
	e.decide(ap, "deny")
	e.finish(c)
	for _, args := range [][2]string{{"list_flows", `{"flow":"up"}`}, {"export_flows", `{}`}} {
		r := call(t.Context(), cs, args[0], args[1])
		r.has(t, "{{host}}/x?…")
		r.hasNot(t, "literal-", "sekret")
	}
}

// In a flow that uploads, no reply has the query of an address in it, whatever
// its parameters are called and wherever the server sends it.
func TestUploadHidesOtherAddresses(t *testing.T) {
	for _, fails := range []bool{false, true} {
		e := newEnv(t, Options{}, standalone.WithUploads("127.0.0.1"))
		e.openPage()
		_, host := newStorage(t, e)
		e.setReply(func(c received, _ grpc.ServerStream, resp *dynamic.Message) error {
			if c.method == "Get" {
				resp.SetFieldByName("text", "/up?st="+signature)
				return nil
			}
			if fails {
				return status.Error(codes.NotFound, "nothing at https://a.example/f?st="+signature)
			}
			resp.SetFieldByName("text", "https://a.example/dl?st="+signature)
			return nil
		})
		flow := strings.Replace(uploadFlow, `"url":"{{where}}"`, `"url":"`+host+`{{where}}"`, 1)
		flow = strings.TrimSuffix(flow, "}]}") + `,"extract":[{"var":"down","path":"text"}]}` + `,{"type":"rpc","service":"t.S","method":"Other","request":{"data":{"id":"{{down}}"}},"extract":[{"var":"down","path":"text"}],
			"branches":[{"when":{"field":"text"},"then":{"end":"outcome","label":"There","detailPath":"text"}}]}]}`
		e.addFlow("up", flow)
		cs := e.connect()
		c := startTool(cs, "run_flow", `{"flow":"up"}`)
		if code, out := e.answer(e.waiting(1)[0].ID, "once", true); code != 200 {
			t.Fatal(out)
		}
		run := e.finish(c).run(t)
		c = startTool(cs, "continue_flow", fmt.Sprintf(`{"run_id":%q,"file":%q}`, run, write(t, t.TempDir(), "a", "x")))
		e.decide(e.waiting(1)[0], "once")
		r := e.finish(c)
		if fails {
			r.has(t, `"status":"fail"`, "nothing at https://a.example/f?…")
		} else {
			r.has(t, `"status":"outcome"`, `"detail":"https://a.example/dl?…"`, `{"name":"down","value":"https://a.example/dl?…"}`, `{"name":"where","hidden":true}`)
		}
		for id := 1; id <= 2; id++ {
			call(t.Context(), cs, "read_history", fmt.Sprintf(`{"id":%d}`, id))
		}
		e.mu.Lock()
		raw := e.raw.String()
		e.mu.Unlock()
		if h := e.must("GET", "/api/history?target=target", nil); strings.Contains(h, signature) || !fails && !strings.Contains(h, "/dl?…") {
			t.Errorf("history: %s", h)
		}
		if strings.Contains(raw, signature) {
			t.Errorf("fails=%v: the assistant got a signature: %s", fails, r.text)
		}
	}
}

func TestUploadImportAnswer(t *testing.T) {
	e := newEnv(t, Options{}, standalone.WithUploads("*"))
	r := call(t.Context(), e.connect(), "import_flows", `{"check_only":true,"data":{"rpcFlows":[{"name":"up","flow":`+uploadFlow+`}]}}`)
	r.hasNot(t, "methods_not_on_server")
	if r.code != "" {
		t.Error(r.text)
	}
}

func TestAddressThatIsSecret(t *testing.T) {
	r := newRedactor()
	r.addVariable("https://hooks.example/T0/SECRETPATH?token=abcd1234", "{{hook}}", "mixed")
	if got := r.String("at https://hooks.example/T0/SECRETPATH?token=abcd1234"); got != "at {{hook}}" {
		t.Error(got)
	}
	r = newRedactor()
	r.library.addSecret("https://hooks.example/T0/SECRETPATH?token=abcd1234", "{{hook}}")
	if got := r.String("https://hooks.example/T0/SECRETPATH?token=abcd1234"); got != "{{hook}}" {
		t.Error(got)
	}
}
