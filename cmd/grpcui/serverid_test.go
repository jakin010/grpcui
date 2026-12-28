package main

import "testing"

func TestServerID(t *testing.T) {
	for _, c := range []struct {
		target, authority, serverName string
		unix                          bool
		want                          string
	}{
		{"localhost:9000", "", "", false, "localhost:9000"},
		{"gw:443", "dev.example", "", false, "gw:443 (authority dev.example)"},
		{"gw:443", "", "dev.example", false, "gw:443 (authority dev.example)"},
		{"/tmp/sock", "a", "", true, "/tmp/sock (authority a) (unix)"},
	} {
		if got := serverID(c.target, c.authority, c.serverName, c.unix); got != c.want {
			t.Errorf("serverID(%q, %q, %q, %v) = %q, want %q", c.target, c.authority, c.serverName, c.unix, got, c.want)
		}
	}
}
