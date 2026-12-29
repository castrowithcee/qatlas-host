package cli

import (
	"fmt"
	"os"
	"os/exec"
	"slices"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/tui"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// sudoKey is the key of tui.yaml that holds the idle time after which the interface makes sudo forget the password.
const sudoKey = tuiparts.SudoForgetKey

// runCommand runs a command to its end; a variable so a test never runs the real sudo.
var runCommand = (*exec.Cmd).Run

// forgetSudo makes sudo forget the password it remembers for this terminal. -k and not -K: it leaves the
// passwords of other terminals alone. It never asks for anything.
func forgetSudo() error {
	sudo, err := lookPath("sudo")
	if err != nil {
		return nil // no sudo, nothing remembered
	}
	cmd := exec.Command(sudo, "-k")
	cmd.Stdin = os.Stdin // sudo finds the terminal through its standard streams
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	return runCommand(cmd)
}

// loadSudoMinutes reads the idle time from the file at path. A missing file or key gives the default; a value the
// interface does not offer gives the default and a warning.
func loadSudoMinutes(path string) (int, []string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return tui.DefaultSudoMinutes, nil // uiprefs.Load already warned about a file it cannot read
	}
	var raw map[string]any
	if yaml.Unmarshal(data, &raw) != nil {
		return tui.DefaultSudoMinutes, nil
	}
	v, ok := raw[sudoKey]
	if !ok {
		return tui.DefaultSudoMinutes, nil
	}
	if n, isInt := v.(int); isInt && slices.Contains(tui.SudoMinutes, n) {
		return n, nil
	}
	return tui.DefaultSudoMinutes, []string{fmt.Sprintf("%s: %s %v is not one of %v, using %d", path, sudoKey, v, tui.SudoMinutes, tui.DefaultSudoMinutes)}
}

// prefsStore saves the preferences together with what uiprefs does not know, which a save of it alone would drop.
type prefsStore struct {
	path        string
	schema      uiprefs.Schema
	minutes     int
	tooltipsOff bool
}

func (s *prefsStore) save(p uiprefs.Prefs) error {
	return tuiparts.SavePrefs(s.path, p, s.schema, map[string]any{sudoKey: s.minutes, tuiparts.TooltipsKey: !s.tooltipsOff})
}

func (s *prefsStore) setMinutes(n int) { s.minutes = n }

func (s *prefsStore) setTooltips(off bool) { s.tooltipsOff = off }

// loadPrefs gives opts the preferences of the device, the way to save them and the way to make sudo forget.
func loadPrefs(opts *tui.Options, schema uiprefs.Schema) {
	opts.Prefs = tuiparts.DefaultPrefs(schema)
	opts.Sudo = tui.SudoForget{Minutes: tui.DefaultSudoMinutes, Forget: forgetSudo}
	path, err := prefsPath()
	if err != nil {
		opts.PrefsWarnings = []string{fmt.Sprintf("no home directory, using the defaults: %v", err)}
		return
	}
	opts.Prefs, opts.PrefsWarnings = tuiparts.LoadPrefs(path, schema)
	minutes, warns := loadSudoMinutes(path)
	off, tipWarns := tuiparts.LoadTooltips(path)
	store := &prefsStore{path: path, schema: schema, minutes: minutes, tooltipsOff: off}
	opts.PrefsWarnings = append(append(opts.PrefsWarnings, warns...), tipWarns...)
	opts.Tooltips = tuiparts.Tooltips{Off: off, Set: store.setTooltips}
	opts.SavePrefs = store.save
	opts.Sudo.Minutes, opts.Sudo.SetMinutes = minutes, store.setMinutes
}
