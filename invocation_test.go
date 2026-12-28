package grpcui

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/jhump/protoreflect/desc"
	"github.com/jhump/protoreflect/desc/protoparse"
	"github.com/jhump/protoreflect/dynamic"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const invocationProto = `syntax = "proto3";
package t;
import "google/protobuf/any.proto";
import "google/protobuf/struct.proto";
message Req {
  string user_id = 1;
  repeated string ids = 2;
  oneof pick { string a = 3; int32 b = 4; }
  map<int32, Req> by_num = 5;
  Req child = 6;
  google.protobuf.Any any = 7;
  google.protobuf.Struct st = 8;
  int64 n = 9;
  optional string opt = 10;
}
service S {
  rpc Unary(Req) returns (Req);
  rpc Server(Req) returns (stream Req);
  rpc Client(stream Req) returns (Req);
  rpc Bidi(stream Req) returns (stream Req);
}`

// startEchoServer runs a server for invocationProto. The first message's
// user_id says what it does: "endless", "hang", "fail" or, by default,
// answer with the messages it got (just the last one for one answer).
func startEchoServer(t *testing.T) (*grpc.ClientConn, map[string]*desc.MethodDescriptor, *metadata.MD) {
	t.Helper()
	p := protoparse.Parser{Accessor: protoparse.FileContentsFromMap(map[string]string{"t.proto": invocationProto})}
	fds, err := p.ParseFiles("t.proto")
	if err != nil {
		t.Fatal(err)
	}
	methods := map[string]*desc.MethodDescriptor{}
	for _, md := range fds[0].FindService("t.S").GetMethods() {
		methods[md.GetName()] = md
	}
	var got metadata.MD
	svr := grpc.NewServer(grpc.UnknownServiceHandler(func(_ any, str grpc.ServerStream) error {
		name, _ := grpc.MethodFromServerStream(str)
		md := methods[name[strings.LastIndex(name, "/")+1:]]
		got, _ = metadata.FromIncomingContext(str.Context())
		var msgs []*dynamic.Message
		for {
			m := dynamic.NewMessage(md.GetInputType())
			if err := str.RecvMsg(m); err != nil {
				break
			}
			msgs = append(msgs, m)
			if !md.IsClientStreaming() {
				break
			}
		}
		_ = str.SendHeader(metadata.Pairs("h", "1"))
		str.SetTrailer(metadata.Pairs("t-bin", "\x01"))
		what := ""
		if len(msgs) > 0 {
			what = msgs[0].GetFieldByName("user_id").(string)
		}
		switch what {
		case "endless":
			for str.Context().Err() == nil {
				if err := str.SendMsg(msgs[0]); err != nil {
					return err
				}
				time.Sleep(time.Millisecond)
			}
			return str.Context().Err()
		case "hang":
			<-str.Context().Done()
			return str.Context().Err()
		case "fail":
			return status.Error(codes.NotFound, "no such thing")
		}
		if !md.IsServerStreaming() {
			return str.SendMsg(msgs[len(msgs)-1])
		}
		for _, m := range msgs {
			if err := str.SendMsg(m); err != nil {
				return err
			}
		}
		return nil
	}))
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = svr.Serve(lis) }()
	t.Cleanup(svr.Stop)
	cc, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cc.Close() })
	return cc, methods, &got
}

func raws(msgs ...string) []json.RawMessage {
	var out []json.RawMessage
	for _, m := range msgs {
		out = append(out, json.RawMessage(m))
	}
	return out
}

func TestInvocationRun(t *testing.T) {
	cc, methods, got := startEchoServer(t)
	const second = time.Second
	for _, c := range []struct {
		name, method string
		messages     []json.RawMessage
		limits       InvocationLimits
		code, cutOff string
		received     int
	}{
		{"no message", "Unary", nil, InvocationLimits{}, "OK", "", 1},
		{"unary", "Unary", raws(`{"n":"9007199254740993"}`), InvocationLimits{Duration: second}, "OK", "", 1},
		{"client", "Client", raws(`{"n":1}`, `{"n":2}`), InvocationLimits{Duration: second}, "OK", "", 1},
		{"bidi", "Bidi", raws(`{"n":1}`, `{"n":2}`), InvocationLimits{Duration: second}, "OK", "", 2},
		{"exactly as many as wanted", "Bidi", raws(`{"n":1}`, `{"n":2}`), InvocationLimits{Messages: 2}, "OK", "", 2},
		{"error", "Unary", raws(`{"user_id":"fail"}`), InvocationLimits{}, "NotFound", "", 0},
		{"stream error", "Server", raws(`{"user_id":"fail"}`), InvocationLimits{}, "NotFound", "", 0},
		{"endless, messages", "Server", raws(`{"user_id":"endless"}`), InvocationLimits{Duration: 5 * second, Messages: 3}, "OK", CutOffMessages, 3},
		{"endless bidi, messages", "Bidi", raws(`{"user_id":"endless"}`), InvocationLimits{Duration: 5 * second, Messages: 3}, "OK", CutOffMessages, 3},
		{"endless, size", "Server", raws(`{"user_id":"endless"}`), InvocationLimits{Duration: 5 * second, Bytes: 500}, "OK", CutOffSize, -1},
		{"endless, time", "Server", raws(`{"user_id":"endless"}`), InvocationLimits{Duration: second / 4}, "OK", CutOffTime, -1},
		{"silent stream, time", "Server", raws(`{"user_id":"hang"}`), InvocationLimits{Duration: second / 4}, "DeadlineExceeded", CutOffTime, 0},
		{"unary, time", "Unary", raws(`{"user_id":"hang"}`), InvocationLimits{Duration: second / 4}, "DeadlineExceeded", CutOffTime, 0},
		{"client, time", "Client", raws(`{"user_id":"hang"}`), InvocationLimits{Duration: second / 4}, "DeadlineExceeded", CutOffTime, 0},
	} {
		inv, err := NewInvocation(methods[c.method], c.messages, []Header{{"X-A", "1"}, {"x-b", "2"}}, InvokeOptions{ExtraMetadata: []string{"x-b: extra"}, PreserveHeaders: []string{"x-a"}})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		start := time.Now()
		res := inv.Run(context.Background(), cc, c.limits)
		if took := time.Since(start); took > c.limits.Duration+second {
			t.Errorf("%s: took %v", c.name, took)
		}
		if res.Name != c.code || res.CutOff != c.cutOff || c.received >= 0 && res.Received != c.received || res.Received != len(res.Responses)+btoi(res.CutOff == CutOffSize) {
			t.Errorf("%s: %s, cut off %q, %d received, %d kept", c.name, res.Name, res.CutOff, res.Received, len(res.Responses))
		}
		if a, b := strings.Join(got.Get("x-a"), "|"), strings.Join(got.Get("x-b"), "|"); a != "1" || b != "extra" {
			t.Errorf("%s: sent x-a %q, x-b %q", c.name, a, b)
		}
		if c.name == "unary" && (!strings.Contains(string(res.Responses[0]), "9007199254740993") || len(res.Trailers) != 1 || res.Trailers[0].Value != "AQ==") {
			t.Errorf("response %s, trailers %v", res.Responses, res.Trailers)
		}
	}

	inv, err := NewInvocation(methods["Server"], raws(`{"user_id":"endless"}`), nil, InvokeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if res := inv.Run(ctx, cc, InvocationLimits{Duration: time.Minute}); res.Name == "OK" || res.CutOff != "" {
		t.Errorf("cancelled by the caller: %s, cut off %q", res.Name, res.CutOff)
	}

	dead, err := grpc.NewClient("127.0.0.1:1", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dead.Close() }()
	for name, md := range methods {
		inv, err := NewInvocation(md, nil, nil, InvokeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if res := inv.Run(context.Background(), dead, InvocationLimits{Duration: time.Second}); res.Name != "Unavailable" || res.Message == "" {
			t.Errorf("%s without a server: %s %q", name, res.Name, res.Message)
		}
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestNewInvocationRefuses(t *testing.T) {
	_, methods, _ := startEchoServer(t)
	for _, bad := range []string{
		`{"user_id":"1","userId":"2"}`, `{"ids":["a"],"ids":["b"]}`, `{"a":"x","b":1}`, `{"by_num":{"1":{},"01":{}}}`, `{"byNum":{"1":{},"by_num":{}}}`,
		`{"child":{"child":{"user_id":"1","userId":"2"}}}`, `{"by_num":{"1":{"a":"x","b":1}}}`, `{"st":{"x":1,"x":2}}`, `{"st":{"l":[{"x":1,"\u0078":2}]}}`,
		`{"any":{"@type":"type.googleapis.com/t.Req","user_id":"1","userId":"2"}}`, `{"any":{"@type":"t.Req","child":{"a":"","b":0}}}`,
		// decoders would take the last element, or leave the field empty
		`{"user_id":["safe","evil"]}`, `{"child":[{"user_id":"safe"},{"user_id":"evil"}]}`, `{"child":[{"a":"x","b":1}]}`, `{"by_num":{"1":[{},{}]}}`,
		`{"ids":[["a","b"]]}`, `{"ids":"a"}`, `{"by_num":[]}`, `{"st":[1]}`, `{"child":[]}`, `{"any":[{"@type":"t.Req"}]}`,
		`{"any":{"@type":"t.Req","user_id":["safe","evil"]}}`, `{"any":{"@type":"google.protobuf.Struct","value":[{}]}}`,
		`{"nope":1}`, `{"n":"x"}`, `[]`, `{`, `{} {}`, strings.Repeat(`{"child":`, 200) + `{}` + strings.Repeat(`}`, 200),
	} {
		if _, err := NewInvocation(methods["Unary"], raws(bad), nil, InvokeOptions{}); err == nil {
			t.Errorf("%.80s: no error", bad)
		}
	}
	for _, good := range []string{
		`{}`, `{"by_num":{"1":{},"2":{"userId":"3"}},"st":{"a":{"x":1},"b":{"x":1}},"opt":"","n":"9007199254740993"}`,
		`{"any":{"@type":"type.googleapis.com/t.Req","user_id":"1"}}`,
		`{"st":{"l":[1,[2]]},"ids":[],"child":null,"by_num":null}`, `{"ids":null,"any":null,"n":null}`,
	} {
		if _, err := NewInvocation(methods["Unary"], raws(good), nil, InvokeOptions{}); err != nil {
			t.Errorf("%s: %v", good, err)
		}
	}
	if _, err := NewInvocation(methods["Server"], raws(`{}`, `{}`), nil, InvokeOptions{}); err == nil {
		t.Error("two messages for one: no error")
	}
	for _, h := range []Header{{"authorization: evil", "x"}, {"", "x"}, {" a", "x"}, {"grpc-timeout", "1S"}, {"User-Agent", "x"}, {"te", "x"}, {"a", "x\ny"}, {"a", "é"}, {":path", "x"}, {"a\n", "x"}} {
		_, err := NewInvocation(methods["Unary"], nil, []Header{{"ok", "1"}, h}, InvokeOptions{ExtraMetadata: []string{"authorization: real"}})
		var he *HeaderError
		if !errors.As(err, &he) || he.Index != 1 {
			t.Errorf("%q: %v", h, err)
		} else if len(h.Name) > 3 && h.Name != "grpc-timeout" && h.Name != "User-Agent" && strings.Contains(err.Error(), h.Name) {
			t.Errorf("error has the header's name: %v", err)
		}
	}
	inv, err := NewInvocation(methods["Unary"], nil, []Header{{"x-bin", "AQI"}, {"y-bin", "\x01"}}, InvokeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if md := inv.Metadata(); md.Get("x-bin")[0] != "\x01\x02" || md.Get("y-bin")[0] != "\x01" {
		t.Errorf("metadata %q", md)
	}
}

// Extensions aren't checked for being set twice, so they must stay refused.
func TestNewInvocationExtensions(t *testing.T) {
	fds, err := (protoparse.Parser{Accessor: protoparse.FileContentsFromMap(map[string]string{"x.proto": `syntax = "proto2";
package x;
message Req { extensions 100 to 200; }
extend Req { optional string user_id = 100; }
service S { rpc Do(Req) returns (Req); }`})}).ParseFiles("x.proto")
	if err != nil {
		t.Fatal(err)
	}
	md := fds[0].FindService("x.S").GetMethods()[0]
	if _, err := NewInvocation(md, raws(`{"[x.user_id]":"a"}`), nil, InvokeOptions{}); err == nil {
		t.Error("no error")
	}
}

// Indentation would make this hundreds of times larger than it is.
func TestInvocationDeepResponse(t *testing.T) {
	cc, methods, _ := startEchoServer(t)
	const depth = 90
	msg := strings.Repeat(`{"child":`, depth) + `{}` + strings.Repeat(`}`, depth)
	inv, err := NewInvocation(methods["Unary"], raws(msg), nil, InvokeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	res := inv.Run(context.Background(), cc, InvocationLimits{Duration: 5 * time.Second})
	if len(res.Responses) != 1 || string(res.Responses[0]) != msg {
		t.Errorf("%s %s", res.Name, res.Responses)
	}
	m := dynamic.NewMessage(methods["Unary"].GetInputType())
	if el := responseToJSONIndent(inv.source, m, false, ""); strings.Contains(string(el.Data), "\n") {
		t.Errorf("%q", el.Data)
	}
}
