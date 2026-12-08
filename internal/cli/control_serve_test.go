package cli

import (
	"strings"
	"testing"
)

func TestControlServeAndPairRefuseAnIDOfAnotherForm(t *testing.T) {
	for _, verb := range []string{"serve", "pair"} {
		for _, id := range []string{"", "Office", "a;id", "a b", "--help-x"} {
			code, out, stderr := run(t, "control", verb, id)
			if code == 0 || out != "" || strings.Contains(stderr, "/") {
				t.Fatalf("%s %q: %d %q %q", verb, id, code, out, stderr)
			}
		}
	}
}

func TestControlListsAndRemovesButServeAndPairAreHidden(t *testing.T) {
	_, out, _ := run(t, "control", "--help")
	if !strings.Contains(out, "list") || !strings.Contains(out, "remove") || strings.Contains(out, "serve") ||
		strings.Contains(out, "  pair") {
		t.Fatalf("help of control: %s", out)
	}
}
