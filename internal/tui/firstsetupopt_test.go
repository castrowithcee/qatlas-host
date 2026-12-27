package tui

import (
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	hostareas "github.com/castrowithcee/qatlas-host/internal/areas"
	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// openBasics is a secured host on which every optional step is open: apt, no firewall, automatic updates that qhost
// can set up, no tool that bans addresses and no choice of the purpose areas.
func openBasics(st firstsetup.State) firstsetup.State {
	st.Facts = firstsetup.Facts{Firewall: "ufw", Bans: true, AreasOpen: true,
		Auto: pkgmgr.AutoUpdates{Supported: true, Backend: "apt", Package: "unattended-upgrades"}}
	return st
}

func TestFirewallDeadlineIsTheOneTheActionTakes(t *testing.T) {
	if d, err := time.ParseDuration(sshRevertAfter); err != nil || d != hostchange.FirewallEnableRevertAfter {
		t.Fatalf("the question names %q, the action takes %s", sshRevertAfter, hostchange.FirewallEnableRevertAfter)
	}
}

func TestFirstSetupOffersTheOptionalStepsInOrderAndLetsEachBeSkipped(t *testing.T) {
	h := &fakeSetup{st: openBasics(securedHost(22))}
	m, f := setupModel(t, i18n.English, wideWidth, 40, 1001, h)
	for _, step := range []struct{ shown, key string }{
		{"Optional: move SSH from port 22", "change port"}, {"Turn on the firewall ufw.", "turn on firewall"},
		{"Install security updates automatically", "set up updates"}, {"Install fail2ban.", "install fail2ban"},
		{"Choose the parts of Qatlas Host", "choose parts"},
	} {
		lacks(t, "step", flat(m.render()), step.shown, step.key, "skip")
		send(m, "s")
	}
	screen := flat(m.render())
	lacks(t, "list", screen, "The first setup is done", "Still open:", "SSH port: Security > SSH", "Firewall: Security > Firewall",
		"Automatic security updates: Host > Updates", "recipe fail2ban", "Settings > Areas", "regular backups", "Network > VPN",
		"Firewall: skipped", "Parts of Qatlas Host: skipped")
	if m.fsKey() != "" || m.fsSkippable() || len(f.reqs) != 0 {
		t.Fatalf("the list offers a step or skipping changed the host: %q", applyActions(f))
	}
}

func TestFirstSetupShowsWhatIsDoneAndOffersNothingOnASetUpHost(t *testing.T) {
	st := openBasics(securedHost(24680))
	st.UFW, st.BanTool, st.AreasOpen, st.Auto.Active = true, "fail2ban", false, true
	m, f := setupModel(t, i18n.English, wideWidth, 40, 1001, &fakeSetup{st: st})
	lacks(t, "page", flat(m.render()), "Firewall: on (ufw)", "Automatic security updates: switched on", "Blocking of failed logins: fail2ban",
		"Parts of Qatlas Host: chosen", "Nothing is left to change", "regular backups")
	if m.fsKey() != "" || m.fsSkippable() || len(f.reqs) != 0 {
		t.Fatal("a set up host offers a step")
	}
}

func TestFirstSetupDoesNotTakeOverAnotherFirewall(t *testing.T) {
	st := openBasics(securedHost(24680))
	st.OtherFirewall = "nftables"
	m, _ := setupModel(t, i18n.English, wideWidth, 40, 1001, &fakeSetup{st: st})
	lacks(t, "page", flat(m.render()), "Firewall: nftables leads, see Security > Firewall")
	fsHasNot(t, "page", flat(m.render()), "Turn on the firewall ufw.")
	if p, _ := m.fsNext(); p != setupOffer || m.fsOffered() != firstsetup.StepUpdates {
		t.Fatalf("phase %v, offered %q", p, m.fsOffered())
	}
}

func TestFirstSetupTurnsTheFirewallOnAndConfirmsItFromANewLogin(t *testing.T) {
	h := &fakeSetup{st: openBasics(securedHost(24680)), login: 24680}
	m, f := setupModel(t, i18n.English, wideWidth, 40, 1001, h)
	send(m, "enter")
	lacks(t, "question", flat(m.render()), "Turn on the firewall ufw?", "ufw --force enable", "SSH on port 24680 is", "within 10m")
	h.st.UFW, h.st.FirewallTrial = true, "demo-fw"
	send(m, "y")
	if got := applyActions(f); !slices.Equal(got, []string{"firewall.enable"}) {
		t.Fatalf("ran %q", got)
	}
	if args := f.reqs[len(f.reqs)-1].Args; !slices.Contains(args, "--revert-after") || !slices.Contains(args, sshRevertAfter) {
		t.Errorf("the firewall runs without its deadline: %q", args)
	}
	lacks(t, "result", flat(m.render()), "within 10m")
	send(m, "esc")
	lacks(t, "page", flat(m.render()), "The firewall is on and SSH stays open on port 24680", "confirm firewall")
	send(m, "enter")
	lacks(t, "question", flat(m.render()), "Confirm the firewall?", "qhost host confirm demo-fw")
	h.st.FirewallTrial = ""
	send(m, "y")
	if got := f.reqs[len(f.reqs)-1].Args; !slices.Equal(got, []string{"host", "confirm", "demo-fw"}) {
		t.Fatalf("confirmed with %q", got)
	}
	send(m, "esc")
	lacks(t, "page", flat(m.render()), "Firewall: on (ufw)")
}

func TestFirstSetupTakesARefusedFirewallForContainersAsNotNeeded(t *testing.T) {
	st := openBasics(securedHost(24680))
	st.UFW, st.ContainersOff, st.Auto.Active, st.BanTool, st.AreasOpen = true, true, true, "fail2ban", false
	h := &fakeSetup{st: st}
	m, f := setupModel(t, i18n.English, wideWidth, 40, 1001, h)
	f.reports = func(argv []string) string {
		return `{"journal_id":"","action":"firewall.containers","sentence":"x","commands":[],"result":"refused","check":"","check_error":"",` +
			`"restored":false,"reversible":true,"error":"Docker does not run as a service of the system","warning":""}`
	}
	lacks(t, "page", flat(m.render()), "Docker opens the ports of containers past the firewall", "Firewall for containers: open")
	send(m, "enter")
	lacks(t, "question", flat(m.render()), "Let ufw decide for the ports of containers too?")
	send(m, "y", "esc")
	if got := applyActions(f); !slices.Equal(got, []string{"firewall.containers"}) {
		t.Fatalf("ran %q", got)
	}
	if m.fsOffered() == firstsetup.StepContainers {
		t.Error("a refused step is offered again")
	}
}

func TestFirstSetupSetsUpUpdatesAndFail2banWithTheRecommendation(t *testing.T) {
	st := openBasics(securedHost(24680))
	st.UFW = true
	h := &fakeSetup{st: st}
	m, f := setupModel(t, i18n.English, wideWidth, 40, 1001, h)
	lacks(t, "page", flat(m.render()), "Install security updates automatically, without restarting the host.")
	send(m, "enter")
	lacks(t, "question", flat(m.render()), "security updates only", "unattended-upgrades")
	h.st.Auto.Active = true
	send(m, "y", "esc")
	got := applyActions(f)
	if len(got) != 1 || !hasPrefixWords(got[0], "updates.auto-setup security no-reboot") || !slices.Contains(f.reqs[0].Args, "install") {
		t.Fatalf("ran %q", got)
	}
	lacks(t, "page", flat(m.render()), "Install fail2ban.", "failed SSH logins within")
	send(m, "enter")
	lacks(t, "question", flat(m.render()), "Install fail2ban?", "fail2ban blocks an address for")
	send(m, "y", "esc")
	if got := applyActions(f); !slices.Equal(got[1:], []string{"recipe.install fail2ban"}) {
		t.Fatalf("ran %q", got)
	}
}

func hasPrefixWords(s, prefix string) bool { return len(s) >= len(prefix) && s[:len(prefix)] == prefix }

func TestFirstSetupWithoutAScheduleOffersNoUpdatesButSkipping(t *testing.T) {
	st := openBasics(securedHost(24680))
	st.UFW = true
	m, f := setupModel(t, i18n.English, wideWidth, 40, 1001, &fakeSetup{st: st})
	m.sec.setup.sched = ScheduleInfo{Problem: "the service is not running"}
	lacks(t, "page", flat(m.render()), "The schedule cannot be read (the service is not running)", "Host > Updates")
	if m.fsKey() != "" || !m.fsSkippable() {
		t.Error("the step offers a key without a schedule or cannot be skipped")
	}
	send(m, "enter")
	if m.modal != nil || len(f.reqs) != 0 {
		t.Fatal("enter asked without a schedule")
	}
}

func TestFirstSetupSwitchesThePurposeAreasChosen(t *testing.T) {
	st := openBasics(securedHost(24680))
	st.UFW, st.BanTool, st.Auto.Active = true, "fail2ban", true
	h := &fakeSetup{st: st}
	m, f := setupModel(t, i18n.English, wideWidth, 40, 1001, h)
	send(m, "enter")
	if m.set.form == nil || m.set.form.kind != formFsAreas {
		t.Fatalf("no form:\n%s", m.render())
	}
	m.submitFsAreas(m.set.form, map[kittui.FieldID]kittui.FormValue{fieldFsAreas: {Selected: []kittui.ChoiceID{hostareas.Control}}})
	lacks(t, "question", flat(m.render()), "Change the parts of Qatlas Host?", "Show Control", "No service is stopped")
	h.st.AreasOpen = false
	send(m, "y")
	if want := []fsAreaChange{{hostareas.Control, true}}; !slices.Equal(h.areaSet, want) {
		t.Fatalf("wrote %v, want %v", h.areaSet, want)
	}
	if len(f.reqs) != 0 {
		t.Error("the areas ran as a root action")
	}
	lacks(t, "page", flat(m.render()), "Parts of Qatlas Host: chosen")
}

func TestFirstSetupKeepsAreasUntouchedWhenNothingChanges(t *testing.T) {
	st := openBasics(securedHost(24680))
	st.UFW, st.BanTool, st.Auto.Active = true, "fail2ban", true
	h := &fakeSetup{st: st}
	m, _ := setupModel(t, i18n.English, wideWidth, 40, 1001, h)
	send(m, "enter")
	m.submitFsAreas(m.set.form, map[kittui.FieldID]kittui.FormValue{fieldFsAreas: {}})
	if m.modal != nil || len(h.areaSet) != 0 || m.fsOffered() == firstsetup.StepAreas {
		t.Fatal("an unchanged choice asked or wrote, or the step stays")
	}
}

func TestFirstSetupDoesNotOfferToConfirmAChangeThatDoesNotStand(t *testing.T) {
	for name, port := range map[string]bool{"port": true, "firewall": false} {
		h := &fakeSetup{st: securedHost(22, 24680), login: 24680}
		h.st.Port, h.st.NewPort, h.st.OldPort, h.st.TrialID, h.st.UFW = firstsetup.PortTrial, 24680, 22, "demo-trial", true
		if port {
			h.st.PortUnfinished = testNow.Add(4 * time.Minute)
		} else {
			h.st = openBasics(securedHost(24680))
			h.st.UFW, h.st.FirewallTrial, h.st.FirewallUnfinished = true, "demo-fw", testNow.Add(4*time.Minute)
		}
		m, f := setupModel(t, i18n.English, wideWidth, 40, 1001, h)
		s := flat(m.render())
		lacks(t, name, s, "The host takes it back at", "Host > Changes")
		fsHasNot(t, name, s, "host confirm", "confirm firewall", "confirm port change", "waits for confirmation")
		send(m, "enter")
		if m.modal != nil || len(f.reqs) != 0 {
			t.Errorf("%s: modal %v, requests %v", name, m.modal, f.reqs)
		}
	}
}
