package reqvars

import (
	"strings"
	"unicode"
)

// Row is one header of a scope, as edited in the web form.
type Row struct {
	Name, Value string
	Enabled     bool
}

// Layer is the header rows of one scope. Source is "defaults", "global",
// "pkg:a.b", "svc:a.b.Svc", "mtd:a.b.Svc.Method", "skip" or "request".
type Layer struct {
	Source string
	Rows   []Row
}

// Header is a header to send, before variables are filled in, and the layer
// it comes from.
type Header struct {
	Name, Value, Source string
}

// ParseHeader splits a "name: value" header as given on the command line.
func ParseHeader(s string) (name, value string) {
	name, value, _ = strings.Cut(s, ":")
	return strings.TrimSpace(name), strings.TrimLeftFunc(value, unicode.IsSpace)
}

// Chain returns the layers a method inherits from, lowest priority first:
// the defaults, global, each package from the outside in, the service and
// the method. The service is a fully-qualified name.
func Chain(defaults []Row, scopes map[string][]Row, service, method string) []Layer {
	layers := []Layer{{"defaults", defaults}}
	add := func(key string) { layers = append(layers, Layer{key, scopes[key]}) }
	add("global")
	for i, c := range service {
		if c == '.' && i > 0 {
			add("pkg:" + service[:i])
		}
	}
	add("svc:" + service)
	add("mtd:" + service + "." + method)
	return layers
}

// Skip returns a layer that removes the named headers from those before it.
func Skip(names []string) Layer {
	l := Layer{Source: "skip"}
	for _, n := range names {
		l.Rows = append(l.Rows, Row{Name: n})
	}
	return l
}

// Resolve merges layers into the headers to send. The rows a layer has for
// a name replace all those of the layers before it; if they are all off, the
// header isn't sent. Names are compared without regard to case. Variables
// must be filled in afterwards.
func Resolve(layers []Layer) []Header {
	type group struct {
		name, source string
		values       []string
		on           bool
	}
	merged := map[string]group{}
	var order []string // keys of merged; may hold removed ones
	for _, l := range layers {
		groups := map[string]*group{}
		var names []string
		for _, r := range l.Rows {
			name, key := trimJS(r.Name), HeaderKey(r.Name)
			if key == "" {
				continue
			}
			g := groups[key]
			if g == nil {
				g = &group{name: name, source: l.Source}
				groups[key] = g
				names = append(names, key)
			}
			if r.Enabled {
				g.values = append(g.values, r.Value)
				g.on = true
			}
		}
		for _, key := range names {
			g := groups[key]
			_, had := merged[key]
			switch {
			case g.on:
				if !had {
					order = append(order, key)
				}
				merged[key] = *g
			case had:
				delete(merged, key)
				for i, k := range order {
					if k == key {
						order = append(order[:i], order[i+1:]...)
						break
					}
				}
			}
		}
	}
	var out []Header
	for _, key := range order {
		g := merged[key]
		for _, v := range g.values {
			out = append(out, Header{Name: g.name, Value: v, Source: g.source})
		}
	}
	return out
}

const jsSpaceChars = "\t\n\v\f\r \u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000\ufeff"

// trimJS does what trim does to a JavaScript string.
func trimJS(s string) string { return strings.Trim(s, jsSpaceChars) }

// HeaderKey returns what Resolve compares headers by. Two names are the same
// header if this is the same.
func HeaderKey(name string) string { return strings.ToLower(trimJS(name)) }
