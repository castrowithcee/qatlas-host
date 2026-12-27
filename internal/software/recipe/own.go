package recipe

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

// OwnFile is a file of qhost alone, beside what the tool has: it is written on install, configure and take-over and
// removed with the recipe.
type OwnFile struct {
	Path     string
	Template string
}

// OwnData is a folder of data that the tool makes for qhost. Removing the recipe deletes the named files and then the
// folder if it is empty; nothing brings them back.
type OwnData struct {
	Dir   string
	Files []string
}

// Unschedule switches off a schedule that a package brings for the tool, so that it does not run beside the one of
// qhost: a timer is masked, a cron script is made not executable, which dpkg keeps over an upgrade of the package.
// A step names one of the two. A timer is masked before its package is installed, a cron script changed after it.
// Removing the recipe puts back what was found. Backend, when set, limits the step to a host of that package manager.
type Unschedule struct {
	Backend string
	Timer   string
	Cron    string
}

// Unscheduled is what a step of Unschedule changed, so that it can be put back: empty Timer and Cron mean that it
// changed neither.
type Unscheduled struct {
	Timer string `json:"timer,omitempty"`
	// Start says the timer ran and is started again when the recipe is removed.
	Start bool   `json:"start,omitempty"`
	Cron  string `json:"cron,omitempty"`
	// Mode is the mode of the cron script before.
	Mode uint32 `json:"mode,omitempty"`
}

// DataRoot is the folder below which a OwnData folder lies. Tests point it at a temporary tree.
var DataRoot = "/var/lib/"

var timerUnit = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]*\.timer$`)

// pathRegexps renders a list of paths separated by spaces as regular expressions that match them literally. Values are
// checked before they are rendered.
func pathRegexps(v string) []string {
	out := strings.Fields(v)
	for i, p := range out {
		out[i] = regexp.QuoteMeta(p)
	}
	return out
}

func cleanBelow(p, root string) bool {
	return filepath.IsAbs(p) && filepath.Clean(p) == p && strings.HasPrefix(p, root) && strings.IndexFunc(p, unicode.IsControl) < 0
}

// Valid says the record names nothing but a timer and a cron script, as the state file may hold them.
func (u Unscheduled) Valid() bool {
	return (u.Timer == "" || timerUnit.MatchString(u.Timer)) && (u.Cron == "" || checkPath(u.Cron) == nil) && u.Mode <= 0o777
}

func (f OwnFile) validate() error { return File{Path: f.Path, Template: f.Template}.validate() }
func (f OwnFile) files() []string { return []string{f.Path} }
func (f OwnFile) render(r Recipe, backend string, values map[string]string) ([]RenderedFile, error) {
	return File{Path: f.Path, Template: f.Template}.render(r, backend, values)
}

func (d OwnData) validate() error {
	if !cleanBelow(d.Dir, DataRoot) || len(d.Files) == 0 {
		return fmt.Errorf("%q is not a data folder below %s with files", d.Dir, DataRoot)
	}
	for _, f := range d.Files {
		if !word.MatchString(f) {
			return fmt.Errorf("%q is not a plain file name", f)
		}
	}
	return nil
}
func (OwnData) files() []string                                                  { return nil }
func (OwnData) render(Recipe, string, map[string]string) ([]RenderedFile, error) { return nil, nil }

func (u Unschedule) validate() error {
	if (u.Timer == "") == (u.Cron == "") || !(Unscheduled{Timer: u.Timer, Cron: u.Cron}).Valid() {
		return fmt.Errorf("an unschedule step needs either a timer unit or a cron script below %s", WriteRoot)
	}
	return nil
}
func (Unschedule) files() []string                                                  { return nil }
func (Unschedule) render(Recipe, string, map[string]string) ([]RenderedFile, error) { return nil, nil }
