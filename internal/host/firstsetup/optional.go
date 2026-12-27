package firstsetup

import (
	"context"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/toolrelease"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// The optional steps come after the required ones. The person may skip each; a step that is done, or that does not
// apply on this host, is not offered.
const (
	StepFirewall   Step = "firewall"
	StepContainers Step = "containers"
	StepRestore    Step = "restore"
	StepUpdates    Step = "updates"
	StepBans       Step = "bans"
	StepAreas      Step = "areas"
)

// Optional lists the optional steps in the order they are offered. The firewall comes after the port, so that
// firewall.enable opens the port SSH listens on then. The restore from a backup comes before the steps that set up
// what it brings back.
var Optional = []Step{StepPort, StepFirewall, StepContainers, StepRestore, StepUpdates, StepBans, StepAreas}

// BanRecipe is the recipe the step for banning addresses installs.
const BanRecipe = "fail2ban"

// Facts is what the optional steps read from the host. The zero value has every optional step done.
type Facts struct {
	// Firewall names the firewall firewall.enable turns on here, ufw or firewalld; empty for none.
	Firewall string
	// Bans says the host has a package manager the ban recipe installs with.
	Bans bool
	// Firewalld says firewalld leads the firewall, as ufw does on Debian and Ubuntu; OtherFirewall names a firewall
	// other than these two (nftables, iptables or plesk).
	Firewalld     bool
	OtherFirewall string
	// ContainersOff says ufw leads and the ports Docker publishes still pass in front of it, where qhost can change that.
	ContainersOff bool
	// Auto is the automatic update setup; Supported is false where qhost knows none for the host.
	Auto pkgmgr.AutoUpdates
	// BanTool names the running tool that bans addresses (fail2ban or crowdsec); empty when none runs.
	BanTool string
	// Backend is the package manager of the host, "apt" or "dnf"; empty when qhost knows none.
	Backend string
	// Recipes is what the host has of each recipe, by name; a recipe that could not be read is missing.
	Recipes map[string]recipe.Detection
	// NoDeploy says no deploy service is set up.
	NoDeploy bool
	// AreasOpen says no purpose area has a choice yet and no deploy service is set up.
	AreasOpen bool
	// RestoreOffer says that nothing of a backup is set up yet, so this server may replace another one.
	RestoreOffer bool
}

// ReadFacts reads the real host except the firewall and the purpose areas, which the command surface reads.
func ReadFacts(ctx context.Context) Facts {
	env := pkgmgr.SystemEnv()
	fw := hostfirewall.SystemEnv()
	be := pkgmgr.Detect(env)
	f := Facts{Firewall: hostfirewall.ToEnable(fw.FS), Bans: be != nil, Backend: pkgmgr.BackendName(env), Recipes: readRecipes(ctx, env)}
	if auto, err := pkgmgr.ReadAuto(ctx, env); err == nil {
		f.Auto = auto
	}
	for _, unit := range []string{"fail2ban", "crowdsec"} {
		if hostfirewall.ServiceActive(ctx, fw, unit) {
			f.BanTool = unit
			break
		}
	}
	return f
}

// Leads says that a firewall qhost opens and closes ports in leads the host.
func (s State) Leads() bool { return s.UFW || s.Firewalld }

// readRecipes detects every recipe of the build. Without the state file of the recipes it finds none, so that nothing
// is taken for a tool of somebody else.
func readRecipes(ctx context.Context, env pkgmgr.Env) map[string]recipe.Detection {
	st, err := recipe.ReadState()
	if err != nil {
		return nil
	}
	out, _ := DetectRecipes(ctx, env, st)
	return out
}

// DetectRecipes is what the host has of each recipe of the build, by name. A recipe that cannot be read is missing from
// the result, and the first such failure is returned with it.
func DetectRecipes(ctx context.Context, env pkgmgr.Env, st recipe.State) (map[string]recipe.Detection, error) {
	var failed error
	out := map[string]recipe.Detection{}
	reg := recipes.Default().For(pkgmgr.BackendName(env))
	for _, name := range reg.Names() {
		rec, _ := reg.Get(name)
		d, err := recipe.Detect(ctx, packages{env}, rec, st)
		if err == nil {
			out[name] = d
		} else if failed == nil {
			failed = err
		}
	}
	return out, failed
}

// packages reads the installed packages and releases for the detection of the recipes.
type packages struct{ env pkgmgr.Env }

func (p packages) Installed(ctx context.Context, names []string) (map[string]string, error) {
	return pkgmgr.Installed(ctx, p.env, names)
}

func (p packages) Release(ctx context.Context, rel recipe.Release, user string) (recipe.ReleaseFound, error) {
	return toolrelease.Find(ctx, p.env.FS, rel, user), nil
}

func (s State) doneOptional(step Step) bool {
	switch step {
	case StepFirewall:
		return s.Leads() || s.OtherFirewall != "" || s.Firewall == ""
	case StepContainers:
		return !(s.UFW && s.ContainersOff)
	case StepRestore:
		return !s.RestoreOffer
	case StepUpdates:
		return !s.Auto.Supported || s.Auto.Active
	case StepBans:
		return s.BanTool != "" || !s.Bans
	case StepAreas:
		return !s.AreasOpen
	}
	return false
}

// NextOptional is the first optional step that is open and not skipped.
func (s State) NextOptional(skipped map[Step]bool) (Step, bool) {
	for _, st := range Optional {
		if !s.Done(st) && !skipped[st] {
			return st, true
		}
	}
	return "", false
}

// Open are the optional steps that are not done, skipped or not.
func (s State) Open() []Step {
	return slices.DeleteFunc(slices.Clone(Optional), s.Done)
}

// OptionalActions are the root actions of an optional step; the steps for the port, the updates and the areas
// need input and have none here.
func (s State) OptionalActions(step Step) []Action {
	switch step {
	case StepFirewall:
		return []Action{{Step: step, ID: hostchange.ActionFirewallEnable}}
	case StepContainers:
		return []Action{{Step: step, ID: hostchange.ActionFirewallContainers}}
	case StepBans:
		return []Action{{Step: step, ID: hostchange.ActionRecipeInstall, Args: []string{BanRecipe}}}
	}
	return nil
}

// AutoAction sets up the automatic updates as recommended: security updates only and no restart, at the place of the
// updates in the schedule.
func (s State) AutoAction(days []string, start int, zone string) Action {
	req := hostchange.AutoSetupRequest{Select: pkgmgr.SelectSecurity, Days: days, Start: start, Zone: zone, Install: !s.Auto.Installed}
	return Action{Step: StepUpdates, ID: hostchange.ActionUpdatesAutoSetup, Args: hostchange.AutoSetupArgs(req)}
}

// firewallTrial is the journal ID of the firewall.enable in entries that waits for its confirmation or deadline.
func firewallTrial(entries []hostchange.Entry) string {
	i := slices.IndexFunc(entries, func(e hostchange.Entry) bool { return e.Action == hostchange.ActionFirewallEnable && e.RevertOpen() })
	if i < 0 {
		return ""
	}
	return entries[i].ID
}

// takenBackAt is when the host takes back the change of the action that does not stand; zero when there is none.
func takenBackAt(entries []hostchange.Entry, action string) time.Time {
	i := slices.IndexFunc(entries, func(e hostchange.Entry) bool { return e.Action == action && e.OpenHalfMade() })
	if i < 0 {
		return time.Time{}
	}
	return entries[i].RevertAt
}
