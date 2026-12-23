package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// ActionFirewallEnable turns the firewall of the system on where none leads the host: firewalld on the RHEL family
// (firewall_enable_firewalld.go), ufw on Debian and Ubuntu. For ufw it installs ufw when it is missing, opens the
// ports of the SSH server with a reason, blocks incoming connections by default and turns ufw on. It takes no
// argument. Unless a new login confirms it within FirewallEnableRevertAfter, the root helper takes it back, so that a
// mistake cannot lock the admin out. Ports that Docker publishes are not opened here: the firewall for containers
// (ActionFirewallContainers) does that and keeps them under the rules of ufw, and it runs once ufw is on.
const ActionFirewallEnable = "firewall.enable"

// FirewallEnableRevertAfter is the deadline of firewall.enable unless --revert-after sets another.
const FirewallEnableRevertAfter = 10 * time.Minute

const (
	ufwConf    = "/etc/ufw/ufw.conf"
	ufwDefault = "/etc/default/ufw"
	ufwUser4   = "/etc/ufw/user.rules"
	ufwUser6   = "/etc/ufw/user6.rules"
	ufwPackage = "ufw"
)

// enableState is the journaled state: the files ufw changes (and the list of open ports when its folder exists), whether
// this change installed ufw and, when ufw was there already, whether its unit started at boot.
type enableState struct {
	Files     []fileState `json:"files"`
	Installed bool        `json:"installed,omitempty"`
	Unit      string      `json:"unit,omitempty"`
	// Firewall is fwFirewalld for a change of firewalld; empty is ufw. Zone is its default zone and Docker says that
	// Docker runs and restarts with the firewall.
	Firewall string `json:"firewall,omitempty"`
	Zone     string `json:"zone,omitempty"`
	Docker   bool   `json:"docker,omitempty"`
	// SSH are the ports the change opens. Missing says that it did not get as far as installing the package, so that
	// nothing of the firewall is there.
	SSH     []int `json:"ssh_ports,omitempty"`
	Missing bool  `json:"missing,omitempty"`
}

func (h FirewallHost) enableFiles() []string {
	return []string{h.Root + ufwConf, h.Root + ufwDefault, h.Root + ufwUser4, h.Root + ufwUser6, h.listPath()}
}

// enableChange is one turning on, planned. Capture refuses a host where it must not happen and reads what it changes;
// Resolve turns that into commands.
type enableChange struct {
	h       FirewallHost
	st      enableState
	install []string // the command that installs ufw; empty when the host has no package manager to ask
	ports   []int    // ports of the SSH server
	want    []byte   // the list of open ports after the change; nil when the folder of the list is missing
}

func (h FirewallHost) planEnable(args []string, _ []byte) (Plan, error) {
	if len(args) != 0 {
		return Plan{}, Argf("%s takes no argument", ActionFirewallEnable)
	}
	if hostfirewall.ToEnable(h.Env.FS) == fwFirewalld {
		return h.planEnableFirewalld(), nil
	}
	c := &enableChange{h: h}
	if h.Env.FS != nil {
		_, argv, err := pkgmgr.Commands(pkgmgr.Env{FS: h.Env.FS}, pkgmgr.OpInstall, []string{ufwPackage})
		if err == nil && len(argv) == 1 {
			c.install = argv[0]
		}
	}
	sentence := fmt.Sprintf("Turn on the firewall ufw, which no firewall leads yet. qhost installs the package ufw if it is missing, "+
		"opens the port of the SSH server with the reason %q first, so that your login stays possible, blocks all other incoming "+
		"connections by default, lets ufw start at boot and turns it on. Then it writes the list of open ports to %s where %s "+
		"exists. Containers: a port that Docker publishes passes in front of the rules of ufw until the firewall for containers "+
		"(%s) is on, so run it afterwards. Unless a new login confirms the change with qhost host confirm, it is taken back "+
		"after %s, so that a mistake cannot lock you out. Undo turns ufw off again, puts its files back and removes the package "+
		"if this change installed it.", SSHPortReason, hostfirewall.PortsFile, firewallDir, ActionFirewallContainers, FirewallEnableRevertAfter)
	return Plan{
		Sentence:    sentence,
		Commands:    c.commands(true),
		Capture:     c.capture,
		Resolve:     func(context.Context) ([]Command, error) { return c.commands(false), nil },
		Seal:        c.seal,
		Check:       c.check,
		RevertAfter: FirewallEnableRevertAfter,
	}, nil
}

// commands are the steps; the preview names a placeholder port and every optional step.
func (c *enableChange) commands(preview bool) []Command {
	var cmds []Command
	if len(c.install) > 0 && (preview || c.st.Installed) {
		cmds = append(cmds, Command{Argv: c.install})
	}
	if preview {
		cmds = append(cmds, Command{Argv: []string{"ufw", "allow", "<port>/tcp", "comment", SSHPortReason}})
	}
	for _, p := range c.ports {
		cmds = append(cmds, ufwPorts{}.openCommand(p, "tcp", SSHPortReason))
	}
	cmds = append(cmds, Command{Argv: []string{"ufw", "default", "deny", "incoming"}},
		Command{Argv: []string{"systemctl", "enable", "--now", "--", ufwPackage}}, Command{Argv: []string{"ufw", "--force", "enable"}})
	if preview || c.want != nil {
		in, _ := json.Marshal(writeInput{Content: c.want})
		cmds = append(cmds, Command{Argv: []string{stepFileWrite, c.h.listPath()}, Builtin: true, Secret: in, SecretLabel: contentLabel})
	}
	return cmds
}

func (c *enableChange) capture(ctx context.Context) (json.RawMessage, error) {
	h := c.h
	if hostfirewall.ToEnable(h.Env.FS) != fwUFW {
		return nil, Refusef("qhost turns on ufw on Debian and Ubuntu and firewalld on the RHEL family; this host is neither")
	}
	if err := h.refuseLedFirewall(ctx); err != nil {
		return nil, err
	}
	var err error
	if c.ports, err = h.portsToKeep(ctx); err != nil {
		return nil, err
	}
	c.st.SSH = c.ports
	c.st.Installed = !hostfirewall.PackageInstalled(h.Env.FS, ufwPackage)
	if !c.st.Installed {
		out, _ := h.Env.Run(ctx, "systemctl", "is-enabled", ufwPackage)
		if u := strings.TrimSpace(string(out)); u == "enabled" || u == "disabled" {
			c.st.Unit = u
		}
	}
	if err := c.captureFiles(ctx); err != nil {
		return nil, err
	}
	return json.Marshal(c.st)
}

// portsToKeep are the ports of the SSH server, which stay open; without them the firewall would cut the login.
func (h FirewallHost) portsToKeep(ctx context.Context) ([]int, error) {
	ssh, err := h.SSHPorts(ctx)
	if err != nil || len(ssh) == 0 {
		return nil, Refusef("qhost cannot read the port of the SSH server (sshd -T), so it cannot keep your login open and does not turn the firewall on")
	}
	ports := slices.Clone(ssh)
	slices.Sort(ports)
	return slices.Compact(ports), nil
}

// captureFiles reads the files before the change and, where the folder of the list exists, builds the list after it.
func (c *enableChange) captureFiles(ctx context.Context) error {
	for _, p := range c.h.enableFiles() {
		if p == c.h.listPath() {
			if _, err := os.Stat(c.h.Root + firewallDir); err != nil {
				continue
			}
			if _, _, err := hostfirewall.ReadPortsFile(p); err != nil {
				return Refusef("%v; qhost leaves it as it is", err)
			}
		}
		f, err := captureFileOrMissingFolder(p)
		if err != nil {
			return err
		}
		c.st.Files = append(c.st.Files, f)
	}
	ports, _ := ufwPorts{c.h.Env}.openPorts() // none while ufw is not installed
	for _, p := range c.ports {
		if !slices.ContainsFunc(ports, func(o hostfirewall.OpenPort) bool { return o.Port == p && o.Protocol == "tcp" }) {
			ports = append(ports, hostfirewall.OpenPort{Port: p, Protocol: "tcp", Reason: SSHPortReason})
		}
	}
	if len(c.st.Files) > 0 && c.st.Files[len(c.st.Files)-1].Path == c.h.listPath() {
		// ufw loads a block of the firewall for containers left in its files when it is turned on; a ufw this
		// change installs has none.
		on := false
		if !c.st.Installed {
			var err error
			if _, on, err = c.h.readBlockFiles(); err != nil {
				return err
			}
		}
		c.want = hostfirewall.PortsFileContent(sortedPorts(ports), on)
		c.st.Files[len(c.st.Files)-1].writes(ctx, c.want)
	}
	return nil
}

// refuseLedFirewall refuses when ufw is on already, which is done, or another firewall leads the host: Plesk, firewalld,
// the nftables service or rules of iptables that nothing of ufw, Docker or a ban list wrote.
func (h FirewallHost) refuseLedFirewall(ctx context.Context) error {
	other := ""
	switch {
	case hostfirewall.UFWEnabled(ctx, h.Env):
		return Refusef("ufw is turned on already, so there is nothing to do")
	case hostfirewall.ToEnable(h.Env.FS) == fwFirewalld && hostfirewall.FirewalldLeads(ctx, h.Env):
		return Refusef("firewalld is turned on already, so there is nothing to do")
	case hostfirewall.PleskLeads(h.Env.FS):
		other = "the firewall module of Plesk"
	case hostfirewall.FirewalldLeads(ctx, h.Env):
		other = "firewalld"
	case hostfirewall.ServiceActive(ctx, h.Env, "nftables"):
		other = "nftables"
	case h.handLoadedIptables(ctx):
		other = "rules of iptables"
	default:
		return nil
	}
	return Refusef("another firewall (%s) leads this host, and qhost only assesses it: it turns a firewall on only where none leads, "+
		"so that two firewalls never fight over the rules", other)
}

// handLoadedIptables reports a policy that drops incoming connections or a rule in INPUT that does not jump to a chain
// of ufw, Docker or a ban list (fail2ban, CrowdSec). It reads nothing it cannot read: without a reading there is none.
func (h FirewallHost) handLoadedIptables(ctx context.Context) bool {
	out, err := h.Env.Run(ctx, "iptables", "-S", "INPUT")
	if err != nil {
		return false
	}
	for _, l := range strings.Split(string(out), "\n") {
		f := strings.Fields(l)
		switch {
		case len(f) == 3 && f[0] == "-P":
			if f[2] != "ACCEPT" {
				return true
			}
		case len(f) > 2 && f[0] == "-A":
			target := f[len(f)-1]
			if !slices.ContainsFunc([]string{"ufw", "DOCKER", "f2b-", "crowdsec"}, func(p string) bool { return strings.HasPrefix(target, p) }) {
				return true
			}
		}
	}
	return false
}

func (c *enableChange) seal(context.Context) (json.RawMessage, error) {
	for i := range c.st.Files {
		if c.st.Files[i].Path == c.h.Root+ufwConf {
			continue // ufw writes it again when it is turned off, so the undo puts it back whatever it holds then
		}
		after, err := resultOf(c.st.Files[i].Path)
		if errors.As(err, new(missingFolderError)) {
			err = nil // the change failed before ufw brought its folder
		}
		if err != nil {
			return nil, err
		}
		c.st.Files[i].After = &after
	}
	return json.Marshal(c.st)
}

func (c *enableChange) check(ctx context.Context) error {
	h := c.h
	if !hostfirewall.UFWEnabled(ctx, h.Env) {
		return fmt.Errorf("ufw is not turned on after the change")
	}
	if def, err := fs.ReadFile(h.Env.FS, "etc/default/ufw"); err != nil || !strings.Contains(string(def), `DEFAULT_INPUT_POLICY="DROP"`) {
		return fmt.Errorf("ufw does not block incoming connections by default after the change")
	}
	open, err := ufwPorts{h.Env}.openPorts()
	if err != nil {
		return err
	}
	for _, p := range c.ports {
		if !slices.ContainsFunc(open, func(o hostfirewall.OpenPort) bool { return o.Port == p && o.Protocol == "tcp" }) {
			return fmt.Errorf("ufw does not show port %d (tcp) of the SSH server open after the change", p)
		}
	}
	if c.want != nil {
		if got, err := os.ReadFile(h.listPath()); err != nil || string(got) != string(c.want) {
			return fmt.Errorf("%s does not hold the list of open ports after the change", hostfirewall.PortsFile)
		}
	}
	return nil
}

// inverseEnable takes the change back in the firewall it was made in.
func (h FirewallHost) inverseEnable(prev json.RawMessage) (Plan, error) {
	var st enableState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	switch st.Firewall {
	case "":
		return h.inverseEnableUFW(st)
	case fwFirewalld:
		return h.inverseEnableFirewalld(st)
	}
	return Plan{}, fmt.Errorf("the recorded state of the firewall is not usable")
}

// inverseEnableUFW turns ufw off and puts the recorded files back. Its Commands are also the way back from a failed change.
func (h FirewallHost) inverseEnableUFW(st enableState) (Plan, error) {
	bad := fmt.Errorf("the recorded state of ufw is not usable")
	if st.Unit != "" && st.Unit != "enabled" && st.Unit != "disabled" || st.Installed && st.Unit != "" || len(st.Files) == 0 {
		return Plan{}, bad
	}
	cmds, err := h.restoreEnableFiles(st)
	if err != nil {
		return Plan{}, err
	}
	if st.Unit == "disabled" {
		cmds = append(cmds, Command{Argv: []string{"systemctl", "disable", "--", ufwPackage}})
	}
	sentence := "Take the change back: turn ufw off and put its files and the list of open ports back as they were."
	if st.Installed {
		_, remove, err := pkgmgr.Commands(pkgmgr.Env{FS: h.Env.FS}, pkgmgr.OpRemove, []string{ufwPackage})
		if err != nil || len(remove) != 1 {
			return Plan{}, bad
		}
		cmds = append(cmds, Command{Argv: remove[0]})
		sentence += " Remove the package ufw, which the change installed."
	}
	return Plan{Sentence: sentence, Commands: cmds, Check: func(ctx context.Context) error {
		if hostfirewall.UFWEnabled(ctx, h.Env) {
			return fmt.Errorf("ufw is still turned on after the change")
		}
		return nil
	}}, nil
}

// restoreEnableFiles are the steps that turn ufw off and put the recorded files back.
func (h FirewallHost) restoreEnableFiles(st enableState) ([]Command, error) {
	var cmds []Command
	if !st.Missing {
		cmds = append(cmds, Command{Argv: []string{"ufw", "--force", "disable"}})
	}
	known := h.enableFiles()
	for _, f := range st.Files {
		if !slices.Contains(known, f.Path) || checkFileState(f) != nil {
			return nil, fmt.Errorf("the recorded state of ufw is not usable")
		}
		if !f.Existed && (f.After == nil || !f.After.Exists) {
			continue // the change never wrote it, or it is ufw.conf, which the package keeps and ufw turned off
		}
		restore, err := restoreCommand(f)
		if err != nil {
			return nil, err
		}
		cmds = append(cmds, restore)
	}
	return cmds, nil
}
