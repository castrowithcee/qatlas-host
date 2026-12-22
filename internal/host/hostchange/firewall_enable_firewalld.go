package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// On the RHEL family firewall.enable turns firewalld on. The port of SSH goes into the default zone while firewalld is
// still off, so that no moment without it exists. A running Docker joins firewalld only when it starts, so it is
// restarted after the firewall came or went; without that its containers lose their network.

const (
	firewallOfflineCmd = "firewall-offline-cmd"
	firewalldZones     = "/etc/firewalld/zones"
	// firewalldFirstZone is the default zone of a firewalld that was just installed.
	firewalldFirstZone = "public"
)

// enableFirewalld is one turning on of firewalld, planned as enableChange is for ufw.
type enableFirewalld struct {
	h       FirewallHost
	st      enableState
	install []string
	ports   []int
	// opens are the options that open the ports of SSH in the zone; wantReasons and wantList are the files after the
	// change, nil when they stay.
	opens                 []string
	wantReasons, wantList []byte
}

func (h FirewallHost) planEnableFirewalld() Plan {
	c := &enableFirewalld{h: h, st: enableState{Firewall: fwFirewalld}}
	c.st.Installed = !h.hasFirewalld()
	c.st.Docker = h.Env.Run != nil && hostfirewall.ServiceActive(context.Background(), h.Env, "docker")
	if _, argv, err := pkgmgr.Commands(pkgmgr.Env{FS: h.Env.FS}, pkgmgr.OpInstall, []string{fwFirewalld}); err == nil && len(argv) == 1 {
		c.install = argv[0]
	}
	sentence := fmt.Sprintf("Turn on the firewall firewalld, as no firewall leads this host yet. qhost installs the package firewalld if it is "+
		"missing, opens the port of the SSH server in its default zone while it is still off, so that your login stays possible, lets "+
		"firewalld start at boot and starts it. Every other incoming connection is blocked then, except what the zone of the system opens "+
		"itself. The reason %q of a port other than 22 goes into %s and the list of open ports into %s where %s exists. ",
		SSHPortReason, hostfirewall.ReasonsFile, hostfirewall.PortsFile, firewallDir)
	if c.st.Docker {
		sentence += "Docker runs here and joins firewalld only when it starts, so qhost restarts it: its containers stop for a moment, and one " +
			"without a restart policy stays stopped. "
	}
	sentence += fmt.Sprintf("Unless a new login confirms the change with qhost host confirm, it is taken back after %s, so that a mistake cannot "+
		"lock you out. Undo turns firewalld off again, puts its files back and removes the package if this change installed it.", FirewallEnableRevertAfter)
	return Plan{
		Sentence:    sentence,
		Commands:    c.commands(true),
		Capture:     c.capture,
		Resolve:     func(context.Context) ([]Command, error) { return c.commands(false), nil },
		Seal:        c.seal,
		Check:       c.check,
		RevertAfter: FirewallEnableRevertAfter,
	}
}

func (h FirewallHost) hasFirewalld() bool {
	if h.Env.FS == nil {
		return false
	}
	_, err := fs.Stat(h.Env.FS, "usr/sbin/firewalld")
	return err == nil
}

func (h FirewallHost) zonePath(zone string) string {
	return h.Root + firewalldZones + "/" + zone + ".xml"
}

// commands are the steps; the preview names a placeholder zone and the port of SSH in general.
func (c *enableFirewalld) commands(preview bool) []Command {
	var cmds []Command
	if c.st.Installed && len(c.install) > 0 {
		cmds = append(cmds, Command{Argv: c.install})
	}
	zone, opens := c.st.Zone, c.opens
	if preview {
		zone, opens = zonePlaceholder, []string{"--add-port=<port>/tcp"}
	}
	for _, o := range opens {
		cmds = append(cmds, Command{Argv: []string{firewallOfflineCmd, "--zone=" + zone, o}})
	}
	cmds = append(cmds, Command{Argv: []string{"systemctl", "enable", "--", fwFirewalld}}, Command{Argv: []string{"systemctl", "start", "--", fwFirewalld}})
	if c.st.Docker {
		cmds = append(cmds, restartDocker())
	}
	write := func(path string, content []byte) {
		if preview || content != nil {
			in, _ := json.Marshal(writeInput{Content: content})
			cmds = append(cmds, Command{Argv: []string{stepFileWrite, path}, Builtin: true, Secret: in, SecretLabel: contentLabel})
		}
	}
	write(c.h.reasonsPath(), c.wantReasons)
	write(c.h.listPath(), c.wantList)
	return cmds
}

func restartDocker() Command { return Command{Argv: []string{"systemctl", "restart", "--", "docker"}} }

func (c *enableFirewalld) capture(ctx context.Context) (json.RawMessage, error) {
	h := c.h
	if err := h.refuseLedFirewall(ctx); err != nil {
		return nil, err
	}
	var err error
	if c.ports, err = h.portsToKeep(ctx); err != nil {
		return nil, err
	}
	c.st.SSH = c.ports
	c.st.Installed, c.st.Zone = !h.hasFirewalld(), firewalldFirstZone
	c.st.Docker = hostfirewall.ServiceActive(ctx, h.Env, "docker")
	var listed, services []string
	if !c.st.Installed {
		if listed, services, err = c.readOff(ctx); err != nil {
			return nil, err
		}
	}
	for _, p := range c.ports {
		spec := strconv.Itoa(p) + "/tcp"
		switch {
		case slices.Contains(listed, spec) || p == 22 && slices.Contains(services, firewalldSSH):
		case p == 22:
			c.opens = append(c.opens, "--add-service="+firewalldSSH)
		default:
			c.opens, listed = append(c.opens, "--add-port="+spec), append(listed, spec)
		}
	}
	if err := c.captureFiles(ctx, listed); err != nil {
		return nil, err
	}
	return json.Marshal(c.st)
}

// readOff reads what the firewalld that is installed and off will load: its default zone with the ports and services of
// it, and whether it starts at boot.
func (c *enableFirewalld) readOff(ctx context.Context) (ports, services []string, err error) {
	out, _ := c.h.Env.Run(ctx, "systemctl", "is-enabled", fwFirewalld)
	switch u := strings.TrimSpace(string(out)); u {
	case "enabled", "disabled":
		c.st.Unit = u
	case "masked":
		return nil, nil, Refusef("firewalld is masked on this host, so somebody keeps it off on purpose; run 'sudo systemctl unmask firewalld' first if qhost may turn it on")
	}
	read := func(args ...string) []string {
		out, rerr := c.h.Env.Run(ctx, firewallOfflineCmd, args...)
		if rerr != nil {
			err = Refusef("the configuration of firewalld cannot be read (%s %s)", firewallOfflineCmd, strings.Join(args, " "))
		}
		return strings.Fields(string(out))
	}
	zone := read("--get-default-zone")
	if err != nil || len(zone) != 1 || !hostfirewall.ValidZone(zone[0]) {
		return nil, nil, Refusef("the default zone of firewalld cannot be read with %s", firewallOfflineCmd)
	}
	c.st.Zone = zone[0]
	ports = read("--zone="+c.st.Zone, "--list-ports")
	services = read("--zone="+c.st.Zone, "--list-services")
	return ports, services, err
}

// captureFiles records the files before the change and makes the reasons and the list after it. ports are those of the
// zone once firewalld runs.
func (c *enableFirewalld) captureFiles(ctx context.Context, ports []string) error {
	h := c.h
	reasons, _, err := hostfirewall.ReadReasons(h.Env.FS)
	if err != nil {
		return Refusef("%v; qhost leaves it as it is", err)
	}
	for _, p := range c.ports {
		if slices.Contains(c.opens, "--add-port="+strconv.Itoa(p)+"/tcp") && hostfirewall.ReasonOf(reasons, "tcp", p) == "" {
			reasons = append(reasons, hostfirewall.PortReason{Port: p, Protocol: "tcp", Reason: SSHPortReason})
			c.wantReasons = hostfirewall.ReasonsFileContent(reasons)
		}
	}
	paths := []string{h.zonePath(c.st.Zone)}
	if _, err := fs.Stat(h.Env.FS, strings.TrimPrefix(reasonsDir, "/")); err != nil {
		c.wantReasons = nil
	}
	if c.wantReasons != nil {
		paths = append(paths, h.reasonsPath())
	}
	if _, err := fs.Stat(h.Env.FS, strings.TrimPrefix(firewallDir, "/")); err == nil {
		if _, _, err := hostfirewall.ReadPortsFile(h.listPath()); err != nil {
			return Refusef("%v; qhost leaves it as it is", err)
		}
		c.wantList = hostfirewall.PortsFileContent(hostfirewall.FirewalldOpenPorts(ports, reasons), false)
		paths = append(paths, h.listPath())
	}
	for _, p := range paths {
		f, err := captureFileOrMissingFolder(p)
		if err != nil {
			return err
		}
		switch p {
		case h.reasonsPath():
			f.writes(ctx, c.wantReasons)
		case h.listPath():
			f.writes(ctx, c.wantList)
		}
		c.st.Files = append(c.st.Files, f)
	}
	return nil
}

func (c *enableFirewalld) seal(context.Context) (json.RawMessage, error) {
	for i := range c.st.Files {
		after, err := resultOf(c.st.Files[i].Path)
		if errors.As(err, new(missingFolderError)) {
			err = nil // the change failed before the package brought the folder
		}
		if err != nil {
			return nil, err
		}
		c.st.Files[i].After = &after
	}
	return json.Marshal(c.st)
}

func (c *enableFirewalld) check(ctx context.Context) error {
	env := c.h.Env
	if !hostfirewall.FirewalldLeads(ctx, env) {
		return errors.New("firewalld does not run after the change")
	}
	zone, err := hostfirewall.FirewalldDefaultZone(ctx, env)
	if err != nil {
		return err
	}
	for _, p := range c.ports {
		if open, err := hostfirewall.FirewalldLetsIn(ctx, env, zone, p); err != nil || !open {
			return fmt.Errorf("the zone %s of firewalld does not let port %d (tcp) of the SSH server in after the change", zone, p)
		}
	}
	if c.st.Docker && !hostfirewall.ServiceActive(ctx, env, "docker") {
		return errors.New("Docker does not run after its restart")
	}
	return nil
}

// recordedFirewalldUsable says an undo can use the recorded state.
func (h FirewallHost) recordedFirewalldUsable(st enableState) bool {
	if !slices.Contains([]string{"", "enabled", "disabled"}, st.Unit) || st.Installed && st.Unit != "" || !hostfirewall.ValidZone(st.Zone) {
		return false
	}
	known := []string{h.zonePath(st.Zone), h.reasonsPath(), h.listPath()}
	return len(st.Files) > 0 && !slices.ContainsFunc(st.Files, func(f fileState) bool {
		return !slices.Contains(known, f.Path) || checkFileState(f) != nil
	})
}

// inverseEnableFirewalld turns firewalld off and puts the recorded files back. Its Commands are also the way back from a
// failed change.
func (h FirewallHost) inverseEnableFirewalld(st enableState) (Plan, error) {
	bad := errors.New("the recorded state of firewalld is not usable")
	if !h.recordedFirewalldUsable(st) {
		return Plan{}, bad
	}
	var cmds []Command
	if !st.Missing {
		cmds = append(cmds, Command{Argv: []string{"systemctl", "stop", "--", fwFirewalld}})
	}
	if st.Unit == "disabled" {
		cmds = append(cmds, Command{Argv: []string{"systemctl", "disable", "--", fwFirewalld}})
	}
	for _, f := range st.Files {
		if !f.Existed && (f.After == nil || !f.After.Exists) {
			continue // the change never wrote it
		}
		restore, err := restoreCommand(f)
		if err != nil {
			return Plan{}, err
		}
		cmds = append(cmds, restore)
	}
	sentence := "Take the change back: turn firewalld off and put its zone, the reasons and the list of open ports back as they were."
	// Before the removal, so that a take-back that stops after it left nothing to do.
	if st.Docker {
		cmds = append(cmds, restartDocker())
		sentence += " Restart Docker, so that its containers keep their network."
	}
	if st.Installed {
		_, remove, err := pkgmgr.Commands(pkgmgr.Env{FS: h.Env.FS}, pkgmgr.OpRemove, []string{fwFirewalld})
		if err != nil || len(remove) != 1 {
			return Plan{}, bad
		}
		cmds = append(cmds, Command{Argv: remove[0]})
		sentence += " Remove the package firewalld, which the change installed."
	}
	return Plan{Sentence: sentence, Commands: cmds, Check: func(ctx context.Context) error {
		if hostfirewall.ServiceActive(ctx, h.Env, fwFirewalld) {
			return errors.New("firewalld still runs after the change")
		}
		return nil
	}}, nil
}
