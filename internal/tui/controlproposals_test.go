package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/controlview"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
)

// TestAStationAndAHostKnowTheSameServiceNames keeps the check of the form alike to that of the host, whose package does
// not build for every system the form runs on.
func TestAStationAndAHostKnowTheSameServiceNames(t *testing.T) {
	template := "getty@.service"
	for _, name := range []string{"nginx.service", strings.Replace(template, "@", "@tty1", 1), template, "ssh.socket", "nginx", "", "-x.service", "a b.service",
		strings.Repeat("a", 247) + ".service", strings.Repeat("a", 248) + ".service"} {
		if own, host := controlview.ValidUnit(name), hostservices.ValidUnit(name) == nil; own != host {
			t.Errorf("%q: the form says %v, the host %v", name, own, host)
		}
	}
}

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
	send(m, seq(keys("I", "down"), typed("patchday"), keys("ctrl+s"))...)
	contains(t, m, "Propose to web.example.org to install", "Reason: patchday", "Nothing changes on web.example.org")
	send(m, "n")
	if len(h.proposed) != 0 || m.modal != nil {
		t.Fatalf("cancelling sent %v", h.proposed)
	}
	send(m, seq(keys("I", "ctrl+s", "y"))...)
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
	if m.set.form == nil || m.set.form.title != "title.ctlrecipe" {
		t.Fatal("the recipe form did not open")
	}
	send(m, "ctrl+s", "ctrl+s", "y") // the first recipe has a setting, which a second form asks for
	if len(h.proposed) != 1 || h.proposed[0].Recipe == "" || h.proposed[0].RestartService != "" || h.proposed[0].Updates {
		t.Fatalf("sent %+v", h.proposed)
	}
}

func TestControlProposeServiceNeedsTheFullName(t *testing.T) {
	h := demoProposeHosts()
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	send(m, seq(keys("S"), typed("nginx"), keys("ctrl+s"))...)
	contains(t, m, "full name of one service")
	if m.set.form == nil || len(h.proposed) != 0 {
		t.Fatal("a short name went on")
	}
	m = proposeModel(t, i18n.English, h, wideWidth, 80)
	send(m, seq(keys("S"), typed("nginx.service"), keys("ctrl+s"))...)
	contains(t, m, "Propose to web.example.org to restart", "nginx.service?")
	send(m, "y")
	if len(h.proposed) != 1 || h.proposed[0].RestartService != "nginx.service" {
		t.Fatalf("sent %+v", h.proposed)
	}
}

func TestControlProposeReasonIsChecked(t *testing.T) {
	h := demoProposeHosts()
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	send(m, seq(keys("I", "down"), typed(strings.Repeat("a", 501)), keys("ctrl+s"))...)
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
	send(m, "ctrl+s")
	contains(t, m, "Withdraw the proposal \"hp-6\" on web.example.org?")
	send(m, "y")
	if len(h.withdrawn) != 1 || h.withdrawn[0].ID != "hp-6" || h.withdrawn[0].Host != "web.example.org" {
		t.Fatalf("withdrawn %+v", h.withdrawn)
	}
	h2 := demoProposeHosts()
	h2.stackProps, h2.props = nil, h2.props[1:]
	m = proposeModel(t, i18n.English, h2, wideWidth, 80)
	send(m, "x")
	if m.set.form != nil || !strings.Contains(toldNotice(m), "no open proposal") {
		t.Fatalf("no open proposal: form %v, notice %q", m.set.form != nil, toldNotice(m))
	}
}

func TestControlUnclearSendIsNotRepeatedAndReadsTheList(t *testing.T) {
	h := demoProposeHosts()
	h.sendErr = &control.Error{Code: control.CodeCoupledUnclear, Message: "no valid answer"}
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	send(m, "I", "ctrl+s", "y")
	contains(t, m, "The request to web.example.org failed", "may have arrived", "never sent again by itself")
	if h.lists != 2 {
		t.Fatalf("%d reads, want the list read after an unclear answer", h.lists)
	}
	h.sendErr = &control.Error{Code: control.CodeCoupledUnreachable, Message: "x"}
	send(m, "esc", "I", "ctrl+s", "y")
	if h.lists != 2 {
		t.Fatal("the list was read after a failure that sent nothing")
	}
}

func TestControlRefusalAndForeignTextAreEscaped(t *testing.T) {
	h := demoProposeHosts()
	h.sendErr = &control.Error{Code: control.CodeCoupledRefused, Message: "no \x1b[31mway (not-allowed)"}
	h.props[0].Args = []string{"evil\x1b]0;x\a.service"}
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	send(m, "I", "ctrl+s", "y")
	contains(t, m, "The host refused: no")
	if screen := m.render(); strings.Contains(screen, "\x1b[31mway") || strings.Contains(screen, "\a") {
		t.Fatalf("a control sequence of the host reached the screen:\n%q", screen)
	}
}

func TestControlProposalListShowsWhyItCannotBeRead(t *testing.T) {
	h := demoProposeHosts()
	h.listErr = &control.Error{Code: control.CodeCoupledUnsupported, Message: "unsupported"}
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	contains(t, m, "does not know proposals", "Update Qatlas Host on that host")
	h.listErr = errors.New("boom")
	send(m, "R")
	contains(t, m, "boom")
}
