package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// The host service compares without root, so the administrator, SSH and the firewall stay unread on the Profiles page. This action runs
// `sudo qhost profile compare`, which only reads, and shows its answer for every building block with the steps to match
// the host. A change drops that answer: the page then shows what the host service reads until the action runs again.
// Started as root, the page compares directly, see alertState.compareRoot.

const actProfileCompare kittui.ActionID = "profilecompare"

func profileCompareKeys() []kittui.Action {
	return []kittui.Action{act(actProfileCompare, kittui.LevelLetter, textKeyProfileCompare, "v")}
}

// rootCompareOffered says that a building block waits for a comparison as root.
func (m *Model) rootCompareOffered() bool {
	if m.euid() == 0 {
		return false
	}
	for _, d := range m.set.profilePage.drift {
		if d.Status == string(profile.StatusNeedsRoot) {
			return true
		}
	}
	return false
}

// compareAsRoot reads the comparison through sudo, which asks for the password itself. It changes nothing, so no question
// comes first.
func (m *Model) compareAsRoot() tea.Cmd {
	return m.runSudo([]string{"profile", "compare", "--output", "json"}, func(r sudoRun) tea.Cmd {
		var blocks []control.ProfileDrift
		if !r.decode(&blocks) || slices.ContainsFunc(blocks, func(d control.ProfileDrift) bool { return d.Block == "" || d.Status == "" }) {
			m.failAs("profile.read", r.problem)
			return nil
		}
		m.msgs.Settle("profile.read")
		p := &m.set.profilePage
		p.drift, p.driftErr, p.byRoot = driftByBlock(blocks), "", true
		return m.readRevert()
	})
}

// matched drops the comparison once a change ran, so that no step of it is offered again, and reads the page anew.
func (m *Model) matched() tea.Cmd {
	m.set.profilePage.drift = nil
	// A step can show or hide an area of the interface.
	m.readChoice()
	return tea.Batch(m.loadPage(true), m.readRevert())
}

const (
	textKeyProfileCompare kittui.TextID = "key.profilecompare"
	textWhatDriftRoot     kittui.TextID = "what.driftroot"
	textDriftOrderOpen    kittui.TextID = "drift.orderopen"
)

func profileRootEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyProfileCompare: "Compare with sudo",
		textWhatDriftRoot:     "This is one change of the host. Compare with sudo again afterwards for the next difference.",
		textDriftOrderOpen:    "A change of the host waits for its confirmation. Confirm it from a new login or wait until it is taken back, then match the host.",
	}
}

func profileRootGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyProfileCompare: "Mit sudo vergleichen",
		textWhatDriftRoot:     "Das ist eine einzelne Änderung am Host. Vergleiche danach erneut mit sudo für die nächste Abweichung.",
		textDriftOrderOpen:    "Eine Änderung am Host wartet auf ihre Bestätigung. Bestätige sie aus einer neuen Anmeldung oder warte, bis sie zurückgenommen ist, und gleiche dann den Host an.",
	}
}
