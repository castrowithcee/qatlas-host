package backupcompare

import (
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

func itoa(n int) string { return strconv.Itoa(n) }

// accountRule compares the accounts that people made, by name: the files of an account belong to its number.
func accountRule(c *collector, old, here hostdescription.Description) {
	var moved, taken []string
	for _, o := range old.Access.Accounts {
		if o.System {
			continue
		}
		if i := slices.IndexFunc(here.Access.Accounts, func(h hostdescription.Account) bool { return h.Name == o.Name }); i >= 0 {
			if here.Access.Accounts[i].UID != o.UID {
				moved = append(moved, Mask(o.Name)+" "+itoa(o.UID)+" to "+itoa(here.Access.Accounts[i].UID))
			}
		} else if j := slices.IndexFunc(here.Access.Accounts, func(h hostdescription.Account) bool { return h.UID == o.UID }); j >= 0 {
			taken = append(taken, Mask(o.Name)+" "+itoa(o.UID)+" is "+Mask(here.Access.Accounts[j].Name))
		}
	}
	if len(taken) > 0 {
		c.conflict("account-number", "accounts", "The account comes back with a new number and the owners of its files are rewritten at the restore.",
			"The numbers of %d accounts are used here by other accounts (%s): files would belong to the wrong person if copied as they are.",
			len(taken), nameList(taken))
	}
	if len(moved) > 0 {
		c.info("account-uid", "accounts", "The account keeps this server's number; owners of restored files are rewritten.",
			"%d accounts exist here with other numbers (%s).", len(moved), nameList(moved))
	}
}

func groupRule(c *collector, old, here hostdescription.Description) {
	var taken []string
	for _, o := range old.Access.Groups {
		if o.System || slices.ContainsFunc(here.Access.Groups, func(h hostdescription.Group) bool { return h.Name == o.Name }) {
			continue
		}
		if j := slices.IndexFunc(here.Access.Groups, func(h hostdescription.Group) bool { return h.GID == o.GID }); j >= 0 {
			taken = append(taken, Mask(o.Name)+" "+itoa(o.GID)+" is "+Mask(here.Access.Groups[j].Name))
		}
	}
	if len(taken) > 0 {
		c.conflict("group-number", "accounts", "The group comes back with a new number and the group owners of its files are rewritten at the restore.",
			"The numbers of %d groups are used here by other groups (%s).", len(taken), nameList(taken))
	}
}

// portRule finds published ports of containers of the old server that something already uses here, and a different SSH port.
func portRule(c *collector, old, here hostdescription.Description) {
	var busy []string
	sameServer := old.System.OriginID != "" && old.System.OriginID == here.System.OriginID
	for _, o := range old.Network.Ports {
		// Only the published ports of containers, which the stacks bring along, can collide; services of the host exist on every server.
		if sameServer || o.Origin != firewall.OriginContainer {
			continue
		}
		for _, h := range here.Network.Ports {
			if h.Origin != firewall.OriginFirewall && h.Protocol == o.Protocol && h.Port == o.Port && !slices.Contains(busy, o.Protocol+"/"+itoa(o.Port)) {
				busy = append(busy, Mask(o.Protocol)+"/"+itoa(o.Port))
			}
		}
	}
	if len(busy) > 0 {
		c.conflict("ports", "network", "Move the stack to another port or stop what listens here before you start it.",
			"The old server listened on %s, which something here already uses: a restored stack may not start.", nameList(busy))
	}
	if len(old.Access.SSHPorts) > 0 && len(here.Access.SSHPorts) > 0 && !slices.Equal(old.Access.SSHPorts, here.Access.SSHPorts) {
		c.info("ssh-port", "network", "Keep this server's SSH port open; the firewall rules come back last, with a time to take them back.",
			"SSH listened on %v on the old server and listens on %v here.", old.Access.SSHPorts, here.Access.SSHPorts)
	}
}
