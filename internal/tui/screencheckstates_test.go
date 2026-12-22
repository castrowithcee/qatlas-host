package tui

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	kitview "github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/tuitest"
)

// pressKeys leads the model to a screen by keys, as the keys of the tests do.
func pressKeys(keys ...string) func(*testing.T, *Model) {
	return func(_ *testing.T, m *Model) { send(m, keys...) }
}

// notSetUp shows the area as a host without the deploy service shows it.
func notSetUp(keys ...string) func(*testing.T, *Model) {
	return func(_ *testing.T, m *Model) {
		m.notSetUp = true
		send(m, keys...)
	}
}

// stationPermissionsCase is the view of what one control station may run.
func stationPermissionsCase() screenCase {
	return screenCase{id: "host/stations/permissions", open: func(t *testing.T, m *Model) {
		send(m, "go:system")
		m.stationGrants, m.hostLog = fakeGrants{}, demoRuns()
		toStationsPage(t, m, demoStations())
		send(m, "down", "enter")
	}}
}

// stateCases are the states of an area, a tab or the stack detail that cover its page, and the findings of the
// doctor: every ID of helpStateTable and the doctor. A screen that is a dialog or a form over a page is a window.
func stateCases() []screenCase {
	browser := []string{"tab:host/folders", "down"}
	preview := append([]string(nil), browser...)
	for _, name := range []string{"etc", "demo-app", "app.yaml"} {
		preview = append(append(append(preview, "/"), typed(name)...), "enter", "enter")
	}
	secrets := []string{"up", "I"}
	for _, name := range []string{"demo-stack", "secrets.env"} {
		secrets = append(append(append(secrets, "/"), typed(name)...), "enter", "enter")
	}
	return []screenCase{
		{id: "deployment/stacks/setup", open: notSetUp("go:stacks")},
		{id: "deployment/runs/setup", open: notSetUp("go:runs")},
		{id: "deployment/containers/setup", open: notSetUp("go:containers")},
		{id: "deployment/proposals/setup", open: notSetUp("go:proposals")},
		{id: "detail/setup", backend: detailGrantBackend, open: func(_ *testing.T, m *Model) {
			send(m, "down", "enter")
			m.notSetUp = true
		}},
		{id: "detail", backend: detailGrantBackend, open: pressKeys("down", "enter")},
		{id: "detail/pick", backend: detailGrantBackend, open: func(_ *testing.T, m *Model) {
			m.euid = func() int { return 1000 }
			send(m, "enter", "g")
		}},
		{id: "detail/clog", backend: clogBackend, open: pressKeys("down", "enter", "l")},
		{id: "deployment/containers/clog", backend: clogBackend, open: pressKeys("go:containers", "l")},
		{id: "deployment/runs/clog", backend: svcBackend, open: pressKeys("go:runs", "l")},
		{id: "deployment/runs/log", backend: svcBackend, open: pressKeys("go:runs", "enter")},
		{id: "deployment/stacks/key", backend: func() *fakeBackend { return keyBackend() }, open: pressKeys(toKey...)},
		{id: "deployment/stacks/changes", backend: changesBackend, open: pressKeys("up", "N")},
		{id: "deployment/stacks/history", backend: historyBackend, open: pressKeys("up", "h")},
		{id: "deployment/stacks/preview", backend: stackFilesBackend, open: pressKeys(secrets...)},
		{id: "deployment/stacks/progress", open: func(t *testing.T, m *Model) {
			var held []tea.Msg
			send(m, "home", "u")
			runHeld(m, press(m, "y"), &held)
		}},
		{id: "deployment/containers/detail", backend: containersBackend, open: pressKeys("go:containers", "enter")},
		{id: "deployment/containers/adoptmulti", backend: multiBackend, open: func(t *testing.T, m *Model) {
			m.euid = func() int { return 1000 }
			m.root = (&fakeRoot{report: jsonOf(t, map[string]any{"into": moveSource, "projects": defaultPreviews()})}).hook()
			send(m, "go:containers", "M")
		}},
		{id: "deployment/proposals/preview", backend: proposalBackend, open: pressKeys("go:proposals", "enter")},
		{id: "overview/proposals/preview", backend: proposalBackend, open: pressKeys("go:inbox", "enter")},
		{id: "deployment/proposals/handover", backend: handoverBackend, open: pressKeys(seq(keys("go:proposals"), slices.Repeat(keys("down"), hovFirstRow+4), keys("enter"))...)},
		stationPermissionsCase(),
		{id: "host/users/pick", open: pressKeys("go:system", "enter")},
		{id: "host/folders/rights", open: pressKeys("tab:host/folders", "i")},
		{id: "host/folders/preview", open: pressKeys(preview...)},
		{id: "security/firewall/bans", open: func(t *testing.T, m *Model) {
			m.euid = func() int { return 1000 }
			m.hostProps = demoBans(t)
			send(m, "tab:security/firewall")
			m.sec.fw.src = nil
			send(m, "tab", "right")
		}},
		{id: kitview.ScreenID, open: pressKeys(":", "d", "o", "c", "t", "o", "r", "enter")},
	}
}

var screenDeviations = []tuitest.Deviation(nil)

// screenExceptions are the findings that stay, each with its reason.
var screenExceptions = []tuitest.Exception{
	{Rule: tuitest.RuleAnswer, Screen: "title:title.vpndevicefile", Item: "enter", Reason: textInputReason},
	{Rule: tuitest.RuleAnswer, Screen: "title:title.vpndevicefile", Item: "no", Reason: textInputReason},
}

// textInputReason is why the answers of a dialog with a text input take no click: the mouse is off while the input has
// the focus, so that the terminal can select and paste into it, and the keys answer.
const textInputReason = "a dialog with a text input leaves the mouse to the terminal, which selects and pastes into the input; the answers are keys"
