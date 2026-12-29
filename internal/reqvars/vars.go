// Package reqvars fills in "{{name}}" variables in requests and works out
// which headers a request inherits. It does what the web form does in the
// browser (see webform.js and docs/variables.md); the fixtures in testdata
// are run against both.
package reqvars

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// jsSpace is what \s matches in JavaScript, for use inside [].
const jsSpace = `\t\n\v\f\r\x{20}\x{A0}\x{1680}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}\x{FEFF}`

const varPattern = `\{\{[` + jsSpace + `]*([^{}` + jsSpace + `]+)[` + jsSpace + `]*\}\}`

var (
	varRE      = regexp.MustCompile(varPattern)
	wholeVarRE = regexp.MustCompile(`^` + varPattern + `$`)
	jsonLikeRE = regexp.MustCompile(`^[` + jsSpace + `]*[\[{]`)
)

// ErrDuplicateKey is returned by Vars.JSON when an object has the same key
// twice once variables are filled in.
var ErrDuplicateKey = errors.New("an object has the same key twice")

// Var is the value of a variable in effect.
type Var struct {
	Value  string
	Secret bool
	// Own variables have text that the assistant chose. Comparing that with
	// secrets where it can see the result would let it check guesses.
	Own bool
}

// Vars are the variables in effect, by name.
type Vars map[string]Var

// NamedVar is one variable of an environment.
type NamedVar struct {
	Name, Value     string
	Enabled, Secret bool
}

// Merge returns the variables in effect given the variables of the global
// environment and then those of the selected one, which win. Variables that
// are off are skipped, so they don't hide one with the same name before them.
func Merge(envs ...[]NamedVar) Vars {
	out := Vars{}
	for _, env := range envs {
		for _, v := range env {
			if v.Enabled && v.Name != "" {
				out[v.Name] = Var{Value: v.Value, Secret: v.Secret}
			}
		}
	}
	return out
}

// SecretUse is a place where a secret variable was filled in.
type SecretUse struct {
	Name string
	// Place is "body:" and the path of the field, or "header:" and the
	// header's name. It is made of names as written, before variables are
	// filled in, so it never holds a variable's value.
	Place string
}

// Result is a JSON value with its variables filled in.
type Result struct {
	// Sent has every variable filled in. Shown is the same, except that
	// secret variables are still "{{name}}".
	Sent, Shown json.RawMessage
	Secrets     []SecretUse // unique, in the order they were found
	Used        []string    // all variables filled in, without built-in values
	Missing     []string    // names that aren't defined, left as they were
}

// TextResult is a string with its variables filled in; see Result.
type TextResult struct {
	Sent, Shown            string
	Secrets, Used, Missing []string
}

// Text fills in the variables in s, always as text.
func (v Vars) Text(s string) TextResult {
	var res TextResult
	if !strings.Contains(s, "{{") {
		res.Sent, res.Shown = s, s
		return res
	}
	var sent, shown strings.Builder
	var used, secrets, missing unique[string]
	last := 0
	for _, m := range varRE.FindAllStringSubmatchIndex(s, -1) {
		sent.WriteString(s[last:m[0]])
		shown.WriteString(s[last:m[0]])
		last = m[1]
		name := s[m[2]:m[3]]
		if vr, ok := v[name]; ok {
			used.add(name)
			sent.WriteString(vr.Value)
			if vr.Secret {
				secrets.add(name)
				shown.WriteString("{{" + name + "}}")
			} else {
				shown.WriteString(vr.Value)
			}
			continue
		}
		val, ok := builtin(name)
		if !ok {
			missing.add(name)
			val = s[m[0]:m[1]]
		}
		sent.WriteString(val)
		shown.WriteString(val)
	}
	sent.WriteString(s[last:])
	shown.WriteString(s[last:])
	res.Sent, res.Shown = sent.String(), shown.String()
	res.Used, res.Secrets, res.Missing = used.list, secrets.list, missing.list
	return res
}

// JSON fills in the variables in the strings and object keys of a JSON
// value. A string that is just "{{name}}" becomes the variable's value as
// JSON if that is an object or an array. The order of keys and the way
// numbers are written are kept. It returns ErrDuplicateKey if an object has
// the same key twice afterwards: decoders don't agree on what that means.
// Also then, Secrets, Used and Missing are complete.
func (v Vars) JSON(raw json.RawMessage) (Result, error) {
	w := jsonWalker{vars: v}
	err := w.run(raw)
	res := Result{Secrets: w.secrets.list, Used: w.used.list, Missing: w.missing.list}
	if err == nil && w.duplicate {
		err = ErrDuplicateKey
	}
	if err == nil {
		res.Sent, res.Shown = w.sent.Bytes(), w.shown.Bytes()
	}
	return res, err
}

type jsonWalker struct {
	vars        Vars
	sent, shown bytes.Buffer
	secrets     unique[SecretUse]
	used        unique[string]
	missing     unique[string]
	duplicate   bool
}

func (w *jsonWalker) run(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := w.value(dec, "", true, true); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("there is more than one JSON value")
	}
	return nil
}

func (w *jsonWalker) write(s string, show bool) {
	w.sent.WriteString(s)
	if show {
		w.shown.WriteString(s)
	}
}

// value copies the next value of dec. fill says whether to fill in
// variables, and show whether to write to shown as well as sent.
func (w *jsonWalker) value(dec *json.Decoder, path string, fill, show bool) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	switch t := tok.(type) {
	case json.Delim:
		if t == '[' {
			w.write("[", show)
			for i := 0; dec.More(); i++ {
				if i > 0 {
					w.write(",", show)
				}
				if err := w.value(dec, path, fill, show); err != nil {
					return err
				}
			}
			w.write("]", show)
		} else {
			w.write("{", show)
			if err := w.members(dec, path, fill, show); err != nil {
				return err
			}
			w.write("}", show)
		}
		_, err := dec.Token() // the closing delimiter
		return err
	case string:
		if !fill {
			w.write(quote(t), show)
			return nil
		}
		return w.str(t, path)
	case json.Number:
		w.write(t.String(), show)
	case bool:
		w.write(fmt.Sprint(t), show)
	default:
		w.write("null", show)
	}
	return nil
}

func (w *jsonWalker) members(dec *json.Decoder, path string, fill, show bool) error {
	seen := map[string]bool{}
	for i := 0; dec.More(); i++ {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		written, ok := tok.(string)
		if !ok {
			return errors.New("an object key is not a string")
		}
		if i > 0 {
			w.write(",", show)
		}
		key := TextResult{Sent: written, Shown: written}
		if fill {
			key = w.vars.Text(written)
			w.note(key, joinPath(path, "{key}"))
		}
		// go on, so that what else is wrong doesn't depend on values
		w.duplicate = w.duplicate || seen[key.Sent]
		seen[key.Sent] = true
		w.sent.WriteString(quote(key.Sent) + ":")
		if show {
			w.shown.WriteString(quote(key.Shown) + ":")
		}
		if err := w.value(dec, joinPath(path, escapeKey(written)), fill, show); err != nil {
			return err
		}
	}
	return nil
}

// str writes a string, with its variables filled in.
func (w *jsonWalker) str(s, path string) error {
	if m := wholeVarRE.FindStringSubmatch(s); m != nil {
		vr, ok := w.vars[m[1]]
		if ok && jsonLikeRE.MatchString(vr.Value) && json.Valid([]byte(vr.Value)) {
			res := TextResult{Used: []string{m[1]}}
			if vr.Secret {
				res.Secrets = res.Used
				w.shown.WriteString(quote("{{" + m[1] + "}}"))
			}
			w.note(res, path)
			dec := json.NewDecoder(strings.NewReader(vr.Value))
			dec.UseNumber()
			return w.value(dec, path, false, !vr.Secret)
		}
	}
	res := w.vars.Text(s)
	w.note(res, path)
	w.sent.WriteString(quote(res.Sent))
	w.shown.WriteString(quote(res.Shown))
	return nil
}

func (w *jsonWalker) note(t TextResult, path string) {
	for _, n := range t.Secrets {
		w.secrets.add(SecretUse{Name: n, Place: "body:" + path})
	}
	for _, n := range t.Used {
		w.used.add(n)
	}
	for _, n := range t.Missing {
		w.missing.add(n)
	}
}

func joinPath(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

// escapeKey makes a key safe to use in a path: dots separate names there,
// and "{key}" stands for the key itself.
func escapeKey(k string) string {
	k = strings.NewReplacer(`\`, `\\`, `.`, `\.`).Replace(k)
	if k == "{key}" {
		return `\{key}`
	}
	return k
}

// quote returns s as a JSON string, without escaping <, > and &.
func quote(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s) // strings can't fail
	return strings.TrimSuffix(b.String(), "\n")
}

// unique is a list without duplicates.
type unique[T comparable] struct {
	list []T
	seen map[T]bool
}

func (u *unique[T]) add(v T) {
	if u.seen[v] {
		return
	}
	if u.seen == nil {
		u.seen = map[T]bool{}
	}
	u.seen[v] = true
	u.list = append(u.list, v)
}

// Names returns the names of the variables and built-in values s refers to.
func Names(s string) []string {
	var out unique[string]
	for _, m := range varRE.FindAllStringSubmatch(s, -1) {
		out.add(m[1])
	}
	return out.list
}

var (
	secretNameRE = regexp.MustCompile(`(?i)token|secret|password|key|auth`)
	sensitiveRE  = regexp.MustCompile(`(?i)auth|token|secret|passw|pwd|key|cookie|session|credential|jwt|signature|bearer`)
	camelRE      = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	shortWordRE  = regexp.MustCompile(`(?i)(^|[^a-z])(pass|pin)([^a-z]|$)`)
)

// SecretName reports whether the web form marks a new variable with this
// name as secret by itself.
func SecretName(name string) bool {
	return secretNameRE.MatchString(name)
}

// Sensitive reports whether a variable, header or field with this name is
// likely to hold a credential. It is true for every SecretName.
func Sensitive(name string) bool {
	return sensitiveRE.MatchString(name) || shortWordRE.MatchString(camelRE.ReplaceAllString(name, "${1}_${2}"))
}
