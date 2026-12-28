package reqvars

import (
	"os/exec"
	"testing"
)

// TestBrowser checks that the web form does the same as this package.
func TestBrowser(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "testdata/browser.js", "../resources/webform/webform.js",
		"testdata/substitution.json", "testdata/headers.json").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
