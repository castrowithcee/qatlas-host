package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// demoProposals are proposals of invented values in every state the list words.
func demoProposals() []control.StationProposal {
	p := func(id, state, action string, day int, args ...string) control.StationProposal {
		return control.StationProposal{ID: id, State: state, Action: action, Args: args, Submitted: at(day, 9, 0), Expires: at(day+14, 9, 0)}
	}
	rejected := p("hp-3", control.ProposalRejected, "recipe.install", 26, "fail2ban")
	rejected.Message = "Not before the maintenance window."
	return []control.StationProposal{p("hp-6", control.ProposalOpen, "service.restart", 28, "demo-app.service"), p("hp-5", control.ProposalApplied, "packages.upgrade", 27),
		rejected, p("hp-2", control.ProposalWithdrawn, "packages.upgrade", 25), p("hp-1", control.ProposalFailed, "service.restart", 24, "worker.service")}
}

// demoProposeHosts has the first host paired with the role propose and the proposals above on it.
func demoProposeHosts() *fakeHosts {
	h := demoHosts()
	h.res.Hosts[0].Role = "propose"
	h.props = demoProposals()
	h.stackProps = demoStackProposals()
	h.res.Hosts[0].Stacks = control.HostReading[control.HostStacks]{Available: true, Value: demoStacks()}
	return h
}

func proposeModel(t *testing.T, lang i18n.Lang, h *fakeHosts, width, rows int) *Model {
	t.Helper()
	m := controlModel(t, lang, h, width, rows)
	m.loc = time.UTC
	send(m, "enter")
	return m
}

func TestControlProposalsListIsReadOnOpenAndOnReload(t *testing.T) {
	h := demoProposeHosts()
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	if h.lists != 1 {
		t.Fatalf("%d reads on opening, want 1", h.lists)
	}
	screen := flat(m.render())
	for _, want := range []string{"Proposals", "open: Restart the service demo-app.service", "applied: Install all available updates",
		"rejected: Install the recipe fail2ban", "Reason of the administrator: Not before the maintenance window.", "withdrawn", "failed",
		"Why a change failed is shown on that host only", "Nothing changes on the host until an administrator there applies"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the section lacks %q:\n%s", want, m.render())
		}
	}
	send(m, "R")
	if h.lists != 2 {
		t.Fatalf("%d reads after a reload, want 2", h.lists)
	}
	send(m, "esc", "enter")
	if h.lists != 3 {
		t.Fatalf("%d reads after opening again, want 3", h.lists)
	}
}

func TestControlProposalsRoleReadHasNoFormsAndNoRead(t *testing.T) {
	h := demoHosts()
	h.props = demoProposals()
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	contains(t, m, "role read", "invites it again with the role propose")
	send(m, "I", "p", "S", "x")
	if h.lists != 0 || m.set.form != nil || m.modal != nil {
		t.Fatalf("a host with the role read: %d reads, form %v, question %v", h.lists, m.set.form != nil, m.modal != nil)
	}
	if strings.Contains(footerLine(m), "install updates") {
		t.Fatalf("the footer offers a proposal: %q", footerLine(m))
	}
	m = proposeModel(t, i18n.German, h, wideWidth, 80)
	contains(t, m, "Rolle lesen", "mit der Rolle anfragen")
}

func TestControlProposeUpdatesAsksNamingTheHostAndSendsOnYes(t *testing.T) {
	h := demoProposeHosts()
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	send(m, seq(keys("I"), typed("patchday"), keys("f2"))...)
	contains(t, m, "Propose to web.example.org to install", "Reason: patchday", "Nothing changes on web.example.org")
	send(m, "n")
	if len(h.proposed) != 0 || m.modal != nil {
		t.Fatalf("cancelling sent %v", h.proposed)
	}
	send(m, seq(keys("I", "f2", "y"))...)
	if len(h.proposed) != 1 || !h.proposed[0].Updates || h.proposed[0].Host != "web.example.org" || h.proposed[0].Reason != "" {
		t.Fatalf("sent %+v", h.proposed)
	}
	contains(t, m, "Proposal sent to web.example.org", "Nothing changes on that host")
	if h.lists != 2 {
		t.Fatalf("%d reads, want the list read once more after sending", h.lists)
	}
}

func TestControlProposeRecipeOffersOnlyWhatCanBeProposed(t *testing.T) {
	h := demoProposeHosts()
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	send(m, "p")
	if m.set.form == nil || m.set.form.kind != formCtlRecipe {
		t.Fatal("the recipe form did not open")
	}
	send(m, "f2", "y")
	if len(h.proposed) != 1 || h.proposed[0].Recipe == "" || h.proposed[0].RestartService != "" || h.proposed[0].Updates {
		t.Fatalf("sent %+v", h.proposed)
	}
}

func TestControlProposeServiceNeedsTheFullName(t *testing.T) {
	h := demoProposeHosts()
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	send(m, seq(keys("S"), typed("nginx"), keys("f2"))...)
	contains(t, m, "full name of one service")
	if m.set.form == nil || len(h.proposed) != 0 {
		t.Fatal("a short name went on")
	}
	m = proposeModel(t, i18n.English, h, wideWidth, 80)
	send(m, seq(keys("S"), typed("nginx.service"), keys("f2"))...)
	contains(t, m, "Propose to web.example.org to restart", "nginx.service?")
	send(m, "y")
	if len(h.proposed) != 1 || h.proposed[0].RestartService != "nginx.service" {
		t.Fatalf("sent %+v", h.proposed)
	}
}

func TestControlProposeReasonIsChecked(t *testing.T) {
	h := demoProposeHosts()
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	send(m, seq(keys("I"), typed(strings.Repeat("a", 501)), keys("f2"))...)
	contains(t, m, "at most 500 characters")
	if len(h.proposed) != 0 || m.modal != nil {
		t.Fatal("a reason that is too long went on")
	}
}

func TestControlWithdrawOffersOpenProposalsOnly(t *testing.T) {
	h := demoProposeHosts()
	h.stackProps = nil
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	send(m, "x")
	contains(t, m, "Withdraw a proposal", "Restart the service demo-app.service")
	send(m, "f2")
	contains(t, m, "Withdraw the proposal \"hp-6\" on web.example.org?")
	send(m, "y")
	if len(h.withdrawn) != 1 || h.withdrawn[0].ID != "hp-6" || h.withdrawn[0].Host != "web.example.org" {
		t.Fatalf("withdrawn %+v", h.withdrawn)
	}
	h2 := demoProposeHosts()
	h2.stackProps, h2.props = nil, h2.props[1:]
	m = proposeModel(t, i18n.English, h2, wideWidth, 80)
	send(m, "x")
	if m.set.form != nil || !strings.Contains(m.notice, "no open proposal") {
		t.Fatalf("no open proposal: form %v, notice %q", m.set.form != nil, m.notice)
	}
}

// ctlCodes are every code of the commands about the proposals on a coupled host.
var ctlCodes = []string{control.CodeControlAreaOff, control.CodeNotCoupled, control.CodeCoupledReadOnly, control.CodeCoupledUnreachable,
	control.CodeCoupledRejected, control.CodeCoupledTimeout, control.CodeCoupledInvalid, control.CodeCoupledUnsupported,
	control.CodeCoupledRefused, control.CodeCoupledUnclear, control.CodeHostKeyMismatch}

func TestControlEveryCodeHasATextAndANextStepInBothLanguages(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		m := proposeModel(t, lang, demoProposeHosts(), wideWidth, 80)
		for _, code := range ctlCodes {
			why, next := m.ctlFailure(&control.Error{Code: code, Message: "host said so"})
			if why == "" || next == "" || strings.Contains(why+next, "%!") || strings.Contains(why+next, "{") {
				t.Errorf("%s %s: why %q next %q", lang, code, why, next)
			}
		}
	}
	m := proposeModel(t, i18n.English, demoProposeHosts(), wideWidth, 80)
	_, next := m.ctlFailure(&control.Error{Code: control.CodeCoupledUnclear})
	if !strings.Contains(next, "list") || !strings.Contains(next, "never sent again by itself") {
		t.Fatalf("unclear points to %q", next)
	}
}

func TestControlUnclearSendIsNotRepeatedAndReadsTheList(t *testing.T) {
	h := demoProposeHosts()
	h.sendErr = &control.Error{Code: control.CodeCoupledUnclear, Message: "no valid answer"}
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	send(m, "I", "f2", "y")
	contains(t, m, "The request to web.example.org failed", "may have arrived", "never sent again by itself")
	if h.lists != 2 {
		t.Fatalf("%d reads, want the list read after an unclear answer", h.lists)
	}
	h.sendErr = &control.Error{Code: control.CodeCoupledUnreachable, Message: "x"}
	send(m, "esc", "I", "f2", "y")
	if h.lists != 2 {
		t.Fatal("the list was read after a failure that sent nothing")
	}
}

func TestControlRefusalAndForeignTextAreEscaped(t *testing.T) {
	h := demoProposeHosts()
	h.sendErr = &control.Error{Code: control.CodeCoupledRefused, Message: "no \x1b[31mway (not-allowed)"}
	h.props[0].Args = []string{"evil\x1b]0;x\a.service"}
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	send(m, "I", "f2", "y")
	contains(t, m, "The host refused: no")
	if screen := m.render(); strings.Contains(screen, "\x1b[31mway") || strings.Contains(screen, "\a") {
		t.Fatalf("a control sequence of the host reached the screen:\n%q", screen)
	}
}

func TestControlProposalListShowsWhyItCannotBeRead(t *testing.T) {
	h := demoProposeHosts()
	h.listErr = &control.Error{Code: control.CodeCoupledUnsupported, Message: "unsupported"}
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	contains(t, m, "does not know proposals", "Update qhost on that host")
	h.listErr = errors.New("boom")
	send(m, "R")
	contains(t, m, "boom")
}

func TestControlAnswersOfAClosedOrChangedViewAreDropped(t *testing.T) {
	h := demoProposeHosts()
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	gen := m.ctl.props.gen
	send(m, "esc")
	m.Update(ctlPropListMsg{gen: gen, host: "web.example.org", res: control.ControlProposalsResult{StationProposalsResult: control.StationProposalsResult{Proposals: demoProposals()}}})
	m.Update(ctlSentMsg{ctlPropListMsg: ctlPropListMsg{gen: gen, host: "web.example.org"}})
	if m.modal != nil || m.ctl.props.read || m.ctl.props.list != nil {
		t.Fatalf("an answer of a closed view was taken: %+v", m.ctl.props)
	}
	m.Update(ctlSentMsg{ctlPropListMsg: ctlPropListMsg{gen: gen, host: "web.example.org"}, err: &control.Error{Code: control.CodeCoupledUnclear}})
	if m.modal != nil || !strings.Contains(m.notice, "web.example.org") || !strings.Contains(m.notice, "may have arrived") {
		t.Fatalf("the result of a proposal is lost after the view closed: %q", m.notice)
	}
	send(m, "enter")
	m.Update(ctlPropListMsg{gen: gen, host: "web.example.org"})
	if len(m.ctl.props.list) != len(demoProposals())+len(demoStackProposals()) {
		t.Fatal("an answer of an earlier view replaced the list")
	}
}

func TestControlProposalListIsNotStartedTwice(t *testing.T) {
	h := demoProposeHosts()
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	m.ctl.props.reading = true
	if cmd := m.readProposals(); cmd != nil {
		t.Fatal("a second read started while one is under way")
	}
}
