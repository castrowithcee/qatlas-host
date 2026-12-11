package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/tui"
)

func fakeFirstSetup(t *testing.T) {
	t.Helper()
	old := firstSetupSource
	firstSetupSource = func() *tui.FirstSetup { return &tui.FirstSetup{ActingUID: 1001} }
	t.Cleanup(func() { firstSetupSource = old })
}

func TestSetupStartsTheInterfaceOnTheFirstSetup(t *testing.T) {
	fakeFirstSetup(t)
	asRoot(t)
	out, started := fakeTerminal(t)
	code, stderr := runOn(out, "setup")
	if code != 0 || len(*started) != 1 {
		t.Fatalf("code %d, started %d, stderr %q", code, len(*started), stderr)
	}
	if opts := (*started)[0]; opts.FirstSetup == nil || opts.FirstSetup.ActingUID != 1001 || opts.HostRun == nil || opts.Orders == nil {
		t.Fatalf("options = %+v", opts)
	}
}

func TestSetupIsForAPersonWithSudoAtATerminal(t *testing.T) {
	fakeFirstSetup(t)
	out, started := fakeTerminal(t)
	old := hostEnv.euid
	hostEnv.euid = func() int { return 1000 }
	t.Cleanup(func() { hostEnv.euid = old })
	if code, stderr := runOn(out, "setup"); code == 0 || !strings.Contains(stderr, "must run as root") || !strings.Contains(stderr, "sudo") {
		t.Errorf("without root: code %d, stderr %q", code, stderr)
	}
	asRoot(t)
	if code, stderr := runOn(out, "setup", "--agent"); code == 0 || !strings.Contains(stderr, "not for an agent") {
		t.Errorf("agent: code %d, stderr %q", code, stderr)
	}
	stdinStream = func() io.Reader { return strings.NewReader("") }
	useControllingTerminal(t, false)
	if code, stderr := runOn(out, "setup"); code == 0 || !strings.Contains(stderr, "needs a terminal") {
		t.Errorf("no terminal: code %d, stderr %q", code, stderr)
	}
	if len(*started) != 0 {
		t.Fatalf("a refused setup started the interface %d times", len(*started))
	}
}

func TestSetupWritesTheChoiceOfAnAreaAsTheAreaCommandDoes(t *testing.T) {
	file := useAreas(t, 0)
	src := firstSetupSource()
	if err := src.SetArea("control", true); err != nil {
		t.Fatal(err)
	}
	if s := readAreaState("control"); !s.On || !s.Chosen {
		t.Fatalf("control after the setup: %+v (file %s)", s, file)
	}
	if err := src.SetArea("nothing", true); err == nil {
		t.Error("an unknown area was written")
	}
}

func TestSetupFileIsReadForThePageAndRefusedWithoutItsContent(t *testing.T) {
	fakeFirstSetup(t)
	asRoot(t)
	out, started := fakeTerminal(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "setup.yaml")
	content := "format: 1\nadmin:\n  password: demo-secret-text\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, stderr := runOn(out, "setup", "--file", path); code != 0 || len(*started) != 1 || string((*started)[0].FirstSetup.File) != content {
		t.Fatalf("code %d, started %d, stderr %q", code, len(*started), stderr)
	}
	for _, bad := range []string{dir, filepath.Join(dir, "missing.yaml"), "-", ""} {
		code, stderr := runOn(out, "setup", "--file", bad)
		if code == 0 || strings.Contains(stderr, "demo-secret-text") {
			t.Errorf("--file %q: code %d, stderr %q", bad, code, stderr)
		}
	}
	if len(*started) != 1 {
		t.Fatalf("a refused file started the interface: %d", len(*started))
	}
}
