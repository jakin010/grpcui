// Package flows runs RPC flows and passkey flows. It does what the web form
// does in the browser (see webform.js, docs/rpc-flows.md and
// docs/passkeys.md); the tests run the same flows through both.
package flows

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// JSON values are kept as they came, so that the order of keys and the way
// strings are written survive when a part of a response is saved.

type pathPart struct {
	name    string
	index   int
	isIndex bool // written as [index]
}

var pathSegRE = regexp.MustCompile(`^([^\[\]]*)((?:\[\d+\])*)$`)
var digitsRE = regexp.MustCompile(`\d+`)

// pathParts splits a path like "items[2].name".
func pathParts(path string) []pathPart {
	var out []pathPart
	for seg := range strings.SplitSeq(path, ".") {
		m := pathSegRE.FindStringSubmatch(seg)
		if m == nil {
			out = append(out, pathPart{name: seg})
			continue
		}
		if m[1] != "" {
			out = append(out, pathPart{name: m[1]})
		}
		for _, d := range digitsRE.FindAllString(m[2], -1) {
			n, err := strconv.Atoi(d)
			if err != nil {
				n = -1 // too big for any list
			}
			out = append(out, pathPart{name: d, index: n, isIndex: true})
		}
	}
	return out
}

// get returns the value at path in a JSON value, or nil if there is none or
// it is null.
func get(raw json.RawMessage, path string) json.RawMessage {
	for _, p := range pathParts(path) {
		raw = bytes.TrimSpace(raw)
		if len(raw) == 0 {
			return nil
		}
		switch raw[0] {
		case '{':
			var obj map[string]json.RawMessage
			if json.Unmarshal(raw, &obj) != nil {
				return nil
			}
			raw = obj[p.name]
		case '[':
			i := p.index
			if !p.isIndex {
				n, err := strconv.Atoi(p.name)
				if err != nil || strconv.Itoa(n) != p.name {
					return nil
				}
				i = n
			}
			var list []json.RawMessage
			if json.Unmarshal(raw, &list) != nil || i < 0 || i >= len(list) {
				return nil
			}
			raw = list[i]
		default:
			return nil
		}
	}
	return notNull(raw)
}

func notNull(raw json.RawMessage) json.RawMessage {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return raw
}

func isObject(raw json.RawMessage) bool {
	raw = bytes.TrimSpace(raw)
	return len(raw) > 0 && raw[0] == '{'
}

func isList(raw json.RawMessage) bool {
	raw = bytes.TrimSpace(raw)
	return len(raw) > 0 && raw[0] == '['
}

// asString returns the value of a JSON string.
func asString(raw json.RawMessage) (string, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '"' {
		return "", false
	}
	var s string
	return s, json.Unmarshal(raw, &s) == nil
}

// text returns a string as it is, and anything else as JSON, written the way
// JavaScript does.
func text(raw json.RawMessage) string {
	if s, ok := asString(raw); ok {
		return s
	}
	var out bytes.Buffer
	if err := rewrite(json.NewDecoder(bytes.NewReader(raw)), &out); err != nil {
		return string(raw)
	}
	return out.String()
}

func quote(s string) json.RawMessage {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s) // strings can't fail
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}

func rewrite(dec *json.Decoder, out *bytes.Buffer) error {
	dec.UseNumber()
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
				s, _ := key.(string)
				out.Write(quote(s))
				out.WriteByte(':')
			}
			if err := rewrite(dec, out); err != nil {
				return err
			}
		}
		end, err := dec.Token()
		if err != nil {
			return err
		}
		if d, ok := end.(json.Delim); ok {
			out.WriteString(d.String())
		}
	case string:
		out.Write(quote(t))
	case json.Number:
		s := t.String()
		if strings.ContainsAny(s, ".eE") {
			// encoding/json formats floats like JavaScript
			if f, err := t.Float64(); err == nil {
				if b, err := json.Marshal(f); err == nil {
					s = string(b)
				}
			}
		}
		out.WriteString(s)
	case bool:
		out.WriteString(strconv.FormatBool(t))
	default:
		out.WriteString("null")
	}
	return nil
}

// member is a member of an object, in the order they are written.
type member struct {
	key   string
	value json.RawMessage
}

func members(raw json.RawMessage) []member {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil
	}
	var out []member
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return out
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return out
		}
		s, _ := key.(string)
		out = append(out, member{s, v})
	}
	return out
}

func elements(raw json.RawMessage) []json.RawMessage {
	var out []json.RawMessage
	_ = json.Unmarshal(raw, &out)
	return out
}

// setPath sets the value at a dotted path, making the objects on the way.
func setPath(obj map[string]any, path string, value any) {
	parts := strings.Split(path, ".")
	for _, p := range parts[:len(parts)-1] {
		next, ok := obj[p].(map[string]any)
		if !ok {
			next = map[string]any{}
			obj[p] = next
		}
		obj = next
	}
	obj[parts[len(parts)-1]] = value
}

// decode returns raw as Go values, with numbers kept as they are written.
func decode(raw json.RawMessage) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, io.ErrUnexpectedEOF
	}
	return v, nil
}

func encode(v any) json.RawMessage {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return json.RawMessage("null")
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}
