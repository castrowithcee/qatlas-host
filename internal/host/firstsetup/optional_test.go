package firstsetup

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// basics is a host on which every optional step is open.
func basics() State {
	return State{Port: PortDefault, Facts: Facts{Firewall: "ufw", Bans: true, AreasOpen: true,
		Auto: pkgmgr.AutoUpdates{Supported: true, Backend: "apt", Package: "unattended-upgrades"}}}
}

func TestOptionalStepsComeInOrderAndSkippedOnesStayOpen(t *testing.T) {
	s := basics()
	skipped := map[Step]bool{}
	var got []Step
	for {
		step, ok := s.NextOptional(skipped)
		if !ok {
			break
		}
		got = append(got, step)
		skipped[step] = true
	}
	if want := []Step{StepPort, StepFirewall, StepUpdates, StepBans, StepAreas}; !slices.Equal(got, want) {
		t.Fatalf("offered %v, want %v", got, want)
	}
	if open := s.Open(); !slices.Equal(open, got) {
		t.Fatalf("open after skipping everything: %v, want %v", open, got)
	}
}

func TestOptionalStepsThatAreDoneOrNotNeededAreNotOffered(t *testing.T) {
	zero := State{}
	if _, ok := zero.NextOptional(nil); !ok || len(zero.Open()) != 1 || zero.Open()[0] != StepPort {
		t.Fatalf("a state without facts has only the port open: %v", zero.Open())
	}
	s := basics()
	s.Port, s.UFW, s.BanTool, s.Auto.Active, s.AreasOpen = PortMoved, true, "crowdsec", true, false
	if got := s.Open(); len(got) != 0 {
		t.Fatalf("a set up host has %v open", got)
	}
	s = basics()
	s.OtherFirewall = "nftables"
	s.Firewall = ""
	if !s.Done(StepFirewall) || s.Done(StepBans) {
		t.Error("a host of the RHEL family is offered the firewall ufw or not the recipe that bans addresses")
	}
	s.Bans = false
	if !s.Done(StepBans) {
		t.Error("a host without a known package manager is offered the recipe that bans addresses")
	}
}

func TestContainersFollowOnlyWhereUFWLeadsAndDockerPassesIt(t *testing.T) {
	s := basics()
	s.ContainersOff = true
	if !s.Done(StepContainers) {
		t.Error("the firewall for containers is offered without ufw")
	}
	s.UFW = true
	if s.Done(StepContainers) {
		t.Error("the firewall for containers is not offered with ufw on and Docker in front of it")
	}
	if next, _ := s.NextOptional(map[Step]bool{StepPort: true}); next != StepContainers {
		t.Errorf("next %q, want the containers right after the firewall", next)
	}
}

func TestOptionalActionsAreTheRecommendedOnes(t *testing.T) {
	s := basics()
	for step, want := range map[Step]string{StepFirewall: hostchange.ActionFirewallEnable, StepContainers: hostchange.ActionFirewallContainers,
		StepBans: hostchange.ActionRecipeInstall} {
		if acts := s.OptionalActions(step); len(acts) != 1 || acts[0].ID != want || acts[0].Step != step {
			t.Errorf("%s: %+v", step, acts)
		}
	}
	if acts := s.OptionalActions(StepBans); acts[0].Args[0] != BanRecipe {
		t.Errorf("recipe %v", acts[0].Args)
	}
	for _, step := range []Step{StepPort, StepUpdates, StepAreas} {
		if acts := s.OptionalActions(step); len(acts) != 0 {
			t.Errorf("%s has root actions without input: %+v", step, acts)
		}
	}
	a := s.AutoAction([]string{"mon", "tue"}, 5*60, "UTC")
	if want := []string{"security", "no-reboot", "mon,tue", "05:00", "UTC", "install"}; a.ID != hostchange.ActionUpdatesAutoSetup || !slices.Equal(a.Args, want) {
		t.Errorf("auto action %+v, want args %v", a, want)
	}
	s.Auto.Installed = true
	if a := s.AutoAction([]string{"mon"}, 0, "UTC"); slices.Contains(a.Args, "install") {
		t.Errorf("the package is installed already: %v", a.Args)
	}
}

func TestFirewallTrialIsTheOpenFirewallEnable(t *testing.T) {
	open := hostchange.Entry{ID: "demo-fw", Action: hostchange.ActionFirewallEnable, Result: hostchange.ResultApplied}
	open.RevertAt = time.Now()
	closed := open
	closed.ID, closed.UndoneBy = "demo-old", "x"
	if got := firewallTrial([]hostchange.Entry{closed, open}); got != "demo-fw" {
		t.Errorf("trial %q", got)
	}
	if got := firewallTrial([]hostchange.Entry{closed}); got != "" {
		t.Errorf("an undone change waits: %q", got)
	}
}

func TestDetectReadsTheFactsAndTheWaitingFirewall(t *testing.T) {
	w := newWorld(t)
	w.entries = []hostchange.Entry{{ID: "demo-fw", Action: hostchange.ActionFirewallEnable, Result: hostchange.ResultApplied, RevertAt: time.Now()}}
	h := w.host()
	h.Facts = func(context.Context) Facts { return Facts{Firewall: "ufw", BanTool: "fail2ban"} }
	s, err := h.Detect(context.Background())
	if err != nil || s.FirewallTrial != "demo-fw" || s.Firewall != "ufw" || s.BanTool != "fail2ban" {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestDetectSaysWhenAChangeThatDoesNotStandIsTakenBack(t *testing.T) {
	at := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, action := range []string{hostchange.ActionSSHPort, hostchange.ActionFirewallEnable} {
		stands := hostchange.Entry{ID: "demo", Action: action, Result: hostchange.ResultApplied, RevertAt: at}
		cut, notRestored := stands, stands
		cut.Result = hostchange.ResultPending
		notRestored.Result, notRestored.NotRestored = hostchange.ResultFailed, true
		for name, c := range map[string]struct {
			e    hostchange.Entry
			want time.Time
		}{"stands": {stands, time.Time{}}, "cut off": {cut, at}, "not restored": {notRestored, at}} {
			w := newWorld(t)
			w.entries = []hostchange.Entry{c.e}
			s, err := w.host().Detect(context.Background())
			got := s.PortUnfinished
			if action == hostchange.ActionFirewallEnable {
				got = s.FirewallUnfinished
			}
			if err != nil || !got.Equal(c.want) {
				t.Errorf("%s %s: %v %v", action, name, got, err)
			}
		}
	}
}
