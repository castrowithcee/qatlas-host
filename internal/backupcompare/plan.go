package backupcompare

import (
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
)

// Action is what a restore does with a part.
type Action string

const (
	ActionTake     Action = "take"
	ActionMerge    Action = "merge"
	ActionRecreate Action = "recreate"
	ActionSkip     Action = "skip"
)

// Part is one part of the host in the plan. Selected is the preset of the plan, Selectable whether the admin can turn
// it the other way: a part that cannot work on this server is deselected and not selectable when no way exists.
type Part struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Action     Action `json:"action"`
	Reason     string `json:"reason"`
	Selected   bool   `json:"selected"`
	Selectable bool   `json:"selectable"`
}

// kind groups the parts whose plan depends on the same fact about this server.
type kind int

const (
	kindPlain    kind = iota
	kindForeign       // belongs to the old server: skipped unless the snapshot comes from this server
	kindPackage       // needs the same distribution
	kindDocker        // needs an engine on the old server
	kindFirewall      // needs a firewall on the old server and one here that qhost changes
	kindSELinux
)

type template struct {
	id, name string
	action   Action
	kind     kind
	reason   string
	// off presets the part as not chosen, which the admin may change.
	off bool
}

const (
	reasonDisks    = "it names the disks of the old server: a UUID that is not here keeps the start in emergency mode"
	reasonNetwork  = "it holds the addresses and the MAC of the network of the old server"
	reasonResolver = "the network of this server writes it"
	reasonID       = "it must be unique for each machine"
	reasonCloud    = "it belongs to the provider, and cloud-init sets up each new server on its own"
	reasonBoot     = "it depends on the disks and the hardware of the old server"
	reasonAccounts = "the accounts and their folders belong to the old server: restored as a file it locks out the admin of this one"
	reasonPackages = "it comes from the installation of this server"
)

var templates = []template{
	{"etc-disks", "Disks and mounts (/etc)", ActionSkip, kindForeign, reasonDisks, false},
	{"etc-network", "Network configuration (/etc)", ActionSkip, kindForeign, reasonNetwork, false},
	{"etc-resolver", "Name resolution (/etc)", ActionSkip, kindForeign, reasonResolver, false},
	{"etc-machine-id", "Machine ID", ActionSkip, kindForeign, reasonID, false},
	{"etc-cloud", "Cloud setup (/etc)", ActionSkip, kindForeign, reasonCloud, false},
	{"etc-boot", "Boot and hardware (/etc)", ActionSkip, kindForeign, reasonBoot, false},
	{"etc-account-files", "Account files as files (/etc)", ActionSkip, kindForeign, reasonAccounts, false},
	{"etc-package-manager", "Package manager itself (/etc)", ActionSkip, kindForeign, reasonPackages, false},
	{"etc-vault-dropin", "Machine key drop-in of the vault", ActionSkip, kindPlain, "the key file is never in a backup, so without it the host service would not start", false},
	{"credstore", "Encrypted systemd credentials", ActionRecreate, kindForeign, "they are encrypted with the key of the old server: attach the backup target again", false},
	{"selinux", "SELinux rules", ActionRecreate, kindSELinux, "they are generated anew and Qatlas Host sets its own", false},
	{"qhost-units", "Units and files that Qatlas Host writes", ActionRecreate, kindPlain, "the installer, 'deploy-service setup' and 'backup enable' write them again", false},
	{"firewall-containers", "Firewall rules for containers", ActionRecreate, kindPlain, "the action firewall.containers writes them again", false},
	{"recipe-tools", "Recipe tools and their files", ActionRecreate, kindPlain, "install the recipe again and take its settings from the old file", false},
	{"ca-certificates", "System certificate store", ActionRecreate, kindPlain, "update-ca-certificates or update-ca-trust builds it: restore-services brings your own authorities back on your choice", false},
	{"security-db", "Security baseline of Qatlas Host", ActionRecreate, kindPlain, "it records accounts, keys and ports of the old server and would raise alerts here", false},
	{"journal", "Journal of host changes", ActionSkip, kindPlain, "it shows the old changes as own, and undoing them would write the old state onto this server: keep it as an archive", false},
	{"description", "Description of the old host", ActionSkip, kindPlain, "it is only read for this comparison", false},

	{"accounts", "Accounts and groups", ActionMerge, kindPlain, "compared by name, never by number: a missing account comes back with its old number if it is free, otherwise with a new one and its files are rewritten", false},
	{"home", "/home", ActionTake, kindPlain, "account by account after the accounts, and the folder of this server's admin is never overwritten", false},
	{"root-home", "/root", ActionMerge, kindPlain, "it holds access to the old server's neighbours: root's authorized_keys never comes back, so choose files by hand", true},
	{"srv-opt", "/srv and /opt", ActionTake, kindPlain, "your own data: owners match only if system accounts have their old numbers", false},
	{"usr-local", "/usr/local without Qatlas Host", ActionTake, kindPlain, "your own programs and units", false},
	{"cron", "Cron jobs and timers of accounts", ActionTake, kindPlain, "account by account", false},
	{"sysctl", "Kernel values and limits", ActionTake, kindPlain, "sysctl.d and limits.d", false},
	{"timezone", "Time zone and language", ActionTake, kindPlain, "so scheduled jobs keep their clock times", false},
	{"sudo", "sudo rules", ActionMerge, kindPlain, "file by file, checked with visudo, only for accounts that exist", true},
	{"hosts", "Own lines of /etc/hosts", ActionMerge, kindPlain, "own lines only", false},
	{"hostname", "Host name", ActionSkip, kindPlain, "the name of this server stays unless you want the old one", true},
	{"qhost-state", "State of Qatlas Host", ActionTake, kindPlain, "restored with the service stopped and the owner set to the account of this server", false},
	{"vault", "Vault of Qatlas Host", ActionTake, kindPlain, "opens with the passphrase, and the machine key is generated anew", false},
	{"qhost-config", "Configuration of Qatlas Host", ActionMerge, kindPlain, "schedule, areas, domains, reasons and accepted findings: recipes and VPN only with their recipe", false},
	{"deploy-state", "State of the deploy services", ActionMerge, kindPlain, "sources with their stacks stopped, credentials and settings, not the history of runs or rights", false},
	{"deploy-dumps", "Database dumps of the stacks", ActionTake, kindPlain, "only as the source of restore-stack", false},
	{"metrics-copy", "History of load (metrics)", ActionTake, kindPlain, "history only: it needs the service stopped", true},
	{"control-keys", "Keys of control stations", ActionTake, kindPlain, "open invitations are left out: without them each station pairs again", false},
	{"own-units", "Own systemd units", ActionMerge, kindPlain, "units without their program or package stay red, and links in *.wants are not copied but enabled", false},
	{"package-services", "Settings of packaged services", ActionTake, kindPackage, "changed files only, after their package, chosen folder by folder", true},
	{"package-sources", "Package sources of your own", ActionMerge, kindPackage, "foreign sources only, keys first", false},
	{"packages", "Chosen packages", ActionMerge, kindPackage, "the difference to this server is installed, but kernel, drivers, bootloader and packages of the provider stay out", false},
	{"docker-config", "Docker daemon settings", ActionMerge, kindDocker, "before the first stack: a different data-root moves the volumes too", false},
	{"stacks", "Stacks and their volumes", ActionTake, kindDocker, "volume by volume with restore-stack, which creates what is missing and starts the stack with its data", false},
	{"wireguard", "WireGuard", ActionMerge, kindPlain, "only while the old server is off, because two hosts with one key disturb each other", true},
	{"ssh-host-keys", "SSH host keys of the server", ActionTake, kindPlain, "the fingerprint stays the same: choose it only while the old server is off and was not compromised", false},
	{"ssh-config", "SSH settings", ActionMerge, kindPlain, "the hardening of the first setup wins: it is checked with sshd -t and taken back after a time limit, and it comes last", false},
	{"firewall", "Firewall rules", ActionMerge, kindFirewall, "the SSH port of this server stays open. This comes last and is taken back after a time limit", false},
}

func buildPlan(in Input, origin Origin) []Part {
	var parts []Part
	for _, t := range templates {
		parts = append(parts, planPart(t, in, origin))
	}
	if in.Old != nil {
		parts = slices.DeleteFunc(parts, func(p Part) bool { return p.ID == "stacks" })
		parts = append(parts, stackParts(*in.Old)...)
	}
	return parts
}

func stackParts(old hostdescription.Description) []Part {
	if !hasEngine(old) {
		return []Part{{ID: "stacks", Name: "Stacks and their volumes", Action: ActionSkip, Reason: "the old server had no Docker engine"}}
	}
	var parts []Part
	for _, s := range old.Needs.Stacks {
		parts = append(parts, Part{ID: "stack:" + Mask(s.Engine) + "/" + Mask(s.Stack), Name: "Stack " + Mask(s.Stack) + " (" + Mask(s.Engine) + ")",
			Action: ActionTake, Reason: "its volumes and folders come back with restore-stack, which creates what is missing", Selected: true, Selectable: true})
	}
	if len(parts) == 0 {
		parts = append(parts, Part{ID: "stacks", Name: "Stacks and their volumes", Action: ActionTake, Reason: "no stack of the old server is named: volumes come back with restore-stack", Selected: true, Selectable: true})
	}
	return parts
}

func hasEngine(old hostdescription.Description) bool { return len(old.Software.Engines) > 0 }

// planPart turns a template into the part of this comparison.
func planPart(t template, in Input, origin Origin) Part {
	p := Part{ID: t.id, Name: t.name, Action: t.action, Reason: t.reason, Selected: t.action != ActionSkip && !t.off, Selectable: true}
	byKind(&p, t.kind, in, origin)
	if fixedParts[t.id] {
		p.Selectable = false
	}
	if in.Old == nil && t.kind != kindForeign && t.kind != kindPlain {
		p.Reason += ". The snapshot has no description, so it is not known whether this fits"
	}
	return p
}

// byKind adjusts a part to what is known of the old server and of this one.
func byKind(p *Part, k kind, in Input, origin Origin) {
	old, here := in.Old, in.Here
	switch k {
	case kindForeign:
		if origin == OriginSame {
			p.Action, p.Reason, p.Selected = ActionTake, "the snapshot comes from this server", true
		} else {
			p.Selectable = false
		}
	case kindPackage:
		packagePart(p, old, here)
	case kindDocker:
		if old != nil && !hasEngine(*old) {
			p.skip("the old server had no Docker engine")
		}
	case kindFirewall:
		firewallPart(p, old, here)
	case kindSELinux:
		if old != nil && old.System.SELinux == "" && here.System.SELinux == "" {
			p.skip("neither server uses SELinux")
		}
	}
}

// fixedParts are the parts whose action the admin cannot turn: they are never copied, or always made anew.
var fixedParts = map[string]bool{"etc-vault-dropin": true, "journal": true, "description": true, "security-db": true, "qhost-units": true,
	"firewall-containers": true, "recipe-tools": true, "ca-certificates": true}

// skip leaves the part out with a reason and no way to choose it.
func (p *Part) skip(reason string) {
	p.Action, p.Reason, p.Selected, p.Selectable = ActionSkip, reason, false, false
}

func packagePart(p *Part, old *hostdescription.Description, here hostdescription.Description) {
	if old == nil || old.System.Distribution == nil || here.System.Distribution == nil {
		return
	}
	o, h := old.System.Distribution, here.System.Distribution
	switch {
	case o.ID != h.ID || (old.Software.PackageManager != "" && old.Software.PackageManager != here.Software.PackageManager):
		p.skip("the old server ran " + Mask(o.ID) + " and this one runs " + Mask(h.ID) + ", so names, sources and files do not fit")
	case major(o.Version) != major(h.Version):
		p.Selected = false
		p.Reason = "the old server ran version " + Mask(o.Version) + " and this one runs " + Mask(h.Version) + ", so packages may not fit: choose by hand"
	}
}

func firewallPart(p *Part, old *hostdescription.Description, here hostdescription.Description) {
	if old == nil {
		return
	}
	switch {
	case old.Network.Firewall == nil:
		p.skip("the old server had no firewall rules in the description")
	case here.Network.Firewall == nil || old.Network.Firewall.Tool == here.Network.Firewall.Tool:
	default:
		used := "the old server used " + Mask(old.Network.Firewall.Tool) + " and this one uses " + Mask(here.Network.Firewall.Tool)
		// restore-firewall opens ports with ufw or firewalld only, which a host without a firewall can turn on.
		if t := here.Network.Firewall.Tool; t != "ufw" && t != "firewalld" && t != "none" {
			p.skip(used + ", which Qatlas Host does not change, so no port is opened")
			return
		}
		p.Reason = used + ", so its open ports come over with the firewall that is on here, the SSH port of this server stays open, and it comes last with a time limit"
	}
}
