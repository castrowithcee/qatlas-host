package tui

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/security/assess"
)

// asLocalJSON is an invented report of a run without root: SSH could not be checked, so it holds no finding for it.
const asLocalJSON = `{"checked_at":"2026-01-02T10:00:00Z","checked_with_root":false,"score":84,"open":{"critical":0,"important":2,"note":1},
"findings":[
{"id":"updates.reboot","check":"security-updates","subject":"restart needed","urgency":"important","why":"Updates that are installed already protect you only after a restart.","fix":{"action":"host.reboot","args":[]}},
{"id":"bans.none","check":"ban-tool","subject":"nothing bans attackers","urgency":"important","why":"Without a ban tool a bot can try without end.","fix":{"action":"recipe.install","args":["fail2ban"]}},
{"id":"port-reason:tcp/8080","check":"port-reasons","subject":"port tcp/8080","urgency":"note","why":"Nobody wrote down why this port is open.","fix":{"action":"firewall.reason-set","args":["8080","tcp"],"input":"reason"}}],
"accepted":[],"unmatched":[],"checks":[{"id":"ssh","state":"needs-root","note":"the settings of the SSH server can be read only as root"},{"id":"firewall","state":"ok"}],"notes":["run 'sudo qhost security assess' to check what only root can read"]}`

// asRootJSON is the same invented host read with root: a critical finding for SSH, one finding accepted, and one
// acceptance that no finding matches any more.
const asRootJSON = `{"checked_at":"2026-01-02T10:05:00Z","checked_with_root":true,"score":50,"open":{"critical":1,"important":1,"note":0},
"findings":[
{"id":"ssh.password","check":"ssh","subject":"SSH login with a password","urgency":"critical","why":"Anyone on the internet can try passwords.","fix":{"action":"ssh.harden","args":[]}},
{"id":"updates.reboot","check":"security-updates","subject":"restart needed","urgency":"important","why":"Updates that are installed already protect you only after a restart.","fix":{"action":"host.reboot","args":[]}}],
"accepted":[{"id":"bans.none","check":"ban-tool","subject":"nothing bans attackers","urgency":"important","why":"Without a ban tool a bot can try without end.","accepted":{"reason":"demo host sits behind a VPN","time":"2026-01-01T09:00:00Z"}}],
"unmatched":[{"id":"admin:demo-gone","reason":"left the team","time":"2025-12-01T09:00:00Z"}],
"checks":[{"id":"ssh","state":"findings"},{"id":"firewall","state":"ok"}],"notes":[]}`

func decodeAssess(t *testing.T, s string) assess.Report {
	t.Helper()
	var r assess.Report
	if err := json.Unmarshal([]byte(s), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// assessModel opens the page. local is what the process reads on its own, sudo what the command prints with root.
func assessModel(t *testing.T, lang i18n.Lang, euid int, local, sudo string) (*Model, *fakeRoot, *int) {
	t.Helper()
	m := newTestModel(t, lang, demoBackend(), wideWidth, 40)
	m.euid = func() int { return euid }
	f := &fakeRoot{report: sudo, root: euid == 0}
	f.reports = func(argv []string) string {
		if slices.Contains(argv, "assess") {
			return sudo
		}
		return appliedReport(hostchange.ActionSSHHarden)
	}
	m.root = f.hook()
	reads := new(int)
	m.sec.as.src = func(context.Context, Backend) assess.Report { *reads++; return decodeAssess(t, local) }
	send(m, "go:security")
	return m, f, reads
}

func TestAssessPageShowsScoreAndListTogetherAndSaysWhatNeedsRoot(t *testing.T) {
	m, f, reads := assessModel(t, i18n.English, 1000, asLocalJSON, asRootJSON)
	if *reads != 1 || len(f.reqs) != 0 || m.modal != nil {
		t.Fatalf("reads %d, requests %v, modal %v: the page must read on its own without sudo", *reads, f.reqs, m.modal)
	}
	screen := flat(m.render())
	for _, w := range []string{"score 84 of 100", "Open: 0 critical, 2 important, 1 notes", "without root", "SSH (needs root)", "Important", "restart needed",
		"nothing bans attackers", "Notes", "port tcp/8080", "runs them with sudo", "reload (R)", "fix it", "accept"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the page lacks %q:\n%s", w, screen)
		}
	}
	if i, j := strings.Index(screen, "Important"), strings.Index(screen, "Notes"); i < 0 || j < i {
		t.Errorf("the notes stand before the important findings:\n%s", screen)
	}
}

func TestAssessReadsWithRootAfterTheQuestionAndShowsAcceptedApart(t *testing.T) {
	m, f, _ := assessModel(t, i18n.English, 1000, asLocalJSON, asRootJSON)
	send(m, "R")
	if m.modal == nil || !strings.Contains(flat(m.render()), "$ sudo qhost security assess --output json") || len(f.reqs) != 0 {
		t.Fatalf("no question with the exact command:\n%s", m.render())
	}
	send(m, "y")
	screen := flat(m.render())
	for _, w := range []string{"score 50 of 100", "with root", "Critical", "SSH login with a password", "Accepted", "demo host sits behind a VPN", "administrator demo-gone"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the page lacks %q:\n%s", w, screen)
		}
	}
	if strings.Contains(screen, "needs root") {
		t.Errorf("the page still says a check needs root:\n%s", screen)
	}
}

func TestAssessFixAsksWithTheExactCommandAndReadsAgain(t *testing.T) {
	m, f, _ := assessModel(t, i18n.English, 0, asRootJSON, asRootJSON)
	send(m, "F")
	screen := flat(m.render())
	for _, w := range []string{"Fix this finding: SSH login with a password?", "Anyone on the internet can try passwords against your SSH login", "sshd -t"} {
		if !strings.Contains(screen, w) {
			t.Fatalf("the question lacks %q:\n%s", w, screen)
		}
	}
	send(m, "y")
	want := []string{"host", "apply", "--confirm", "--output", "json", "--", hostchange.ActionSSHHarden}
	if !slices.ContainsFunc(f.reqs, func(r HostRequest) bool { return slices.Equal(r.Args, want) }) {
		t.Fatalf("requests %v, want one with %q", f.reqs, want)
	}
}

func TestAssessAcceptNeedsAReasonAndAsksWithTheCommand(t *testing.T) {
	m, f, _ := assessModel(t, i18n.English, 0, asRootJSON, asRootJSON)
	send(m, seq(keys("y"), keys("ctrl+s"))...)
	if s := shown(m); m.modal != nil || !strings.Contains(s, "a reason is required") {
		t.Fatalf("an empty reason was not refused at the field:\n%s", s)
	}
	send(m, seq(typed("demo host sits behind a VPN"), keys("ctrl+s"))...)
	s := shown(m)
	for _, w := range []string{"Accept the finding SSH login with a password? Reason: demo host sits behind a VPN", "/etc/qhost/security.json"} {
		if m.modal == nil || !strings.Contains(s, w) {
			t.Fatalf("question lacks %q:\n%s", w, s)
		}
	}
	send(m, "y")
	if !askedApply(f, hostchange.ActionSecurityAccept) {
		t.Fatalf("no apply request: %v", f.reqs)
	}
}

func TestAssessFixWithAReasonOpensTheFormFirst(t *testing.T) {
	m, f, _ := assessModel(t, i18n.English, 0, asLocalJSON, asLocalJSON)
	// the cursor starts on the first finding, and the group rows of the list are rows too
	send(m, seq(keys("down", "down", "down"), keys("F"))...)
	if m.set.form == nil {
		t.Fatalf("no form:\n%s", m.render())
	}
	send(m, seq(typed("demo blog"), keys("ctrl+s"))...)
	if s := flat(m.render()); m.modal == nil || !strings.Contains(s, "Reason to save: demo blog") {
		t.Fatalf("no question with the reason:\n%s", s)
	}
	send(m, "y")
	if !slices.ContainsFunc(f.reqs, func(r HostRequest) bool {
		return slices.Contains(r.Args, "8080") && slices.Contains(r.Args, "demo blog")
	}) {
		t.Fatalf("no apply request with the port and the reason: %v", f.reqs)
	}
}

func TestAssessWithdrawAsksAndAcceptedRowsOfferNoFix(t *testing.T) {
	m, f, _ := assessModel(t, i18n.English, 0, asRootJSON, asRootJSON)
	send(m, "down", "down", "down", "down")
	s := flat(m.render())
	if !strings.Contains(s, "withdraw") || strings.Contains(s, "fix it") {
		t.Fatalf("the accepted row offers a fix or no withdrawal:\n%s", s)
	}
	send(m, "d")
	if s := flat(m.render()); m.modal == nil || !strings.Contains(s, "Withdraw the acceptance of nothing bans attackers?") {
		t.Fatalf("no question:\n%s", s)
	}
	send(m, "y")
	if !askedApply(f, hostchange.ActionSecurityUnaccept) {
		t.Fatalf("no apply request: %v", f.reqs)
	}
}

func TestAssessPageAnswersGermanAndShowsTheOverview(t *testing.T) {
	m, _, _ := assessModel(t, i18n.German, 1000, asLocalJSON, asRootJSON)
	screen := flat(m.render())
	for _, w := range []string{"Punktzahl 84 von 100", "Offen: 0 kritisch, 2 wichtig, 1 Hinweise", "ohne root", "SSH (braucht root)", "Neustart nötig", "beheben"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the page lacks %q:\n%s", w, screen)
		}
	}
	m, _, _ = assessModel(t, i18n.English, 1000, asLocalJSON, asRootJSON)
	send(m, "go:overview")
	screen = flat(m.render())
	for _, w := range []string{"Security", "Critical findings", "Important findings", "Checks that need root did not run"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the overview lacks %q:\n%s", w, screen)
		}
	}
}

func TestAssessHintsNameTheKeyThatReadsAgain(t *testing.T) {
	const withoutRoot = `{"checked_at":"2026-01-02T10:00:00Z","checked_with_root":false,"score":100,"checks":[{"id":"firewall","state":"ok"}]}`
	for _, tc := range []struct {
		lang             i18n.Lang
		notRead, asAdmin string
	}{
		{i18n.English, "Press R to check the host.", "Press R to run them with sudo"},
		{i18n.German, "Drücke R, um den Host zu prüfen.", "R führt sie nach deiner Bestätigung mit sudo aus"},
	} {
		m, _, _ := assessModel(t, tc.lang, 1000, withoutRoot, asRootJSON)
		if screen := flat(m.render()); !strings.Contains(screen, tc.asAdmin) {
			t.Errorf("the page lacks %q:\n%s", tc.asAdmin, screen)
		}
		m.sec.as.read = false
		if screen := flat(m.render()); !strings.Contains(screen, tc.notRead) {
			t.Errorf("the page lacks %q:\n%s", tc.notRead, screen)
		}
	}
}

func TestGoldenSecurityAssess(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m := newTestModel(t, lang, demoBackend(), dim[0], dim[1])
				m.euid = func() int { return 1000 }
				m.sec.as.src = func(context.Context, Backend) assess.Report { return decodeAssess(t, asRootJSON) }
				send(m, "go:security")
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, "security.assess."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

type fakeBans struct {
	*fakeHostProposals
	n   int
	err error
}

func (f *fakeBans) BanCount(context.Context) (int, error) { return f.n, f.err }

const asBanToolJSON = `{"checked_at":"2026-01-02T10:00:00Z","checked_with_root":true,"score":100,"open":{"critical":0,"important":0,"note":0},
"findings":[],"accepted":[],"unmatched":[],"checks":[{"id":"ban-tool","state":"ok"}],"notes":[]}`

func TestAssessPageShowsTheNumberOfBansOrSaysItCouldNotBeRead(t *testing.T) {
	for _, tc := range []struct {
		lang i18n.Lang
		fake *fakeBans
		want string
	}{
		{i18n.English, &fakeBans{n: 3}, "Banned addresses now: 3"},
		{i18n.German, &fakeBans{n: 3}, "Jetzt gesperrte Adressen: 3"},
		{i18n.English, &fakeBans{err: errors.New("no service")}, "could not be read: the host service did not answer"},
		{i18n.German, &fakeBans{err: errors.New("no service")}, "konnte nicht gelesen werden"},
	} {
		tc.fake.fakeHostProposals = demoHostProposals(t)
		m := newTestModel(t, tc.lang, demoBackend(), wideWidth, 40)
		m.hostProps = tc.fake
		m.sec.as.src = func(context.Context, Backend) assess.Report { return decodeAssess(t, asBanToolJSON) }
		send(m, "go:security")
		if screen := flat(m.render()); !strings.Contains(screen, tc.want) {
			t.Errorf("the page lacks %q:\n%s", tc.want, screen)
		}
	}
	// With no ban tool running the page names no count.
	m, _, _ := assessModel(t, i18n.English, 1000, asLocalJSON, asRootJSON)
	if screen := flat(m.render()); strings.Contains(screen, "Banned addresses") {
		t.Errorf("a count without a tool:\n%s", screen)
	}
}
