package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// The restart the host needs after updates. The Overview and System > Updates show it; the restart itself runs
// through host apply like every other change that needs root.

// rebootKey is the key of the hint line in the Overview, which opens System > Updates.
const rebootKey = "hint:reboot"

// overviewRebootPackages is how many of the packages that asked for the restart the Overview names.
const overviewRebootPackages = 3

// rebootState is what the interface knows of the restart the host needs; read says it was asked.
type rebootState struct {
	r    pkgmgr.Reboot
	read bool
}

// rebootMsg carries a read of the restart marker.
type rebootMsg struct {
	r   pkgmgr.Reboot
	err error
}

// readReboot reads whether the host needs a restart off the event loop; it stays idle where no source is set.
func (m *Model) readReboot() tea.Cmd {
	src := m.rebootSrc
	if src == nil {
		return nil
	}
	return func() tea.Msg {
		r, err := src()
		return rebootMsg{r: r, err: err}
	}
}

// applyTo takes a read; a failed read keeps what was known before.
func (msg rebootMsg) applyTo(m *Model) {
	if msg.err == nil {
		m.reboot = rebootState{r: msg.r, read: true}
	}
}

// rebootHint is the line of the Overview that says the host needs a restart; ok is false when it does not.
func (m *Model) rebootHint() (ovLine, bool) {
	r := m.reboot.r
	if !m.reboot.read || !r.Required {
		return ovLine{}, false
	}
	t := m.text
	word := t.Lookup(textOvRebootNeeded)
	if len(r.Packages) > 0 {
		shown := r.Packages[:min(len(r.Packages), overviewRebootPackages)]
		by := strings.Join(shown, ", ")
		if more := len(r.Packages) - len(shown); more > 0 {
			by = t.Lookup(textOvRebootMore, by, more)
		}
		word += ": " + by
	}
	return ovLine{key: rebootKey, label: t.Lookup(textOvRebootLabel), word: m.styles.Glyph(kittui.GlyphWarning) + " " + kittui.Escape(word),
		tone: kittui.StyleWarn, area: areaSystem}, true
}

// rebootAction is the restart of the host on the updates page; nil for another key or while no restart is needed.
func (m *Model) rebootAction(id kittui.ActionID) func() tea.Cmd {
	if id == actHostReboot && m.reboot.read && m.reboot.r.Required {
		return m.askHostReboot
	}
	return nil
}

// askHostReboot asks to restart the host. The question names that everything stops, since the restart takes every
// service and stack down at once.
func (m *Model) askHostReboot() tea.Cmd {
	m.askHost(hostAsk{id: hostchange.ActionHostReboot, danger: true,
		question: m.text.Lookup(textAskHostReboot), final: m.text.Lookup(textHostRebootFinal)}, nil)
	return nil
}

// rebootBarActions is the button of the restart on the updates page, while the host needs one.
func (m *Model) rebootBarActions() []kittui.BarAction {
	if m.reboot.read && m.reboot.r.Required {
		return []kittui.BarAction{{Action: actHostReboot, Label: textKeyHostReboot, Kind: kittui.ButtonDanger}}
	}
	return nil
}

// readRebootNeeded reads the marker of the package manager; a host without a known one never needs a restart.
func readRebootNeeded() (pkgmgr.Reboot, error) {
	env := pkgmgr.SystemEnv()
	be := pkgmgr.Detect(env)
	if be == nil {
		return pkgmgr.Reboot{}, nil
	}
	return be.Reboot(env)
}
