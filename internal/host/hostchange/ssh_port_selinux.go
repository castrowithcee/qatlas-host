package hostchange

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// Where SELinux runs, sshd may listen only on ports of the type ssh_port_t. ssh.port gives the new port that type with
// semanage before SSH reads its configuration again, and its undo takes it away once SSH left the port. The policy
// itself and the mode of SELinux stay as they are.
const (
	sshPortType     = "ssh_port_t"
	semanagePackage = "policycoreutils-python-utils"
)

// commonPortTypes are the types the policy gives every port that no service claims.
var commonPortTypes = []string{"port_t", "reserved_port_t", "hi_reserved_port_t", "unreserved_port_t", "ephemeral_port_t"}

// selinuxActive tells whether SELinux runs, enforcing or permissive.
func (h SSHHost) selinuxActive() bool {
	if h.Env.FS == nil {
		return false
	}
	_, err := fs.Stat(h.Env.FS, "sys/fs/selinux/enforce")
	return err == nil
}

// previewService names the unit of SSH before anything is read as root: sshd where dnf is the package manager.
func (h SSHHost) previewService() string {
	if h.Env.FS == nil {
		return ""
	}
	if be := pkgmgr.Detect(pkgmgr.Env{FS: h.Env.FS}); be != nil && be.Name() == "dnf" {
		return "sshd"
	}
	return ""
}

func (h SSHHost) hasSemanage() bool {
	return slices.ContainsFunc([]string{"usr/sbin/semanage", "usr/bin/semanage"}, func(p string) bool {
		_, err := fs.Stat(h.Env.FS, p)
		return err == nil
	})
}

// labelCommands give the port the type of SSH; a host without semanage gets its package first.
func (h SSHHost) labelCommands(port int) []Command {
	var cmds []Command
	if !h.hasSemanage() {
		if _, argv, err := pkgmgr.Commands(pkgmgr.Env{FS: h.Env.FS}, pkgmgr.OpInstall, []string{semanagePackage}); err == nil && len(argv) == 1 {
			cmds = append(cmds, Command{Argv: argv[0]})
		}
	}
	return append(cmds, Command{Argv: []string{"semanage", "port", "--add", "--type", sshPortType, "--proto", "tcp", strconv.Itoa(port)}})
}

func unlabelCommand(port int) Command {
	return Command{Argv: []string{"semanage", "port", "--delete", "--proto", "tcp", strconv.Itoa(port)}}
}

func labelSentence(port int) string {
	return fmt.Sprintf("SELinux runs on this host and lets sshd listen only on ports of the type %s, so qhost first gives port %d that type "+
		"with semanage, unless it has it, and the take-back removes it again; SELinux stays on. semanage comes with the package %s, which qhost "+
		"installs when it is missing and keeps. ", sshPortType, port, semanagePackage)
}

// captureLabel leaves the label out where the port has the type already and refuses a port the policy gives another
// service. Without semanage the types cannot be read yet; semanage itself then refuses a port that is taken.
func (c *sshPortChange) captureLabel(ctx context.Context) error {
	c.label = nil
	if !c.h.selinuxActive() {
		return nil
	}
	if c.h.hasSemanage() {
		types, err := c.h.portTypes(ctx, c.st.Port)
		if err != nil {
			return err
		}
		if slices.Contains(types, sshPortType) {
			return nil
		}
		if i := slices.IndexFunc(types, func(t string) bool { return !slices.Contains(commonPortTypes, t) }); i >= 0 {
			return Refusef("SELinux keeps port %d for another service (type %s), so sshd may not listen on it; choose another port", c.st.Port, types[i])
		}
	}
	c.label = c.h.labelCommands(c.st.Port)
	return nil
}

// sealLabel records the label only once it is there, so that the way back of a change that failed before removes none.
func (c *sshPortChange) sealLabel(ctx context.Context) {
	if len(c.label) > 0 {
		types, _ := c.h.portTypes(ctx, c.st.Port)
		c.st.Label = slices.Contains(types, sshPortType)
	}
}

// portTypes are the SELinux types of the TCP port, as semanage lists them.
func (h SSHHost) portTypes(ctx context.Context, port int) ([]string, error) {
	out, err := h.Env.Run(ctx, "semanage", "port", "--list", "--noheading")
	if err != nil {
		return nil, Refusef("the SELinux types of the ports cannot be read with semanage port --list")
	}
	var types []string
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(strings.ReplaceAll(line, ",", " "))
		if len(f) < 3 || f[1] != "tcp" {
			continue
		}
		if slices.ContainsFunc(f[2:], func(span string) bool { return inPortSpan(span, port) }) {
			types = append(types, f[0])
		}
	}
	return types, nil
}

// inPortSpan tells whether port lies in span, a port or a range such as 1024-32767.
func inPortSpan(span string, port int) bool {
	low, high, ranged := strings.Cut(span, "-")
	if !ranged {
		high = low
	}
	a, errA := strconv.Atoi(low)
	b, errB := strconv.Atoi(high)
	return errA == nil && errB == nil && a <= port && port <= b
}
