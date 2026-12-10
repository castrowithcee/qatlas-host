package uninstall

import (
	"context"
	"fmt"
	"os"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// planFirewall adds the removal of the block of the firewall for containers from the files of ufw. ufw is reloaded
// afterwards, which does nothing while it is turned off, and the chain DOCKER-USER, which a reload does not empty,
// loses the rules of the block. The ports opened in ufw stay open: they are rules of ufw like any other.
// The list of open ports for the deploy instances then says that the firewall for containers is off.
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
	list, err := hostfirewall.ReadPortsList(h.path(hostfirewall.PortsFile))
	if err != nil {
		return fmt.Errorf("%s: %w; nothing was changed", hostfirewall.PortsFile, err)
	}
	if list.Exists {
		plan.Steps = append(plan.Steps, Step{Command: "set container_firewall to false in " + hostfirewall.PortsFile,
			do: func(context.Context) error { return h.listContainersOff() }})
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
