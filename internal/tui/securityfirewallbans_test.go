package tui

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/security/assess"
)

// fakeBanLister is a host service that answers the read of the blocked addresses.
type fakeBanLister struct {
	*fakeHostProposals
	res   control.SoftwareBansResult
	err   error
	reads int
}

func (f *fakeBanLister) Bans(context.Context) (control.SoftwareBansResult, error) {
	f.reads++
	return f.res, f.err
}

func (f *fakeBanLister) BanCount(context.Context) (int, error) { return len(f.res.Bans), f.err }

// demoBans are invented bans: two jails of fail2ban, a CrowdSec address and a CrowdSec range.
func demoBans(t *testing.T) *fakeBanLister {
	t.Helper()
	until := at(30, 12, 0)
	since := at(30, 9, 0)
	return &fakeBanLister{fakeHostProposals: demoHostProposals(t), res: control.SoftwareBansResult{
		Tools: []control.SoftwareBanTool{{Tool: "fail2ban", State: "ok"}, {Tool: "crowdsec", State: "ok"}},
		Bans: []control.SoftwareBan{
			{Tool: "fail2ban", Jail: "sshd", Address: "192.0.2.7", Since: &since, Until: &until},
			{Tool: "fail2ban", Jail: "recidive", Address: "2001:db8::5", Since: &since},
			{Tool: "crowdsec", Jail: "crowdsecurity/ssh-bf", Address: "198.51.100.9"},
			{Tool: "crowdsec", Jail: "cscli", Address: "203.0.113.0/24"}}}}
}

func bansModel(t *testing.T, lang i18n.Lang, h *fakeBanLister) (*Model, *fakeRoot) {
	t.Helper()
	m := newTestModel(t, lang, demoBackend(), wideWidth, 40)
	m.euid = func() int { return 1000 }
	f := &fakeRoot{report: `{"journal_id":"j-1","action":"fail2ban.unban","result":"applied","reversible":true}`}
	m.root = f.hook()
	m.hostProps = h
	send(m, "tab:security/firewall")
	m.sec.fw.src = nil
	return m, f
}

func TestFirewallTabKeepsItsContentAsTheFirstSectionAndHasBansAsTheSecond(t *testing.T) {
	m, _ := bansModel(t, i18n.English, demoBans(t))
	screen := flat(m.render())
	for _, w := range []string{"Rules and ports", "Blocked addresses"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the section line lacks %q:\n%s", w, screen)
		}
	}
	if m.bansShown() {
		t.Fatal("the tab opened on the bans, not on its former content")
	}
	send(m, "tab", "right")
	if !m.bansShown() || !strings.Contains(flat(m.render()), "192.0.2.7") {
		t.Fatalf("the second section does not list the bans:\n%s", m.render())
	}
	send(m, "left")
	if m.bansShown() {
		t.Fatal("left does not return to the first section")
	}
}

func TestBansListNamesToolJailAddressAndTimes(t *testing.T) {
	h := demoBans(t)
	m, f := bansModel(t, i18n.English, h)
	send(m, "tab", "right")
	if h.reads != 1 || len(f.reqs) != 0 || m.modal != nil {
		t.Fatalf("reads %d, requests %v: the section must read on its own without sudo", h.reads, f.reqs)
	}
	screen := flat(m.render())
	for _, w := range []string{"TOOL", "JAIL OR SCENARIO", "ADDRESS", "fail2ban", "sshd", "192.0.2.7", "recidive", "2001:db8::5", "CrowdSec",
		"crowdsecurity/ssh-bf", "198.51.100.9", "no end", "both run on this host"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the list lacks %q:\n%s", w, screen)
		}
	}
}

func TestBansSectionSaysWhatIsWrongWithATool(t *testing.T) {
	for _, tc := range []struct{ state, want string }{
		{"not-running", "CrowdSec is not running or cannot be read"},
		{"no-read-key", "Qatlas Host has no read key that CrowdSec accepts"},
		{"vault-locked", "The read key for CrowdSec is in the vault of the host service, which is locked"},
		{"not-installed", "CrowdSec is not installed"},
	} {
		h := demoBans(t)
		h.res.Tools[1].State, h.res.Bans = tc.state, h.res.Bans[:1]
		h.res.Skipped, h.res.Truncated = 2, true
		m, _ := bansModel(t, i18n.English, h)
		send(m, "tab", "right")
		screen := flat(m.render())
		for _, w := range []string{tc.want, "2 jails, lines or decisions could not be read", "The list is not complete."} {
			if !strings.Contains(screen, w) {
				t.Errorf("%s: the section lacks %q:\n%s", tc.state, w, screen)
			}
		}
		if strings.Contains(screen, "both run on this host") != (tc.state != "not-installed" && tc.state != "not-running") {
			t.Errorf("%s: wrong note about both tools:\n%s", tc.state, screen)
		}
	}
	h := demoBans(t)
	h.res = control.SoftwareBansResult{Tools: []control.SoftwareBanTool{{Tool: "fail2ban", State: "not-installed"}, {Tool: "crowdsec", State: "not-installed"}}}
	m, _ := bansModel(t, i18n.German, h)
	send(m, "tab", "right")
	if screen := flat(m.render()); !strings.Contains(screen, "Weder fail2ban noch CrowdSec ist installiert") || !strings.Contains(screen, "Gerade ist keine Adresse gesperrt.") {
		t.Errorf("no note for a host without a tool:\n%s", screen)
	}
}

func TestBansSectionSaysWhenTheServiceCannotBeAsked(t *testing.T) {
	h := demoBans(t)
	h.err = client.ErrNotRunning
	m, _ := bansModel(t, i18n.English, h)
	send(m, "tab", "right")
	if screen := flat(m.render()); !strings.Contains(screen, "The host service is not running") {
		t.Fatalf("no message:\n%s", screen)
	}
	h.err = control.NewError(control.CodeNotAdmin, "not an administrator")
	send(m, "R")
	if screen := flat(m.render()); !strings.Contains(screen, "reserved for administrators") {
		t.Fatalf("no message for a person without the right:\n%s", screen)
	}
}

func TestBansLiftAsksWithTheExactCommandForFail2banThenReads(t *testing.T) {
	h := demoBans(t)
	m, f := bansModel(t, i18n.English, h)
	send(m, "tab", "right", "down") // the first row of the list: fail2ban, sshd
	send(m, "u")
	if m.modal == nil || len(f.reqs) != 0 {
		t.Fatalf("no question before sudo:\n%s", m.render())
	}
	screen := flat(m.render())
	for _, w := range []string{"Lift the ban of 192.0.2.7 in the fail2ban jail sshd?", "$ fail2ban-client set sshd unbanip 192.0.2.7"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the question lacks %q:\n%s", w, screen)
		}
	}
	send(m, "y")
	want := []string{"host", "apply", "--confirm", "--output", "json", "--", "fail2ban.unban", "sshd", "192.0.2.7"}
	if !slices.ContainsFunc(f.reqs, func(r HostRequest) bool { return slices.Equal(r.Args, want) }) {
		t.Fatalf("requests %v, want one with %q", f.reqs, want)
	}
	if h.reads < 2 {
		t.Errorf("reads %d: the list was not read again after the change", h.reads)
	}
}

func TestBansLiftOfACrowdSecAddressGivesOnlyTheAddress(t *testing.T) {
	m, f := bansModel(t, i18n.German, demoBans(t))
	send(m, "tab", "right", "down", "down", "down") // fail2ban sshd, recidive, then crowdsec
	send(m, "u")
	if m.modal == nil || !strings.Contains(flat(m.render()), "Jede CrowdSec-Sperre von 198.51.100.9 aufheben?") {
		t.Fatalf("no question for CrowdSec:\n%s", m.render())
	}
	send(m, "y")
	want := []string{"host", "apply", "--confirm", "--output", "json", "--", "crowdsec.unban", "198.51.100.9"}
	if !slices.ContainsFunc(f.reqs, func(r HostRequest) bool { return slices.Equal(r.Args, want) }) {
		t.Fatalf("requests %v, want one with %q", f.reqs, want)
	}
}

func TestBansLiftIsNotOfferedForARangeAndSaysWhy(t *testing.T) {
	m, f := bansModel(t, i18n.English, demoBans(t))
	send(m, "tab", "right", "down", "down", "down", "down") // the range of CrowdSec
	send(m, "u")
	screen := flat(m.render())
	if m.modal != nil || len(f.reqs) != 0 {
		t.Fatalf("a question for a range:\n%s", screen)
	}
	if !strings.Contains(screen, "Qatlas Host lifts single addresses only") || strings.Contains(screen, "lift ban") {
		t.Errorf("the reason is missing or the key is offered:\n%s", screen)
	}
}

func TestBansTextsOfTheToolsAreShownEscapedAndNeverBecomeACommandLine(t *testing.T) {
	h := demoBans(t)
	h.res.Bans = []control.SoftwareBan{{Tool: "fail2ban", Jail: "sshd\x1b[31m; rm -rf /", Address: "192.0.2.7"}}
	m, f := bansModel(t, i18n.English, h)
	send(m, "tab", "right", "down")
	if strings.Contains(m.render(), "\x1b[31m;") {
		t.Errorf("an escape sequence of the jail reached the screen")
	}
	send(m, "u")
	if m.modal != nil || len(f.reqs) != 0 {
		// The registry refuses the jail name; nothing runs.
		send(m, "y")
		for _, r := range f.reqs {
			if len(r.Args) < 8 || r.Args[6] != "fail2ban.unban" {
				t.Errorf("unexpected request %v", r.Args)
			}
		}
	}
}

func TestAssessLeadsFromTheNumberOfBansToTheSection(t *testing.T) {
	h := demoBans(t)
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 40)
	m.hostProps = h
	m.sec.as.src = func(context.Context, Backend) assess.Report { return decodeAssess(t, asBanToolJSON) }
	send(m, "go:security")
	if screen := flat(m.render()); !strings.Contains(screen, "Banned addresses now: 4") || !strings.Contains(screen, "show bans") {
		t.Fatalf("the count or its way is missing:\n%s", screen)
	}
	send(m, "b")
	if m.sec.page != secFirewall || !m.bansShown() || !strings.Contains(flat(m.render()), "192.0.2.7") {
		t.Fatalf("b did not lead to the list of bans:\n%s", m.render())
	}
	if m.focus() != kittui.ZoneRows {
		t.Errorf("focus %v, want the list", m.focus())
	}
}

func TestGoldenSecurityFirewallBans(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m := newTestModel(t, lang, demoBackend(), dim[0], dim[1])
				m.euid = func() int { return 1000 }
				m.hostProps = demoBans(t)
				send(m, "tab:security/firewall", "tab", "right", "down")
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, "security.firewall.bans."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}
