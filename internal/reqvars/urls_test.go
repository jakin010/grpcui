package reqvars

import "testing"

func TestHideQueries(t *testing.T) {
	for _, c := range []struct{ in, some, all string }{
		{"https://a.b/c?x=1", "https://a.b/c?x=1", "https://a.b/c?…"},
		{"see https://a.b/c?x=1&X-Amz-Signature=abc now", "see https://a.b/c?… now", "see https://a.b/c?… now"},
		{"http://a:9/b?sv=1&sig=a%2Bb", "http://a:9/b?…", "http://a:9/b?…"},
		{"https://a.b/c?sig={{sig}}", "https://a.b/c?sig={{sig}}", "https://a.b/c?…"},
		{"https://a.b/c?design=1&monkey=2", "https://a.b/c?design=1&monkey=2", "https://a.b/c?…"},
		{"https://a/o'b.jpg?n=o'c&token=d", "https://a/o'b.jpg?…", "https://a/o'b.jpg?…"},
		{`"https:\/\/a\/b?token=d\/e"`, `"https:\/\/a\/b?…"`, `"https:\/\/a\/b?…"`},
		{`"https://a/b?c\u003d1\u0026token\u003dd\u003cx"`, `"https://a/b?…\u003cx"`, `"https://a/b?…\u003cx"`},
		{"why? token=1", "why? token=1", "why? token=1"},
	} {
		if got := HideQueries(c.in, false); got != c.some {
			t.Errorf("%s: %s", c.in, got)
		}
		if got := HideQueries(c.in, true); got != c.all {
			t.Errorf("%s, all: %s", c.in, got)
		}
	}
}

func TestHideQuery(t *testing.T) {
	for in, want := range map[string]string{
		"{{base}}/x?sig=abc": "{{base}}/x?…", "{{base}}&token=abc": "{{base}}&…", "{{base}}/x?sig={{sig}}": "{{base}}/x?sig={{sig}}",
		"{{url}}": "{{url}}", "http://a/x?b=1": "http://a/x?b=1", "": "",
	} {
		if got := HideQuery(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}
