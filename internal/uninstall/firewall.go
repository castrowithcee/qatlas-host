package uninstall

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// planFirewall adds the removal of the block of the firewall for containers from the files of ufw. ufw is reloaded
// afterwards, which does nothing while it is turned off, and the chain DOCKER-USER, which a reload does not empty,
// loses the rules of the block. The ports opened in ufw stay open: they are rules of ufw like any other.
// The list of open ports for the deploy instances then says that the firewall for containers is off, under firewalld
// as well where the table goes.
func (h Host) planFirewall(plan *Plan, exists func(string) (bool, error)) error {
	for _, p := range hostfirewall.AfterRules {
		ok, err := exists(p)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		data, err := os.ReadFile(h.path(p))
		if err != nil {
			return fmt.Errorf("read %s: %w", p, err)
		}
		if !hostfirewall.HasContainerBlock(data) {
			continue
		}
		if _, err := hostfirewall.SetContainerBlock(data, ""); err != nil {
			return fmt.Errorf("%s: %w; nothing was changed", p, err)
		}
		plan.ContainerFirewall = true
		plan.Steps = append(plan.Steps, Step{Command: "remove the block of qhost for containers from " + p,
			do: func(context.Context) error { return h.removeBlock(p) }})
	}
	if !plan.ContainerFirewall {
		return nil
	}
	if err := h.planListOff(plan); err != nil {
		return err
	}
	plan.Steps = append(plan.Steps, Step{Command: "ufw reload", do: func(ctx context.Context) error { return h.run(ctx, "ufw", "reload") }})
	for _, program := range []string{"iptables", "ip6tables"} {
		plan.Steps = append(plan.Steps, Step{Command: program + " -F DOCKER-USER if the chain exists", do: func(ctx context.Context) error {
			if h.run(ctx, program, "-S", "DOCKER-USER") != nil {
				return nil
			}
			return h.run(ctx, program, "-F", "DOCKER-USER")
		}})
	}
	return nil
}

// planListOff adds the step that sets container_firewall to false in the list of open ports, once, where the list
// exists. A damaged list stops the plan before anything changes.
func (h Host) planListOff(plan *Plan) error {
	command := "set container_firewall to false in " + hostfirewall.PortsFile
	for _, st := range plan.Steps {
		if st.Command == command {
			return nil
		}
	}
	list, err := hostfirewall.ReadPortsList(h.path(hostfirewall.PortsFile))
	if err != nil {
		return fmt.Errorf("%s: %w; nothing was changed", hostfirewall.PortsFile, err)
	}
	if list.Exists {
		plan.Steps = append(plan.Steps, Step{Command: command, do: func(context.Context) error { return h.listContainersOff() }})
	}
	return nil
}

// listContainersOff writes the list of open ports again, in the current format and with the firewall for containers
// off, in place so that owner and mode stay. The ports stay as they are.
func (h Host) listContainersOff() error {
	list, err := hostfirewall.ReadPortsList(h.path(hostfirewall.PortsFile))
	if err != nil || !list.Exists {
		return err
	}
	info, err := os.Stat(h.path(hostfirewall.PortsFile))
	if err != nil {
		return err
	}
	return os.WriteFile(h.path(hostfirewall.PortsFile), hostfirewall.PortsFileContent(list.Ports, false), info.Mode().Perm())
}

// removeBlock removes the block from the regular file p in place, so that its owner and mode stay.
func (h Host) removeBlock(p string) error {
	info, err := os.Lstat(h.path(p))
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", p)
	}
	data, err := os.ReadFile(h.path(p))
	if err != nil {
		return err
	}
	out, err := hostfirewall.SetContainerBlock(data, "")
	if err != nil {
		return err
	}
	return os.WriteFile(h.path(p), out, info.Mode().Perm())
}

// firewallSentence says what goes of the firewall for containers.
func (p Plan) firewallSentence() string {
	s := ""
	if p.ContainerFirewall {
		s += " The rules of the firewall for containers are removed from /etc/ufw/after.rules and /etc/ufw/after6.rules, ufw is reloaded and the chain DOCKER-USER is emptied, so ports that containers publish are reached in front of the rules of ufw again; the ports opened in ufw stay open."
	}
	if p.ContainerTable {
		s += " The firewall for containers under firewalld goes: the unit " + hostfirewall.ContainerUnit + " is stopped and disabled, the nftables table " +
			hostfirewall.ContainerTableName + " is removed and the unit and " + hostfirewall.ContainerTableFile + " are deleted, so ports that containers " +
			"publish are reached past the zones of firewalld again; firewalld is not reloaded and the ports opened in it stay open."
	}
	if s != "" {
		s += " The list of open ports in " + hostfirewall.PortsFile + ", if there is one, then says that the firewall for containers is off."
	}
	return s
}

// containerTableFiles are the unit and the file of the table of the firewall for containers under firewalld.
func containerTableFiles() []string {
	return []string{hostfirewall.ContainerUnitPath, hostfirewall.ContainerTableFile}
}

// planContainerTable adds the removal of the table of the firewall for containers under firewalld where its unit or
// file is there: the unit is stopped and disabled, the table removed where nftables holds it and both files deleted.
// A unit found sets reload, because systemd must read the units again. The ports opened in firewalld stay open.
func (h Host) planContainerTable(plan *Plan, reload *bool, exists func(string) (bool, error), file func(string) error) error {
	unit, err := exists(hostfirewall.ContainerUnitPath)
	if err != nil {
		return err
	}
	table, err := exists(hostfirewall.ContainerTableFile)
	if err != nil || !unit && !table {
		return err
	}
	plan.ContainerTable = true
	if err := h.planListOff(plan); err != nil {
		return err
	}
	if unit {
		plan.Steps = append(plan.Steps, Step{Command: "systemctl disable --now " + hostfirewall.ContainerUnit, do: func(ctx context.Context) error {
			return h.run(ctx, "systemctl", "disable", "--now", hostfirewall.ContainerUnit)
		}})
		*reload = true
	}
	name := hostfirewall.ContainerTableName
	plan.Steps = append(plan.Steps, Step{Command: "nft delete table " + name + " if nftables holds it", do: func(ctx context.Context) error {
		if h.run(ctx, "nft", append([]string{"list", "table"}, strings.Fields(name)...)...) != nil {
			return nil
		}
		return h.run(ctx, "nft", append([]string{"delete", "table"}, strings.Fields(name)...)...)
	}})
	for _, p := range containerTableFiles() {
		if err := file(p); err != nil {
			return err
		}
	}
	return nil
}
