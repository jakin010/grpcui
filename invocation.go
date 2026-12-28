package grpcui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang/protobuf/jsonpb" //lint:ignore SA1019 we have to import this because it appears in grpcurl APIs used herein
	"github.com/golang/protobuf/proto"  //lint:ignore SA1019 we have to import this because it appears in grpcurl APIs used herein
	"github.com/jhump/protoreflect/desc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/fullstorydev/grpcurl"
)

// Header is a request header, or a header or trailer of a response. The
// value of a header whose name ends in "-bin" is base64.
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// HeaderError says what is wrong with one of the headers given to
// NewInvocation. It never holds the header's name or value.
type HeaderError struct {
	Index   int
	Problem string
}

func (e *HeaderError) Error() string {
	return fmt.Sprintf("header %d %s", e.Index+1, e.Problem)
}

// InvocationLimits say when to stop a call that is still going on. Zero
// means no limit.
type InvocationLimits struct {
	Duration time.Duration
	Messages int // response messages
	Bytes    int // of response JSON
}

// Reasons for a call being cut off.
const (
	CutOffMessages = "max_messages"
	CutOffTime     = "max_time"
	CutOffSize     = "size"
)

// maxMessageDepth is how deep the JSON of a request message may be nested,
// like the limit of protobuf decoders.
const maxMessageDepth = 100

// Invocation is a checked RPC that is ready to be sent. It can't change.
type Invocation struct {
	method       *desc.MethodDescriptor
	source       grpcurl.DescriptorSource
	messages     []json.RawMessage
	headers      []string
	emitDefaults bool
}

// InvocationResult is the outcome of an Invocation.
type InvocationResult struct {
	Headers, Trailers []Header
	Responses         []json.RawMessage
	// Received counts all responses, and Undecodable those that couldn't be
	// turned into JSON. Those are not in Responses.
	Received, Undecodable int
	Code                  uint32
	Name                  string // such as "OK" or "NotFound"
	Message               string
	Details               []json.RawMessage
	// CutOff is why the call was stopped before it ended, or "".
	CutOff   string
	Duration time.Duration
}

// NewInvocation checks the messages, which are JSON, against the method's
// request type, and works out the metadata to send. The ExtraMetadata of
// opts overrides headers; its PreserveHeaders is ignored.
//
// It refuses messages that decoders would read differently than people, such
// as ones that set a field twice, and headers that would be taken for others.
// If a header is wrong, the error is a *HeaderError.
func NewInvocation(md *desc.MethodDescriptor, messages []json.RawMessage, headers []Header, opts InvokeOptions) (*Invocation, error) {
	// headers come first, so that an error about one says nothing about the
	// messages
	sent := metadata.MD{}
	for i, h := range headers {
		if problem := checkHeader(h); problem != "" {
			return nil, &HeaderError{Index: i, Problem: problem}
		}
		sent.Append(h.Name, h.Value)
	}
	source, err := grpcurl.DescriptorSourceFromFileDescriptors(md.GetFile())
	if err != nil {
		return nil, fmt.Errorf("failed to create descriptor source: %w", err)
	}
	if !md.IsClientStreaming() && len(messages) > 1 {
		return nil, fmt.Errorf("the method takes one message, not %d", len(messages))
	}
	inv := &Invocation{method: md, source: source, emitDefaults: opts.EmitDefaults}
	for i, raw := range messages {
		if err := checkMessage(source, md.GetInputType(), raw); err != nil {
			if len(messages) > 1 {
				err = fmt.Errorf("message %d: %w", i+1, err)
			}
			return nil, err
		}
		inv.messages = append(inv.messages, slices.Clone(raw))
	}
	if err := validateMessages(md, source, inv.messages); err != nil {
		return nil, err
	}

	opts.PreserveHeaders = nil
	inv.headers = opts.computeHeaders(http.Header{}, sent)
	return inv, nil
}

var headerNameRE = regexp.MustCompile(`^[0-9a-z_.-]+$`)

// ReservedHeader reports whether gRPC ignores or replaces a header with this
// name when it is sent.
func ReservedHeader(name string) bool {
	switch name = strings.ToLower(name); name {
	case "content-type", "user-agent", "te":
		return true
	}
	return strings.HasPrefix(name, "grpc-")
}

// checkHeader returns what is wrong with a header, or "". This matters for
// safety: grpcurl splits "name: value" at the first colon, so a name with a
// colon in it would set another header, next to one that is meant to win.
func checkHeader(h Header) string {
	name := strings.ToLower(h.Name)
	switch {
	case name == "":
		return "has no name"
	case !headerNameRE.MatchString(name):
		return "has a name with characters that aren't allowed (use letters, digits, - _ .)"
	case strings.HasPrefix(name, "grpc-"):
		return `has a name that starts with "grpc-", which is reserved`
	case ReservedHeader(name):
		return "can't be set, because gRPC sets it itself"
	}
	if !strings.HasSuffix(name, "-bin") {
		for _, c := range []byte(h.Value) {
			if c < 0x20 || c > 0x7e {
				return "has a value with characters that aren't allowed (only a header whose name ends in -bin can have them)"
			}
		}
	}
	return ""
}

// Metadata returns the metadata that will be sent.
func (inv *Invocation) Metadata() metadata.MD {
	return grpcurl.MetadataFromHeaders(inv.headers)
}

// Run sends the RPC and waits until it ends or reaches a limit.
func (inv *Invocation) Run(ctx context.Context, ch grpc.ClientConnInterface, limits InvocationLimits) *InvocationResult {
	start := time.Now()
	limited, cancel := context.WithCancel(ctx)
	defer cancel()
	if limits.Duration > 0 {
		var cancelTimeout context.CancelFunc
		limited, cancelTimeout = context.WithTimeout(limited, limits.Duration)
		defer cancelTimeout()
	}
	h := &invocationHandler{inv: inv, limits: limits, cancel: cancel}

	pending := inv.messages
	if len(pending) == 0 && !inv.method.IsClientStreaming() {
		pending = []json.RawMessage{json.RawMessage("{}")}
	}
	next := func(m proto.Message) error {
		if len(pending) == 0 {
			return io.EOF
		}
		raw := pending[0]
		pending = pending[1:]
		u := jsonpb.Unmarshaler{AnyResolver: grpcurl.AnyResolverFromDescriptorSource(inv.source)}
		return u.Unmarshal(bytes.NewReader(raw), m)
	}
	err := grpcurl.InvokeRPC(limited, inv.source, ch, inv.method.GetFullyQualifiedName(), inv.headers, h, next)

	h.mu.Lock()
	defer h.mu.Unlock()
	h.done = true
	res := &h.res
	res.Duration = time.Since(start)
	if !h.ended {
		// grpcurl reports no status if the call couldn't be started
		st := status.New(codes.Unavailable, "The call couldn't be started. Is the server reachable?")
		if limited.Err() != nil {
			st = status.FromContextError(limited.Err())
		} else if err != nil {
			st = status.New(codes.Unavailable, err.Error())
		}
		h.setStatus(st)
	}
	switch code := codes.Code(res.Code); {
	case ctx.Err() != nil:
		// the caller gave up
	case res.CutOff != "":
		if code == codes.Canceled {
			h.setStatus(status.New(codes.OK, ""))
		}
	case code == codes.DeadlineExceeded && limits.Duration > 0 && res.Duration > limits.Duration-limits.Duration/10:
		// the server may notice just before this side does
		res.CutOff = CutOffTime
		if inv.method.IsServerStreaming() && res.Received > 0 {
			h.setStatus(status.New(codes.OK, ""))
		}
	}
	return res
}

// streamEndGrace is how long to wait for the end of a stream that has sent
// as many messages as wanted, to tell whether there are more.
const streamEndGrace = 100 * time.Millisecond

type invocationHandler struct {
	inv    *Invocation
	limits InvocationLimits
	cancel context.CancelFunc

	mu    sync.Mutex
	res   InvocationResult
	size  int
	ended bool // the RPC has a status
	done  bool // Run returned
}

func (h *invocationHandler) OnResolveMethod(*desc.MethodDescriptor) {}

func (h *invocationHandler) OnSendHeaders(metadata.MD) {}

func (h *invocationHandler) OnReceiveHeaders(md metadata.MD) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.res.Headers = h.toHeaders(md)
}

func (h *invocationHandler) OnReceiveResponse(m proto.Message) {
	el := responseToJSONIndent(h.inv.source, m, h.inv.emitDefaults, "")
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.res.CutOff != "" {
		return
	}
	if h.limits.Messages > 0 && h.res.Received >= h.limits.Messages {
		h.cutOff(CutOffMessages)
		return
	}
	h.res.Received++
	if el.IsError {
		h.res.Undecodable++
	} else if raw := compactJSON(el.Data); h.fits(len(raw)) {
		h.res.Responses = append(h.res.Responses, raw)
	} else {
		return
	}
	if h.res.Received == h.limits.Messages && h.inv.method.IsServerStreaming() {
		time.AfterFunc(streamEndGrace, func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			if !h.ended && !h.done {
				h.cutOff(CutOffMessages)
			}
		})
	}
}

func (h *invocationHandler) OnReceiveTrailers(stat *status.Status, md metadata.MD) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ended = true
	h.res.Trailers = h.toHeaders(md)
	h.setStatus(stat)
}

// cutOff stops the call. h.mu must be held.
func (h *invocationHandler) cutOff(why string) {
	if h.res.CutOff == "" {
		h.res.CutOff = why
	}
	h.cancel()
}

// fits counts n more bytes, and stops the call if they are too many.
func (h *invocationHandler) fits(n int) bool {
	h.size += n
	if h.limits.Bytes > 0 && h.size > h.limits.Bytes {
		h.cutOff(CutOffSize)
		return false
	}
	return true
}

func (h *invocationHandler) toHeaders(md metadata.MD) []Header {
	var out []Header
	for _, m := range responseMetadata(md) {
		if !h.fits(len(m.Name) + len(m.Value)) {
			break
		}
		out = append(out, Header(m))
	}
	return out
}

func (h *invocationHandler) setStatus(stat *status.Status) {
	h.res.Code, h.res.Name = uint32(stat.Code()), stat.Code().String()
	h.res.Message, h.res.Details = "", nil
	e := toRpcErrorIndent(h.inv.source, stat, h.inv.emitDefaults, "")
	if e == nil {
		return
	}
	// left out as a whole: a part could hide that it holds a secret
	if h.fits(len(e.Message)) {
		h.res.Message = e.Message
	}
	for _, d := range e.Details {
		if raw := compactJSON(d.Data); !d.IsError && h.fits(len(raw)) {
			h.res.Details = append(h.res.Details, raw)
		}
	}
}

func compactJSON(raw json.RawMessage) json.RawMessage {
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil {
		return raw
	}
	return b.Bytes()
}

// checkMessage refuses JSON that sets something twice. Decoders keep one of
// the values or merge them, without saying so, which would make a request do
// something else than what it seems to say.
func checkMessage(source grpcurl.DescriptorSource, md *desc.MessageDescriptor, raw json.RawMessage) error {
	if !json.Valid(raw) {
		var v any
		return fmt.Errorf("not valid JSON: %w", json.Unmarshal(raw, &v))
	}
	c := messageChecker{source: source}
	return c.message(md, raw, 0)
}

type messageChecker struct {
	source grpcurl.DescriptorSource
}

type jsonMember struct {
	key   string
	value json.RawMessage
}

// Decoders take the last element of an array for a field that isn't repeated.
var errArray = errors.New("an array, where a single value is expected")

var errTooDeep = errors.New("the message is nested too deeply")

func isArray(raw json.RawMessage) bool { return bytes.HasPrefix(bytes.TrimSpace(raw), []byte("[")) }

func isNull(raw json.RawMessage) bool { return bytes.Equal(bytes.TrimSpace(raw), []byte("null")) }

// jsonMembers returns the members of an object, or nil if raw isn't one.
func jsonMembers(raw json.RawMessage) ([]jsonMember, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, err
	}
	var out []jsonMember
	seen := map[string]bool{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		m := jsonMember{key: tok.(string)}
		if err := dec.Decode(&m.value); err != nil {
			return nil, err
		}
		if seen[m.key] {
			return nil, fmt.Errorf("%q is set twice", m.key)
		}
		seen[m.key] = true
		out = append(out, m)
	}
	return out, nil
}

// jsonElements returns the elements of an array, or nil if raw isn't one.
func jsonElements(raw json.RawMessage) []json.RawMessage {
	var out []json.RawMessage
	if json.Unmarshal(raw, &out) != nil {
		return nil // validateMessages reports it
	}
	return out
}

// any checks JSON that isn't described by a message type.
func (c messageChecker) any(raw json.RawMessage, depth int) error {
	if depth > maxMessageDepth {
		return errTooDeep
	}
	members, err := jsonMembers(raw)
	if err != nil {
		return err
	}
	for _, m := range members {
		if err := c.any(m.value, depth+1); err != nil {
			return err
		}
	}
	if members == nil {
		for _, e := range jsonElements(raw) {
			if err := c.any(e, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c messageChecker) message(md *desc.MessageDescriptor, raw json.RawMessage, depth int) error {
	if depth > maxMessageDepth {
		return errTooDeep
	}
	members, err := jsonMembers(raw)
	if err != nil {
		return err
	}
	name := md.GetFullyQualifiedName()
	if isArray(raw) && !isListJSON(name) {
		return errArray
	}
	switch {
	case name == "google.protobuf.Any":
		return c.packed(members, raw, depth)
	case strings.HasPrefix(name, "google.protobuf.") && md.GetFile().GetPackage() == "google.protobuf" && isWellKnownJSON(name):
		return c.any(raw, depth)
	}
	set := map[int32]string{}         // field number -> key
	cases := map[string]string{}      // oneof -> key
	unknown := []json.RawMessage(nil) // fields and extensions, which validateMessages refuses
	for _, m := range members {
		fd := md.FindFieldByJSONName(m.key)
		if fd == nil {
			fd = md.FindFieldByName(m.key)
		}
		if fd == nil {
			unknown = append(unknown, m.value)
			continue
		}
		if other, ok := set[fd.GetNumber()]; ok {
			return fmt.Errorf("%q and %q are the same field", other, m.key)
		}
		set[fd.GetNumber()] = m.key
		if ood := fd.GetOneOf(); ood != nil && !isNull(m.value) {
			if other, ok := cases[ood.GetName()]; ok {
				return fmt.Errorf("%q and %q can't both be set: only one field of %q can", other, m.key, ood.GetName())
			}
			cases[ood.GetName()] = m.key
		}
		if err := c.field(fd, m.value, depth); err != nil {
			return fmt.Errorf("%s: %w", fd.GetName(), err)
		}
	}
	for _, u := range unknown {
		if err := c.any(u, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// isListJSON reports whether a type can be an array in JSON.
func isListJSON(name string) bool {
	return name == "google.protobuf.ListValue" || name == "google.protobuf.Value"
}

// isWellKnownJSON reports whether a google.protobuf type has a JSON form of
// its own instead of an object with its fields.
func isWellKnownJSON(name string) bool {
	switch strings.TrimPrefix(name, "google.protobuf.") {
	case "Struct", "Value", "ListValue", "Timestamp", "Duration", "FieldMask",
		"DoubleValue", "FloatValue", "Int64Value", "UInt64Value", "Int32Value", "UInt32Value",
		"BoolValue", "StringValue", "BytesValue":
		return true
	}
	return false
}

func (c messageChecker) field(fd *desc.FieldDescriptor, raw json.RawMessage, depth int) error {
	value := func(fd *desc.FieldDescriptor, raw json.RawMessage) error {
		if mt := fd.GetMessageType(); mt != nil {
			return c.message(mt, raw, depth+1)
		}
		if isArray(raw) {
			return errArray
		}
		return c.any(raw, depth+1)
	}
	switch {
	case isNull(raw):
		return nil
	case fd.IsMap():
		members, err := jsonMembers(raw)
		if err != nil {
			return err
		}
		seen := map[string]string{}
		for _, m := range members {
			key := mapKey(m.key)
			if other, ok := seen[key]; ok {
				return fmt.Errorf("the keys %q and %q are the same", other, m.key)
			}
			seen[key] = m.key
			if err := value(fd.GetMapValueType(), m.value); err != nil {
				return err
			}
		}
		if !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
			return errors.New("a map must be an object")
		}
		return nil
	case fd.IsRepeated():
		if !isArray(raw) {
			return errors.New("a repeated field must be an array")
		}
		for _, e := range jsonElements(raw) {
			if err := value(fd, e); err != nil {
				return err
			}
		}
		return nil
	default:
		return value(fd, raw)
	}
}

// mapKey returns the same text for keys that can be the same number. For
// string keys this refuses a few that would be fine, such as "1" next to
// "01", which is better than guessing how a key is parsed.
func mapKey(key string) string {
	k := strings.TrimSpace(key)
	if n, err := strconv.ParseInt(k, 0, 64); err == nil {
		return strconv.FormatInt(n, 10)
	}
	if n, err := strconv.ParseInt(k, 10, 64); err == nil {
		return strconv.FormatInt(n, 10)
	}
	if n, err := strconv.ParseUint(k, 0, 64); err == nil {
		return strconv.FormatUint(n, 10)
	}
	return key
}

// packed checks a google.protobuf.Any.
func (c messageChecker) packed(members []jsonMember, raw json.RawMessage, depth int) error {
	var typeURL string
	var rest []jsonMember
	for _, m := range members {
		if m.key == "@type" {
			_ = json.Unmarshal(m.value, &typeURL)
		} else {
			rest = append(rest, m)
		}
	}
	d, err := c.source.FindSymbol(typeURL[strings.LastIndex(typeURL, "/")+1:])
	md, ok := d.(*desc.MessageDescriptor)
	if err != nil || !ok || isWellKnownJSON(md.GetFullyQualifiedName()) {
		for _, m := range rest {
			if ok && isArray(m.value) && !isListJSON(md.GetFullyQualifiedName()) {
				return errArray
			}
		}
		return c.any(raw, depth)
	}
	var b bytes.Buffer
	b.WriteByte('{')
	for i, m := range rest {
		if i > 0 {
			b.WriteByte(',')
		}
		key, err := json.Marshal(m.key)
		if err != nil {
			return err
		}
		b.Write(key)
		b.WriteByte(':')
		b.Write(m.value)
	}
	b.WriteByte('}')
	return c.message(md, b.Bytes(), depth+1)
}
