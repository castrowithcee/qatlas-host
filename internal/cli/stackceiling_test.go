package cli

import "testing"

func ceilings(t *testing.T) map[string]any {
	t.Helper()
	code, out, stderr := run(t, "stack", "list", "--output", "json")
	if code != 0 {
		t.Fatalf("list: %d %s", code, stderr)
	}
	got := map[string]any{}
	for _, r := range rowsOf(t, out) {
		got[r["stack"].(string)] = r["ceiling"]
	}
	return got
}

func TestStackListShowsTheCeiling(t *testing.T) {
	startSettingsService(t)
	if got := ceilings(t); got["demo-stack"] != "minor" || got["plain-stack"] != nil && got["plain-stack"] != "" {
		t.Fatalf("ceilings = %v", got)
	}
	in := "version: 1\nupdate:\n  mode: automatic\n  ceiling: major\n"
	if code, _, stderr := runWithStdin(t, in, "stack", "settings", "set", "plain-stack", "--file", "-"); code != 0 {
		t.Fatalf("set: %d %s", code, stderr)
	}
	if got := ceilings(t); got["plain-stack"] != "major" {
		t.Fatalf("ceilings = %v", got)
	}
}
