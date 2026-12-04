package stackcheck

import (
	"context"
	"strings"
	"testing"
)

func TestUpdateShowsPatchHintOfFixedTag(t *testing.T) {
	const compose = "services:\n  app:\n    image: registry.example.test/demo/app:${DEMO_VERSION}\n" +
		"  cache:\n    image: registry.example.test/demo/cache:7.2.7-bookworm\n"
	list := load(t, with(demoFiles(), map[string]string{"compose.yaml": compose, ".env": "DEMO_VERSION=1.2.3\n"}))
	name := list[0].Name
	for _, tc := range []struct {
		current, patch string
	}{{"7.2.7-bookworm", "7.2.8-bookworm"}, {"7.2.6-bookworm", ""}} {
		hint := PatchHint{Service: "cache", Image: "registry.example.test/demo/cache", Current: tc.current, Available: "7.2.8-bookworm"}
		reps, err := Check(context.Background(), list, fakeGit{}, true, Patches(map[string][]PatchHint{name: {hint}}))
		if err != nil {
			t.Fatal(err)
		}
		f := function(reps[0], FuncUpdate)
		var got string
		for _, n := range f.NotUpdated {
			if n.Service == "cache" {
				got = n.Patch
				if (got != "") != strings.Contains(n.Reason, "patch available: 7.2.8-bookworm") {
					t.Errorf("reason %q does not match patch %q", n.Reason, got)
				}
			}
		}
		if got != tc.patch || reps[0].Patches() != map[bool]int{true: 1, false: 0}[tc.patch != ""] {
			t.Errorf("current %s: patch %q, count %d", tc.current, got, reps[0].Patches())
		}
	}
}
