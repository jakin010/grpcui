package main

import (
	"context"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fullstorydev/grpcui/internal/webauthn"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

const libraryOrigin = "https://localhost"

// libraryClient calls the Library service over a real (in-memory) gRPC
// connection, so the dynamic messages are encoded and decoded as for grpcui.
type libraryClient struct {
	*testing.T
	conn    *grpc.ClientConn
	sd      protoreflect.ServiceDescriptor
	now     time.Time // only changed between calls
	token   string    // sent if set
	trailer metadata.MD
	demo    *libraryDemo
}

func newLibraryClient(t *testing.T) *libraryClient {
	t.Helper()
	file, err := libraryFile()
	if err != nil {
		t.Fatal(err)
	}
	c := &libraryClient{T: t, sd: file.Services().ByName("Library"), now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	d := newLibraryDemo("localhost", []string{libraryOrigin})
	d.now = func() time.Time { return c.now }
	d.logf = t.Logf
	c.demo = d

	l := bufconn.Listen(1 << 20)
	svr := grpc.NewServer()
	registerLibraryService(svr, file, d)
	go func() { _ = svr.Serve(l) }()
	t.Cleanup(svr.Stop)
	c.conn, err = grpc.NewClient("passthrough:///library",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return l.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.conn.Close() })
	return c
}

// try calls a method with a request in JSON.
func (c *libraryClient) try(method, request string) (msg, error) {
	c.Helper()
	md := c.sd.Methods().ByName(protoreflect.Name(method))
	req, out := dynamicpb.NewMessage(md.Input()), dynamicpb.NewMessage(md.Output())
	if err := protojson.Unmarshal([]byte(request), req); err != nil {
		c.Fatalf("%s: %v", method, err)
	}
	ctx := context.Background()
	if c.token != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+c.token)
	}
	c.trailer = nil
	err := c.conn.Invoke(ctx, "/librarydemo.Library/"+method, req, out, grpc.Trailer(&c.trailer))
	return msg{out}, err
}

// call calls a method that has to succeed with the given outcome ("" for
// responses without one).
func (c *libraryClient) call(method, request, outcome string) msg {
	c.Helper()
	out, err := c.try(method, request)
	if err != nil {
		c.Fatalf("%s: %v", method, err)
	}
	if outcome == "" {
		return out
	}
	if got := out.which("outcome"); got != outcome {
		c.Fatalf("%s: outcome %s, want %s: %v", method, got, outcome, out.m)
	}
	return out.sub(outcome)
}

// fails calls a method that has to fail with the code and, unless empty,
// ErrorInfo reason.
func (c *libraryClient) fails(method, request string, code codes.Code, reason string) {
	c.Helper()
	_, err := c.try(method, request)
	st := status.Convert(err)
	got := ""
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			got = info.Reason
		}
	}
	if st.Code() != code || got != reason {
		c.Fatalf("%s: %v (reason %q), want %s (reason %q)", method, err, got, code, reason)
	}
}

func (c *libraryClient) invalid(method, request string, fields ...string) {
	c.Helper()
	var got []string
	for _, p := range c.call(method, request, "invalid").messages("problems") {
		got = append(got, p.str("field"))
		if p.str("message") == "" {
			c.Errorf("%s: no message for %s", method, p.str("field"))
		}
	}
	if !slices.Equal(got, fields) {
		c.Fatalf("%s: problems with %q, want %q", method, got, fields)
	}
}

// options reads a public_key Struct as grpcui does: from its JSON.
func (c *libraryClient) options(m msg, into any) {
	c.Helper()
	roundTrip(c.T, jsonMessage{m.sub("public_key").m}, into)
}

type jsonMessage struct{ m *dynamicpb.Message }

func (j jsonMessage) MarshalJSON() ([]byte, error) { return protojson.Marshal(j.m) }

func quote(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
}

// join orders a card and adds a key to it.
func (c *libraryClient) join(nickname string) (card string, key *webauthn.Passkey) {
	c.Helper()
	card = c.call("OrderCard", `{"nickname":"`+nickname+`","fullName":"Robin Reed","collectAt":"Hill"}`, "card").str("card_number")
	c.fails("StartTapIn", `{"cardNumber":"`+card+`"}`, codes.FailedPrecondition, "NO_KEY")
	prompt := c.call("StartAddKey", `{"cardNumber":"`+card+`","label":"Laptop"}`, "prompt")
	var opts webauthn.CreationOptions
	c.options(prompt, &opts)
	key, cred, err := webauthn.Create(opts, libraryOrigin, func(string, []byte) bool { return false })
	if err != nil {
		c.Fatal(err)
	}
	finish := `{"attempt":"` + prompt.str("attempt") + `","credential":` + quote(string(cred)) + `}`
	if out := c.call("FinishAddKey", finish, ""); out.int("key_count") != 1 || out.str("label") != "Laptop" {
		c.Fatalf("FinishAddKey: %v", out.m)
	}
	c.fails("FinishAddKey", finish, codes.NotFound, "") // works once
	return card, key
}

func (c *libraryClient) tapIn(card string, key *webauthn.Passkey, outcome string) msg {
	c.Helper()
	start := c.call("StartTapIn", `{"cardNumber":"`+card+`"}`, "")
	var opts webauthn.RequestOptions
	c.options(start, &opts)
	cred, err := webauthn.Get(opts, libraryOrigin, key)
	if err != nil {
		c.Fatal(err)
	}
	out := c.call("FinishTapIn", `{"attempt":"`+start.str("attempt")+`","credential":`+quote(string(cred))+`}`, outcome)
	if outcome == "pass" {
		c.token = out.str("desk_token")
	}
	return out
}

// hold places a hold and returns its ID and the locker code.
func (c *libraryClient) hold(request string) (id, code string) {
	c.Helper()
	id = c.call("PlaceHold", request, "hold").str("hold_id")
	if got := c.trailer.Get(lockerCodeTrailer); len(got) == 1 {
		code = got[0]
	}
	if len(code) != 4 {
		c.Fatalf("locker code %q", code)
	}
	return id, code
}

func TestLibraryOrderCard(t *testing.T) {
	c := newLibraryClient(t)
	c.invalid("OrderCard", `{}`, "nickname", "full_name", "delivery")
	c.invalid("OrderCard", `{"nickname":"a b","fullName":"Robin","postTo":{"street":"Quay 1","postcode":"12a4"},
		"favourites":[{"genre":"NATURE","booksAMonth":2},{"booksAMonth":1},{"genre":"NATURE","booksAMonth":11}]}`,
		"nickname", "post_to.postcode", "post_to.town", "favourites[1].genre", "favourites[2].genre", "favourites[2].books_a_month")
	c.invalid("OrderCard", `{"nickname":"robin","fullName":"Robin","collectAt":"Moon"}`, "collect_at")

	good := `{"nickname":"robin","fullName":"Robin","postTo":{"street":"Quay 1","postcode":"1234","town":"Saltby"},"favourites":[{"genre":"MYSTERY","booksAMonth":3}]}`
	card := c.call("OrderCard", good, "card").str("card_number")
	c.fails("OrderCard", good, codes.AlreadyExists, "NICKNAME_IN_USE")
	c.invalid("StartAddKey", `{"cardNumber":"`+card+`"}`, "label")
	c.fails("StartAddKey", `{"cardNumber":"LIB-1"}`, codes.NotFound, "")
	c.fails("StartTapIn", `{"cardNumber":"LIB-1"}`, codes.NotFound, "")
	c.fails("FinishTapIn", `{"credential":"{}"}`, codes.InvalidArgument, "")
}

func TestLibraryBorrow(t *testing.T) {
	c := newLibraryClient(t)
	c.fails("MyShelf", `{}`, codes.Unauthenticated, "NO_PASS")
	c.token = "nope"
	c.fails("MyShelf", `{}`, codes.Unauthenticated, "UNKNOWN_PASS")
	card, key := c.join("robin")
	c.tapIn(card, key, "pass")

	// no copies, and a choice of copies
	c.call("PlaceHold", `{"bookId":"owl"}`, "waiting")
	c.fails("PlaceHold", `{"bookId":"bee"}`, codes.NotFound, "")
	copies := c.call("PlaceHold", `{"bookId":"tide"}`, "choose_copy").messages("copies")
	if len(copies) != 3 || copies[1].str("branch") != "Hill" {
		t.Fatalf("copies: %v", copies)
	}
	if len(c.trailer.Get(lockerCodeTrailer)) != 0 {
		t.Error("a locker code without a hold")
	}
	tide := `{"bookId":"tide","copyId":"` + copies[1].str("copy_id") + `"}`
	id, code := c.hold(tide)
	c.fails("PlaceHold", tide, codes.AlreadyExists, "ON_HOLD")

	// three wrong codes cancel the hold
	wrong := `{"holdId":"` + id + `","lockerCode":"0000"}`
	for left := int32(2); left > 0; left-- {
		if got := c.call("OpenLocker", wrong, "wrong_code").int("tries_left"); got != left {
			t.Errorf("tries_left = %d, want %d", got, left)
		}
	}
	c.fails("OpenLocker", wrong, codes.Aborted, "LOCKER_SHUT")
	c.fails("OpenLocker", `{"holdId":"`+id+`","lockerCode":"`+code+`"}`, codes.NotFound, "")

	// codes ignore case
	id, code = c.hold(tide)
	loan := c.call("OpenLocker", `{"holdId":"`+id+`","lockerCode":"`+strings.ToLower(code)+`"}`, "loan")
	if loan.str("barcode") != "300022" {
		t.Errorf("loan: %v", loan.m)
	}
	c.fails("PlaceHold", tide, codes.AlreadyExists, "ON_LOAN")

	// one copy is held without a choice, and is free again when not collected
	c.hold(`{"bookId":"moss"}`)
	c.fails("PlaceHold", `{"bookId":"owl"}`, codes.ResourceExhausted, "TOO_MANY_BOOKS")
	if shelf := c.call("MyShelf", `{}`, ""); len(shelf.messages("holds")) != 1 || len(shelf.messages("loans")) != 1 ||
		shelf.sub("card").str("nickname") != "robin" {
		t.Errorf("shelf: %v", shelf.m)
	}

	// another reader, whose key says whose card it is
	card2, key2 := c.join("wren")
	c.tapIn("", key2, "pass")
	if got := c.call("MyShelf", `{}`, "").sub("card").str("card_number"); got != card2 {
		t.Errorf("tapped in as %s, want %s", got, card2)
	}
	c.call("PlaceHold", `{"bookId":"moss"}`, "waiting")
	c.fails("PlaceHold", tide, codes.FailedPrecondition, "COPY_TAKEN")
	c.fails("ReturnBook", `{"loanId":"`+loan.str("loan_id")+`"}`, codes.NotFound, "")

	// passes expire
	c.now = c.now.Add(passTTL + time.Second)
	c.fails("MyShelf", `{}`, codes.Unauthenticated, "PASS_EXPIRED")
	c.now = c.now.Add(holdTTL)
	c.tapIn(card, key, "pass")
	c.hold(`{"bookId":"moss"}`)
	c.fails("ReturnBook", `{}`, codes.InvalidArgument, "")
	c.call("ReturnBook", `{"barcode":"300022"}`, "")
	c.fails("ReturnBook", `{"loanId":"`+loan.str("loan_id")+`"}`, codes.NotFound, "")

	books := c.call("ListBooks", `{"genre":"SEA_STORIES"}`, "").messages("books")
	if len(books) != 1 || books[0].int("free_copies") != 3 {
		t.Errorf("books: %v", books)
	}
	if all := c.call("ListBooks", `{}`, "").messages("books"); len(all) != 3 || all[0].int("free_copies") != 0 {
		t.Errorf("all books: %v", all)
	}
}

func TestLibraryFine(t *testing.T) {
	c := newLibraryClient(t)
	card, key := c.join("late-lark")
	if due := c.tapIn(card, key, "fine_due"); due.int("cents") != lateFineCents || due.str("card_number") != card {
		t.Errorf("fine_due: %v", due.m)
	}
	if got := c.call("PayFine", `{"cardNumber":"`+card+`"}`, "").sub("receipt").int("paid_cents"); got != lateFineCents {
		t.Errorf("paid %d", got)
	}
	c.fails("PayFine", `{"cardNumber":"`+card+`"}`, codes.FailedPrecondition, "")
	c.tapIn(card, key, "pass")

	// a new pass replaces the old one, and attempts get too old
	old := c.token
	c.tapIn(card, key, "pass")
	c.token = old
	c.fails("MyShelf", `{}`, codes.Unauthenticated, "UNKNOWN_PASS")
	start := c.call("StartTapIn", `{"cardNumber":"`+card+`"}`, "")
	var opts webauthn.RequestOptions
	c.options(start, &opts)
	cred, err := webauthn.Get(opts, libraryOrigin, key)
	if err != nil {
		t.Fatal(err)
	}
	c.now = c.now.Add(attemptTTL + time.Second)
	c.fails("FinishTapIn", `{"attempt":"`+start.str("attempt")+`","credential":`+quote(string(cred))+`}`, codes.NotFound, "")
}
