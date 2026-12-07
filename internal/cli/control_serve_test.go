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

func TestControlListsAndRemovesButServeIsHidden(t *testing.T) {
	_, out, _ := run(t, "control", "--help")
	if !strings.Contains(out, "list") || !strings.Contains(out, "remove") || strings.Contains(out, "serve") {
		t.Fatalf("help of control: %s", out)
	}
}
