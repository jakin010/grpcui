package main

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestParsePublicURL(t *testing.T) {
	for in, want := range map[string]string{
		"http://localhost:9000":       "http://localhost:9000/",
		"https://x.example/a/grpcui":  "https://x.example/a/grpcui/",
		"https://x.example/a/grpcui/": "https://x.example/a/grpcui/",
		"http://[::1]:80/":            "http://[::1]:80/",
		"localhost:9000":              "",
		"ftp://x":                     "",
		"http://":                     "",
		"http://:80":                  "",
		"http://u:p@x":                "",
		"http://x?a":                  "",
		"http://x#a":                  "",
		"http://a b":                  "",
	} {
		u, err := parsePublicURL(in)
		if (err == nil) != (want != "") || err == nil && u.String() != want {
			t.Errorf("parsePublicURL(%q) = %v, %v; want %q", in, u, err, want)
		}
	}
}

func TestHealthURL(t *testing.T) {
	for _, c := range []struct{ bind, path, want string }{
		{"0.0.0.0", "/", "http://127.0.0.1:81/"},
		{"", "/a", "http://127.0.0.1:81/a/"},
		{"[::]", "/a/", "http://[::1]:81/a/"},
		{"192.168.1.5", "/", "http://192.168.1.5:81/"},
		{"localhost", "/", "http://localhost:81/"},
	} {
		if got := healthURL(c.bind, 81, c.path); got != c.want {
			t.Errorf("healthURL(%q, %q) = %s, want %s", c.bind, c.path, got, c.want)
		}
	}
}

func TestRunningArgs(t *testing.T) {
	proc := t.TempDir()
	if _, err := runningArgs(proc, 1); err == nil {
		t.Error("no error without processes")
	}
	for pid, cmdline := range map[string]string{
		"1":    "/sbin/docker-init\x00--\x00/bin/grpcui\x00-port=1\x00",
		"7":    "/bin/grpcui\x00-port=8080\x00-H\x00a: b c\x00x:1\x00",
		"30":   "/bin/grpcui\x00-version\x00",
		"3":    "/bin/grpcui\x00-healthcheck\x00",
		"2":    "", // a kernel thread
		"self": "/bin/grpcui\x00",
	} {
		if err := os.MkdirAll(filepath.Join(proc, pid), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(proc, pid, "cmdline"), []byte(cmdline), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := runningArgs(proc, 3); err != nil || !slices.Equal(got, []string{"-port=8080", "-H", "a: b c", "x:1"}) {
		t.Errorf("runningArgs = %q, %v", got, err)
	}
}

func TestCheckHealth(t *testing.T) {
	oldBind, oldPort, oldPath := *bind, *port, *basePath
	defer func() { *bind, *port, *basePath = oldBind, oldPort, oldPath }()
	srv := httptest.NewServer(http.StripPrefix("/ui", requireKnownHost(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
		}
	}), "0.0.0.0", nil)))
	defer srv.Close()
	_, p, _ := net.SplitHostPort(srv.Listener.Addr().String())
	*bind, *basePath = "0.0.0.0", "/ui"
	*port, _ = strconv.Atoi(p)
	if err := checkHealth(); err != nil {
		t.Error(err)
	}
	*basePath = "/other"
	if err := checkHealth(); err == nil {
		t.Error("no error for 404")
	}
	srv.Close()
	if err := checkHealth(); err == nil {
		t.Error("no error for a stopped server")
	}
}

func TestServeStops(t *testing.T) {
	const grace = 300 * time.Millisecond
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	waiting := make(chan struct{})  // ended by closeCalls
	arrived := make(chan string, 3) // paths of requests
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived <- r.URL.Path
		switch r.URL.Path {
		case "/approval":
			<-waiting
		case "/short":
			time.Sleep(grace / 3)
		case "/endless":
			<-r.Context().Done()
		}
		_, _ = io.WriteString(w, "ended "+r.URL.Path)
	})
	stop := make(chan os.Signal, 1)
	served := make(chan error, 1)
	go func() { served <- serve(l, h, stop, func() { close(waiting) }, grace) }()

	answers := make(chan string, 3)
	paths := []string{"/approval", "/short", "/endless"}
	for _, p := range paths {
		go func() {
			resp, err := http.Get("http://" + l.Addr().String() + p)
			if err != nil {
				answers <- err.Error()
				return
			}
			defer func() { _ = resp.Body.Close() }()
			b, _ := io.ReadAll(resp.Body)
			answers <- string(b)
		}()
	}
	for range paths {
		<-arrived
	}
	start := time.Now()
	stop <- syscall.SIGTERM
	for range paths {
		if a := <-answers; !strings.HasPrefix(a, "ended /") {
			t.Errorf("a request failed: %s", a)
		}
	}
	if err := <-served; err != nil {
		t.Errorf("serve: %v", err)
	}
	if took := time.Since(start); took < grace || took > 10*grace {
		t.Errorf("stopping took %v", took)
	}
	if _, err := net.Dial("tcp", l.Addr().String()); err == nil {
		t.Error("still listening")
	}
}

func TestServeFails(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_ = l.Close()
	if err := serve(l, noContent, make(chan os.Signal), nil, time.Second); err == nil {
		t.Error("no error for a closed listener")
	}
}
