package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckMCPFlags(t *testing.T) {
	file := func(content string) string {
		name := filepath.Join(t.TempDir(), "token")
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return name
	}
	const good = "0123456789abcdef0123456789abcdef"
	oldEnabled, oldFile, oldTimeout, oldBind := *mcpEnabled, *mcpTokenFile, *mcpApprovalTimeout, *bind
	defer func() {
		*mcpEnabled, *mcpTokenFile, *mcpApprovalTimeout, *bind = oldEnabled, oldFile, oldTimeout, oldBind
	}()
	for _, c := range []struct {
		enabled bool
		file    string
		timeout float64
		bind    string
		token   string
		problem string
	}{
		{false, "", 1, "0.0.0.0", "", ""},
		{true, "", 120, "127.0.0.1", "", ""},
		{true, "", 120, "localhost", "", ""},
		{true, file(" " + good + "\n"), 120, "0.0.0.0", good, ""},
		{true, "", 120, "0.0.0.0", "", "needs -mcp-token-file"},
		{true, "", 4, "127.0.0.1", "", "from 5 to 3600"},
		{true, "", 3601, "127.0.0.1", "", "from 5 to 3600"},
		{true, file("short"), 120, "127.0.0.1", "", "at least 32"},
		{true, file(good + " " + good), 120, "127.0.0.1", "", "must not have spaces"},
		{true, "/nonexistent", 120, "127.0.0.1", "", "Failed to read"},
	} {
		*mcpEnabled, *mcpTokenFile, *mcpApprovalTimeout, *bind = c.enabled, c.file, c.timeout, c.bind
		token, problem := checkMCPFlags()
		if token != c.token || (problem == "") != (c.problem == "") || !strings.Contains(problem, c.problem) {
			t.Errorf("%+v: token %q, problem %q", c, token, problem)
		}
	}
}

func TestMCPAllowAllIsOff(t *testing.T) {
	if f := flags.Lookup("mcp-allow-all"); f == nil || f.DefValue != "false" {
		t.Errorf("%+v", f)
	}
}
