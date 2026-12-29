package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestChooseUploadHosts(t *testing.T) {
	for _, c := range []struct {
		names []string
		given []string
		want  []string
	}{
		{[]string{"127.0.0.1"}, nil, []string{"*"}},
		{[]string{"127.0.0.1", "localhost"}, nil, []string{"*"}},
		{[]string{"127.0.0.1", "grpcui.example"}, nil, nil},
		{[]string{"127.0.0.1", "grpcui.example"}, []string{"a"}, []string{"a"}},
		{[]string{"0.0.0.0"}, nil, nil},
		{[]string{"0.0.0.0"}, []string{"a", "b"}, []string{"a", "b"}},
		{[]string{"localhost"}, []string{"a"}, []string{"a"}},
		{[]string{"localhost"}, []string{"none"}, nil},
	} {
		if got := chooseUploadHosts(c.names, c.given); !slices.Equal(got, c.want) {
			t.Errorf("%s %v: %v", c.names, c.given, got)
		}
	}
}

func TestHomePath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	for in, want := range map[string]string{"": "", "~": home, "~/x": filepath.Join(home, "x"), "~x": "~x", "/a/~/b": "/a/~/b", "x": "x"} {
		if got := homePath(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
