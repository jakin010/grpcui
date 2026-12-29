package main

// Photos of the demo library: uploads with signed addresses, like those of
// S3-compatible storage. StartPhoto gives out an address, the file goes there
// over HTTP, and FinishPhoto checks that it arrived. Files are not kept.

import (
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	photoTTL      = 5 * time.Minute
	maxPhotoBytes = 50_000_000
)

var photoTypes = []string{"image/gif", "image/jpeg", "image/png", "image/webp", "text/plain", "video/mp4"}

type photo struct {
	id, name, contentType string
	size                  int64
	expires               time.Time
	etag                  string // once it has arrived
}

func (d *libraryDemo) startPhoto(_ context.Context, req, out msg) error {
	if d.photoURL == "" {
		return status.Error(codes.Unimplemented, "this server runs without -upload-port")
	}
	var ps problems
	p := &photo{name: strings.TrimSpace(req.str("file_name")), contentType: req.str("content_type"), size: req.m.Get(req.fd("size_bytes")).Int()}
	if p.name == "" || len(p.name) > 200 {
		ps.add("file_name", "must be 1 to 200 characters")
	}
	if !slices.Contains(photoTypes, p.contentType) {
		ps.add("content_type", "must be one of "+strings.Join(photoTypes, ", "))
	}
	if p.size < 1 || p.size > maxPhotoBytes {
		ps.add("size_bytes", fmt.Sprintf("must be 1 to %d", maxPhotoBytes))
	}
	if ps.set(out) {
		return nil
	}
	p.id, p.expires = strings.ToLower(rand.Text()), d.now().Add(photoTTL)
	d.photos[p.id] = p
	u := out.sub("upload")
	u.set("photo_id", p.id).
		set("upload_url", d.photoURL+"/photos/"+p.id+"?expires="+strconv.FormatInt(p.expires.Unix(), 10)+"&signature="+d.signPhoto(p))
	headers := u.m.Mutable(u.fd("headers")).Map()
	for name, value := range map[string]string{"content-type": p.contentType, "if-none-match": "*"} {
		headers.Set(protoreflect.ValueOfString(name).MapKey(), protoreflect.ValueOfString(value))
	}
	u.m.Set(u.fd("valid_until"), protoreflect.ValueOfMessage(timestampFor(u, p.expires)))
	return nil
}

func timestampFor(m msg, t time.Time) protoreflect.Message {
	out := m.m.NewField(m.fd("valid_until")).Message()
	ts := timestamppb.New(t)
	out.Set(out.Descriptor().Fields().ByName("seconds"), protoreflect.ValueOfInt64(ts.Seconds))
	out.Set(out.Descriptor().Fields().ByName("nanos"), protoreflect.ValueOfInt32(ts.Nanos))
	return out
}

func (d *libraryDemo) signPhoto(p *photo) string {
	mac := hmac.New(sha256.New, d.photoKey)
	_, _ = fmt.Fprintf(mac, "PUT\n%s\n%s\n%d\n%d", p.id, p.contentType, p.size, p.expires.Unix())
	return hex.EncodeToString(mac.Sum(nil))
}

func (d *libraryDemo) finishPhoto(_ context.Context, req, out msg) error {
	p := d.photos[req.str("photo_id")]
	switch {
	case p == nil:
		return status.Error(codes.NotFound, "there is no photo with this ID")
	case p.etag == "":
		return errorWithReason(codes.FailedPrecondition, "NOT_UPLOADED", "the file hasn't arrived")
	case req.str("etag") != p.etag:
		return errorWithReason(codes.InvalidArgument, "WRONG_ETAG", "this isn't the ETag that the upload returned")
	}
	out.set("file_name", p.name).set("size_bytes", p.size)
	return nil
}

// ServeHTTP takes the uploads.
func (d *libraryDemo) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	fail := func(code int, name, message string) {
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(code)
		_, _ = fmt.Fprintf(w, "<Error><Code>%s</Code><Message>%s</Message></Error>", name, message)
	}
	// what of the photo is needed below never changes
	check := func() *photo {
		d.mu.Lock()
		defer d.mu.Unlock()
		p := d.photos[strings.TrimPrefix(r.URL.Path, "/photos/")]
		switch q := r.URL.Query(); {
		case r.Method != http.MethodPut:
			fail(http.StatusMethodNotAllowed, "MethodNotAllowed", "Only PUT works here.")
		case p == nil || !hmac.Equal([]byte(q.Get("signature")), []byte(d.signPhoto(p))) || q.Get("expires") != strconv.FormatInt(p.expires.Unix(), 10):
			fail(http.StatusForbidden, "SignatureDoesNotMatch", "The signature isn't right.")
		case d.now().After(p.expires):
			fail(http.StatusForbidden, "AccessDenied", "The address has expired.")
		case r.Header.Get("Content-Type") != p.contentType:
			fail(http.StatusForbidden, "SignatureDoesNotMatch", "The content-type isn't the signed one.")
		case r.Header.Get("If-None-Match") != "*":
			fail(http.StatusForbidden, "SignatureDoesNotMatch", "The if-none-match header is missing.")
		case r.ContentLength < 0:
			fail(http.StatusLengthRequired, "MissingContentLength", "The Content-Length is missing.")
		case r.ContentLength != p.size:
			fail(http.StatusForbidden, "SignatureDoesNotMatch", "The size isn't the signed one.")
		case p.etag != "":
			fail(http.StatusPreconditionFailed, "PreconditionFailed", "The photo is there already.")
		default:
			return p
		}
		return nil
	}
	p := check()
	if p == nil {
		return
	}
	h := md5.New()
	if n, err := io.Copy(h, r.Body); err != nil || n != p.size {
		fail(http.StatusBadRequest, "IncompleteBody", "The file didn't arrive as a whole.")
		return
	}
	etag := `"` + hex.EncodeToString(h.Sum(nil)) + `"`
	d.mu.Lock()
	first := p.etag == ""
	if first {
		p.etag = etag
	}
	d.mu.Unlock()
	if !first {
		fail(http.StatusPreconditionFailed, "PreconditionFailed", "The photo is there already.")
		return
	}
	d.logf("photo %s arrived: %d bytes", p.id, p.size)
	w.Header().Set("ETag", etag)
}

// servePhotosAt sets the address that uploads go to.
func (d *libraryDemo) servePhotosAt(address string) {
	d.photoURL = (&url.URL{Scheme: "http", Host: address}).String()
}
