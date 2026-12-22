package oldaccounts

import (
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// Plan says what a restore does with the accounts and groups of an old server here, in their order in its files. System
// accounts and groups that are here are not listed, and root never is.
type Plan struct {
	Groups   []GroupPlan
	Accounts []AccountPlan
	Numbers  Numbers
}

// GroupPlan is what becomes of a group.
type GroupPlan struct {
	Group
	// Here says that this server has it, Reason why it is not created; without both it is created.
	Here   bool
	Reason string
	// Number is its number here or the one it gets.
	Number int
	// WithAccount says that it is the own group of an account and comes or stays with it.
	WithAccount bool
	Notes       []string
}

// Creates says that a restore creates the group.
func (g GroupPlan) Creates() bool { return !g.Here && g.Reason == "" }

// AccountPlan is what becomes of an account.
type AccountPlan struct {
	Account
	Here   bool
	Reason string
	Number int
	// Primary is its primary group. It is created with the account when it is its own (NewPrimary); any other one that
	// is missing must come first (Waiting).
	Primary    GroupPlan
	NewPrimary bool
	// Groups are its further groups here, Waiting the groups of the old server that must be created before it gets them.
	Groups, Waiting []string
	// Rights are its groups and the rules of sudo that make it an administrator here or let it become root.
	Rights []string
	// Login is its shell here, NewHome says that its home is created with it.
	Login   string
	NewHome bool
	// AddUIDs and AddGIDs are its ranges of subordinate numbers, the same as on the old server.
	AddUIDs, AddGIDs []Range
	Notes            []string
}

// Creates says that a restore creates the account.
func (a AccountPlan) Creates() bool { return !a.Here && a.Reason == "" }

// NeedsGroup is the primary group that must be created before the account, empty when none must.
func (a AccountPlan) NeedsGroup() string {
	if a.Primary.Here || a.NewPrimary {
		return ""
	}
	return a.Primary.Name
}

// asRoot are groups whose members reach root through the service or the devices behind them, or qhost. The admin group
// of this server and the groups in the rules of sudo come on top.
var asRoot = []string{"root", "sudo", "wheel", "admin", "docker", "podman", "lxd", "incus", "incus-admin", "libvirt", "disk", "shadow", "kmem",
	hostadmin.GroupQhost}

// adminGroups are the groups of the administrators on Debian and on the RHEL family. One is never taken for the other.
var adminGroups = []string{"sudo", "wheel"}

type planner struct {
	h         Host
	old, here Databases
	sudoers   map[string]bool
	groups    map[string]GroupPlan
	// uids and gids are the numbers that no new one may take: those here and all of the old server.
	uids, gids map[int]bool
}

func newPlanner(h Host, old, here Databases) planner {
	p := planner{h: h, old: old, here: here, sudoers: h.sudoers(), groups: map[string]GroupPlan{}, uids: map[int]bool{}, gids: map[int]bool{}}
	for _, d := range []Databases{old, here} {
		for _, a := range d.Accounts {
			p.uids[a.UID] = true
		}
		for _, g := range d.Groups {
			p.gids[g.GID] = true
		}
	}
	for _, g := range old.Groups {
		p.groups[g.Name] = p.group(g)
	}
	return p
}

// Plan compares the old server with this one. It changes nothing.
func (h Host) Plan(old Databases) (Plan, error) {
	here, err := h.Read()
	if err != nil {
		return Plan{}, err
	}
	p, out := newPlanner(h, old, here), Plan{Numbers: numbersOf(old, here)}
	for _, a := range old.Accounts {
		if a.Name != "root" && (a.Own() || here.Account(a.Name) == nil) {
			out.Accounts = append(out.Accounts, p.account(a))
		}
	}
	for _, g := range old.Groups {
		if gp := p.groups[g.Name]; g.Name != "root" && (hostadmin.Regular(g.GID) || !gp.Here) {
			i := slices.IndexFunc(out.Accounts, func(a AccountPlan) bool { return a.owns(g) })
			gp.WithAccount = i >= 0 && (gp.Here || out.Accounts[i].Creates())
			out.Groups = append(out.Groups, gp)
		}
	}
	return out, nil
}

// owns reports the group that was made for the account alone.
func (a Account) owns(g Group) bool { return a.Own() && a.Name == g.Name && a.GID == g.GID }

// newNumber is the old number where it is free here, else the first free one that the old server did not use either.
func newNumber(old int, here bool, taken map[int]bool) int {
	if hostadmin.Regular(old) && !here {
		return old
	}
	for n := hostadmin.RegularIDMin; n <= hostadmin.RegularIDMax; n++ {
		if !taken[n] {
			taken[n] = true
			return n
		}
	}
	return -1
}

func changed(old, now int, holder string) string {
	s := fmt.Sprintf("number %d here instead of %d", now, old)
	if holder != "" {
		s += ", which " + holder + " has here"
	}
	return s
}

func (p planner) group(g Group) GroupPlan {
	out := GroupPlan{Group: g}
	if mine := p.here.Group(g.Name); mine != nil {
		out.Here, out.Number = true, mine.GID
		if out.Number != g.GID {
			out.Notes = append(out.Notes, changed(g.GID, out.Number, ""))
		}
		return out
	}
	own := slices.ContainsFunc(p.old.Accounts, func(a Account) bool { return a.owns(g) })
	switch {
	case g.Problem != "":
		out.Reason = g.Problem
	case slices.Contains(asRoot, g.Name):
		out.Reason = "its members could become root: install what it belongs to, which creates it"
	case !own && !hostadmin.Regular(g.GID):
		out.Reason = "a group of the system: the package that uses it creates it"
	default:
		holder := ""
		if i := slices.IndexFunc(p.here.Groups, func(o Group) bool { return o.GID == g.GID }); i >= 0 {
			holder = p.here.Groups[i].Name
		}
		if out.Number = newNumber(g.GID, holder != "", p.gids); out.Number < 0 {
			out.Reason = "no number is free for it"
		} else if out.Number != g.GID {
			out.Notes = append(out.Notes, changed(g.GID, out.Number, holder))
		}
		if g.Guarded {
			out.Notes = append(out.Notes, "its password and its administrators are not taken over")
		}
	}
	return out
}

func (p planner) account(a Account) AccountPlan {
	out := AccountPlan{Account: a}
	if mine := p.here.Account(a.Name); mine != nil {
		out.Here, out.Number = true, mine.UID
		if out.Number != a.UID {
			out.Notes = append(out.Notes, changed(a.UID, out.Number, ""))
		}
		if note := p.rangesHere(a.Name); note != "" {
			out.Notes = append(out.Notes, note)
		}
		return out
	}
	if out.Reason = p.refused(a); out.Reason != "" {
		return out
	}
	i := slices.IndexFunc(p.old.Groups, func(g Group) bool { return g.GID == a.GID })
	if i < 0 {
		out.Reason = "its primary group is not in the group file of the old server"
		return out
	}
	out.Primary = p.groups[p.old.Groups[i].Name]
	switch {
	case out.Primary.Problem != "":
		out.Reason = fmt.Sprintf("its primary group %.40q cannot be used: %s", out.Primary.Name, out.Primary.Problem)
	case out.Primary.Here && out.Primary.Number <= 0:
		out.Reason = "its primary group has the number of root here"
	case out.Primary.Reason != "":
		out.Reason = "its primary group " + out.Primary.Name + " cannot be used: " + out.Primary.Reason
	}
	if out.Reason != "" {
		return out
	}
	holder := ""
	if i := slices.IndexFunc(p.here.Accounts, func(o Account) bool { return o.UID == a.UID }); i >= 0 {
		holder = p.here.Accounts[i].Name
	}
	if out.Number = newNumber(a.UID, holder != "", p.uids); out.Number < 0 {
		out.Reason = "no number is free for it"
		return out
	}
	if out.Number != a.UID {
		out.Notes = append(out.Notes, changed(a.UID, out.Number, holder))
	}
	p.details(&out)
	return out
}

// refused says why an account that is not here is not created.
func (p planner) refused(a Account) string {
	switch {
	case a.Problem != "":
		return a.Problem
	case !a.Own():
		return "an account of the system: the package that uses it creates it"
	}
	var homes []string
	for _, d := range []Databases{p.old, p.here} {
		for _, o := range d.Accounts {
			if o.Name != a.Name {
				homes = append(homes, o.Home)
			}
		}
	}
	return homeProblem(a.Home, homes)
}

// details fills what an account that is created gets.
func (p planner) details(out *AccountPlan) {
	p.memberships(out)
	a := out.Account
	var s string
	out.Login, s = p.h.shell(a.Shell)
	out.note(s)
	out.NewHome, s = p.h.newHome(a.Home)
	out.note(s)
	if a.Password.Problem != "" {
		out.note(a.Password.Problem + ": it comes without one, set it yourself")
	}
	if !printable(a.Comment) || len(a.Comment) > maxString {
		out.Comment = ""
		out.note("its comment is left out")
	}
	out.AddUIDs, out.AddGIDs, s = p.ranges(a.Name)
	out.note(s)
	out.Rights = p.rights(*out)
}

func (a *AccountPlan) note(s string) {
	if s != "" {
		a.Notes = append(a.Notes, s)
	}
}

// memberships are the groups the account joins, now or once they are created, and why it does not join the others.
func (p planner) memberships(out *AccountPlan) {
	a := out.Account
	out.NewPrimary = out.Primary.Creates() && a.owns(out.Primary.Group)
	if !out.Primary.Here && !out.NewPrimary {
		out.Waiting = append(out.Waiting, out.Primary.Name)
	}
	for _, g := range p.old.Groups {
		if g.Name == out.Primary.Name || !slices.Contains(g.Members, a.Name) {
			continue
		}
		switch gp := p.groups[g.Name]; {
		case slices.Contains(out.Groups, g.Name):
		case gp.Here && gp.Number > 0:
			out.Groups = append(out.Groups, g.Name)
		case gp.Here:
			out.note("it does not join " + g.Name + ", the group of root")
		case gp.Creates():
			out.Waiting = append(out.Waiting, g.Name)
		case slices.Contains(adminGroups, g.Name) && g.Name != p.h.AdminGroup:
			out.note("it was in " + g.Name + ", the group of the administrators there; here that is " + p.h.AdminGroup + ", which it does not join")
		case g.Problem == "":
			out.note("it does not join " + g.Name + ", which is not here")
		}
	}
}

func (p planner) rights(a AccountPlan) []string {
	var out []string
	for _, g := range append([]string{a.Primary.Name}, append(slices.Clone(a.Groups), a.Waiting...)...) {
		if (g == p.h.AdminGroup || slices.Contains(asRoot, g) || p.sudoers["%"+g]) && !slices.Contains(out, "the group "+g) {
			out = append(out, "the group "+g)
		}
	}
	if p.sudoers[a.Name] || p.sudoers["ALL"] || p.sudoers[fmt.Sprintf("#%d", a.Number)] {
		out = append(out, "a rule of sudo")
	}
	return out
}

// RightsText names what the account may do here as an administrator, empty without such rights.
func (a AccountPlan) RightsText() string {
	if len(a.Rights) == 0 {
		return ""
	}
	return "ADMINISTRATOR RIGHTS here through " + strings.Join(a.Rights, ", ")
}
