package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func useDisplayName(t *testing.T, euid int) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "etc", "display-name.json")
	oldFile, oldEuid := displayNameFile, displayNameEuid
	displayNameFile, displayNameEuid = func() string { return file }, func() int { return euid }
	t.Cleanup(func() { displayNameFile, displayNameEuid = oldFile, oldEuid })
	return file
}

func TestHostDisplayNameSetShowClear(t *testing.T) {
	file := useDisplayName(t, 0)
	newChangeFixture(t, 0)
	state := func(args ...string) map[string]any {
		t.Helper()
		code, out, stderr := run(t, append([]string{"host", "display-name"}, append(args, "--output", "json")...)...)
		if code != 0 {
			t.Fatalf("%v: %d %s", args, code, stderr)
		}
		return objectOf(t, out)
	}
	if got := state("show"); got["display_name"] != "" || got["file"] != file {
		t.Fatalf("initial = %v", got)
	}
	if got := state("set", "Shop production"); got["display_name"] != "Shop production" {
		t.Fatalf("set = %v", got)
	}
	if got := state("show"); got["display_name"] != "Shop production" {
		t.Fatalf("show after set = %v", got)
	}
	if got := state("clear"); got["display_name"] != "" {
		t.Fatalf("clear = %v", got)
	}
}

func TestHostDisplayNameChecksTheNameNeedsRootAndKeepsADamagedFile(t *testing.T) {
	file := useDisplayName(t, 1000)
	newChangeFixture(t, 0)
	if code, _, stderr := run(t, "host", "display-name", "set", "x"); code == 0 || !strings.Contains(stderr, "sudo") {
		t.Fatalf("non-root: %d %s", code, stderr)
	}
	if _, err := os.Stat(file); err == nil {
		t.Fatal("a file was written without root")
	}
	useDisplayName(t, 0)
	file = displayNameFile()
	if code, _, stderr := run(t, "host", "display-name", "set", strings.Repeat("a", 65)); code == 0 || !strings.Contains(stderr, "64") {
		t.Fatalf("too long: %d %s", code, stderr)
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := run(t, "host", "display-name", "set", "x"); code == 0 || !strings.Contains(stderr, "was not changed") {
		t.Fatalf("damaged: %d %s", code, stderr)
	}
	if b, _ := os.ReadFile(file); string(b) != "{broken" {
		t.Fatalf("file = %q", b)
	}
	if code, out, _ := run(t, "host", "display-name", "show", "--output", "json"); code != 0 || objectOf(t, out)["warning"] == nil {
		t.Fatalf("show of a damaged file: %d %s", code, out)
	}
}
