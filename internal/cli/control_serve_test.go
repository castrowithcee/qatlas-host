package cli

import (
	"strings"
	"testing"
)

func TestControlServeRefusesAnIDOfAnotherForm(t *testing.T) {
	for _, id := range []string{"", "Office", "a;id", "a b", "--help-x"} {
		code, out, stderr := run(t, "control", "serve", id)
		if code == 0 || out != "" || strings.Contains(stderr, "/") {
			t.Fatalf("%q: %d %q %q", id, code, out, stderr)
		}
	}
}

func TestControlServeIsHidden(t *testing.T) {
	_, out, _ := run(t, "--help")
	if strings.Contains(out, "control") {
		t.Fatalf("help lists control: %s", out)
	}
}
