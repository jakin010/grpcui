package mcpserver

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/fullstorydev/grpcui"
	"github.com/fullstorydev/grpcui/internal/reqvars"
	"github.com/fullstorydev/grpcui/storage"
)

const (
	// Shorter secrets only match a whole string. They would match too much
	// otherwise.
	minPartialSecret = 4
	// Shorter ones are looked for in encoded text by decoding it. Their
	// encoded form is too short to tell.
	minEncodedSecret = 8

	hiddenLabel = "[hidden]"
)

// redactor replaces known secrets in text. It never forgets one, so that a
// value that was changed or removed meanwhile stays hidden. It can't find
// secrets that were transformed in ways other than the common encodings,
// split up, or that it doesn't know. It is safe for concurrent use.
type redactor struct {
	mu       sync.RWMutex
	whole    map[string]string // text that is a secret as a whole -> label
	known    map[string]bool   // values given to add
	patterns []secretPattern
	byText   map[string]int   // text of a pattern -> its index
	sizes    map[string][]int // first bytes of patterns -> the lengths of those
	short    []secretPattern  // looked for in what encoded text decodes to
	// library knows the user's secrets and nothing else. They are replaced
	// first, so that what the assistant chose, which the rest of the redactor
	// may know, can't show anything about them.
	library *redactor
	// isField reports whether the schema has a field with this name. Other
	// object keys of a hidden value are data, such as those of a map.
	isField  func(string) bool
	withKeys map[string]bool // values whose keys were added
}

type secretPattern struct {
	text, label string
	// encoded patterns are the part of an encoding that doesn't depend on
	// what is around the secret, so the text around it goes too
	encoded bool
}

func newRedactor() *redactor {
	r := newPlainRedactor()
	r.library = newPlainRedactor()
	return r
}

func newPlainRedactor() *redactor {
	return &redactor{whole: map[string]string{}, known: map[string]bool{}, byText: map[string]int{}, sizes: map[string][]int{}, withKeys: map[string]bool{}}
}

// addSecret adds a secret and the forms that grpcui makes of it when it is
// put in a request.
func (r *redactor) addSecret(value, label string) {
	if r.library != nil {
		r = r.library
	}
	r.learn(value, label)
}

// addResponse is addAnswer for a value that a server just sent. It may have a
// secret of the user in it, which is replaced first.
func (r *redactor) addResponse(value, label string) {
	r.addAnswer(value, label)
	clean := r.library.String(value)
	if t := strings.TrimSpace(value); t != "" && (t[0] == '{' || t[0] == '[') && json.Valid([]byte(t)) {
		clean = string(r.library.JSON([]byte(t)))
	}
	if clean != value {
		r.learn(clean, label)
	}
}

// addTyped adds a secret that the assistant wrote. It knows the value, so this
// is only to keep it out of sight. It hides no part of a longer text: what is
// left could be the rest of an unknown token, and what changes could show
// something about hidden text.
func (r *redactor) addTyped(value, label string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.whole[value]; !ok && value != "" {
		r.whole[value] = label
	}
}

// addVariable adds the value of a variable of the assistant by its origin.
func (r *redactor) addVariable(value, label, origin string) {
	switch origin {
	case storage.OriginAssistant:
		r.addTyped(value, label)
	case storage.OriginMixed:
		r.addAnswer(value, label)
	default:
		r.addResponse(value, label)
	}
}

// addAnswer adds a value from the assistant's environment or run, which it may
// have chosen itself. It must stay hidden, but isn't known to be a credential,
// and could be anything, such as 1.
func (r *redactor) addAnswer(value, label string) {
	r.learn(value, label)
	r.mu.RLock()
	done := r.withKeys[value] || r.isField == nil
	r.mu.RUnlock()
	if done {
		return
	}
	var keys []string
	for _, k := range objectKeys([]byte(value)) {
		if !r.isField(k) {
			keys = append(keys, k)
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.withKeys[value] = true
	for _, k := range keys {
		r.add(k, label)
	}
}

// objectKeys returns the keys of all objects in a JSON value.
func objectKeys(raw []byte) (keys []string) {
	var v any
	if t := bytes.TrimSpace(raw); len(t) == 0 || t[0] != '{' && t[0] != '[' || json.Unmarshal(t, &v) != nil {
		return nil
	}
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case []any:
			for _, x := range v {
				walk(x)
			}
		case map[string]any:
			for k, x := range v {
				keys = append(keys, k)
				walk(x)
			}
		}
	}
	walk(v)
	return keys
}

func (r *redactor) learn(value, label string) {
	r.mu.RLock()
	known := r.known[value]
	r.mu.RUnlock()
	if known || value == "" {
		return
	}
	forms := []string{value}
	if t := strings.TrimSpace(value); t != value {
		forms = append(forms, t)
	}
	if t := strings.Trim(value, "\ufeff\u00a0 \t\r\n\v\f\u2028\u2029"); t != value {
		forms = append(forms, t)
	}
	trimmed := strings.TrimSpace(value)
	if n, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		forms = append(forms, strconv.FormatInt(n, 10))
	} else if n, err := strconv.ParseUint(trimmed, 10, 64); err == nil {
		forms = append(forms, strconv.FormatUint(n, 10))
	} else if f, err := strconv.ParseFloat(trimmed, 64); err == nil {
		if b, err := json.Marshal(f); err == nil {
			forms = append(forms, string(b))
		}
		if b, err := json.Marshal(float32(f)); err == nil {
			forms = append(forms, string(b))
		}
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(trimmed); err == nil && len(b) >= minPartialSecret {
			forms = append(forms, string(b))
			break
		}
	}
	forms = append(forms, jsonLeaves(value)...)

	r.mu.Lock()
	defer r.mu.Unlock()
	r.known[value] = true
	for _, f := range forms {
		r.add(f, label)
	}
}

// jsonLeaves returns the strings and numbers in value if it is a JSON object
// or array, since such a variable fills in a message.
func jsonLeaves(value string) []string {
	t := strings.TrimSpace(value)
	if t == "" || t[0] != '{' && t[0] != '[' || !json.Valid([]byte(t)) {
		return nil
	}
	var out []string
	_, _ = rewriteJSON([]byte(t), true, func(s string) string {
		out = append(out, s)
		return s
	}, func(n string) (string, bool) {
		out = append(out, n)
		return "", false
	})
	return out
}

func (r *redactor) add(value, label string) {
	if value == "" {
		return
	}
	setWhole := func(s string) {
		if _, ok := r.whole[s]; !ok {
			r.whole[s] = label
		}
	}
	setWhole(value)
	if len(value) < minPartialSecret {
		return
	}
	plain := []string{value, url.QueryEscape(value), url.PathEscape(value), unquoted(strconv.Quote(value)), unquoted(strconv.QuoteToASCII(value))}
	if b, err := json.Marshal(value); err == nil {
		plain = append(plain, unquoted(string(b)))
	}
	for _, p := range plain {
		r.pattern(p, label, false)
	}
	raw := []byte(value)
	if len(value) < minEncodedSecret {
		if !slices.ContainsFunc(r.short, func(p secretPattern) bool { return p.text == value }) {
			r.short = append(r.short, secretPattern{text: value, label: label})
		}
		setWhole(hex.EncodeToString(raw))
		setWhole(strings.ToUpper(hex.EncodeToString(raw)))
		for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding} {
			setWhole(enc.EncodeToString(raw))
		}
		return
	}
	r.pattern(hex.EncodeToString(raw), label, true)
	r.pattern(strings.ToUpper(hex.EncodeToString(raw)), label, true)
	for _, enc := range []*base64.Encoding{base64.RawStdEncoding, base64.RawURLEncoding} {
		for before := range 3 {
			text := enc.EncodeToString(append(make([]byte, before), raw...))
			// only characters whose 6 bits all come from the secret
			from, to := (before*8+5)/6, (before+len(raw))*8/6
			r.pattern(text[from:to], label, true)
		}
	}
}

func unquoted(s string) string { return s[1 : len(s)-1] }

func (r *redactor) pattern(text, label string, encoded bool) {
	if _, ok := r.byText[text]; ok {
		return
	}
	r.byText[text] = len(r.patterns)
	r.patterns = append(r.patterns, secretPattern{text, label, encoded})
	if start := text[:minPartialSecret]; !slices.Contains(r.sizes[start], len(text)) {
		r.sizes[start] = append(r.sizes[start], len(text))
	}
}

type span struct {
	from, to int
	label    string
	size     int // of the longest match in it
}

// String returns s with the secrets in it replaced by their labels.
func (r *redactor) String(s string) string {
	if r.library != nil {
		s = r.library.replace(s)
	}
	// last, or a secret that is an address wouldn't be found any more
	return reqvars.HideQueries(r.replace(s), false)
}

func (r *redactor) replace(s string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if l, ok := r.whole[s]; ok {
		return l
	}
	if l, ok := r.whole[strings.TrimSpace(s)]; ok {
		return l
	}
	var spans []span
	next := map[int]int{} // encoded patterns -> where their last match ended
	for at := 0; at+minPartialSecret <= len(s); at++ {
		for _, size := range r.sizes[s[at:at+minPartialSecret]] {
			if at+size > len(s) {
				continue
			}
			i, ok := r.byText[s[at:at+size]]
			if !ok || at < next[i] {
				continue
			}
			p := &r.patterns[i]
			m := span{at, at + len(p.text), p.label, len(p.text)}
			if p.encoded {
				for m.from > 0 && isEncodedChar(s[m.from-1]) {
					m.from--
				}
				for m.to < len(s) && isEncodedChar(s[m.to]) {
					m.to++
				}
				next[i] = m.to
			}
			spans = append(spans, m)
		}
	}
	if len(r.short) > 0 {
		spans = append(spans, r.encodedShort(s)...)
	}
	if spans == nil {
		return s
	}
	slices.SortFunc(spans, func(a, b span) int { return a.from - b.from })
	// merge those that overlap, so that no part of either is left
	merged := spans[:1]
	for _, m := range spans[1:] {
		last := &merged[len(merged)-1]
		if m.from >= last.to {
			merged = append(merged, m)
			continue
		}
		last.to = max(last.to, m.to)
		if m.size > last.size {
			last.label, last.size = m.label, m.size
		}
	}
	var b strings.Builder
	at := 0
	for _, m := range merged {
		b.WriteString(s[at:m.from])
		b.WriteString(m.label)
		at = m.to
	}
	b.WriteString(s[at:])
	return b.String()
}

// encodedShort finds hex and base64 text that has a short secret in it.
func (r *redactor) encodedShort(s string) []span {
	var out []span
	for at := 0; at < len(s); at++ {
		from := at
		for at < len(s) && s[at] != '=' && isEncodedChar(s[at]) {
			at++
		}
		text := s[from:at]
		if len(text) < minPartialSecret {
			continue
		}
		decoded := [][]byte{}
		if b, err := hex.DecodeString(text); err == nil {
			decoded = append(decoded, b)
		}
		// the end of a number of characters that can't be right is ignored
		std := strings.NewReplacer("-", "+", "_", "/").Replace(text)
		if len(std)%4 == 1 {
			std = std[:len(std)-1]
		}
		if b, err := base64.RawStdEncoding.DecodeString(std); err == nil {
			decoded = append(decoded, b)
		}
		for _, b := range decoded {
			for _, p := range r.short {
				if bytes.Contains(b, []byte(p.text)) {
					to := at
					for to < len(s) && s[to] == '=' {
						to++
					}
					out = append(out, span{from, to, p.label, len(p.text)})
				}
			}
		}
	}
	return out
}

func isEncodedChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("+/_=-", c) >= 0
}

// JSON returns the JSON value raw with the secrets in its strings, object
// keys and numbers replaced.
func (r *redactor) JSON(raw json.RawMessage) json.RawMessage {
	out, err := rewriteJSON(raw, false, r.String, func(n string) (string, bool) {
		if r.library != nil {
			if l, ok := r.library.number(n); ok {
				return l, true
			}
		}
		return r.number(n)
	})
	if err != nil {
		return json.RawMessage(`"[unreadable]"`)
	}
	return out
}

func (r *redactor) number(n string) (label string, ok bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	label, ok = r.whole[n]
	return label, ok
}

func (r *redactor) messages(list []json.RawMessage) []json.RawMessage {
	out := make([]json.RawMessage, len(list))
	for i, m := range list {
		out[i] = r.JSON(m)
	}
	return out
}

// headers redacts response headers. Those likely to hold a credential are
// hidden completely.
func (r *redactor) headers(list []grpcui.Header) []grpcui.Header {
	out := make([]grpcui.Header, len(list))
	for i, h := range list {
		out[i] = grpcui.Header{Name: r.String(h.Name), Value: hiddenLabel}
		if !sensitive(h.Name) {
			out[i].Value = r.String(h.Value)
		}
	}
	return out
}

// rewriteJSON copies a JSON value, compact and with keys in the same order,
// passing its strings and keys (unless skipKeys) through str. If num returns
// true for a number, it is replaced by that text, as a string.
func rewriteJSON(raw []byte, skipKeys bool, str func(string) string, num func(string) (string, bool)) (json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	quote := func(s string) error {
		if err := enc.Encode(s); err != nil {
			return err
		}
		out.Truncate(out.Len() - 1) // the newline
		return nil
	}
	var value func() error
	value = func() error {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case json.Delim:
			out.WriteString(t.String())
			for i := 0; dec.More(); i++ {
				if i > 0 {
					out.WriteByte(',')
				}
				if t == '{' {
					key, err := dec.Token()
					if err != nil {
						return err
					}
					k := key.(string)
					if !skipKeys {
						k = str(k)
					}
					if err := quote(k); err != nil {
						return err
					}
					out.WriteByte(':')
				}
				if err := value(); err != nil {
					return err
				}
			}
			end, err := dec.Token()
			if err != nil {
				return err
			}
			out.WriteString(end.(json.Delim).String())
		case string:
			return quote(str(t))
		case json.Number:
			if s, ok := num(t.String()); ok {
				return quote(s)
			}
			out.WriteString(t.String())
		case bool:
			out.WriteString(strconv.FormatBool(t))
		default:
			out.WriteString("null")
		}
		return nil
	}
	if err := value(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, io.ErrUnexpectedEOF
	}
	return out.Bytes(), nil
}

// mapMembers replaces the values of a JSON object, keeping the order of its
// keys. Other JSON is returned as it is.
func mapMembers(raw json.RawMessage, fn func(key string, v json.RawMessage) (json.RawMessage, error)) (json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return raw, err
	}
	var out bytes.Buffer
	out.WriteByte('{')
	for i := 0; dec.More(); i++ {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		key := tok.(string)
		if v, err = fn(key, v); err != nil {
			return nil, err
		}
		k, err := marshal(key)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			out.WriteByte(',')
		}
		out.Write(k)
		out.WriteByte(':')
		out.Write(v)
	}
	out.WriteByte('}')
	return out.Bytes(), nil
}

// marshal is json.Marshal without escaping <, > and &.
func marshal(v any) (json.RawMessage, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

// hideAddresses and hideAddressesJSON replace the queries of all web addresses,
// for flows that upload files.
func hideAddresses(s string) string { return reqvars.HideQueries(s, true) }

func hideAddressesJSON(raw json.RawMessage) json.RawMessage {
	if out, err := rewriteJSON(raw, false, hideAddresses, func(string) (string, bool) { return "", false }); err == nil {
		return out
	}
	return json.RawMessage("null")
}
