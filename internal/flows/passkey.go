package flows

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/fullstorydev/grpcui/internal/reqvars"
	"github.com/fullstorydev/grpcui/internal/webauthn"
)

// Kinds of passkey flows.
const (
	Register = "register"
	Login    = "login"
)

// PasskeyFlow is a passkey flow.
type PasskeyFlow struct {
	ID   int64
	Name string
	Kind string
	PasskeyDef
}

// PasskeyDef is the definition of a passkey flow.
type PasskeyDef struct {
	Authenticator string            `json:"authenticator"`
	Origin        string            `json:"origin"`
	Begin         Call              `json:"begin"`
	Finish        Call              `json:"finish"`
	Map           map[string]Source `json:"map"`
	Result        map[string]Source `json:"result"`
}

// Source says where a value comes from.
type Source struct {
	From  string          `json:"from"` // "response", "value" or "credential"
	Path  string          `json:"path"`
	Value json.RawMessage `json:"value"`
	Key   string          `json:"key"`
	Enc   string          `json:"enc"`
}

// NeedsBrowser reports whether the flow uses an authenticator that only a
// browser can reach.
func (f *PasskeyDef) NeedsBrowser() bool { return f.Authenticator == "device" }

func (f *PasskeyDef) origin() string {
	if f.Origin == "" {
		return "https://localhost"
	}
	return f.Origin
}

func (f *PasskeyDef) host() string {
	u, err := url.Parse(f.origin())
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

type optionField struct {
	key, label             string
	binary, required, list bool
}

var optionFields = map[string][]optionField{
	Register: {
		{key: "challenge", label: "challenge", binary: true, required: true},
		{key: "rp.id", label: "rp.id"},
		{key: "rp.name", label: "rp.name"},
		{key: "user.id", label: "user.id", binary: true, required: true},
		{key: "user.name", label: "user.name", required: true},
		{key: "user.displayName", label: "user.displayName"},
		{key: "excludeCredentials", label: "excludeCredentials[].id", binary: true, list: true},
	},
	Login: {
		{key: "challenge", label: "challenge", binary: true, required: true},
		{key: "rpId", label: "rpId"},
		{key: "allowCredentials", label: "allowCredentials[].id", binary: true, list: true},
	},
}

var binaryParts = map[string]bool{
	"id": true, "response.clientDataJSON": true, "response.attestationObject": true, "response.authenticatorData": true,
	"response.publicKey": true, "response.signature": true, "response.userHandle": true,
}

var base64RE = regexp.MustCompile(`^[A-Za-z0-9+/_-]+={0,2}$`)

// decodeBase64 accepts what browsers do, in both alphabets.
func decodeBase64(s string) ([]byte, error) {
	s = strings.NewReplacer("-", "+", "_", "/", " ", "", "\t", "", "\n", "", "\f", "", "\r", "").Replace(s)
	return base64.RawStdEncoding.DecodeString(strings.TrimRight(s, "="))
}

// toBinary turns the value of a field into base64url.
func toBinary(raw json.RawMessage, enc string, isBytes bool) (string, error) {
	s, ok := asString(raw)
	if !ok {
		return "", errors.New("expected text")
	}
	switch {
	case enc == "text":
		return webauthn.EncodeBinary([]byte(s)), nil
	case enc == "hex":
		b, err := hex.DecodeString(strings.Join(strings.Fields(s), ""))
		if err != nil {
			return "", errors.New("not hex")
		}
		return webauthn.EncodeBinary(b), nil
	case enc == "base64" || isBytes:
		b, err := decodeBase64(s)
		if err != nil {
			return "", errors.New("not base64")
		}
		return webauthn.EncodeBinary(b), nil
	case base64RE.MatchString(s):
		if b, err := decodeBase64(s); err == nil {
			return webauthn.EncodeBinary(b), nil
		}
	}
	return webauthn.EncodeBinary([]byte(s)), nil
}

func (src Source) read(msg json.RawMessage) json.RawMessage {
	if src.From == "value" {
		return notNull(src.Value)
	}
	return get(msg, src.Path)
}

func (src Source) what() string {
	if src.Path == "" {
		return "the value"
	}
	return src.Path
}

// buildOptions makes the WebAuthn options from the begin response.
func buildOptions(kind string, f *PasskeyDef, msg json.RawMessage, leaves map[string]leaf) (map[string]any, []string) {
	var problems []string
	problem := func(format string, args ...any) {
		if p := fmt.Sprintf(format, args...); !slices.Contains(problems, p) {
			problems = append(problems, p)
		}
	}
	opts := map[string]any{}
	if whole := f.Map["$whole"]; whole.From != "" {
		raw := whole.read(msg)
		bad := false
		if s, ok := asString(raw); ok {
			if raw = json.RawMessage(s); !json.Valid(raw) {
				problem("whole options: %s isn't JSON", whole.what())
				bad = true
			}
			raw = notNull(raw)
		}
		if !bad {
			v, _ := decode(raw)
			obj, ok := v.(map[string]any)
			if inner, isObj := obj["publicKey"].(map[string]any); isObj {
				obj = inner
			}
			switch {
			case ok:
				opts = obj
			case raw != nil:
				problem("whole options: %s isn't a JSON object", whole.what())
			case whole.From == "response":
				problem("whole options: the response has no %s", whole.Path)
			}
		}
	}
	for _, def := range optionFields[kind] {
		src := f.Map[def.key]
		if src.From == "" {
			continue
		}
		raw := src.read(msg)
		if s, isString := asString(raw); raw == nil || isString && s == "" || isList(raw) && len(elements(raw)) == 0 && !def.list {
			if src.From == "response" && def.required {
				problem("%s: the response has no %s", def.label, src.Path)
			}
			if !def.list {
				continue
			}
			raw = json.RawMessage("[]")
		}
		isBytes := src.From == "response" && leaves[src.Path].bytes
		var v any
		var err error
		switch {
		case def.list:
			if s, ok := asString(raw); ok && json.Valid([]byte(s)) {
				raw = json.RawMessage(s)
			}
			items := []json.RawMessage{raw}
			if isList(raw) {
				items = elements(raw)
			}
			list := []any{}
			for _, it := range items {
				if isObject(it) {
					it = get(it, "id")
				}
				var id string
				if id, err = toBinary(it, src.Enc, isBytes); err != nil {
					break
				}
				list = append(list, map[string]any{"type": "public-key", "id": id})
			}
			v = list
		case def.binary:
			v, err = toBinary(raw, src.Enc, isBytes)
		default:
			v = text(raw)
		}
		if err != nil {
			problem("%s: %v", def.label, err)
			continue
		}
		setPath(opts, def.key, v)
	}

	child := func(key string) map[string]any {
		m, ok := opts[key].(map[string]any)
		if !ok {
			m = map[string]any{}
			opts[key] = m
		}
		return m
	}
	empty := func(v any) bool { return v == nil || v == "" || v == false }
	or := func(m map[string]any, key string, v any) {
		if empty(m[key]) {
			m[key] = v
		}
	}
	if kind == Register {
		rp, user := child("rp"), child("user")
		or(rp, "id", f.host())
		or(rp, "name", rp["id"])
		if !empty(user["name"]) {
			or(user, "displayName", user["name"])
		}
		if l, ok := opts["pubKeyCredParams"].([]any); !ok || len(l) == 0 {
			opts["pubKeyCredParams"] = []any{map[string]any{"type": "public-key", "alg": -7}, map[string]any{"type": "public-key", "alg": -257}}
		}
		or(opts, "authenticatorSelection", map[string]any{"residentKey": "required", "userVerification": "preferred"})
		or(opts, "attestation", "none")
		if empty(user["id"]) {
			problem("user.id is required")
		}
		if empty(user["name"]) {
			problem("user.name is required")
		}
	} else {
		or(opts, "rpId", f.host())
		or(opts, "userVerification", "preferred")
	}
	if empty(opts["challenge"]) {
		problem("challenge is required")
	}
	return opts, problems
}

// buildFinish fills in the finish request.
func buildFinish(f *PasskeyDef, beginMsg, credential json.RawMessage, leaves map[string]leaf) (json.RawMessage, []string) {
	var problems []string
	v, _ := decode(f.Finish.data())
	data, ok := v.(map[string]any)
	if !ok {
		data = map[string]any{}
	}
	paths := make([]string, 0, len(f.Result))
	for path := range f.Result {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	for _, path := range paths {
		src := f.Result[path]
		if src.From == "" {
			continue
		}
		l := leaves[path]
		var v any
		if src.From == "credential" {
			raw := credential
			if src.Key == "$json" {
				v = text(credential)
			} else if raw = get(credential, src.Key); raw == nil {
				problems = append(problems, path+": the passkey returned no "+src.Key)
				continue
			} else {
				v, _ = decode(raw)
			}
			if s, ok := v.(string); ok && binaryParts[src.Key] && l.bytes {
				if b, err := decodeBase64(s); err == nil {
					v = base64.StdEncoding.EncodeToString(b)
				}
			}
		} else {
			raw := src.read(beginMsg)
			if raw == nil {
				if src.From == "response" {
					problems = append(problems, path+": the begin response has no "+src.Path)
				}
				continue
			}
			// The variables in the request are filled in later. The server
			// must not be able to ask for one, so look at the text itself,
			// not at JSON, in which it can be written in other ways.
			v, _ = decode(raw)
			if src.From == "response" && hasVariable(v) {
				problems = append(problems, path+": the begin response has a {{variable}} at "+src.Path)
				continue
			}
		}
		if _, isList := v.([]any); l.list && !isList {
			v = []any{v}
		}
		setPath(data, path, v)
	}
	return encode(data), problems
}

// hasVariable reports whether a string or key in v has a {{variable}}.
func hasVariable(v any) bool {
	switch v := v.(type) {
	case string:
		return len(reqvars.Names(v)) > 0
	case []any:
		return slices.ContainsFunc(v, hasVariable)
	case map[string]any:
		for k, x := range v {
			if hasVariable(k) || hasVariable(x) {
				return true
			}
		}
	}
	return false
}

func (r *runner) runPasskey(ctx context.Context, pf *PasskeyFlow) (res result) {
	f := &pf.PasskeyDef
	fail := func(e Error) result {
		return result{err: &e}
	}
	if f.NeedsBrowser() {
		return fail(plain("%s uses this device's passkeys, so it only runs in the grpcui page.", pf.Name))
	}
	r.sub("begin")
	begin := r.call(ctx, f.Begin, f.Begin.data(), pf.Name)
	if begin.err != nil {
		return result{err: begin.err, code: begin.code, details: begin.details}
	}
	beginMD := r.host.Method(f.Begin.Service, f.Begin.Method)
	if beginMD == nil {
		return fail(notOnServer(f.Begin))
	}
	r.sub("sign")
	opts, problems := buildOptions(pf.Kind, f, begin.message, leaves(beginMD.GetOutputType(), true))
	if len(problems) > 0 {
		// the response may be another case of a oneof, such as validation
		// errors, which branches can match
		e := plain("Couldn't build the passkey options: %s", strings.Join(problems, "; "))
		return result{err: &e, message: begin.message, method: beginMD, begin: true, headers: begin.headers, trailers: begin.trailers}
	}

	var pending int64 // a passkey made by this run, until the server accepts it
	defer func() {
		if pending != 0 {
			// the run may have been stopped
			if err := r.host.DiscardPasskey(context.WithoutCancel(ctx), pending); err != nil && res.err == nil {
				res = fail(hostError(err))
			}
		}
	}()
	var credential json.RawMessage
	var pk Passkey
	var err error
	if pf.Kind == Register {
		pk, credential, err = r.host.CreatePasskey(ctx, encode(opts), f.origin())
		if err != nil {
			return fail(hostError(err))
		}
		pending = pk.ID
	} else {
		id, stopped, e := r.choosePasskey(ctx, opts)
		if stopped {
			return result{stopped: true}
		} else if e != nil {
			return fail(*e)
		}
		if pk, credential, err = r.host.Sign(ctx, encode(opts), f.origin(), id); err != nil {
			return fail(hostError(err))
		}
	}
	r.step.Passkey = &pk

	r.sub("finish")
	finishMD := r.host.Method(f.Finish.Service, f.Finish.Method)
	if finishMD == nil {
		return fail(notOnServer(f.Finish))
	}
	req, problems := buildFinish(f, begin.message, credential, leaves(finishMD.GetInputType(), false))
	if len(problems) > 0 {
		return fail(plain("%s", strings.Join(problems, "; ")))
	}
	res = r.call(ctx, f.Finish, req, pf.Name)
	if res.err != nil {
		res.message = nil
		return res
	}
	if pending != 0 {
		r.sub("save")
		if err := r.host.ConfirmPasskey(context.WithoutCancel(ctx), pending); err != nil {
			return fail(hostError(err))
		}
		pending = 0
	}
	return res
}

func (r *runner) choosePasskey(ctx context.Context, opts map[string]any) (id int64, stopped bool, _ *Error) {
	rpID, _ := opts["rpId"].(string)
	all, err := r.host.Passkeys(ctx, rpID)
	if err != nil {
		e := hostError(err)
		return 0, false, &e
	}
	allowed := map[string]bool{}
	list, _ := opts["allowCredentials"].([]any)
	for _, d := range list {
		m, _ := d.(map[string]any)
		s, _ := m["id"].(string)
		if b, err := decodeBase64(s); err == nil {
			allowed[webauthn.EncodeBinary(b)] = true
		}
	}
	var found []Passkey
	for _, p := range all {
		if len(list) == 0 || allowed[p.CredentialID] {
			found = append(found, p)
		}
	}
	var e Error
	switch {
	case len(found) == 0 && len(list) > 0:
		e = Error{Safe: "None of grpcui's passkeys for this site is in the server's allowCredentials. Run a registration flow for this user first."}
		e.Text = fmt.Sprintf("None of grpcui's passkeys for %s is in the server's allowCredentials. Run a registration flow for this user first.", rpID)
	case len(found) == 0:
		// the site can come from the response
		e = Error{fmt.Sprintf("grpcui has no passkeys for %s. Run a registration flow first.", rpID),
			"grpcui has no passkeys for the site this flow signs in to. Run a registration flow first."}
	case r.opts.PasskeyID != 0:
		if slices.ContainsFunc(found, func(p Passkey) bool { return p.ID == r.opts.PasskeyID }) {
			return r.opts.PasskeyID, false, nil
		}
		e = plain("The server doesn't accept passkey %d here. Those it accepts are: %s.", r.opts.PasskeyID, passkeyIDs(found))
	case len(found) == 1:
		return found[0].ID, false, nil
	default:
		ans, err := r.host.Ask(ctx, Question{Step: r.step.Number, StepID: r.step.ID, Label: "Which passkey should sign in?", Passkeys: found})
		if err != nil {
			e = hostError(err)
			break
		}
		if ans.Stop {
			return 0, true, nil
		}
		return ans.PasskeyID, false, nil
	}
	return 0, false, &e
}

func passkeyIDs(list []Passkey) string {
	var out []string
	for _, p := range list {
		out = append(out, fmt.Sprint(p.ID))
	}
	return strings.Join(out, ", ")
}
