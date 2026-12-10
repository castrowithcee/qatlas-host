package assess

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

// runChecks runs every check, in the order the report lists them. The firewall is read once for its three checks.
func runChecks(ctx context.Context, e Env) []result {
	var fw firewall.Report
	if e.Firewall != nil {
		fw = e.Firewall(ctx)
	}
	return []result{
		checkSSH(ctx, e),
		checkFirewall(e, fw),
		checkPortReasons(e, fw),
		checkContainerPorts(e, fw),
		checkSecurityUpdates(ctx, e),
		checkAutoUpdates(ctx, e),
		checkBanTool(ctx, e),
		checkAdminUsers(e),
		checkSudoers(e),
	}
}

// checkSSH reads the settings the SSH server really uses, which 'sshd -T' tells only to root.
func checkSSH(ctx context.Context, e Env) result {
	const id = "ssh"
	if !e.Host.Root() {
		return needsRoot(id, "the settings of the SSH server can be read only as root")
	}
	if e.Host.Run == nil {
		return unavailable(id, "no way to run sshd")
	}
	out, err := e.Host.Run(ctx, "sshd", "-T")
	if err != nil || len(out) == 0 {
		return notSetUp(id, "no SSH server answered 'sshd -T', so there is no SSH login to assess")
	}
	s := hostadmin.ParseSSHEffective(out)
	harden := &Fix{Action: hostchange.ActionSSHHarden, Args: []string{}}
	var f []Finding
	if s.PasswordAuthentication == "yes" || s.KbdInteractiveAuthentication == "yes" {
		f = append(f, Finding{ID: "ssh.password", Subject: "SSH login with a password", Urgency: Critical, Fix: harden,
			Why: "Anyone on the internet can try passwords against your SSH login day and night. Keys cannot be guessed that way."})
	}
	if s.PermitRootLogin == "yes" {
		f = append(f, Finding{ID: "ssh.root-login", Subject: "SSH login as root", Urgency: Critical, Fix: harden,
			Why: "Attackers know the account root exists, so they only have to find its password. Log in as your own user and use sudo instead."})
	}
	return found(id, f...)
}

// defaultPolicyRe-less reading of /etc/default/ufw, which every user can read.
func ufwInputPolicy(fsys fs.FS) (string, error) {
	data, err := fs.ReadFile(fsys, "etc/default/ufw")
	if err != nil {
		return "", err
	}
	for _, l := range strings.Split(string(data), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok && k == "DEFAULT_INPUT_POLICY" {
			return strings.ToUpper(strings.Trim(v, `"' `)), nil
		}
	}
	return "", errors.New("DEFAULT_INPUT_POLICY is not set")
}

// checkFirewall asks whether a firewall is on and, for ufw, whether it blocks everything that is not opened.
func checkFirewall(e Env, fw firewall.Report) result {
	const id = "firewall"
	switch {
	case fw.Kind == "":
		return unavailable(id, "the firewall could not be read")
	case fw.Kind == firewall.KindNone && !e.Host.Root():
		return needsRoot(id, "rules loaded by hand are visible only to root, so it is unknown whether a firewall is on")
	case fw.Kind == firewall.KindNone:
		return found(id, Finding{ID: "firewall.inactive", Subject: "no firewall is on", Urgency: Critical,
			Why: "Without a firewall every service that listens on this host can be reached from the internet, also the ones you forgot about."})
	case fw.Kind != firewall.KindUFW:
		r := ok(id)
		r.Note = fmt.Sprintf("%s leads the firewall; qhost does not read its default policy, the port checks show what it lets through", fw.Kind)
		return r
	}
	policy, err := ufwInputPolicy(e.fsys())
	if err != nil {
		return unavailable(id, "the default policy of ufw could not be read: "+err.Error())
	}
	if policy != "DROP" && policy != "REJECT" {
		return found(id, Finding{ID: "firewall.default-allow", Subject: "ufw lets incoming traffic in by default", Urgency: Critical,
			Why: "The firewall is on but blocks nothing that is not forbidden, so every new service is open to the internet at once. It should block everything and open only what you name."})
	}
	return ok(id)
}

// portsReadable says whether the verdicts of the firewall on ports can be trusted, or the result to return.
func portsReadable(id string, e Env, fw firewall.Report) (result, bool) {
	switch {
	case fw.Kind == "":
		return unavailable(id, "the firewall could not be read"), false
	case fw.Kind == firewall.KindNone:
		return unavailable(id, "no firewall is on, see the check firewall"), false
	case fw.Rules == firewall.RulesNeedRoot && !e.Host.Root():
		return needsRoot(id, firewall.NeedsRootNote), false
	case fw.Rules != firewall.RulesRead:
		return unavailable(id, "the rules of the firewall could not be assessed ("+string(fw.Rules)+")"), false
	}
	return result{}, true
}

func portKey(p firewall.Port) string { return fmt.Sprintf("%d/%s", p.Port, p.Protocol) }

// checkPortReasons lists the ports the firewall lets through that nobody gave a reason for.
func checkPortReasons(e Env, fw firewall.Report) result {
	const id = "port-reasons"
	if r, ok := portsReadable(id, e, fw); !ok {
		return r
	}
	var f []Finding
	seen := map[string]bool{}
	for _, p := range fw.Ports {
		if p.Origin == firewall.OriginContainer || p.Reason != "" || (p.Reach != firewall.ReachOpen && p.Reach != firewall.ReachLimited) || seen[portKey(p)] {
			continue
		}
		seen[portKey(p)] = true
		fd := Finding{ID: "port-reason:" + p.Protocol + "/" + fmt.Sprint(p.Port), Subject: "port " + portKey(p), Urgency: Note,
			Why: "Nobody wrote down why this port is open. A port nobody can explain is one nobody will notice when it should be closed."}
		// Where qhost leads ufw the reason is the comment of the rule, which only firewall.open sets.
		if fw.Kind != firewall.KindUFW {
			fd.Fix = &Fix{Action: hostchange.ActionFirewallReasonSet, Args: []string{fmt.Sprint(p.Port), p.Protocol}, Input: "reason"}
		}
		f = append(f, fd)
	}
	return found(id, f...)
}

// checkContainerPorts finds ports Docker publishes around the firewall.
func checkContainerPorts(e Env, fw firewall.Report) result {
	const id = "container-ports"
	if r, ok := portsReadable(id, e, fw); !ok {
		return r
	}
	var f []Finding
	unknown := false
	for _, p := range fw.Ports {
		if p.Origin != firewall.OriginContainer {
			continue
		}
		switch p.Reach {
		case firewall.ReachOpen:
			f = append(f, Finding{ID: "container-port:" + p.Protocol + "/" + fmt.Sprint(p.Port), Subject: fmt.Sprintf("port %s of the container %s", portKey(p), p.Container), Urgency: Important,
				Why: "Docker opens this port in front of the firewall, so the firewall rules do not protect it: anyone on the internet can reach the container."})
		case firewall.ReachUnknown:
			unknown = true
		}
	}
	if len(f) == 0 && unknown {
		return unavailable(id, "the firewall rules for published container ports could not be assessed")
	}
	return found(id, f...)
}

func checkSecurityUpdates(ctx context.Context, e Env) result {
	const id = "security-updates"
	ov, err := pkgmgr.Read(ctx, e.Pkg)
	if err != nil {
		return unavailable(id, "the updates could not be read: "+err.Error())
	}
	if !ov.Supported {
		return notSetUp(id, "qhost does not know the package manager of this host")
	}
	var f []Finding
	var names []string
	held := 0
	for _, u := range ov.Updates {
		switch {
		case !u.Security:
		case u.Held:
			held++
		default:
			names = append(names, u.Package)
		}
	}
	if n := len(names) + held; n > 0 {
		fd := Finding{ID: "updates.security", Subject: fmt.Sprintf("%d security updates waiting", n), Urgency: Important,
			Why: "A security update closes a hole that is known to attackers. Until it is installed, the hole stays open."}
		if len(names) > 0 {
			fd.Fix = &Fix{Action: hostchange.ActionPackagesUpgradeSecurity, Args: names}
		}
		f = append(f, fd)
	}
	if ov.Reboot.Required {
		f = append(f, Finding{ID: "updates.reboot", Subject: "restart needed", Urgency: Important,
			Why: "Updates that are installed already, a new kernel for example, protect you only after a restart.",
			Fix: &Fix{Action: hostchange.ActionHostReboot, Args: []string{}}})
	}
	return found(id, f...)
}

func checkAutoUpdates(ctx context.Context, e Env) result {
	const id = "auto-updates"
	a, err := pkgmgr.ReadAuto(ctx, e.Pkg)
	if err != nil {
		return unavailable(id, "the automatic updates could not be read: "+err.Error())
	}
	if !a.Supported {
		return notSetUp(id, "this host has no package manager with automatic updates that qhost knows")
	}
	if a.Active {
		return ok(id)
	}
	args := hostchange.AutoSetupArgs(hostchange.AutoSetupRequest{Select: pkgmgr.SelectSecurity,
		Days: []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}, Start: 4 * 60, Zone: "local", Install: !a.Installed})
	return found(id, Finding{ID: "updates.auto", Subject: "automatic updates are not running", Urgency: Important,
		Why: "Security updates are installed only when someone remembers to. Automatic updates close known holes within a day, without you.",
		Fix: &Fix{Action: hostchange.ActionUpdatesAutoSetup, Args: args}})
}

// banTools are the services of the tools that ban addresses after failed logins.
var banTools = []string{"fail2ban", "crowdsec"}

// banCountNote says how many addresses the ban tools block now, or why that is not known; "" without a way to read.
func banCountNote(ctx context.Context, e Env) string {
	if e.Bans == nil {
		return ""
	}
	n, err := e.Bans(ctx)
	switch {
	case err != nil:
		return "the number of banned addresses could not be read"
	case n == 1:
		return "1 address is banned now"
	}
	return fmt.Sprintf("%d addresses are banned now", n)
}

func checkBanTool(ctx context.Context, e Env) result {
	const id = "ban-tool"
	for _, unit := range banTools {
		if hostfirewall.ServiceActive(ctx, e.Host, unit) {
			r := ok(id)
			r.Note = banCountNote(ctx, e)
			return r
		}
	}
	return found(id, Finding{ID: "bans.none", Subject: "nothing bans attackers", Urgency: Important,
		Why: "Without a tool that bans addresses after failed logins, a bot can try passwords and exploits from one address without end.",
		Fix: &Fix{Action: hostchange.ActionRecipeInstall, Args: []string{"fail2ban"}}})
}

func checkAdminUsers(e Env) result {
	const id = "admin-users"
	if e.Users == nil {
		return unavailable(id, "the users could not be read")
	}
	users, err := e.Users()
	if err != nil {
		return unavailable(id, "the users could not be read: "+err.Error())
	}
	var f []Finding
	for _, u := range users {
		if u.Admin && !u.System {
			f = append(f, Finding{ID: "admin:" + u.Name, Subject: "administrator " + u.Name, Urgency: Note,
				Why: "This user can do everything on the host as root. Whoever takes over this account, or its keys, owns the host. Accept it if it is meant."})
		}
	}
	return found(id, f...)
}

// checkSudoers looks for users and groups that may run any command as root without a password.
func checkSudoers(e Env) result {
	const id = "sudo-no-password"
	if !e.Host.Root() {
		return needsRoot(id, "the rules of sudo can be read only as root")
	}
	files := []string{"etc/sudoers"}
	entries, err := fs.ReadDir(e.fsys(), "etc/sudoers.d")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return unavailable(id, "the rules of sudo could not be read: "+err.Error())
	}
	for _, ent := range entries {
		// sudo skips names with a dot or a trailing tilde.
		if n := ent.Name(); !strings.Contains(n, ".") && !strings.HasSuffix(n, "~") {
			files = append(files, "etc/sudoers.d/"+n)
		}
	}
	var f []Finding
	seen := map[string]bool{}
	for _, name := range files {
		data, err := fs.ReadFile(e.fsys(), name)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return unavailable(id, "the rules of sudo could not be read: "+err.Error())
		}
		for _, who := range noPasswordPrincipals(string(data)) {
			if seen[who] {
				continue
			}
			seen[who] = true
			f = append(f, Finding{ID: "sudo-no-password:" + who, Subject: "sudo without a password for " + who, Urgency: Important,
				Why: "Whoever gets into this account, with a stolen key or a hijacked session, becomes root without any further hurdle."})
		}
	}
	return found(id, f...)
}

// noPasswordPrincipals returns the users and groups (%group) of the sudoers rules that run ALL commands with NOPASSWD.
func noPasswordPrincipals(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' || line[0] == '@' {
			continue
		}
		fields := strings.Fields(line)
		switch fields[0] {
		case "Defaults", "User_Alias", "Runas_Alias", "Host_Alias", "Cmnd_Alias":
			continue
		}
		_, rest, ok := strings.Cut(line, "NOPASSWD:")
		if !ok {
			continue
		}
		// Further tags such as SETENV: come before the commands.
		for {
			t := strings.TrimSpace(rest)
			tag, after, isTag := strings.Cut(t, ":")
			if !isTag || strings.ContainsAny(tag, " ,/") || tag != strings.ToUpper(tag) {
				rest = t
				break
			}
			rest = after
		}
		for _, c := range strings.Split(rest, ",") {
			if strings.TrimSpace(c) == "ALL" {
				out = append(out, fields[0])
				break
			}
		}
	}
	return out
}
