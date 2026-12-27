package stationtui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tuitest"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// updatable is a config that finds the release latest and installs it with a command that exec takes over.
func updatable(t testing.TB, env tuitest.Env, dir, latest string, runs *[]string, runErr error) config {
	c := testConfig(t, env, dir, demoStation())
	c.Version = "v1.2.3"
	c.SelfUpdate = &SelfUpdate{Newer: func(context.Context) string { return latest },
		Command: func() (tea.ExecCommand, string, error) { return nil, "sudo-fake qhost-fake update", nil }}
	c.exec = func(_ tea.ExecCommand, done tea.ExecCallback) tea.Cmd {
		*runs = append(*runs, "update")
		return func() tea.Msg { return done(runErr) }
	}
	return c
}

// clickText clicks the first cell of text on the screen.
func (u person) clickText(text string) {
	u.Helper()
	for y, line := range strings.Split(u.p.View(), "\n") {
		if x := strings.Index(line, text); x >= 0 {
			u.p.Send(tea.MouseClickMsg{X: len([]rune(line[:x])), Y: y, Button: tea.MouseLeft})
			return
		}
	}
	u.Fatalf("no %q on the screen:\n%s", text, u.p.View())
}

func TestCopyInAFieldReachesTheClipboardAndSaysSo(t *testing.T) {
	u := person{t, start(t, english, testConfig(t, english, existingDir(t), demoStation()))}
	paste(u.p, passphrase)
	u.p.Press("ctrl+s", "r")
	paste(u.p, "laptop")
	u.p.Press("shift+tab", "ctrl+a") // the helper leaves the field
	_, cmd := u.model().Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if toast := u.model().msgs.Toast(); cmd == nil || toast.Kind != kittui.MessageResult {
		t.Fatalf("toast %+v:\n%s", toast, u.p.View())
	}
}

func TestTheVersionStepInstallsTheNewerRelease(t *testing.T) {
	for name, failure := range map[string]error{"installed": nil, "failed": errors.New("exit status 1")} {
		t.Run(name, func(t *testing.T) {
			var runs []string
			u := person{t, start(t, english, updatable(t, english, existingDir(t), "v1.3.0", &runs, failure))}
			u.p.Press("esc")
			u.sees("v1.2.3", "v1.3.0")
			u.clickText("v1.3.0")
			u.sees("Update Qatlas Host from v1.2.3 to v1.3.0?", "sudo-fake qhost-fake update")
			u.p.Press("n")
			if len(runs) != 0 {
				t.Fatalf("declined, but ran %q", runs)
			}
			u.p.Press("U", "y")
			if len(runs) != 1 {
				t.Fatalf("ran %q", runs)
			}
			if failure != nil {
				u.sees("Qatlas Host was not updated", "v1.3.0")
				return
			}
			u.sees("Qatlas Host is updated")
			u.misses("v1.3.0")
		})
	}
}

func TestWithoutANewerReleaseNothingOffersTheUpdate(t *testing.T) {
	for name, edit := range map[string]func(*config){
		"current":      func(*config) {},
		"switched off": func(c *config) { c.Prefs.ReleaseCheck = false },
		"no installer": func(c *config) { c.SelfUpdate = nil },
	} {
		t.Run(name, func(t *testing.T) {
			var runs []string
			latest := "v1.3.0"
			if name == "current" {
				latest = ""
			}
			c := updatable(t, english, existingDir(t), latest, &runs, nil)
			edit(&c)
			u := person{t, start(t, english, c)}
			u.p.Press("esc", "U")
			u.sees("v1.2.3")
			u.misses("v1.3.0", "update Qatlas Host", "Update Qatlas Host from")
		})
	}
}

// A file with bindings on keys the interface now keeps for its own actions, or with the setting of a context menu it
// does not have, loads with a warning for each and every default.
func TestAFileWithReservedKeysLoadsWithWarningsAndTheDefaults(t *testing.T) {
	schema, err := PrefsSchema()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "tui.yaml")
	if err := os.WriteFile(path, []byte("keys:\n  save: ctrl+s\nright_click: false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	prefs, warnings := uiprefs.Load(path, schema)
	if len(warnings) != 2 || !reflect.DeepEqual(prefs, uiprefs.Default(schema)) {
		t.Fatalf("loaded %+v with %q", prefs, warnings)
	}
	c := testConfig(t, english, t.TempDir(), demoStation())
	c.PrefsWarnings = warnings
	m, err := newModel(c)
	if err != nil {
		t.Fatal(err)
	}
	toast := m.msgs.Toast()
	if toast.Kind != kittui.MessageWarning || !strings.Contains(toast.Text, "keys") || !strings.Contains(toast.Text, "right_click") {
		t.Errorf("the start tells %+v", toast)
	}
}
