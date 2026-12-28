package mcpserver

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/url"
	"strings"
	"testing"

	"github.com/fullstorydev/grpcui"
)

func TestRedactString(t *testing.T) {
	r := newRedactor()
	r.addSecret("s3cr3t-token/1+", "{{a}}")
	r.addSecret("token/1+tail", "{{b}}")
	r.addSecret("abc", "{{short}}")
	r.addSecret("007", "{{num}}")
	r.addSecret(" padded value ", "{{pad}}")
	r.addSecret(`{"in":"deep-secret","n":[12345]}`, "{{obj}}")
	r.addSecret(base64.StdEncoding.EncodeToString([]byte("binary-key")), "{{bin}}")
	r.addSecret("pass", "{{four}}")
	r.addSecret("quo\"te\nline é", "{{q}}")
	for in, want := range map[string]string{
		"":                                 "",
		"nothing here":                     "nothing here",
		"s3cr3t-token/1+":                  "{{a}}",
		"Bearer s3cr3t-token/1+!":          "Bearer {{a}}!",
		"s3cr3t-token/1+tail":              "{{a}}",
		"xs3cr3t-token/1+x token/1+tail":   "x{{a}}x {{b}}",
		"abc":                              "{{short}}",
		"xabcx":                            "xabcx",
		"7":                                "{{num}}",
		"padded value":                     "{{pad}}",
		"a padded value b":                 "a{{pad}}b",
		"see deep-secret":                  "see {{obj}}",
		"binary-key":                       "{{bin}}",
		"compass":                          "com{{four}}",
		url.QueryEscape("s3cr3t-token/1+"): "{{a}}",
		"u=" + url.PathEscape("s3cr3t-token/1+") + "&x":   "u={{a}}&x",
		`{"m":"quo\"te\nline é"}`:                         `{"m":"{{q}}"}`,
		`quo\"te\nline \u00e9`:                            `{{q}}`,
		hex.EncodeToString([]byte("pass")):                "{{four}}",
		base64.StdEncoding.EncodeToString([]byte("pass")): "{{four}}",
	} {
		if got := r.String(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}

func TestRedactEncoded(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	random := func(n int) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(33 + rng.IntN(94))
		}
		return string(b)
	}
	for range 3000 {
		secret := random(minEncodedSecret + rng.IntN(30))
		r := newRedactor()
		r.addSecret(secret, "X")
		around := random(rng.IntN(7)) + secret + random(rng.IntN(7))
		for name, text := range map[string]string{
			"plain": around, "hex": hex.EncodeToString([]byte(around)), "HEX": strings.ToUpper(hex.EncodeToString([]byte(around))),
			"std": base64.StdEncoding.EncodeToString([]byte(around)), "url": base64.RawURLEncoding.EncodeToString([]byte(around)),
		} {
			got := r.String("<" + text + ">")
			if name != "plain" && got != "<X>" || !strings.Contains(got, "X") || strings.Contains(got, secret) {
				t.Fatalf("%s of %q with %q in it -> %q", name, around, secret, got)
			}
		}
	}
}

func TestRedactJSON(t *testing.T) {
	r := newRedactor()
	r.addSecret("a\"b<c>d", "{{q}}")
	r.addSecret("0042", "{{pin}}")
	got := string(r.JSON(json.RawMessage(`{"z":"x a\"b\u003cc>d","a\"b<c>d":[42,"0042",43,1.0,9007199254740993,true,null,"&"]}`)))
	if want := `{"z":"x {{q}}","{{q}}":["{{pin}}","{{pin}}",43,1.0,9007199254740993,true,null,"&"]}`; got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
	if got := string(r.JSON(json.RawMessage(`{"a":`))); got != `"[unreadable]"` {
		t.Errorf("broken JSON -> %s", got)
	}
	h := r.headers([]grpcui.Header{{Name: "set-cookie", Value: "x"}, {Name: "x", Value: "0042"}, {Name: "y", Value: "ok"}})
	if s := fmt.Sprint(h); s != "[{set-cookie [hidden]} {x {{pin}}} {y ok}]" {
		t.Errorf("headers %s", s)
	}
}
