package upload

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fullstorydev/grpcui/internal/flows"
)

func TestPrepare(t *testing.T) {
	const at = "https://s.example.com/f"
	for _, c := range []struct {
		name string
		up   flows.Upload
		want string // part of the error, or "" and the header names
	}{
		{"plain", flows.Upload{URL: at}, ""},
		{"own header wins", flows.Upload{URL: at, HeadersFrom: `{"content-type":"a/b","X-A":["1","2"]}`, Headers: []flows.Header{{Name: "Content-Type", Value: "c/d"}}}, "Content-Type,X-A"},
		{"list of headers", flows.Upload{URL: at, HeadersFrom: `[{"name":"x-a","value":"1"},{"key":"x-b","value":"2"}]`}, "X-A,X-B"},
		{"null", flows.Upload{URL: at, HeadersFrom: "null"}, ""},
		{"right length and host", flows.Upload{URL: at, HeadersFrom: `{"content-length":"3","host":"S.example.com:443"}`}, ""},
		{"wrong length", flows.Upload{URL: at, HeadersFrom: `{"content-length":"4"}`}, "!3 bytes"},
		{"wrong host", flows.Upload{URL: at, HeadersFrom: `{"host":"other"}`}, "!host of the address"},
		{"not headers", flows.Upload{URL: at, HeadersFrom: `"x"`}, "!map of strings"},
		{"number", flows.Upload{URL: at, HeadersFrom: `{"a":1}`}, "!map of strings"},
		{"line break", flows.Upload{URL: at, Headers: []flows.Header{{Name: "a", Value: "1\r\nb: 2"}}}, "!can't be sent"},
		{"chunked", flows.Upload{URL: at, Headers: []flows.Header{{Name: "transfer-encoding", Value: "chunked"}}}, "!sets itself"},
		{"method", flows.Upload{URL: at, Method: "DELETE"}, "!PUT or POST"},
		{"scheme", flows.Upload{URL: "file:///etc/x"}, "!isn't a URL"},
		{"other scheme", flows.Upload{URL: "ftp://a/x"}, "!https://"},
		{"no address", flows.Upload{URL: ""}, "!isn't a URL"},
		{"user", flows.Upload{URL: "https://u:p@a/x"}, "!user name"},
		{"host", flows.Upload{URL: "https://other/x"}, "!may not upload to other"},
	} {
		r, err := Prepare(c.up, 3, Hosts{"s.example.com", "a"})
		if part, bad := strings.CutPrefix(c.want, "!"); bad {
			if err == nil || !strings.Contains(err.Text, part) {
				t.Errorf("%s: %+v, want %q", c.name, err, part)
			} else if strings.Contains(err.Safe, "3") {
				t.Errorf("%s: the size is in %q", c.name, err.Safe)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %s", c.name, err.Text)
		} else if got := strings.Join(r.HeaderNames(), ","); got != c.want {
			t.Errorf("%s: headers %s", c.name, got)
		}
	}
	r, _ := Prepare(flows.Upload{URL: "HTTPS://A.b:443/x%20y?sig=1#f"}, 1, Hosts{AnyHost})
	if r.Target() != "https://a.b/x%20y?…" || r.Origin() != "https://a.b" {
		t.Errorf("%s %s", r.Target(), r.Origin())
	}
}

func TestHosts(t *testing.T) {
	for _, bad := range []string{"", "https://a.b", "a/b", "*.*.b", "*b", "a:x", "a:0", "a b", "u@h"} {
		if CheckHost(bad) == nil {
			t.Errorf("%q is accepted", bad)
		}
	}
	for _, c := range []struct {
		host, address string
		allows        bool
	}{
		{"a.b", "https://A.B/x", true}, {"a.b", "https://a.b:444/", true}, {"a.b:444", "https://a.b/", false}, {"a.b:443", "https://a.b/", true},
		{"a.b", "https://x.a.b/", false}, {"*.a.b", "https://x.a.b/", true}, {"*.a.b", "https://a.b/", false}, {"*.a.b", "https://xa.b/", false},
		{"::1", "http://[::1]:9/", true}, {"[::1]:9", "http://[::1]:9/", true}, {"localhost:9", "http://localhost:9/", true}, {"*", "http://x/", true},
	} {
		u, _ := url.Parse(c.address)
		if err := CheckHost(c.host); err != nil {
			t.Errorf("%s: %v", c.host, err)
		}
		if got := (Hosts{c.host}).Allows(u); got != c.allows {
			t.Errorf("%s allows %s: %v", c.host, c.address, got)
		}
	}
	u, _ := url.Parse("http://x/")
	if (Hosts{"*"}).Listed(u) || !(Hosts{"*", "x"}).Listed(u) {
		t.Error("* isn't a named host")
	}
}

func send(t *testing.T, h http.HandlerFunc, up flows.Upload, path string, body []byte) flows.Reply {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	up.URL = srv.URL + path
	r, err := Prepare(up, int64(len(body)), Hosts{AnyHost})
	if err != nil {
		t.Fatal(err.Text)
	}
	return r.Send(context.Background(), bytes.NewReader(body), nil)
}

func TestSend(t *testing.T) {
	for _, size := range []int{0, 5, 3 << 20} {
		body := bytes.Repeat([]byte("x"), size)
		rep := send(t, func(w http.ResponseWriter, r *http.Request) {
			got, _ := io.ReadAll(r.Body)
			if r.Method != "PUT" || r.ContentLength != int64(size) || len(r.TransferEncoding) > 0 || len(got) != size || r.URL.RawQuery != "a=1&b=%2F" {
				t.Errorf("%d: %s length %d %v, got %d, %s", size, r.Method, r.ContentLength, r.TransferEncoding, len(got), r.URL.RawQuery)
			}
			var names []string
			for n := range r.Header {
				if n != "Expect" {
					names = append(names, n)
				}
			}
			if slices.Sort(names); strings.Join(names, ",") != "Content-Length,Content-Type,User-Agent" {
				t.Errorf("headers %v", names)
			}
			w.Header().Set("ETag", `"e"`)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"n":12345678901234567890}`))
		}, flows.Upload{Headers: []flows.Header{{Name: "content-type", Value: "a/b"}}}, "/x?a=1&b=%2F", body)
		if rep.Err != nil || rep.Code != "200" || string(rep.Message) != `{"body":{"n":12345678901234567890},"status":200}` || !slices.Contains(rep.Headers, flows.Header{Name: "Etag", Value: `"e"`}) {
			t.Errorf("%d: %+v %s", size, rep, rep.Message)
		}
	}
}

func TestSendRefused(t *testing.T) {
	const secret = "0123456789abcdef"
	rep := send(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(403)
		_, _ = fmt.Fprintf(w, "<E>bad %s of http://%s%s</E>", r.URL.Query().Get("sig"), r.Host, r.URL)
	}, flows.Upload{}, "/x?sig="+secret, bytes.Repeat([]byte("x"), 8<<20))
	if rep.Code != "403" || rep.Err == nil || !strings.Contains(rep.Err.Text, "403 Forbidden: <E>bad") || strings.Contains(rep.Err.Text, secret) || rep.Err.Safe != "The storage answered 403 Forbidden." {
		t.Errorf("%+v %+v", rep, rep.Err)
	}

	followed := false
	rep = send(t, func(w http.ResponseWriter, r *http.Request) {
		followed = followed || r.URL.Path == "/next"
		w.Header().Set("Location", "/next")
		w.WriteHeader(307)
	}, flows.Upload{}, "/x", []byte("a"))
	if rep.Code != "307" || rep.Err == nil || !strings.Contains(rep.Err.Text, "redirects") || followed {
		t.Errorf("%+v, followed %v", rep, followed)
	}

	// no error has the address in it
	r, _ := Prepare(flows.Upload{URL: "http://127.0.0.1:1/x?sig=" + secret}, 1, Hosts{AnyHost})
	if rep := r.Send(context.Background(), strings.NewReader("a"), nil); rep.Err == nil || strings.Contains(rep.Err.Text, secret) || !strings.Contains(rep.Err.Text, "127.0.0.1:1") {
		t.Errorf("%+v", rep.Err)
	}
	r, _ = Prepare(flows.Upload{URL: "http://169.254.169.254/x"}, 1, Hosts{AnyHost})
	if rep := r.Send(context.Background(), strings.NewReader("a"), nil); rep.Err == nil || !strings.Contains(rep.Err.Text, "link-local") {
		t.Errorf("%+v", rep.Err)
	}
}

func TestSendCancelled(t *testing.T) {
	arrived := make(chan bool, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		arrived <- true
		_, _ = io.Copy(io.Discard, r.Body)
	}))
	defer srv.Close()
	pr, pw := io.Pipe()
	defer func() { _ = pw.Close() }()
	r, _ := Prepare(flows.Upload{URL: srv.URL}, 100, Hosts{AnyHost})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan flows.Reply, 1)
	go func() { done <- r.Send(ctx, pr, nil) }()
	_, _ = pw.Write([]byte("abc"))
	<-arrived
	cancel()
	go func() { // like a browser that goes away
		time.Sleep(50 * time.Millisecond)
		_ = pw.Close()
	}()
	select {
	case rep := <-done:
		if rep.Err == nil || !strings.Contains(rep.Err.Text, "cancelled") {
			t.Errorf("%+v", rep.Err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("it doesn't end")
	}
}

func TestSums(t *testing.T) {
	sha, md, n, err := Sums(context.Background(), strings.NewReader("abc"))
	f := SumFields(sha, md)
	if err != nil || n != 3 || f["sha256"] != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" || f["md5_base64"] != "kAFQmDzST7DWlj99KOF/cg==" {
		t.Errorf("%v %d %v", f, n, err)
	}
}

func TestSendRefusedEarly(t *testing.T) {
	for i := range 30 {
		rep := send(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(412)
		}, flows.Upload{}, "/x", bytes.Repeat([]byte("x"), 2<<20))
		if rep.Code != "412" {
			t.Fatalf("%d: %+v %+v", i, rep, rep.Err)
		}
	}
	// nothing is sent before the server says so
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(403) }))
	defer srv.Close()
	r, _ := Prepare(flows.Upload{URL: srv.URL}, 2<<20, Hosts{AnyHost})
	var sent int64
	r.Send(context.Background(), bytes.NewReader(make([]byte, 2<<20)), func(n int64) { sent = n })
	if sent != 0 {
		t.Errorf("%d bytes were sent", sent)
	}
}

func TestSendAnswerStopsMoving(t *testing.T) {
	defer func(old time.Duration) { idle = old }(idle)
	idle = 200 * time.Millisecond
	release := make(chan bool)
	for _, code := range []int{200, 403} {
		start := time.Now()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "10")
			w.WriteHeader(code)
			_, _ = w.Write([]byte("ab"))
			w.(http.Flusher).Flush()
			<-release
		}))
		defer srv.Close()
		r, _ := Prepare(flows.Upload{URL: srv.URL}, 1, Hosts{AnyHost})
		rep := r.Send(context.Background(), strings.NewReader("a"), nil)
		if rep.Err == nil || rep.Code != fmt.Sprint(code) || rep.Message != nil || time.Since(start) > 5*time.Second {
			t.Errorf("%d: %+v after %s", code, rep, time.Since(start))
		}
	}
	close(release)
}

func TestSendAnswerCutOff(t *testing.T) {
	rep := send(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write([]byte(`{"key":`))
	}, flows.Upload{}, "/x", []byte("a"))
	if rep.Err == nil || rep.Code != "200" || !strings.Contains(rep.Err.Text, "didn't arrive") {
		t.Errorf("%+v %+v", rep, rep.Err)
	}
}

func TestProxy(t *testing.T) {
	at, _ := url.Parse("http://proxy:1")
	for address, refused := range map[string]bool{"http://169.254.169.254/x": true, "http://[fe80::1]/x": true, "http://127.0.0.1/x": false} {
		req, _ := http.NewRequest("PUT", address, nil)
		got, err := proxy(func(*http.Request) (*url.URL, error) { return at, nil })(req)
		if (err != nil) != refused || !refused && got != at {
			t.Errorf("%s: %v %v", address, got, err)
		}
		if got, err := proxy(func(*http.Request) (*url.URL, error) { return nil, nil })(req); got != nil || err != nil {
			t.Errorf("%s without a proxy: %v %v", address, got, err)
		}
	}
}

// Over HTTP/2, the last part of a file can wait for the server after all of the
// file was read.
func TestSendStopsMovingHTTP2(t *testing.T) {
	defer func(old time.Duration) { idle = old }(idle)
	idle = 200 * time.Millisecond
	release := make(chan bool)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	srv.EnableHTTP2 = true
	srv.Config.HTTP2 = &http.HTTP2Config{MaxReceiveBufferPerStream: 64 << 10, MaxReceiveBufferPerConnection: 64 << 10}
	srv.StartTLS()
	defer srv.Close()
	defer close(release)
	old := client
	defer func() { client = old }()
	client = srv.Client()
	for _, size := range []int{60000, 70000, 75000, 300000} {
		r, _ := Prepare(flows.Upload{URL: srv.URL}, int64(size), Hosts{AnyHost})
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		rep := r.Send(ctx, bytes.NewReader(make([]byte, size)), nil)
		if ctx.Err() != nil || rep.Err == nil || !strings.Contains(rep.Err.Text, "nothing moved") {
			t.Errorf("%d: %+v", size, rep.Err)
		}
		cancel()
	}
}

func TestMoving(t *testing.T) {
	defer func(old time.Duration) { idle = old }(idle)
	idle = 200 * time.Millisecond
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, Moving(w, r).Body); err != nil {
			w.WriteHeader(400)
			return
		}
		time.Sleep(2 * idle) // the time to answer has no limit here
		if r.Context().Err() != nil {
			t.Error("the request was cancelled")
		}
	}))
	defer srv.Close()
	for _, size := range []int{100000, 1000000} {
		conn, err := net.Dial("tcp", srv.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fmt.Fprintf(conn, "POST / HTTP/1.1\r\nHost: x\r\nContent-Length: %d\r\n\r\nabc", size)
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		b := make([]byte, 12)
		if _, err := io.ReadFull(conn, b); err != nil || string(b) != "HTTP/1.1 400" {
			t.Errorf("%d: %q %v", size, b, err)
		}
		_ = conn.Close()
	}
	for range 2 { // on one connection
		res, err := http.Post(srv.URL, "", strings.NewReader("abc"))
		if err != nil || res.StatusCode != 200 {
			t.Fatal(res, err)
		}
		_, _ = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
	}
}
