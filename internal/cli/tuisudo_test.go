package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/tui"
)

func TestForgetSudoRunsSudoKWithoutTheRealSudo(t *testing.T) {
	fakeSudo(t, 1000)
	var got []string
	old := runCommand
	runCommand = func(c *exec.Cmd) error { got = c.Args; return nil }
	t.Cleanup(func() { runCommand = old })
	if err := forgetSudo(); err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, " ") != "/invented/bin/sudo -k" {
		t.Fatalf("ran %q", got)
	}
}

func TestForgetSudoWithoutSudoDoesNothing(t *testing.T) {
	fakeSudo(t, 1000)
	lookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	old := runCommand
	runCommand = func(*exec.Cmd) error { t.Fatal("ran a command"); return nil }
	t.Cleanup(func() { runCommand = old })
	if err := forgetSudo(); err != nil {
		t.Fatal(err)
	}
}

func TestSudoMinutesLoadWithTheDefaultAndWarnForAValueNotOffered(t *testing.T) {
	dir := t.TempDir()
	for name, tc := range map[string]struct {
		content string
		want    int
		warn    bool
	}{
		"no file":      {"", tui.DefaultSudoMinutes, false},
		"no key":       {"theme: terminal\n", tui.DefaultSudoMinutes, false},
		"offered":      {sudoKey + ": 15\n", 15, false},
		"not offered":  {sudoKey + ": 7\n", tui.DefaultSudoMinutes, true},
		"not a number": {sudoKey + ": soon\n", tui.DefaultSudoMinutes, true},
	} {
		path := filepath.Join(dir, strings.ReplaceAll(name, " ", "-")+".yaml")
		if tc.content != "" {
			if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if got, warns := loadSudoMinutes(path); got != tc.want || (len(warns) > 0) != tc.warn {
			t.Errorf("%s: %d %v", name, got, warns)
		}
	}
}

// The key survives the saves of the interface, a file without it loads with the default, and a binary that does not
// know the key loads the file without a warning and drops the key at its next save.
func TestSudoMinutesSurviveSavesAndAnOlderBinaryIgnoresThem(t *testing.T) {
	schema, err := tui.PrefsSchema()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "tui.yaml")
	store := &prefsStore{path: path, schema: schema, minutes: tui.DefaultSudoMinutes}
	prefs := uiprefs.Default(schema)
	store.setMinutes(30)
	if err := store.save(prefs); err != nil {
		t.Fatal(err)
	}
	prefs.MouseEnabled = false
	if err := store.save(prefs); err != nil { // another setting saves: the idle time stays
		t.Fatal(err)
	}
	if n, warns := loadSudoMinutes(path); n != 30 || len(warns) != 0 {
		t.Fatalf("read back %d %v", n, warns)
	}
	// The older binary is the same schema without the key.
	got, warnings := uiprefs.Load(path, schema)
	if len(warnings) != 0 || got.MouseEnabled {
		t.Fatalf("an older binary read %+v with %v", got, warnings)
	}
	if err := uiprefs.Save(path, got, schema); err != nil {
		t.Fatal(err)
	}
	if n, warns := loadSudoMinutes(path); n != tui.DefaultSudoMinutes || len(warns) != 0 {
		t.Fatalf("after the older binary saved: %d %v", n, warns)
	}
}
