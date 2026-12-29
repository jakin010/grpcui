package main

// The demo library described in library.proto, for trying grpcui's multi-step
// flows. It is built like the passkey demo (passkeys.go): the proto is parsed
// when the server starts, its messages are dynamic, and passkeys are checked
// with github.com/go-webauthn/webauthn.

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

//go:embed library.proto
var libraryProto string

const libraryProtoName = "library.proto"

// libraryFile parses library.proto.
func libraryFile() (protoreflect.FileDescriptor, error) {
	return parseEmbeddedProto(libraryProtoName, libraryProto)
}

const (
	attemptTTL     = 3 * time.Minute
	passTTL        = 90 * time.Second
	holdTTL        = 20 * time.Minute
	loanPeriod     = 21 * 24 * time.Hour
	maxLockerTries = 3
	maxBooks       = 2 // holds and loans per reader
	lateFineCents  = 250

	// lockerCodeTrailer carries the locker code in PlaceHold's response
	// trailer. DEMO ONLY: a real service must never return the code; it is
	// there so flows and tests can go on without a phone.
	lockerCodeTrailer = "x-demo-locker-code"
)

var libraryBranches = []string{"Harbour", "Hill", "Mill Lane"}

type book struct {
	id, title, genre string
	copies           []*bookCopy
}

type bookCopy struct {
	id, branch, condition, barcode string
	taken                          bool // on hold or lent
}

func libraryBooks() []*book {
	return []*book{
		{id: "moss", title: "A Field Guide to Quiet Mosses", genre: "NATURE", copies: []*bookCopy{
			{id: "moss-1", branch: "Hill", condition: "a leaf inside", barcode: "300011"},
		}},
		{id: "tide", title: "The Tide Keeper's Almanac", genre: "SEA_STORIES", copies: []*bookCopy{
			{id: "tide-1", branch: "Harbour", condition: "like new", barcode: "300021"},
			{id: "tide-2", branch: "Hill", condition: "well read", barcode: "300022"},
			{id: "tide-3", branch: "Mill Lane", condition: "smells of salt", barcode: "300023"},
		}},
		{id: "owl", title: "The Owl Who Kept Receipts", genre: "MYSTERY"},
	}
}

type reader struct {
	webauthnID  []byte
	card        string
	nickname    string
	fullName    string
	fineCents   int32
	credentials []webauthn.Credential
}

func (r *reader) WebAuthnID() []byte                         { return r.webauthnID }
func (r *reader) WebAuthnName() string                       { return r.nickname }
func (r *reader) WebAuthnDisplayName() string                { return r.fullName }
func (r *reader) WebAuthnCredentials() []webauthn.Credential { return r.credentials }

// keyAttempt is a passkey being added (to reader) or used (by reader, or by
// anyone if nil).
type keyAttempt struct {
	data    webauthn.SessionData
	adding  bool
	label   string
	reader  *reader
	expires time.Time
}

type deskPass struct {
	reader  *reader
	expires time.Time
}

type hold struct {
	id      string
	reader  *reader
	book    *book
	copy    *bookCopy
	code    string
	tries   int
	expires time.Time
}

type loan struct {
	id     string
	reader *reader
	book   *book
	copy   *bookCopy
	due    time.Time
}

// libraryDemo is the state behind the Library service.
type libraryDemo struct {
	rp   *passkeyDemo // relying party settings and origin checks
	now  func() time.Time
	logf func(format string, args ...any)

	mu       sync.Mutex
	books    []*book
	readers  map[string]*reader // by card number
	attempts map[string]*keyAttempt
	passes   map[string]deskPass // by token
	holds    []*hold             // oldest first
	loans    []*loan             // oldest first
	photos   map[string]*photo   // see photos.go
	photoKey []byte              // signs the addresses of uploads
	photoURL string              // where uploads go; empty if they are off
}

func newLibraryDemo(rpID string, origins []string) *libraryDemo {
	rp := newPasskeyDemo(rpID, origins)
	rp.rpName = "grpcui demo library"
	photoKey := make([]byte, 32)
	_, _ = rand.Read(photoKey) // never fails
	return &libraryDemo{
		rp:       rp,
		now:      time.Now,
		logf:     log.Printf,
		books:    libraryBooks(),
		readers:  map[string]*reader{},
		attempts: map[string]*keyAttempt{},
		passes:   map[string]deskPass{},
		photos:   map[string]*photo{},
		photoKey: photoKey,
	}
}

// registerLibraryService adds the Library service to the server.
func registerLibraryService(svr *grpc.Server, file protoreflect.FileDescriptor, d *libraryDemo) {
	// one call at a time, without what has expired
	locked := func(fn rpcHandler) rpcHandler {
		return func(ctx context.Context, req, out msg) error {
			d.mu.Lock()
			defer d.mu.Unlock()
			d.prune()
			return fn(ctx, req, out)
		}
	}
	// for a reader with a desk pass
	withPass := func(fn func(ctx context.Context, r *reader, req, out msg) error) rpcHandler {
		return locked(func(ctx context.Context, req, out msg) error {
			r, err := d.passHolder(ctx)
			if err != nil {
				return err
			}
			return fn(ctx, r, req, out)
		})
	}
	registerDynamicService(svr, file.Services().ByName("Library"), map[string]rpcHandler{
		"ListBooks":    locked(d.listBooks),
		"OrderCard":    locked(d.orderCard),
		"StartAddKey":  locked(d.startAddKey),
		"FinishAddKey": locked(d.finishAddKey),
		"StartTapIn":   locked(d.startTapIn),
		"FinishTapIn":  locked(d.finishTapIn),
		"PayFine":      locked(d.payFine),
		"StartPhoto":   locked(d.startPhoto),
		"FinishPhoto":  locked(d.finishPhoto),
		"PlaceHold":    withPass(d.placeHold),
		"OpenLocker":   withPass(d.openLocker),
		"ReturnBook":   withPass(d.returnBook),
		"MyShelf":      withPass(d.myShelf),
	})
}

// prune forgets attempts and holds that have expired. Expired passes stay, so
// that using one can say why it doesn't work.
func (d *libraryDemo) prune() {
	now := d.now()
	for k, a := range d.attempts {
		if now.After(a.expires) {
			delete(d.attempts, k)
		}
	}
	for id, p := range d.photos {
		if now.After(p.expires.Add(photoTTL)) {
			delete(d.photos, id)
		}
	}
	for _, h := range slices.Clone(d.holds) {
		if now.After(h.expires) {
			d.dropHold(h)
			h.copy.taken = false
		}
	}
}

// ----- books and cards -----

func (d *libraryDemo) listBooks(_ context.Context, req, out msg) error {
	for _, b := range d.books {
		m := msg{dynamicpb.NewMessage(out.fd("books").Message())}
		m.set("book_id", b.id).set("title", b.title).setEnum("genre", b.genre).set("free_copies", int32(len(b.free())))
		if g := req.enum("genre"); g == 0 || g == m.enum("genre") {
			out.append("books", m)
		}
	}
	return nil
}

func (b *book) free() []*bookCopy {
	var free []*bookCopy
	for _, c := range b.copies {
		if !c.taken {
			free = append(free, c)
		}
	}
	return free
}

func (d *libraryDemo) orderCard(_ context.Context, req, out msg) error {
	var ps problems
	nickname := strings.ToLower(strings.TrimSpace(req.str("nickname")))
	if n := len(nickname); n < 3 || n > 20 || strings.Trim(nickname, "abcdefghijklmnopqrstuvwxyz0123456789._-") != "" {
		ps.add("nickname", "must be 3 to 20 letters, digits, dots, dashes or underscores")
	}
	fullName := strings.TrimSpace(req.str("full_name"))
	if fullName == "" || utf8.RuneCountInString(fullName) > 60 {
		ps.add("full_name", "must be 1 to 60 characters")
	}
	switch req.which("delivery") {
	case "post_to":
		a := req.sub("post_to")
		if strings.TrimSpace(a.str("street")) == "" {
			ps.add("post_to.street", "is needed to post the card")
		}
		if pc := a.str("postcode"); len(pc) != 4 || strings.Trim(pc, "0123456789") != "" {
			ps.add("post_to.postcode", "must be 4 digits")
		}
		if strings.TrimSpace(a.str("town")) == "" {
			ps.add("post_to.town", "is needed to post the card")
		}
	case "collect_at":
		if !slices.Contains(libraryBranches, req.str("collect_at")) {
			ps.add("collect_at", "must be one of "+strings.Join(libraryBranches, ", "))
		}
	default:
		ps.add("delivery", "choose post_to or collect_at")
	}
	favourites := req.messages("favourites")
	if len(favourites) > 3 {
		ps.add("favourites", "must be at most 3")
	}
	seen := map[protoreflect.EnumNumber]bool{}
	for i, f := range favourites {
		at := fmt.Sprintf("favourites[%d].", i)
		g := f.enum("genre")
		switch {
		case g == 0 || f.fd("genre").Enum().Values().ByNumber(g) == nil:
			ps.add(at+"genre", "choose a genre")
		case seen[g]:
			ps.add(at+"genre", "is in the list twice")
		}
		seen[g] = true
		if n := f.int("books_a_month"); n < 1 || n > 10 {
			ps.add(at+"books_a_month", "must be 1 to 10")
		}
	}
	if ps.set(out) {
		return nil
	}

	for _, r := range d.readers {
		if r.nickname == nickname {
			return errorWithReason(codes.AlreadyExists, "NICKNAME_IN_USE", "another reader has this nickname")
		}
	}
	r := &reader{webauthnID: randomID(), nickname: nickname, fullName: fullName}
	for r.card == "" || d.readers[r.card] != nil {
		r.card = "LIB-" + randomCode("0123456789", 6)
	}
	if strings.HasPrefix(nickname, "late") {
		r.fineCents = lateFineCents
	}
	d.readers[r.card] = r
	r.describe(out.sub("card"))
	return nil
}

func (r *reader) describe(card msg) {
	card.set("card_number", r.card).
		set("nickname", r.nickname).
		set("full_name", r.fullName).
		set("key_count", int32(len(r.credentials))).
		set("fine_cents", r.fineCents)
}

func (d *libraryDemo) reader(card string) (*reader, error) {
	card = strings.TrimSpace(card)
	if card == "" {
		return nil, status.Error(codes.InvalidArgument, "card_number is required")
	}
	r := d.readers[strings.ToUpper(card)]
	if r == nil {
		return nil, status.Error(codes.NotFound, "there is no card with this number")
	}
	return r, nil
}

func (d *libraryDemo) payFine(_ context.Context, req, out msg) error {
	r, err := d.reader(req.str("card_number"))
	if err != nil {
		return err
	}
	if r.fineCents == 0 {
		return status.Error(codes.FailedPrecondition, "there is no fine on this card")
	}
	out.sub("receipt").set("paid_cents", r.fineCents)
	r.fineCents = 0
	return nil
}

// ----- keys -----

func (d *libraryDemo) startAddKey(_ context.Context, req, out msg) error {
	r, err := d.reader(req.str("card_number"))
	if err != nil {
		return err
	}
	var ps problems
	label := strings.TrimSpace(req.str("label"))
	if label == "" || utf8.RuneCountInString(label) > 30 {
		ps.add("label", "must be 1 to 30 characters")
	}
	if ps.set(out) {
		return nil
	}
	rp, err := d.rp.relyingParty("")
	if err != nil {
		return err
	}
	var exclude []protocol.CredentialDescriptor
	for _, c := range r.credentials {
		exclude = append(exclude, c.Descriptor())
	}
	creation, session, err := rp.BeginRegistration(r,
		webauthn.WithExclusions(exclude),
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired))
	if err != nil {
		return webauthnError(err)
	}
	return d.newAttempt(out.sub("prompt"), creation.Response, &keyAttempt{data: *session, adding: true, label: label, reader: r})
}

// newAttempt sets out's attempt and public_key.
func (d *libraryDemo) newAttempt(out msg, options any, a *keyAttempt) error {
	data, err := json.Marshal(options)
	if err != nil {
		return err
	}
	if err := protojson.Unmarshal(data, out.sub("public_key").m); err != nil {
		return err
	}
	a.expires = d.now().Add(attemptTTL)
	id := "try-" + b64url(randomID())
	d.attempts[id] = a
	out.set("attempt", id)
	return nil
}

// takeAttempt removes and returns an attempt: each works once.
func (d *libraryDemo) takeAttempt(id string, adding bool) (*keyAttempt, error) {
	a := d.attempts[id]
	if a == nil || a.adding != adding {
		return nil, status.Error(codes.NotFound, "this attempt is unknown, used or too old; start again")
	}
	delete(d.attempts, id)
	return a, nil
}

func (d *libraryDemo) finishAddKey(_ context.Context, req, out msg) error {
	parsed, err := protocol.ParseCredentialCreationResponseBytes([]byte(req.str("credential")))
	if err != nil {
		return status.Error(codes.InvalidArgument, "credential: "+status.Convert(webauthnError(err)).Message())
	}
	rp, err := d.rp.relyingParty(parsed.Response.CollectedClientData.Origin)
	if err != nil {
		return err
	}
	a, err := d.takeAttempt(req.str("attempt"), true)
	if err != nil {
		return err
	}
	cred, err := rp.CreateCredential(a.reader, a.data, parsed)
	if err != nil {
		return webauthnError(err)
	}
	a.reader.credentials = append(a.reader.credentials, *cred)
	out.set("label", a.label).set("key_count", int32(len(a.reader.credentials)))
	return nil
}

func (d *libraryDemo) startTapIn(_ context.Context, req, out msg) error {
	rp, err := d.rp.relyingParty("")
	if err != nil {
		return err
	}
	a := &keyAttempt{}
	var assertion *protocol.CredentialAssertion
	var session *webauthn.SessionData
	if strings.TrimSpace(req.str("card_number")) == "" {
		assertion, session, err = rp.BeginDiscoverableLogin()
	} else {
		if a.reader, err = d.reader(req.str("card_number")); err != nil {
			return err
		}
		if len(a.reader.credentials) == 0 {
			return errorWithReason(codes.FailedPrecondition, "NO_KEY", "this card has no key yet; add one with StartAddKey")
		}
		assertion, session, err = rp.BeginLogin(a.reader)
	}
	if err != nil {
		return webauthnError(err)
	}
	a.data = *session
	return d.newAttempt(out, assertion.Response, a)
}

func (d *libraryDemo) finishTapIn(_ context.Context, req, out msg) error {
	parsed, err := protocol.ParseCredentialRequestResponseBytes([]byte(req.str("credential")))
	if err != nil {
		return status.Error(codes.InvalidArgument, "credential: "+status.Convert(webauthnError(err)).Message())
	}
	rp, err := d.rp.relyingParty(parsed.Response.CollectedClientData.Origin)
	if err != nil {
		return err
	}
	a, err := d.takeAttempt(req.str("attempt"), false)
	if err != nil {
		return err
	}
	r := a.reader
	var cred *webauthn.Credential
	if r == nil {
		cred, err = rp.ValidateDiscoverableLogin(func(_, userHandle []byte) (webauthn.User, error) {
			for _, cand := range d.readers {
				if string(cand.webauthnID) == string(userHandle) {
					r = cand
					return cand, nil
				}
			}
			return nil, errors.New("no card has this key")
		}, a.data, parsed)
	} else {
		cred, err = rp.ValidateLogin(r, a.data, parsed)
	}
	if err != nil {
		return webauthnError(err)
	}
	for i := range r.credentials {
		if string(r.credentials[i].ID) == string(cred.ID) {
			r.credentials[i] = *cred
		}
	}

	if r.fineCents > 0 {
		out.sub("fine_due").
			set("card_number", r.card).
			set("cents", r.fineCents).
			set("note", fmt.Sprintf("A fine of %d.%02d is due before you can borrow.", r.fineCents/100, r.fineCents%100))
		return nil
	}
	for k, p := range d.passes {
		if p.reader == r {
			delete(d.passes, k) // one pass per reader
		}
	}
	token := "desk-" + b64url(randomID())
	p := deskPass{reader: r, expires: d.now().Add(passTTL)}
	d.passes[token] = p
	out.sub("pass").set("desk_token", token).setTime("valid_until", p.expires)
	return nil
}

func (d *libraryDemo) passHolder(ctx context.Context) (*reader, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	auth := strings.Join(md.Get("authorization"), "")
	scheme, token, _ := strings.Cut(strings.TrimSpace(auth), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return nil, errorWithReason(codes.Unauthenticated, "NO_PASS", "tap in first, then send the metadata authorization: Bearer <desk_token>")
	}
	p, ok := d.passes[strings.TrimSpace(token)]
	if !ok {
		return nil, errorWithReason(codes.Unauthenticated, "UNKNOWN_PASS", "this desk pass is unknown or was replaced; tap in again")
	}
	if d.now().After(p.expires) {
		return nil, errorWithReason(codes.Unauthenticated, "PASS_EXPIRED", "this desk pass has expired; tap in again")
	}
	return p.reader, nil
}

// ----- holds and loans -----

func (d *libraryDemo) placeHold(ctx context.Context, r *reader, req, out msg) error {
	i := slices.IndexFunc(d.books, func(b *book) bool { return b.id == req.str("book_id") })
	if i < 0 {
		return status.Error(codes.NotFound, "there is no such book; see ListBooks")
	}
	b := d.books[i]
	count := 0
	for _, h := range d.holds {
		if h.reader == r {
			count++
			if h.book == b {
				return errorWithReason(codes.AlreadyExists, "ON_HOLD", "you have this book on hold already")
			}
		}
	}
	for _, l := range d.loans {
		if l.reader == r {
			count++
			if l.book == b {
				return errorWithReason(codes.AlreadyExists, "ON_LOAN", "you are reading this book already")
			}
		}
	}
	if count >= maxBooks {
		return errorWithReason(codes.ResourceExhausted, "TOO_MANY_BOOKS", fmt.Sprintf("%d books at once is the most; return one first", maxBooks))
	}

	free := b.free()
	var c *bookCopy
	if id := req.str("copy_id"); id != "" {
		i := slices.IndexFunc(b.copies, func(c *bookCopy) bool { return c.id == id })
		if i < 0 {
			return status.Error(codes.NotFound, "this book has no such copy")
		}
		if c = b.copies[i]; c.taken {
			return errorWithReason(codes.FailedPrecondition, "COPY_TAKEN", "another reader was first; choose another copy")
		}
	} else if len(free) == 0 {
		out.sub("waiting").set("readers_before_you", int32(4+len(b.copies)))
		return nil
	} else if len(free) > 1 {
		list := out.sub("choose_copy")
		for _, c := range free {
			list.add("copies").set("copy_id", c.id).set("branch", c.branch).set("condition", c.condition)
		}
		return nil
	} else {
		c = free[0]
	}

	c.taken = true
	// no letters and digits that look alike
	h := &hold{id: "hold-" + randomCode("0123456789abcdef", 8), reader: r, book: b, copy: c,
		code: randomCode("ACDEFHJKMNPRTWXY3479", 4), expires: d.now().Add(holdTTL)}
	d.holds = append(d.holds, h)
	d.logf("librarydemo: message to %s: %q is in a locker at %s, code %s", r.nickname, b.title, c.branch, h.code)
	// DEMO ONLY, see lockerCodeTrailer
	_ = grpc.SetTrailer(ctx, metadata.Pairs(lockerCodeTrailer, h.code))
	h.describe(out.sub("hold"))
	return nil
}

func (h *hold) describe(m msg) {
	m.set("hold_id", h.id).set("title", h.book.title).set("branch", h.copy.branch).setTime("kept_until", h.expires)
}

func (l *loan) describe(m msg) {
	m.set("loan_id", l.id).set("barcode", l.copy.barcode).set("title", l.book.title).setTime("due_back", l.due)
}

func (d *libraryDemo) dropHold(h *hold) {
	d.holds = slices.DeleteFunc(d.holds, func(x *hold) bool { return x == h })
}

func (d *libraryDemo) openLocker(_ context.Context, r *reader, req, out msg) error {
	i := slices.IndexFunc(d.holds, func(h *hold) bool { return h.reader == r && h.id == req.str("hold_id") })
	if i < 0 {
		return status.Error(codes.NotFound, "you have no such hold, or it was kept too long")
	}
	h := d.holds[i]
	code := strings.ToUpper(strings.TrimSpace(req.str("locker_code")))
	if subtle.ConstantTimeCompare([]byte(code), []byte(h.code)) != 1 {
		h.tries++
		if h.tries >= maxLockerTries {
			d.dropHold(h)
			h.copy.taken = false
			return errorWithReason(codes.Aborted, "LOCKER_SHUT", "too many wrong codes: the hold is cancelled; place it again")
		}
		out.sub("wrong_code").set("tries_left", int32(maxLockerTries-h.tries))
		return nil
	}
	d.dropHold(h)
	l := &loan{id: "loan-" + randomCode("0123456789abcdef", 8), reader: r, book: h.book, copy: h.copy, due: d.now().Add(loanPeriod)}
	d.loans = append(d.loans, l)
	l.describe(out.sub("loan"))
	return nil
}

func (d *libraryDemo) returnBook(_ context.Context, r *reader, req, out msg) error {
	which := req.which("which")
	if which == "" {
		return status.Error(codes.InvalidArgument, "loan_id or barcode is required")
	}
	i := slices.IndexFunc(d.loans, func(l *loan) bool {
		return l.reader == r && (which == "loan_id" && l.id == req.str(which) || which == "barcode" && l.copy.barcode == req.str(which))
	})
	if i < 0 {
		return status.Error(codes.NotFound, "you have no such loan")
	}
	l := d.loans[i]
	d.loans = slices.Delete(d.loans, i, i+1)
	l.copy.taken = false
	out.set("title", l.book.title)
	return nil
}

func (d *libraryDemo) myShelf(_ context.Context, r *reader, _, out msg) error {
	r.describe(out.sub("card"))
	for _, h := range d.holds {
		if h.reader == r {
			h.describe(out.add("holds"))
		}
	}
	for _, l := range d.loans {
		if l.reader == r {
			l.describe(out.add("loans"))
		}
	}
	return nil
}

// ----- helpers -----

// problems are what is wrong with a request: field path and message.
type problems [][2]string

func (p *problems) add(field, message string) { *p = append(*p, [2]string{field, message}) }

// set sets out's invalid case if there are problems, and reports whether
// there were.
func (p problems) set(out msg) bool {
	for _, x := range p {
		out.sub("invalid").add("problems").set("field", x[0]).set("message", x[1])
	}
	return len(p) > 0
}

// errorWithReason returns a status error with an ErrorInfo detail.
func errorWithReason(c codes.Code, reason, message string) error {
	st := status.New(c, message)
	if withDetails, err := st.WithDetails(&errdetails.ErrorInfo{Reason: reason, Domain: "librarydemo"}); err == nil {
		st = withDetails
	}
	return st.Err()
}

func randomCode(alphabet string, n int) string {
	code := make([]byte, n)
	for i := range code {
		x, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			panic(err)
		}
		code[i] = alphabet[x.Int64()]
	}
	return string(code)
}

// ----- more msg helpers (see passkeys.go) -----

func (m msg) int(name string) int32 { return int32(m.m.Get(m.fd(name)).Int()) }
func (m msg) enum(name string) protoreflect.EnumNumber {
	return m.m.Get(m.fd(name)).Enum()
}

// sub returns a message field, setting it (and so choosing it in its oneof).
func (m msg) sub(name string) msg {
	return msg{m.m.Mutable(m.fd(name)).Message().(*dynamicpb.Message)}
}

func (m msg) append(name string, v msg) {
	m.m.Mutable(m.fd(name)).List().Append(protoreflect.ValueOfMessage(v.m))
}

// add appends a new message to a repeated field and returns it.
func (m msg) add(name string) msg {
	v := msg{dynamicpb.NewMessage(m.fd(name).Message())}
	m.append(name, v)
	return v
}

func (m msg) messages(name string) []msg {
	l := m.m.Get(m.fd(name)).List()
	out := make([]msg, l.Len())
	for i := range out {
		out[i] = msg{l.Get(i).Message().(*dynamicpb.Message)}
	}
	return out
}

func (m msg) setEnum(name, value string) msg {
	fd := m.fd(name)
	ev := fd.Enum().Values().ByName(protoreflect.Name(value))
	if ev == nil {
		panic(fmt.Sprintf("%s has no value %s", fd.Enum().FullName(), value))
	}
	m.m.Set(fd, protoreflect.ValueOfEnum(ev.Number()))
	return m
}

// setTime sets a google.protobuf.Timestamp field.
func (m msg) setTime(name string, t time.Time) msg {
	m.sub(name).set("seconds", t.Unix())
	return m
}

// which returns the name of the field set in a oneof, or "".
func (m msg) which(oneof string) string {
	od := m.m.Descriptor().Oneofs().ByName(protoreflect.Name(oneof))
	if od == nil {
		panic(fmt.Sprintf("%s has no oneof %s", m.m.Descriptor().FullName(), oneof))
	}
	if fd := m.m.WhichOneof(od); fd != nil {
		return string(fd.Name())
	}
	return ""
}
