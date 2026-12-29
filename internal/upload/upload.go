// Package upload sends files to HTTP addresses that a gRPC server gave out,
// such as presigned URLs of S3-compatible storage. Such an address is a
// credential: whoever has it can use it. No error here has one in it.
package upload

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"golang.org/x/net/http/httpguts"

	"github.com/fullstorydev/grpcui/internal/flows"
	"github.com/fullstorydev/grpcui/internal/reqvars"
)

const (
	// maxAnswer is how much of an answer is read.
	maxAnswer = 100_000
	// Idle is how long an upload may stand still, and how long the other side
	// may take to answer after it.
	Idle = 2 * time.Minute
	// Larger files wait for the server to say that it wants them, like curl
	// does. A refusal otherwise gets lost when it closes the connection.
	expectFrom = 1 << 20
)

// AnyHost in Hosts stands for all hosts.
const AnyHost = "*"

// Hosts are those that files may be sent to: "host", "host:port",
// "*.example.com" for all below it, or AnyHost.
type Hosts []string

// CheckHost returns an error if a pattern isn't one of those in Hosts.
func CheckHost(pattern string) error {
	if pattern == AnyHost {
		return nil
	}
	host, port := splitHost(strings.TrimPrefix(pattern, "*."))
	if port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return errors.New("the port isn't a number from 1 to 65535")
		}
	}
	if host == "" || strings.ContainsAny(host, "*/@ \t?#[]") || strings.Contains(host, ":") && net.ParseIP(host) == nil {
		return errors.New(`it must be a host name, such as "storage.example.com", "*.example.com" or "localhost:9000", without "https://"`)
	}
	return nil
}

func splitHost(s string) (host, port string) {
	if h, p, err := net.SplitHostPort(s); err == nil {
		return strings.ToLower(h), p
	}
	return strings.ToLower(strings.Trim(s, "[]")), ""
}

// Listed reports whether u's host was named, rather than allowed by AnyHost.
func (hs Hosts) Listed(u *url.URL) bool {
	want, port := strings.ToLower(u.Hostname()), u.Port()
	if port == "" {
		port = defaultPort(u.Scheme)
	}
	return slices.ContainsFunc(hs, func(p string) bool {
		if p == AnyHost {
			return false
		}
		below, wild := strings.CutPrefix(p, "*.")
		host, only := splitHost(below)
		if only != "" && only != port {
			return false
		}
		return !wild && want == host || wild && strings.HasSuffix(want, "."+host)
	})
}

// Allows reports whether files may be sent to u.
func (hs Hosts) Allows(u *url.URL) bool { return slices.Contains(hs, AnyHost) || hs.Listed(u) }

func defaultPort(scheme string) string {
	if scheme == "http" {
		return "80"
	}
	return "443"
}

func problem(format string, args ...any) *flows.Error {
	s := fmt.Sprintf(format, args...)
	return &flows.Error{Text: s, Safe: s}
}

// Request is an upload that is ready to be sent.
type Request struct {
	method string
	url    *url.URL
	header http.Header
	size   int64
}

// Prepare checks an upload of a file of size bytes.
func Prepare(up flows.Upload, size int64, hosts Hosts) (*Request, *flows.Error) {
	r := &Request{method: up.Method, header: http.Header{}, size: size}
	if r.method == "" {
		r.method = http.MethodPut
	}
	if r.method != http.MethodPut && r.method != http.MethodPost {
		return nil, problem("The method of an upload must be PUT or POST.")
	}
	u, err := url.Parse(strings.TrimSpace(up.URL))
	switch {
	case err != nil || !u.IsAbs() || u.Host == "" || u.Hostname() == "":
		return nil, problem("The address to upload to isn't a URL.")
	case u.Scheme != "https" && u.Scheme != "http":
		return nil, problem("The address to upload to must start with https:// or http://.")
	case u.User != nil:
		return nil, problem("The address to upload to has a user name or password in it, which isn't supported.")
	}
	u.Fragment, u.RawFragment = "", ""
	u.Host = strings.ToLower(u.Host)
	if p := u.Port(); p == defaultPort(u.Scheme) {
		u.Host = strings.TrimSuffix(u.Host, ":"+p)
	}
	r.url = u
	if !hosts.Allows(u) {
		return nil, &flows.Error{Text: "grpcui may not upload to " + u.Host + ". Its -upload-host argument says where it may.",
			Safe: "grpcui may not upload to this host. Its -upload-host argument says where it may."}
	}

	list, e := parseHeaders(up.HeadersFrom)
	if e != nil {
		return nil, e
	}
	// the step's own win over those of the server
	for _, h := range up.Headers {
		key := http.CanonicalHeaderKey(strings.TrimSpace(h.Name))
		list = slices.DeleteFunc(list, func(o flows.Header) bool { return http.CanonicalHeaderKey(strings.TrimSpace(o.Name)) == key })
	}
	for _, h := range append(list, up.Headers...) {
		if e := r.addHeader(strings.TrimSpace(h.Name), strings.TrimSpace(h.Value)); e != nil {
			return nil, e
		}
	}
	return r, nil
}

func (r *Request) addHeader(name, value string) *flows.Error {
	bad := func(what string) *flows.Error {
		safe := what
		if strings.EqualFold(name, "content-length") {
			safe = "doesn't match the size of the file."
		}
		return &flows.Error{Text: "The header " + strconv.Quote(name) + " " + what, Safe: "A header of the upload " + safe}
	}
	if !httpguts.ValidHeaderFieldName(name) || !httpguts.ValidHeaderFieldValue(value) {
		return bad("has characters that can't be sent.")
	}
	switch strings.ToLower(name) {
	case "host":
		// signed addresses often come with it
		if h := strings.ToLower(value); h != r.url.Host && h != r.url.Host+":"+defaultPort(r.url.Scheme) {
			return bad("isn't the host of the address.")
		}
	case "content-length":
		if n, err := strconv.ParseInt(value, 10, 64); err != nil || n != r.size {
			return bad(fmt.Sprintf("doesn't match the file, which has %d bytes.", r.size))
		}
	case "transfer-encoding", "connection", "keep-alive", "upgrade", "te", "trailer", "proxy-connection", "expect":
		return bad("is one that grpcui sets itself.")
	default:
		r.header.Add(name, value)
	}
	return nil
}

// parseHeaders reads headers as servers return them: an object with a string
// or a list of strings for each, or a list of {name or key, value}.
func parseHeaders(from string) ([]flows.Header, *flows.Error) {
	from = strings.TrimSpace(from)
	if from == "" || from == "null" {
		return nil, nil
	}
	bad := problem("The headers for the upload must be a map of strings, or a list of objects with name and value.")
	var out []flows.Header
	if from[0] == '[' {
		var list []struct{ Name, Key, Value string }
		if json.Unmarshal([]byte(from), &list) != nil {
			return nil, bad
		}
		for _, h := range list {
			if h.Name == "" {
				h.Name = h.Key
			}
			out = append(out, flows.Header{Name: h.Name, Value: h.Value})
		}
		return out, nil
	}
	var m map[string]json.RawMessage
	if json.Unmarshal([]byte(from), &m) != nil {
		return nil, bad
	}
	for name, raw := range m {
		var one string
		var many []string
		if json.Unmarshal(raw, &one) == nil {
			many = []string{one}
		} else if json.Unmarshal(raw, &many) != nil {
			return nil, bad
		}
		for _, v := range many {
			out = append(out, flows.Header{Name: name, Value: v})
		}
	}
	slices.SortFunc(out, func(a, b flows.Header) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// URL returns where the file goes. It is a credential.
func (r *Request) URL() *url.URL { return r.url }

// Method returns "PUT" or "POST".
func (r *Request) Method() string { return r.method }

// Origin returns the scheme and the host, such as "https://example.com".
func (r *Request) Origin() string { return r.url.Scheme + "://" + r.url.Host }

// Target returns the address without its query, which can hold a signature.
func (r *Request) Target() string {
	t := r.Origin() + r.url.EscapedPath()
	if r.url.RawQuery != "" {
		t += "?…"
	}
	return t
}

// HeaderNames returns the names of the headers, in order.
func (r *Request) HeaderNames() []string {
	names := []string{}
	for n := range r.header {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

var client = &http.Client{
	// The address was allowed, not where it leads.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	Transport: &http.Transport{
		Proxy:                 proxy(http.ProxyFromEnvironment),
		DialContext:           (&net.Dialer{Timeout: 30 * time.Second, Control: refuseLinkLocal}).DialContext,
		TLSHandshakeTimeout:   30 * time.Second,
		ResponseHeaderTimeout: Idle,
		ExpectContinueTimeout: time.Second,
		IdleConnTimeout:       30 * time.Second,
		ForceAttemptHTTP2:     true,
		DisableCompression:    true, // it would add a header
	},
}

var errLinkLocal = errors.New("it is a link-local address, where cloud providers keep credentials of the machine")

func refuseLinkLocal(_, address string, _ syscall.RawConn) error {
	if host, _, err := net.SplitHostPort(address); err == nil {
		host, _, _ = strings.Cut(host, "%")
		if ip := net.ParseIP(host); ip != nil && ip.IsLinkLocalUnicast() {
			return errLinkLocal
		}
	}
	return nil
}

// proxy returns from, but refuses link-local addresses: with a proxy, only the
// address of the proxy gets to refuseLinkLocal. A name that only the proxy can
// look up is left to it.
func proxy(from func(*http.Request) (*url.URL, error)) func(*http.Request) (*url.URL, error) {
	return func(req *http.Request) (*url.URL, error) {
		p, err := from(req)
		if err != nil || p == nil {
			return p, err
		}
		ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
		defer cancel()
		ips, _ := net.DefaultResolver.LookupIPAddr(ctx, req.URL.Hostname())
		if slices.ContainsFunc(ips, func(ip net.IPAddr) bool { return ip.IP.IsLinkLocalUnicast() }) {
			return nil, errLinkLocal
		}
		return p, nil
	}
}

var idle = Idle // tests change it

var errIdle = errors.New("nothing moved for 2 minutes")

// Send sends the file, and tells sent (if not nil) how much of it so far. It
// has stopped reading body when it returns, so a read of body must not block
// for good.
func (r *Request) Send(ctx context.Context, body io.Reader, sent func(int64)) flows.Reply {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	b := &reader{r: body, sent: sent, idle: time.AfterFunc(idle, func() { cancel(errIdle) })}
	defer func() {
		_ = b.Close()
		b.idle.Stop()
	}()
	// without the version, "Expect: 100-continue" is sent but not waited for
	req := (&http.Request{Method: r.method, URL: r.url, Host: r.url.Host, Header: r.header.Clone(), Body: b, ContentLength: r.size,
		Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1}).WithContext(ctx)
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "grpcui")
	}
	if r.size == 0 {
		b.idle.Stop()
		req.Body = http.NoBody
	} else if r.size >= expectFrom {
		req.Header.Set("Expect", "100-continue")
	}
	res, err := client.Do(req)
	b.idle.Stop()
	if err != nil {
		if cause := context.Cause(ctx); cause != nil {
			err = cause
		}
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // without the address
		}
		if errors.Is(err, context.Canceled) {
			return flows.Reply{Err: problem("The upload was cancelled.")}
		}
		return flows.Reply{Err: &flows.Error{Text: "Couldn't upload to " + r.url.Host + ": " + err.Error(), Safe: "The upload didn't work."}}
	}
	defer func() { _ = res.Body.Close() }()
	timer := time.AfterFunc(idle, func() { cancel(errIdle) })
	defer timer.Stop()
	raw, err := io.ReadAll(io.LimitReader(readerFunc(func(p []byte) (int, error) {
		timer.Reset(idle)
		return res.Body.Read(p)
	}), maxAnswer+1))
	rep := r.reply(res, raw)
	if err != nil && rep.Err == nil {
		// the file has probably arrived, but what the answer says is unknown
		rep.Message = nil
		if cause := context.Cause(ctx); cause != nil {
			err = cause
		}
		if errors.Is(err, context.Canceled) {
			rep.Err = problem("The upload was cancelled.")
		} else {
			rep.Err = problem("The storage answered %s, but the rest of its answer didn't arrive.", rep.Code)
		}
	}
	return rep
}

// withoutQuery returns text without what is in the query of the address, which
// storages repeat in errors.
func (r *Request) withoutQuery(text string) string {
	for _, values := range r.url.Query() {
		for _, v := range values {
			if len(v) >= 8 {
				text = strings.NewReplacer(v, "…", url.QueryEscape(v), "…").Replace(text)
			}
		}
	}
	return reqvars.HideQueries(text, true)
}

func (r *Request) reply(res *http.Response, raw []byte) flows.Reply {
	rep := flows.Reply{Code: strconv.Itoa(res.StatusCode)}
	for name, values := range res.Header {
		for _, v := range values {
			rep.Headers = append(rep.Headers, flows.Header{Name: name, Value: v})
		}
	}
	slices.SortStableFunc(rep.Headers, func(a, b flows.Header) int { return strings.Compare(a.Name, b.Name) })
	long := len(raw) > maxAnswer
	if long {
		raw = raw[:maxAnswer]
		for i := 0; i < utf8.UTFMax && len(raw) > 0 && !utf8.Valid(raw); i++ {
			raw = raw[:len(raw)-1]
		}
	}
	body := string(raw)
	if !utf8.ValidString(body) {
		body = ""
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		status := strings.TrimSpace(rep.Code + " " + http.StatusText(res.StatusCode))
		rep.Err = &flows.Error{Text: "The storage answered " + status + ".", Safe: "The storage answered " + status + "."}
		if res.StatusCode >= 300 && res.StatusCode < 400 {
			rep.Err.Text += " grpcui doesn't follow redirects."
		} else if t := strings.TrimSpace(body); t != "" {
			rep.Err.Text = strings.TrimSuffix(rep.Err.Text, ".") + ": " + r.withoutQuery(t)
		}
		return rep
	}
	msg := map[string]any{"status": res.StatusCode}
	if body != "" {
		msg["body"] = body
		if mt, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type")); !long && (mt == "application/json" || strings.HasSuffix(mt, "+json")) && json.Valid(raw) {
			msg["body"] = json.RawMessage(raw)
		}
	}
	rep.Message, _ = json.Marshal(msg)
	return rep
}

// reader is the body of a request. The HTTP client may go on reading one after
// it returned, unless it is closed.
type reader struct {
	mu     sync.Mutex
	r      io.Reader
	n      int64
	sent   func(int64)
	idle   *time.Timer
	closed bool
}

func (b *reader) Read(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return 0, errors.New("the upload has ended")
	}
	n, err := b.r.Read(p)
	b.n += int64(n)
	b.idle.Reset(idle)
	if err != nil {
		// The last part may still have to be sent (HTTP/2 reads on before it
		// sends), and then the time to answer counts.
		b.idle.Reset(2 * idle)
	}
	if b.sent != nil && n > 0 {
		b.sent(b.n)
	}
	return n, err
}

func (b *reader) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	return nil
}

// Sums returns the SHA-256 and MD5 of all that r has.
func Sums(ctx context.Context, r io.Reader) (sha, md []byte, size int64, err error) {
	a, b := sha256.New(), md5.New()
	size, err = io.Copy(io.MultiWriter(a, b), readerFunc(func(p []byte) (int, error) {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return r.Read(p)
	}))
	return a.Sum(nil), b.Sum(nil), size, err
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

// SumFields returns the fields that a chosen file has for its sums.
func SumFields(sha, md []byte) map[string]string {
	return map[string]string{
		"sha256": hex.EncodeToString(sha), "sha256_base64": base64.StdEncoding.EncodeToString(sha),
		"md5": hex.EncodeToString(md), "md5_base64": base64.StdEncoding.EncodeToString(md),
	}
}

// types are those that systems don't agree on, or don't know.
var types = map[string]string{".csv": "text/csv", ".heic": "image/heic", ".md": "text/markdown", ".mov": "video/quicktime", ".mp3": "audio/mpeg",
	".mp4": "video/mp4", ".pdf": "application/pdf", ".txt": "text/plain", ".zip": "application/zip"}

// TypeOf returns the MIME type for a file name.
func TypeOf(name string) string {
	ext := strings.ToLower(path.Ext(name))
	if t := types[ext]; t != "" {
		return t
	}
	if t, _, err := mime.ParseMediaType(mime.TypeByExtension(ext)); err == nil && t != "" {
		return t
	}
	return "application/octet-stream"
}
