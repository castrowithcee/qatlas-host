package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
)

const profileSSHText = "format: 1\nssh:\n  harden: true\n  port: random\nupdates:\n  automatic: true\n"

// rootDriftModel is the Profiles page of a profile with SSH, which the host service cannot read. sudo qhost profile
// compare answers blocks.
func rootDriftModel(t *testing.T, lang i18n.Lang, blocks string) (*Model, *fakeRoot) {
	t.Helper()
	m, f, _ := profileModel(t, lang, map[profile.Layer]string{profile.LayerBase: profileSSHText})
	m.hostReg = hostchange.Default()
	m.alerts.compare = &fakeCompare{res: control.ProfileCompareResult{Blocks: []control.ProfileDrift{
		drift("ssh", profile.StatusNeedsRoot, "demo"), drift("updates", profile.StatusFits, "fits")}}}
	f.reports = func(argv []string) string {
		if slices.Contains(argv, "compare") {
			return blocks
		}
		return appliedReport(hostchange.ActionSSHPort)
	}
	send(m, "R")
	return m, f
}

func sshBlocks(message, steps string) string {
	return `[{"block":"ssh","layer":"base","status":"differs","message":"` + message + `","steps":[` + steps + `]},` +
		`{"block":"updates","layer":"base","status":"differs","message":"` + profile.UpdatesOn + `","steps":[]}]`
}

func TestProfilesPageComparesWithSudoAndMovesSSHWithItsDeadline(t *testing.T) {
	for _, tt := range []struct {
		lang        i18n.Lang
		before, got []string
		question    []string
	}{
		{i18n.English, []string{"Only root can read this", "compare with sudo"}, []string{"The host differs: SSH port 22 -> 23456.", "the profile wants them off", "match host"},
			[]string{"Move SSH to port 23456?", "Unless you confirm from a new login through port 23456 within 10m", "firewall of your provider", "Compare with sudo again"}},
		{i18n.German, []string{"Das kann nur root lesen", "mit sudo vergleichen"}, []string{"Der Host weicht ab: SSH-Port 22 -> 23456.", "Host angleichen"},
			[]string{"SSH auf Port 23456 umstellen?", "nimmt der Host die Änderung von selbst zurück", "Vergleiche danach erneut mit sudo"}},
	} {
		m, f := rootDriftModel(t, tt.lang, sshBlocks(profile.SSHPortDiffers+"22 -> 23456", `{"action":"ssh.port","args":["23456"]}`))
		contains(t, m, tt.before...)
		if strings.Contains(shown(m), tt.got[len(tt.got)-1]) {
			t.Fatal("a change is offered before the comparison as root")
		}
		send(m, "v")
		if got := askedArgs(f); !strings.HasSuffix(got, "profile compare --output json") {
			t.Fatalf("command %q", got)
		}
		contains(t, m, tt.got...)
		if strings.Contains(shown(m), tt.before[1]) {
			t.Error("the comparison is offered although every building block was read")
		}
		m.askDrift()
		if m.modal == nil {
			t.Fatalf("no question: %s", toldFailure(m))
		}
		lacks(t, "the question", dialogText(m), tt.question...)
		send(m, "y")
		args := strings.Join(f.lastArgs(t), " ")
		if !strings.HasSuffix(args, "--revert-after 10m -- ssh.port 23456") {
			t.Fatalf("arguments %q", args)
		}
		m.modal = nil
		if _, _, ok := m.driftStep(); ok || !m.rootCompareOffered() {
			t.Fatal("the page still offers a step of the comparison before the change")
		}
		contains(t, m, tt.before...)
	}
}

func TestProfilesPageHardensSSHAsTheSecurityPageDoes(t *testing.T) {
	m, f := rootDriftModel(t, i18n.English, sshBlocks(profile.SSHNotHardened, `{"action":"ssh.harden","args":[]}`))
	send(m, "v")
	contains(t, m, "SSH is not hardened")
	send(m, "e", "y")
	if args := strings.Join(f.lastArgs(t), " "); !strings.HasSuffix(args, "--revert-after 10m -- ssh.harden") {
		t.Fatalf("arguments %q", args)
	}
}

func TestProfilesPageOffersNoStepWhileAChangeWaitsForItsConfirmation(t *testing.T) {
	for want, unfinished := range map[string]bool{"waits for its confirmation": false, "did not finish": true} {
		m, f := rootDriftModel(t, i18n.English, sshBlocks(profile.SSHNotHardened, `{"action":"ssh.harden","args":[]}`))
		m.orders = func() ([]roothelper.OpenOrder, error) {
			return []roothelper.OpenOrder{{ID: "demo", Made: m.now(), At: m.now().Add(time.Minute), Unfinished: unfinished}}, nil
		}
		send(m, "v")
		ran := len(f.reqs)
		send(m, "e")
		if m.modal != nil || len(f.reqs) != ran {
			t.Fatalf("a step is asked for beside the change that waits:\n%s", m.render())
		}
		contains(t, m, want)
	}
}

func TestProfilesPageKeepsWhatItShowsWhenTheComparisonAsRootFails(t *testing.T) {
	m, _ := rootDriftModel(t, i18n.English, "")
	send(m, "v")
	if toldFailure(m) == "" || !m.rootCompareOffered() {
		t.Fatalf("no failure, or the comparison is gone: %q", toldFailure(m))
	}
}

func TestProfilesPageAsRootComparesDirectly(t *testing.T) {
	m, f := rootDriftModel(t, i18n.English, "")
	m.euid = func() int { return 0 }
	m.alerts.compareRoot = &fakeCompare{res: control.ProfileCompareResult{Blocks: []control.ProfileDrift{
		drift("ssh", profile.StatusDiffers, profile.SSHNeedsAdmin)}}}
	send(m, "R")
	contains(t, m, "an administrator with a password and an SSH key comes first", "only shows this")
	if strings.Contains(m.render(), "compare with sudo") || len(f.reqs) != 0 {
		t.Fatalf("root is asked for sudo, or a command ran:\n%s", m.render())
	}
}

func TestSSHDifferencesAreNamedInBothLanguages(t *testing.T) {
	all := []string{profile.SSHNotHardened, profile.SSHNeedsAdmin, profile.SSHStaysHardened, profile.SSHPortDiffers + "demo", profile.SSHPortWaits + "demo", profile.SSHPortUnfinished + "2030-01-02T03:04:05Z",
		profile.SSHHardenByHand + "demo", profile.SSHPortByHand + "demo"}
	m, _ := rootDriftModel(t, i18n.German, "")
	for _, text := range all {
		if got := m.sshDrift(text); got == text || !strings.Contains(got, "SSH") {
			t.Errorf("%q is shown as %q", text, got)
		}
	}
}
