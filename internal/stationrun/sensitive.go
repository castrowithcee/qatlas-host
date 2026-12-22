package stationrun

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
)

// sensitive are the units whose restart can restart or stop the host, open a console or a session on it, end the
// sessions of a user, take the message bus from everything that runs, or touch a way to the host or what guards it: the
// network, SSH, a VPN, the firewall and the programs that ban addresses. A template stands for all its instances.
var sensitive = func() map[string]bool {
	set := map[string]bool{}
	for _, unit := range slices.Concat([]string{
		"systemd-reboot.service", "systemd-poweroff.service", "systemd-halt.service", "systemd-kexec.service",
		"systemd-soft-reboot.service", "systemd-exit.service", "systemd-suspend.service", "systemd-hibernate.service",
		"systemd-hybrid-sleep.service", "systemd-suspend-then-hibernate.service",
		"reboot.target", "poweroff.target", "halt.target", "kexec.target", "soft-reboot.target", "exit.target",
		"ctrl-alt-del.target", "suspend.target", "hibernate.target", "hybrid-sleep.target", "suspend-then-hibernate.target",
		"rescue.target", "emergency.target", "rescue.service", "emergency.service", "debug-shell.service",
		"initrd-switch-root.service",

		ownunits.Template("getty"), ownunits.Template("serial-getty"), ownunits.Template("container-getty"),
		ownunits.Template("autovt"), ownunits.Template("kmsconvt"), "console-getty.service", "display-manager.service",
		ownunits.Template("user"), ownunits.Template("user-runtime-dir"),

		// A watchdog or a fence that is not fed in time restarts the host.
		"watchdog.service", "wd_keepalive.service", "sbd.service", "corosync.service", "pacemaker.service",

		"dbus.service", "dbus-broker.service",

		"ssh.service", "ssh.socket", ownunits.Template("ssh"),
		"tailscaled.service", "headscale.service", ownunits.Template("wg-quick"), "wg-quick.target",
		"zerotier-one.service", "ipsec.service",
		"systemd-logind.service", "systemd-networkd.service", "NetworkManager.service", "networking.service",
		"fail2ban.service",
	}, hostchange.FirewallUnits()) {
		set[unit] = true
	}
	return set
}()

// sensitivePrefixes begin the names of the units of programs that come with several.
var sensitivePrefixes = []string{"sshd", "openvpn", "strongswan", "netbird", "crowdsec"}

func isSensitive(unit string) bool {
	if at := strings.IndexByte(unit, '@'); at >= 0 {
		unit = unit[:at+1] + unit[strings.LastIndexByte(unit, '.'):]
	}
	return sensitive[unit] || slices.ContainsFunc(sensitivePrefixes, func(p string) bool { return strings.HasPrefix(unit, p) })
}

// isProtected is what no order may touch along with its target.
func isProtected(unit string) bool { return ownunits.Is(unit) || isSensitive(unit) }
