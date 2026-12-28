package mcpserver

import (
	"fmt"

	"github.com/fullstorydev/grpcui/internal/reqvars"
)

// toolError is an error the assistant is told about. Other errors are only
// logged, since their text could hold a secret.
type toolError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *toolError) Error() string { return e.Message }

// secretError wraps a toolError that depends on the value of a secret. The
// assistant could try values until it knows the secret, so it only gets such
// an error where a valid call would be shown to the user.
type secretError struct{ error }

func (e secretError) Unwrap() error { return e.error }

func toolErrorf(code, format string, args ...any) *toolError {
	return &toolError{Code: code, Message: fmt.Sprintf(format, args...)}
}

// brief returns text of the assistant for an error, quoted and shortened.
func brief(s string) string {
	if r := []rune(s[:min(len(s), 1000)]); len(s) > 1000 || len(r) > 200 {
		return fmt.Sprintf("%q…", string(r[:min(len(r), 200)]))
	}
	return fmt.Sprintf("%q", s)
}

// sensitive reports whether a variable, header or field with this name is
// likely to hold a credential.
func sensitive(name string) bool { return reqvars.Sensitive(name) }
