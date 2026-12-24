package profilehost

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// The limits of the format, which a profile of a host can exceed.
const (
	exportKeys  = 16
	exportPorts = 64
)

// admin names one administrator with its public keys. Its only errors are about the choice.
func (x *exporter) admin(o ExportOptions) error {
	users, err := usersAsRoot(x.s.Accounts())
	if err != nil {
		x.comment("The administrator is not part of it: the accounts could not be read.")
		return nil
	}
	admins := slices.DeleteFunc(slices.Clone(users), func(u hostadmin.User) bool { return !u.Admin || u.System || u.UID == 0 })
	if len(admins) == 0 {
		if o.Admin != "" {
			return ErrNotAdmin
		}
		x.comment("The administrator is not part of it: this host has none.")
		return nil
	}
	i := slices.IndexFunc(admins, func(u hostadmin.User) bool {
		if o.Admin != "" {
			return u.Name == o.Admin
		}
		return u.UID == o.Actor
	})
	switch {
	case i < 0 && o.Admin != "":
		return ErrNotAdmin
	case i < 0 && len(admins) > 1:
		names := make([]string, len(admins))
		for n, u := range admins {
			names[n] = u.Name
		}
		return ChooseAdminError{names}
	}
	if len(admins) > 1 {
		x.comment("Other administrators of this host that are not part of it: %d.", len(admins)-1)
	}
	x.adminKeys(admins[max(i, 0)])
	return nil
}

// adminKeys keeps the keys that an action takes. A key with options, such as a forced command, would lose its limit
// without them, so it is left out.
func (x *exporter) adminKeys(u hostadmin.User) {
	var keys []string
	left := 0
	for _, k := range u.SSHKeys {
		parsed, err := hostchange.ParseKey(k.Line)
		switch {
		case k.Line == "" || err != nil:
			left++
		case !slices.Contains(keys, parsed.Line):
			keys = append(keys, parsed.Line)
		}
	}
	slices.Sort(keys)
	if left > 0 {
		x.comment("SSH keys of the administrator that are not part of it, because they have options or a form qhost does not take: %d.", left)
	}
	if over := len(keys) - exportKeys; over > 0 {
		keys = keys[:exportKeys]
		x.comment("SSH keys of the administrator beyond what a profile holds: %d.", over)
	}
	switch {
	case !profile.ValidUserName(u.Name):
		x.comment("The administrator is not part of it: its user name has a form that a profile does not take.")
	case u.SSHKeys == nil:
		x.comment("The administrator is not part of it: its SSH keys could not be read.")
	case len(keys) == 0:
		x.comment("The administrator is not part of it: it has no SSH key that a profile can hold.")
	default:
		x.doc.Admin = &exportAdmin{User: u.Name, Keys: keys}
	}
}

// ssh reads the SSH server and returns the entry as the firewall needs it.
func (x *exporter) ssh(ctx context.Context) profile.SSHWant {
	eff, err := x.s.SSH.Host().Effective(ctx)
	if err != nil {
		x.comment("SSH is not part of it: the settings of the SSH server could not be read.")
		return profile.SSHWant{}
	}
	x.doc.SSH = &exportSSH{Harden: eff.Hardened()}
	ports := slices.Compact(slices.Sorted(slices.Values(eff.Ports)))
	if len(ports) == 1 {
		x.doc.SSH.Port = ports[0]
	} else {
		x.comment("The port of SSH is not part of it: SSH listens on %d ports.", len(ports))
	}
	return profile.SSHWant{Harden: x.doc.SSH.Harden, Loose: !x.doc.SSH.Harden, Port: x.doc.SSH.Port}
}

// firewall names the ports that are open for everyone. It is left out unless the host fits what the entry says, so that
// matching another host never closes a port because this one could not be described.
func (x *exporter) firewall(ctx context.Context, ssh profile.SSHWant) {
	r, err := newFirewallReading(ctx, x.s.Firewall, x.s.SSH, ssh)
	switch {
	case err != nil:
		x.comment("The firewall is not part of it: it could not be read.")
		return
	case r.seen.Leads == leadsNone:
		x.comment("The firewall is not part of it: it is off.")
		return
	case !r.leads():
		x.comment("The firewall is not part of it: qhost does not lead the firewall of this host (%s).", r.seen.Leads)
		return
	}
	want, vpn := r.openForAll(ctx)
	if len(want) > exportPorts {
		x.comment("The firewall is not part of it: it has %d open ports, more than a profile holds.", len(want))
		return
	}
	if diff := r.need(ctx, want).Differences; len(diff) > 0 {
		x.comment("The firewall is not part of it: %s.", whyNot(diff))
		return
	}
	entry := &exportFirewall{Ports: []exportPort{}}
	for _, p := range want {
		entry.Ports = append(entry.Ports, exportPort{p.Port, p.Proto, p.Reason})
	}
	x.doc.Firewall = entry
	if vpn > 0 {
		x.comment("The port of the VPN of qhost is not part of it: %d/udp.", vpn)
	}
	if n := r.scopedRules(); n > 0 {
		x.comment("Firewall rules for some senders only that are not part of it: %d.", n)
	}
	if len(r.zones) > 0 {
		x.comment("Other zones of firewalld that are not part of it: %d.", len(r.zones))
	}
}

// openForAll are the single ports that every layer of the firewall lets everyone in on, with their reasons, and the
// port of the VPN if it is one of them.
func (r *fwReading) openForAll(ctx context.Context) (want []profile.FirewallPort, vpn int) {
	n := fwNeed{r: r, ctx: ctx}
	ports, _ := n.openings()
	for _, p := range ports {
		layers, reason := r.open(p.Low, p.Protocol)
		switch {
		case layers != len(r.layers):
		case r.owner(p.Low, p.Protocol) == "VPN":
			vpn = p.Low
		default:
			want = append(want, profile.FirewallPort{Port: p.Low, Proto: p.Protocol, Reason: reasonText(reason)})
		}
	}
	return want, vpn
}

// reasonText is the reason of a port in the form the format takes.
func reasonText(reason string) string {
	reason = visible(reason)
	if len(reason) > 200 {
		reason = strings.ToValidUTF8(reason[:200], "")
	}
	return cmp.Or(strings.TrimSpace(reason), profile.NoReason)
}

func (r *fwReading) scopedRules() int {
	var seen []string
	for _, l := range r.layers {
		for _, o := range l.Openings {
			if o.Scoped && !slices.Contains(seen, o.Label()) {
				seen = append(seen, o.Label())
			}
		}
	}
	return len(seen)
}

// whyNot says why the open ports of a profile cannot describe this firewall, without a value of any rule.
func whyNot(differences []string) string {
	var why []string
	for _, d := range differences {
		text := "it differs from what a profile can say"
		switch {
		case strings.HasPrefix(d, profile.FirewallContainers):
			text = "Docker publishes ports past it, turn on the firewall for containers and export again"
		case strings.HasPrefix(d, profile.FirewallExtraByHand):
			text = "it has rules that open more than one port, such as ranges, services or application profiles"
		case strings.HasPrefix(d, profile.FirewallExtra):
			text = "some ports are open in a part of it only, such as only for IPv4 or only until a restart"
		}
		if !slices.Contains(why, text) {
			why = append(why, text)
		}
	}
	return strings.Join(why, ", and ")
}
