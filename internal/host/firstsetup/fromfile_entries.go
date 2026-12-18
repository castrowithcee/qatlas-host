package firstsetup

import (
	"fmt"
	"slices"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// Where to catch up a step in qhost. The required steps have none: the setup asks for them again.
const (
	wayPort       = "Security > SSH"
	wayFirewall   = "Security > Firewall"
	wayUpdates    = "Host > Updates"
	wayRecipes    = "Software > Recipes, recipe fail2ban"
	wayAllRecipes = "Software > Recipes"
	wayAreas      = "Platform > Areas, or sudo qhost area on|off <area>"
)

var stepWays = map[Step]string{StepPort: wayPort, StepFirewall: wayFirewall, StepContainers: wayFirewall,
	StepUpdates: wayUpdates, StepBans: wayRecipes, StepAreas: wayAreas}

// stepEntries names the entry of the file that settles a step.
var stepEntries = map[Step]string{StepAdmin: "admin", StepHarden: "ssh", StepRoot: "ssh", StepPort: "ssh",
	StepFirewall: "firewall", StepContainers: "firewall", StepUpdates: "updates", StepBans: "recipes", StepAreas: "areas"}

func (b *fileBuilder) openEntry(entry, reason, way string) {
	b.plan.Open = append(b.plan.Open, OpenPoint{Entry: entry, Reason: reason, Way: way})
}

func (b *fileBuilder) admin() {
	a := b.v.Admin
	if a == nil {
		return
	}
	b.plan.HasPassword = len(a.Password) > 0
	if b.s.Done(StepAdmin) {
		b.declare("admin", StepAdmin)
		return
	}
	pw := a.Password
	if len(pw) == 0 {
		pw = b.in.Password
	}
	exists := slices.ContainsFunc(b.s.Users, func(u hostadmin.User) bool { return u.Name == a.User })
	if !exists && len(pw) == 0 {
		b.plan.NeedPassword, b.adminOK = true, true
		b.declare("admin", StepAdmin)
		b.set(EntryResult{Name: "admin", Status: EntryRuns, Reason: "a new administrator needs a password"})
		return
	}
	acts, err := b.s.adminActions(Input{Admin: a.User, Password: pw, Keys: a.Keys})
	if err == nil && len(acts) == 0 {
		err = fmt.Errorf("the account %s cannot be completed by the setup", a.User)
	}
	if err != nil {
		b.set(EntryResult{Name: "admin", Status: EntryNoFit, Reason: err.Error()})
		return
	}
	b.acts, b.adminOK = append(b.acts, acts...), true
	b.declare("admin", StepAdmin)
}

// ssh plans the hardening and the lock of root, which go together: the lock has no building block of its own.
// An entry that does not fit runs nothing of it.
func (b *fileBuilder) ssh() {
	v := b.v.SSH
	if v == nil {
		return
	}
	b.adminOK = b.adminOK || b.s.Done(StepAdmin)
	want, reason := b.wantPort(v.Port, v.Random)
	if reason != "" {
		b.set(EntryResult{Name: "ssh", Status: EntryNoFit, Reason: reason})
		return
	}
	b.wanted = want
	b.covered[StepPort] = v.Random || v.Port != 0
	if want > 0 {
		b.declare("ssh", StepPort)
	}
	if !v.Harden {
		return
	}
	if !b.adminOK {
		b.reasons[StepHarden], b.reasons[StepRoot] = "an administrator is needed first", "an administrator is needed first"
		return
	}
	b.declare("ssh", StepHarden, StepRoot)
	if !b.s.Done(StepHarden) {
		b.acts = append(b.acts, hardenAction())
	}
	if !b.s.Done(StepRoot) {
		b.acts = append(b.acts, lockRootAction())
	}
}

// wantPort maps the port of the file to the port to move to: 0 leaves it. A second result says why it does not fit.
func (b *fileBuilder) wantPort(port int, random bool) (int, string) {
	switch {
	case random:
		if p := b.in.SuggestPort; p >= MinPort && p <= MaxPort {
			return p, ""
		}
		if b.s.Port != PortDefault {
			return 0, ""
		}
		return 0, "no random port is available"
	case port == DefaultSSHPort || port == 0:
		return 0, ""
	case port < MinPort:
		return 0, fmt.Sprintf("port %d is below %d; use a port from %d to %d, or leave it at %d", port, MinPort, MinPort, MaxPort, DefaultSSHPort)
	}
	return port, ""
}

// port continues a move that began and starts one only for a wanted port; see State.portActions.
func (b *fileBuilder) port() {
	acts, err := b.s.portActions(b.wanted)
	if err != nil {
		b.reasons[StepPort] = err.Error()
		return
	}
	b.acts = append(b.acts, acts...)
	if b.s.Port == PortBoth || b.s.Port == PortTrial {
		b.covered[StepPort] = true
	}
}

func (b *fileBuilder) firewall() {
	fw := b.v.Firewall
	if fw == nil {
		return
	}
	for _, p := range fw.Ports {
		if !reasonFits(p.Reason) {
			b.set(EntryResult{Name: "firewall", Status: EntryNoFit,
				Reason: fmt.Sprintf("a reason is not one line of text of at most %d characters, or starts with a dash", hostchange.MaxFirewallReason)})
			return
		}
	}
	if b.s.OtherFirewall != "" || (!b.s.Leads() && b.s.Firewall == "") {
		reason := "qhost turns on neither ufw nor firewalld on this host"
		if b.s.OtherFirewall != "" {
			reason = b.s.OtherFirewall + " leads the firewall"
		}
		b.set(EntryResult{Name: "firewall", Status: EntryElsewhere, Reason: reason, Way: wayFirewall})
		b.openEntry("firewall", reason, wayFirewall)
		return
	}
	b.declare("firewall", StepFirewall, StepContainers)
	for _, st := range []Step{StepFirewall, StepContainers} {
		if !b.s.Done(st) {
			b.acts = append(b.acts, b.s.OptionalActions(st)...)
		}
	}
	b.firewallPorts(fw.Ports)
}

// firewallPorts opens the ports of the file that are not open yet, where firewall.open can keep its list.
func (b *fileBuilder) firewallPorts(ports []profile.FirewallPort) {
	var open []Action
	for _, p := range ports {
		key := fmt.Sprintf("%d/%s", p.Port, p.Proto)
		if !slices.Contains(b.in.OpenPorts, key) {
			open = append(open, Action{Step: StepFirewall, ID: hostchange.ActionFirewallOpen, Args: []string{fmt.Sprint(p.Port), p.Proto, p.Reason}})
		}
	}
	if len(open) > 0 && b.in.NoPortList {
		reason := "ports are opened only once the deploy service is set up (sudo qhost deploy-service setup)"
		b.openEntry("firewall", reason, wayFirewall)
		if b.s.Done(StepFirewall) && b.s.Done(StepContainers) {
			b.set(EntryResult{Name: "firewall", Status: EntryElsewhere, Reason: reason, Way: wayFirewall})
		}
		return
	}
	b.acts = append(b.acts, open...)
}

// reasonFits mirrors what firewall.open takes as a reason, so a refusal shows before the start.
func reasonFits(s string) bool {
	if s == "" || s[0] == '-' || !utf8.ValidString(s) || utf8.RuneCountInString(s) > hostchange.MaxFirewallReason {
		return false
	}
	return !slices.ContainsFunc([]rune(s), func(r rune) bool { return !unicode.IsPrint(r) })
}

func (b *fileBuilder) updates() {
	u := b.v.Updates
	switch {
	case u == nil:
	case !u.Automatic:
		b.covered[StepUpdates] = true
		b.set(EntryResult{Name: "updates", Status: EntrySkipped, Reason: "automatic updates stay off, as the file says"})
	case b.s.Done(StepUpdates):
		b.declare("updates", StepUpdates)
	case len(b.in.Days) == 0:
		b.reasons[StepUpdates] = "the schedule of the host cannot be read"
		b.set(EntryResult{Name: "updates", Status: EntryNoFit, Reason: b.reasons[StepUpdates]})
	default:
		b.declare("updates", StepUpdates)
		b.acts = append(b.acts, b.s.AutoAction(b.in.Days, b.in.Start, b.in.Zone))
	}
}

func (b *fileBuilder) recipes() {
	if b.v.Recipes == nil {
		return
	}
	hasBan := slices.Contains(b.v.Recipes, BanRecipe)
	if len(b.v.Recipes) > 1 || !hasBan {
		b.openEntry("recipes", "recipes other than "+BanRecipe+" are not part of the setup", wayAllRecipes)
	}
	if !hasBan {
		b.set(EntryResult{Name: "recipes", Status: EntryElsewhere, Reason: "only " + BanRecipe + " is part of the setup", Way: wayAllRecipes})
		return
	}
	b.declare("recipes", StepBans)
	if !b.s.Done(StepBans) {
		b.acts = append(b.acts, b.s.OptionalActions(StepBans)...)
	}
}

func (b *fileBuilder) areas() {
	if b.v.Areas == nil {
		return
	}
	b.declare("areas", StepAreas)
	if b.s.Done(StepAreas) {
		return
	}
	b.plan.Areas = map[string]bool{}
	for _, a := range b.in.KnownAreas {
		b.plan.Areas[a] = slices.Contains(b.v.Areas, a)
	}
	b.set(EntryResult{Name: "areas", Status: EntryRuns})
}
