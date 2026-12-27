// Package stationtui is the terminal interface of the own control station of a person, for a computer that qhost does
// not administer: the main points Control and Settings > General, without root and without a service. The keys and the
// data of the station lie in a vault that a passphrase opens, see internal/ownstation. It builds for every system.
package stationtui

import (
	"context"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/ownstation"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// SelfUpdate is the way to a newer release. The interface starts no program itself, so the command comes from outside.
type SelfUpdate struct {
	// Newer looks for the newest stable release and names it where it is newer than this one, empty otherwise.
	Newer func(context.Context) string
	// Command is what installs it on the terminal, and the line that shows it.
	Command func() (cmd tea.ExecCommand, line string, err error)
}

// Options is what Run needs.
type Options struct {
	In, Out *os.File
	// Dir is the folder of the station.
	Dir string
	// Version is the running version of qhost, shown in the header.
	Version string
	// Prefs are the preferences of this device, PrefsWarnings the problems found while loading them.
	Prefs         uiprefs.Prefs
	PrefsWarnings []string
	// SavePrefs writes the preferences; nil when this device has no place for them.
	SavePrefs func(uiprefs.Prefs) error
	// Tooltips is whether tooltips show and how the device store learns a change.
	Tooltips tuiparts.Tooltips
	// SelfUpdate installs a newer release; nil where qhost cannot update itself or must not look for one.
	SelfUpdate *SelfUpdate
	// OffersHost offers to administer this computer instead, for a Linux host that is not set up yet.
	OffersHost bool
}

// hostAreas are the start views the interface of a host stores in the same file of preferences. This one starts in
// Control and keeps what is stored.
var hostAreas = []string{"overview", "host", "security", "backups", "monitoring", "software", "network", "deployment", "control", "platform"}

// PrefsSchema is what the file of the preferences may hold, the same as for the interface of a host.
func PrefsSchema() (uiprefs.Schema, error) {
	themes, err := kittui.NewThemeSet(nil)
	if err != nil {
		return uiprefs.Schema{}, err
	}
	return uiprefs.Schema{Themes: themes.Names(), Areas: hostAreas, DefaultArea: hostAreas[0], DefaultNavigation: uiprefs.NavigationTabs,
		Navigations: []string{uiprefs.NavigationTabs, uiprefs.NavigationPathLine, uiprefs.NavigationPathHeader, uiprefs.NavigationHeaderChoice},
		UsageLine:   true, ReleaseCheck: true, RightClick: true}, nil
}

// Open is Run on the station and the preferences of this user, for a computer qhost never administers.
func Open(in, out *os.File, version string) error {
	dir, err := ownstation.DefaultDir()
	if err != nil {
		return err
	}
	schema, err := PrefsSchema()
	if err != nil {
		return err
	}
	file := uiprefs.Path(filepath.Dir(dir))
	off, warns := tuiparts.LoadTooltips(file)
	o := Options{In: in, Out: out, Dir: dir, Version: version, Tooltips: tuiparts.Tooltips{Off: off, Set: func(v bool) { off = v }},
		SavePrefs: func(p uiprefs.Prefs) error {
			return tuiparts.SavePrefs(file, p, schema, map[string]any{tuiparts.TooltipsKey: !off})
		}}
	o.Prefs, o.PrefsWarnings = uiprefs.Load(file, schema)
	o.PrefsWarnings = append(o.PrefsWarnings, warns...)
	_, err = Run(o)
	return err
}

// Run shows the interface until the person quits, and locks the station then. host says the person chose to administer
// this computer instead.
func Run(o Options) (host bool, err error) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	env := os.Environ()
	m, err := newModel(config{Options: o, ctx: ctx, profile: kittui.DetectColorProfile(o.Out, env), charset: kittui.DetectCharsetMode(env),
		loc: time.Local, now: time.Now, tick: func() tea.Cmd {
			return tea.Tick(refreshEvery, func(time.Time) tea.Msg { return refreshMsg{} })
		}})
	if err != nil {
		return false, err
	}
	filter := kittui.NewInputFilter(nil)
	program := tea.NewProgram(m, tea.WithContext(ctx), tea.WithInput(o.In), tea.WithOutput(o.Out), tea.WithEnvironment(env), tea.WithFilter(filter.Filter),
		tea.WithoutSignalHandler())
	filter.Attach(program.Send)
	_, err = program.Run()
	m.close()
	if ctx.Err() != nil {
		err = nil // a signal ends the interface as quit does
	}
	return m.toHost, err
}
