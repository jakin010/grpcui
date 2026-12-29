package standalone

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestUploads(t *testing.T) {
	var mu sync.Mutex
	var got []string
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			return // grpcui stopped, because the size isn't right
		}
		mu.Lock()
		defer mu.Unlock()
		got = append(got, r.Method+" "+r.URL.RawQuery+" "+r.Header.Get("X-A")+" "+string(b))
		if r.Header.Get("Cookie") != "" || r.ContentLength != int64(len(b)) {
			t.Errorf("%v, length %d", r.Header, r.ContentLength)
		}
		w.Header().Set("ETag", "e1")
		if strings.HasPrefix(string(b), "bad") {
			w.WriteHeader(412)
		}
	}))
	defer target.Close()
	h := Handler(nil, "t", nil, nil, WithUploads("*"), WithDefaultMetadata([]string{"authorization: x"}))

	sent := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(got)
	}
	do := func(h http.Handler, path, contentType string, body io.Reader, token string) (int, map[string]any) {
		r := httptest.NewRequest("POST", path, body)
		r.Header.Set("Content-Type", contentType)
		r.AddCookie(&http.Cookie{Name: csrfCookieName, Value: "tok"})
		r.Header.Set(csrfHeaderName, token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var v map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &v)
		return w.Code, v
	}
	send := func(spec map[string]any, body, token string) (int, map[string]any) {
		var b bytes.Buffer
		m := multipart.NewWriter(&b)
		s, _ := json.Marshal(spec)
		_ = m.WriteField("spec", string(s))
		f, _ := m.CreateFormFile("file", "x")
		_, _ = io.WriteString(f, body)
		_ = m.Close()
		return do(h, "/upload", m.FormDataContentType(), &b, token)
	}
	spec := func(size int) map[string]any {
		return map[string]any{"method": "PUT", "url": target.URL + "/f?sig=abc", "size": size, "headersFrom": `{"x-a":"1"}`}
	}
	check := func(v map[string]any) (int, map[string]any) {
		b, _ := json.Marshal(v)
		return do(h, "/upload/check", "application/json", bytes.NewReader(b), "tok")
	}

	if code, v := check(spec(1)); code != 200 || v["origin"] != target.URL || v["target"] != target.URL+"/f?…" || v["listed"] != false {
		t.Errorf("%d %v", code, v)
	}
	if code, _ := send(spec(5), "hello", "wrong"); code == 200 || len(sent()) > 0 {
		t.Errorf("without a token: %d %v", code, sent())
	}
	code, v := send(spec(5), "hello", "tok")
	if got := sent(); code != 200 || v["error"] != nil || v["code"] != "200" || len(got) != 1 || got[0] != "PUT sig=abc 1 hello" || !strings.Contains(toJSON(v["headers"]), `"e1"`) {
		t.Errorf("%d %v %v", code, v, got)
	}
	if code, v := send(spec(3), "bad", "tok"); code != 200 || v["code"] != "412" || !strings.Contains(toJSON(v["error"]), "412 Precondition Failed") {
		t.Errorf("%d %v", code, v)
	}
	for _, size := range []int{4, 6} { // not the size of the file
		if _, v := send(spec(size), "hello", "tok"); v["error"] == nil {
			t.Errorf("size %d: %v", size, v)
		}
	}
	if code, v := do(h, "/upload/sums", "application/octet-stream", strings.NewReader("abc"), "tok"); code != 200 || v["md5"] != "900150983cd24fb0d6963f7d28e17f72" {
		t.Errorf("%d %v", code, v)
	}
	if code, _ := do(h, "/upload/sums", "", strings.NewReader("abc"), ""); code == 200 {
		t.Error("sums without a token")
	}
	if code, _ := do(Handler(nil, "t", nil, nil), "/upload/check", "", strings.NewReader("{}"), "tok"); code != 404 {
		t.Errorf("without the option: %d", code)
	}

	named := Handler(nil, "t", nil, nil, WithUploads("storage.example"))
	b, _ := json.Marshal(spec(1))
	if _, v := do(named, "/upload/check", "", bytes.NewReader(b), "tok"); !strings.Contains(toJSON(v["error"]), "may not upload") {
		t.Errorf("another host: %v", v)
	}
	defer func() {
		if recover() == nil {
			t.Error("a bad host is accepted")
		}
	}()
	Handler(nil, "t", nil, nil, WithUploads("https://x"))
}

func toJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// The whole way through a real connection, with a refusal before all is sent.
func TestUploadRefusedEarly(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(403) }))
	defer target.Close()
	srv := httptest.NewServer(Handler(nil, "t", nil, nil, WithUploads("*")))
	defer srv.Close()
	const size = 8 << 20
	for range 10 {
		var b bytes.Buffer
		m := multipart.NewWriter(&b)
		_ = m.WriteField("spec", toJSON(map[string]any{"url": target.URL, "size": size}))
		f, _ := m.CreateFormFile("file", "x")
		_, _ = f.Write(make([]byte, size))
		_ = m.Close()
		req, _ := http.NewRequest("POST", srv.URL+"/upload", &b)
		req.Header.Set("Content-Type", m.FormDataContentType())
		req.Header.Set(csrfHeaderName, "tok")
		req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: "tok"})
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var v map[string]any
		_ = json.NewDecoder(res.Body).Decode(&v)
		_ = res.Body.Close()
		if v["code"] != "403" {
			t.Fatalf("%v", v)
		}
	}
}
