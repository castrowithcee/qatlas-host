package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// demoStacks are stacks of invented values: one failing, one with an update, one with two image variables and two of a
// rootless engine.
func demoStacks() control.HostStacks {
	run := at(28, 3, 5)
	return control.HostStacks{Failing: 1, Stacks: []control.StationStack{
		{Name: "shop", Engine: control.EngineSystem, State: control.StationStackFailing, LastResult: "failed", LastRun: &run,
			Versions: []control.StationStackVersion{{Variable: "APP_IMAGE", Version: "2.0.1"}, {Variable: "DB_IMAGE", Version: "16.1", Update: "16.2"}}},
		{Name: "web", Engine: control.EngineSystem, State: control.StationStackRunning, LastResult: "ok", LastRun: &run,
			Versions: []control.StationStackVersion{{Variable: "WEB_IMAGE", Version: "1.2.3", Update: "1.3.0"}}},
		{Name: "blog", Engine: "rootless:alice", State: control.StationStackPaused},
		{Name: "mail", Engine: "rootless:alice", State: control.StationStackBlocked, Versions: []control.StationStackVersion{{Variable: "MAIL_IMAGE", Version: "4.1"}}},
	}}
}

// demoStackProposals are proposals for stacks that Merged mixes with those of the host.
func demoStackProposals() []control.StationStackProposal {
	return []control.StationStackProposal{
		{ID: "p-0123456789abcdef", State: control.ProposalOpen, Stack: "web", Engine: control.EngineSystem, Action: control.StackActionUpdate, Submitted: at(28, 10, 0)},
		{ID: "p-00000000000000aa", State: control.ProposalApplied, Stack: "blog", Engine: "rootless:alice", Action: control.StackActionRestart, Submitted: at(26, 9, 0)},
	}
}

// demoStackHosts is demoHosts with the stacks above on the first host, which gave this station the role read.
func demoStackHosts() *fakeHosts {
	h := demoHosts()
	h.res.Hosts[0].Stacks = control.HostReading[control.HostStacks]{Available: true, Value: demoStacks()}
	return h
}

func TestControlStacksShowTheCountAndTheStacks(t *testing.T) {
	m := controlModel(t, i18n.English, demoStackHosts(), 200, 20)
	contains(t, m, "FAILING")
	flatList := flat(m.render())
	if !strings.Contains(flatList, "not available") {
		t.Fatalf("no 'not available' for hosts that give no stacks:\n%s", m.render())
	}
	m = proposeModel(t, i18n.English, demoProposeHosts(), wideWidth, 80)
	contains(t, m, "Stacks", "shop", "failing", "APP_IMAGE 2.0.1, DB_IMAGE 16.1, update to 16.2", "web", "1.2.3, update to 1.3.0",
		"rootless:alice", "blocked", "last run: ok 10-28 03:05")
}

func TestControlStacksOfAnOlderHostAreNotAvailable(t *testing.T) {
	m := controlModel(t, i18n.English, demoHosts(), wideWidth, 80)
	send(m, "enter")
	contains(t, m, "does not report its stacks")
}

func TestControlStacksNoteWhatIsMissing(t *testing.T) {
	h := demoHosts()
	st := demoStacks()
	st.Unanswered, st.More = true, true
	h.res.Hosts[0].Stacks = control.HostReading[control.HostStacks]{Available: true, Value: st}
	m := controlModel(t, i18n.English, h, wideWidth, 80)
	send(m, "enter")
	contains(t, m, "The list is incomplete", "The list is cut")
}

func TestControlStackProposalsKeepTheKeysOfTheStacksArea(t *testing.T) {
	h := demoProposeHosts()
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	send(m, "ctrl+r", "ctrl+s", "y")
	if len(h.proposed) != 1 || h.proposed[0].Stack != "shop" || h.proposed[0].Engine != control.EngineSystem || h.proposed[0].StackAction != control.StackActionRestart {
		t.Fatalf("restart proposal %+v", h.proposed)
	}
	send(m, "enter", "u", "ctrl+s", "y")
	if len(h.proposed) != 2 || h.proposed[1].Stack != "shop" || h.proposed[1].StackAction != control.StackActionUpdate {
		t.Fatalf("update proposal %+v", h.proposed)
	}
	send(m, "enter", "a", "ctrl+s", "y")
	if len(h.proposed) != 3 || h.proposed[2].StackAction != control.StackActionDeploy {
		t.Fatalf("deploy proposal %+v", h.proposed)
	}
}

func TestControlStackUpdateIsOfferedOnlyWithAnUpdate(t *testing.T) {
	h := demoProposeHosts()
	st := h.res.Hosts[0].Stacks.Value
	for i := range st.Stacks {
		st.Stacks[i].Versions = nil
	}
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	send(m, "u")
	contains(t, m, "no stack with an update")
	if m.modal != nil {
		t.Fatal("a form opened without a stack to update")
	}
}

func TestControlStackKeysNeedTheRolePropose(t *testing.T) {
	m := proposeModel(t, i18n.English, demoStackHosts(), wideWidth, 80)
	send(m, "ctrl+r", "u", "a")
	if m.modal != nil {
		t.Fatal("a form opened for a station that may only read")
	}
	contains(t, m, "role read and only sees the stacks")
}

func TestControlMixedProposalsWithdrawBothKinds(t *testing.T) {
	h := demoProposeHosts()
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	contains(t, m, "open: Update the stack web", "applied: Restart the stack blog (rootless:alice)", "open: Restart the service demo-app.service")
	send(m, "x", "ctrl+s", "y")
	if len(h.withdrawn) != 1 || h.withdrawn[0].ID != "p-0123456789abcdef" || h.withdrawn[0].Engine != control.EngineSystem {
		t.Fatalf("withdrawal %+v, want the newest open one with its engine", h.withdrawn)
	}
}

func TestControlProposalsNoteMissingStackLists(t *testing.T) {
	h := demoProposeHosts()
	h.listed = control.ControlProposalsResult{StacksUnavailable: true, StackMore: true, StackUnanswered: true}
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	contains(t, m, "does not list proposals for stacks", "Older proposals for stacks", "list of proposals for stacks is incomplete")
}

func TestControlStacksInGerman(t *testing.T) {
	m := proposeModel(t, i18n.German, demoProposeHosts(), wideWidth, 80)
	contains(t, m, "Stacks", "gestört", "Update auf 1.3.0", "letzter Lauf: ok", "Den Stack web aktualisieren")
}
