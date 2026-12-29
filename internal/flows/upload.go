package flows

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/fullstorydev/grpcui/internal/reqvars"
)

// File is a file that was chosen for a step of type "file".
type File struct {
	Name string
	Size int64
	Type string
	// Sums are more fields, if Question.Sums asked for them.
	Sums map[string]string
	// Own says that the assistant gave it, so that it knows Name, Size and Type.
	Own bool
	// Source is the host's own.
	Source any
}

// Upload is an HTTP request that sends a file. Its variables are filled in.
type Upload struct {
	Method  string // "PUT" if empty, or "POST"
	URL     string
	Headers []Header
	// HeadersFrom is JSON with more headers, or empty.
	HeadersFrom string
}

// FileStep returns the index of the step that chooses the file of an upload
// step, or -1.
func (f *Flow) FileStep(st *Step) int {
	return slices.IndexFunc(f.Steps, func(x Step) bool { return x.ID != "" && x.ID == st.File && x.Type == "file" })
}

// HeadersVariable returns the text to fill in for HeadersFrom.
func (st *Step) HeadersVariable() string { return asVariable(st.HeadersFrom) }

func asVariable(from string) string {
	if from = strings.TrimSpace(from); from == "" || strings.Contains(from, "{{") {
		return from
	}
	return "{{" + from + "}}"
}

// sumFields are the fields of a file that need all of it to be read.
var sumFields = []string{"sha256", "sha256_base64", "md5", "md5_base64"}

func needsSums(st *Step) bool {
	is := func(p string) bool { return slices.Contains(sumFields, strings.TrimSpace(p)) }
	return slices.ContainsFunc(st.Extract, func(ex Extract) bool { return strings.TrimSpace(ex.Path) == "" || is(ex.Path) }) ||
		slices.ContainsFunc(st.Branches, func(b Branch) bool { return is(b.When.Field) || is(b.Then.DetailPath) })
}

// ownPath reports whether the assistant knows this part of a file it gave.
func ownPath(path string) bool {
	return slices.Contains([]string{"name", "size", "type"}, strings.TrimSpace(path))
}

// addressVariables returns the names of the variables that upload steps make
// addresses of, and those of them that are in a query.
func addressVariables(f *Flow) (all, query map[string]bool) {
	all, query = map[string]bool{}, map[string]bool{}
	for i := range f.Steps {
		if st := &f.Steps[i]; st.Type == "upload" {
			for _, n := range reqvars.Names(st.URL) {
				all[n] = true
			}
			for _, n := range reqvars.QueryNames(st.URL) {
				query[n] = true
			}
		}
	}
	return all, query
}

var userInfoRE = regexp.MustCompile(`://[^/]*@`)

// signed reports whether value, a part of an address, can have a signature or
// another credential in it.
func signed(value string) bool {
	return strings.ContainsAny(value, "?&=") || userInfoRE.MatchString(value)
}

func (r *runner) chooseFile(ctx context.Context, st *Step) result {
	fail := func(e Error) result { return result{err: &e} }
	vars, err := r.allVars(ctx)
	if err != nil {
		return fail(hostError(err))
	}
	q := Question{Step: r.step.Number, StepID: st.ID, File: true, Sums: needsSums(st)}
	r.label(&q, st.Label, "Which file?", vars)
	ans, err := r.host.Ask(ctx, q)
	switch {
	case err != nil:
		return fail(hostError(err))
	case ans.Stop:
		return result{stopped: true}
	case ans.File == nil:
		return fail(plain("No file was chosen."))
	}
	r.files[st.ID] = ans.File
	msg := map[string]any{"name": ans.File.Name, "size": ans.File.Size, "type": ans.File.Type}
	for k, v := range ans.File.Sums {
		msg[k] = v
	}
	return result{message: encode(msg), own: ans.File.Own}
}

func (r *runner) upload(ctx context.Context, f *Flow, st *Step) result {
	fail := func(e Error) result { return result{err: &e} }
	at := f.FileStep(st)
	if at < 0 {
		return fail(plain("The step that chooses the file for this upload no longer exists."))
	}
	file := r.files[st.File]
	if file == nil {
		return fail(plain("Step %d hasn't chosen a file yet.", at+1))
	}
	vars, err := r.allVars(ctx)
	if err != nil {
		return fail(hostError(err))
	}
	// unlike a call, this sends nothing if a variable isn't defined: the
	// address would lead elsewhere
	var missing []string
	fill := func(s string) string {
		t := vars.Text(s)
		for _, n := range t.Missing {
			if !slices.Contains(missing, n) {
				missing = append(missing, n)
			}
		}
		return t.Sent
	}
	up := Upload{Method: st.Method, URL: fill(st.URL), HeadersFrom: fill(st.HeadersVariable())}
	for _, h := range st.Headers {
		if h.On() && strings.TrimSpace(h.Name) != "" {
			up.Headers = append(up.Headers, Header{Name: fill(h.Name), Value: fill(h.Value)})
		}
	}
	if len(missing) > 0 {
		r.step.Undefined = missing
		return fail(plain("Nothing was uploaded, because %s isn't defined.", names(missing)))
	}
	rep := r.host.Upload(ctx, file, up)
	return result{err: rep.Err, code: rep.Code, message: rep.Message, headers: rep.Headers}
}
