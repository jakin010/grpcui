package reqvars

import (
	"regexp"
	"strings"
)

var (
	// Addresses can also be in JSON that is a string itself, where characters
	// such as "/" and "&" may be escaped. An apostrophe is part of an address
	// more often than its end.
	urlQueryRE = regexp.MustCompile(`(?i)\bhttps?:(?:\\?/){2}(?:[^\s"<>?#\\]|\\/)+\?(?:[^\s"<>#\\]|\\/|\\u00(?:26|27|3d|2b|25|2f|3f))+`)
	// a value that starts with "{{" is only a variable
	signedRE = regexp.MustCompile(`(?i)(?:^|[&;])(?:[^=&;]*(?:signature|credential|token|secret|passw)[^=&;]*|sig|key|api_?key|auth)=(?:[^&;{]|\{[^{])`)
	escapes  = strings.NewReplacer(`\u0026`, "&", `\u003d`, "=", `\u003D`, "=")
)

func isSigned(query string) bool { return signedRE.MatchString(escapes.Replace(query)) }

// HideQueries replaces the query of web addresses in s that have a signature
// or another credential in it, or of all addresses. Whoever has such an
// address, for example a presigned one, can use it.
func HideQueries(s string, all bool) string {
	if !strings.Contains(s, "?") {
		return s
	}
	return urlQueryRE.ReplaceAllStringFunc(s, func(u string) string {
		base, query, _ := strings.Cut(u, "?")
		if all || isSigned(query) {
			return base + "?…"
		}
		return u
	})
}

// HideQuery does the same for the address of an upload step, which can start
// with a variable: only the start of the query is needed to find it.
func HideQuery(address string) string {
	at := queryStart(address)
	if at >= 0 && isSigned(address[at+1:]) {
		return address[:at+1] + "…"
	}
	return address
}

// QueryNames returns the variables in the query of the address of an upload
// step.
func QueryNames(address string) []string {
	if at := queryStart(address); at >= 0 {
		return Names(address[at:])
	}
	return nil
}

func queryStart(address string) int {
	if at := strings.IndexByte(address, '?'); at >= 0 {
		return at
	}
	return strings.IndexByte(address, '&') // the "?" is in a variable
}
