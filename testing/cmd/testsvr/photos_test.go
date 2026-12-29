package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestPhotos(t *testing.T) {
	c := newLibraryClient(t)
	const start = `{"file_name":"a.png","content_type":"image/png","size_bytes":5}`
	c.fails("StartPhoto", start, codes.Unimplemented, "")
	srv := httptest.NewServer(c.demo)
	t.Cleanup(srv.Close)
	c.demo.servePhotosAt(strings.TrimPrefix(srv.URL, "http://"))
	c.invalid("StartPhoto", `{"content_type":"a/b"}`, "file_name", "content_type", "size_bytes")

	up := c.call("StartPhoto", start, "upload")
	id, address := up.str("photo_id"), up.str("upload_url")
	headers := map[string]string{}
	up.m.Get(up.fd("headers")).Map().Range(func(k protoreflect.MapKey, v protoreflect.Value) bool {
		headers[k.String()] = v.String()
		return true
	})
	put := func(address, body, contentType string, want int) string {
		t.Helper()
		req, _ := http.NewRequest("PUT", address, strings.NewReader(body))
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		req.Header.Set("Content-Type", contentType)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("status %d, want %d", res.StatusCode, want)
		}
		return res.Header.Get("ETag")
	}
	finish := `{"photo_id":"` + id + `","etag":"x"}`
	c.fails("FinishPhoto", finish, codes.FailedPrecondition, "NOT_UPLOADED")
	put(strings.Replace(address, "signature=", "signature=0", 1), "12345", "image/png", 403)
	put(address, "1234", "image/png", 403)
	put(address, "12345", "image/gif", 403)
	etag := put(address, "12345", "image/png", 200)
	put(address, "12345", "image/png", 412)
	c.fails("FinishPhoto", finish, codes.InvalidArgument, "WRONG_ETAG")
	if got := c.call("FinishPhoto", `{"photo_id":"`+id+`","etag":"\"`+strings.Trim(etag, `"`)+`\""}`, "").str("file_name"); got != "a.png" {
		t.Errorf("file name %q", got)
	}
	late := c.call("StartPhoto", start, "upload").str("upload_url")
	c.now = c.now.Add(photoTTL + time.Second)
	put(late, "12345", "image/png", 403)
}

func TestPhotosAtOnce(t *testing.T) {
	c := newLibraryClient(t)
	srv := httptest.NewServer(c.demo)
	t.Cleanup(srv.Close)
	c.demo.servePhotosAt(strings.TrimPrefix(srv.URL, "http://"))
	address := c.call("StartPhoto", `{"file_name":"a.png","content_type":"image/png","size_bytes":1}`, "upload").str("upload_url")
	codes := make(chan int, 5)
	for i := range cap(codes) {
		go func() {
			req, _ := http.NewRequest("PUT", address, strings.NewReader(string(rune('a'+i))))
			req.Header.Set("Content-Type", "image/png")
			req.Header.Set("If-None-Match", "*")
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				codes <- 0
				return
			}
			_ = res.Body.Close()
			codes <- res.StatusCode
		}()
	}
	n := map[int]int{}
	for range cap(codes) {
		n[<-codes]++
	}
	if n[200] != 1 || n[412] != 4 {
		t.Errorf("%v", n)
	}
}
