package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
)

// restoreOldFirewall and restoreFirewall read the firewall files of a snapshot and this server; tests replace both.
var (
	restoreOldFirewall = hostchange.ReadOldFirewall
	restoreFirewall    = hostchange.CheckRestoreFirewall
)

const backupRestoreFirewallLong = "restore-firewall opens the ports of the old server in the firewall of this one. It reads the rules of the old\n" +
	"server (ufw, firewalld, nftables or iptables) and the reasons qhost kept for them from the snapshot and lists each\n" +
	"port that everyone could reach there. They are opened with the firewall of this server, ufw or firewalld, also\n" +
	"when the old one had another. A rule that is no plain opening of a port is listed with the reason and not taken\n" +
	"over. Run this step last, when what listens on the ports is back.\n\n" +
	"After your yes it runs the action backup.restore-firewall as root. --confirm skips the question; where nobody can\n" +
	"answer, it changes nothing (exit code 2).\n\n" +
	"Every rule that is here stays, and no port is closed. How SSH of this server is reached never changes. The SSH\n" +
	"port of the old server is left out unless you name it with --add, when SSH does not listen there here. A port\n" +
	"that a rule here blocks for everyone stays blocked. Without a firewall that is on, the step refuses: turn one on\n" +
	"with 'sudo qhost host apply firewall.enable' and confirm it first.\n\n" +
	"All ports are one change with a deadline. Log in anew and confirm it with 'sudo qhost host confirm <id>', or it\n" +
	"is taken back after 10 minutes, also when your session ends or the server restarts: exactly the ports this step\n" +
	"opened are closed and the reasons are as before. --revert-after sets another time from 1m to 24h.\n\n" +
	"--skip and --add take the id of an entry and can be repeated. A second run changes nothing twice. The\n" +
	"snapshot counts as foreign input. An agent cannot run this command."

func newBackupRestoreFirewallCommand(program *cobracli.Program) *cobra.Command {
	return newRestoreStepWith(program, "restore-firewall", "Open the ports of the old server from a snapshot in the firewall of this one (needs root)",
		backupRestoreFirewallLong, hostchange.ActionBackupRestoreFirewall, firewallStep, restoreOptions{deadline: true})
}

func firewallStep(ctx context.Context, target, snapshot string) ([]hostrestore.Entry, error) {
	rec, err := compareRecord(ctx, target, snapshot)
	if err != nil {
		return nil, err
	}
	desc, err := hostrestore.Description(rec)
	if err != nil {
		return nil, err
	}
	old, err := restoreOldFirewall(ctx, target, snapshot)
	if err != nil {
		return nil, err
	}
	return hostrestore.Firewall(ctx, desc, old, func(ctx context.Context, sshThere []int, openings []hostchange.OldOpening) ([]hostchange.RestoreCheck, error) {
		return restoreFirewall(ctx, old, sshThere, openings)
	})
}
