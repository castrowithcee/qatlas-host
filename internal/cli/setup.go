package cli

import (
	"context"
	"os"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"

	"github.com/castrowithcee/qatlas-host/internal/areas"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

const setupLong = "Opens the terminal interface on the page Security > First setup, which secures a new host step by step.\n" +
	"Each step reads the host first, shows what is done and offers only what is missing; on a host that is set up\n" +
	"already every step shows as done and nothing changes. Every change asks first with a sentence and the exact\n" +
	"commands and runs as an action of 'qhost host apply' (see 'qhost help host-admin'):\n\n" +
	"1. An administrator: user.create with a password (typed, or random and shown once; it must be changed at the first\n" +
	"   login), user.set-admin and user.add-key with keys that are pasted or taken over from the keys of root.\n" +
	"2. A test: qhost waits for a new SSH login of the administrator. The next steps turn off the login as root, so they\n" +
	"   run from that login: run 'sudo qhost setup' there.\n" +
	"3. ssh.harden: keys only, no password, no login as root.\n" +
	"4. user.lock root: the password of root is locked.\n" +
	"5. Optional: ssh.port moves SSH to another port, confirmed from a new login through that port, where\n" +
	"   'sudo qhost setup' confirms it and finishes the move with ssh.port-finish.\n\n" +
	"After that the setup offers more basics, one step at a time. Each shows what it recommends, runs only after your\n" +
	"answer and can be skipped with s; a step that is done is shown as done and not offered:\n\n" +
	"6. firewall.enable turns ufw on with SSH open (Debian and Ubuntu, where no other firewall leads), taken back after\n" +
	"   10 minutes unless a new login confirms it ('sudo qhost setup' there). With Docker, firewall.containers follows.\n" +
	"   Another firewall (nftables, iptables, firewalld, Plesk) is not taken over here: see Security > Firewall.\n" +
	"7. updates.auto-setup sets up automatic security updates without restart, at the time of the schedule.\n" +
	"8. recipe.install fail2ban blocks addresses with repeated failed logins (apt systems; skipped where fail2ban or\n" +
	"   CrowdSec runs).\n" +
	"9. The purpose areas: which of Deployment and Control this host shows (see 'qhost help areas').\n\n" +
	"The setup ends with a list of what is still open and where to do it, and points to backups and the VPN.\n\n" +
	"It needs root and a terminal on standard input and output. Only a person runs it: --agent and a process without a\n" +
	"terminal are refused."

// firstSetupSource is what the first setup reads on this host; tests replace it.
var firstSetupSource = func() *tui.FirstSetup {
	host := firstsetup.DefaultHost()
	host.Facts = func(ctx context.Context) firstsetup.Facts {
		f := firstsetup.ReadFacts(ctx)
		readFirewallFacts(ctx, &f)
		f.AreasOpen = !deployPresent() && !slices.ContainsFunc(areas.Known, func(a string) bool { return readAreaState(a).Chosen })
		return f
	}
	return &tui.FirstSetup{
		Detect: host.Detect,
		RootKeys: func() ([]hostchange.Key, error) {
			keys, _, err := firstsetup.RootKeys("")
			return keys, err
		},
		NewSession:  func(uid int, since time.Time) (bool, error) { return firstsetup.NewSession("/proc", uid, since) },
		LoginPort:   callerLoginPort,
		SuggestPort: func() int { p, _ := suggestSSHPort(); return p },
		ActingUID:   sudoUID(),
		SetArea: func(area string, on bool) error {
			err := areas.Write(areaFile(), area, on)
			_ = recordLocalCtx(context.Background(), control.LocalAreaSwitch, err)
			return err
		},
	}
}

// readFirewallFacts reads which firewall leads and whether Docker's ports still pass ufw. The firewall for containers
// needs the folder of the deploy service, as firewall.containers does.
func readFirewallFacts(ctx context.Context, f *firstsetup.Facts) {
	r := firewall.Read(ctx, firewall.SystemEnv(), nil)
	switch r.Kind {
	case firewall.KindNone, firewall.KindUFW:
	default:
		f.OtherFirewall = string(r.Kind)
	}
	_, deployDir := os.Stat("/etc/qhost-deploy")
	f.ContainersOff = r.Kind == firewall.KindUFW && r.ContainerFirewall == firewall.ContainersOff &&
		r.DockerBackend == firewall.DockerIptables && deployDir == nil
}

func newSetupCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "setup",
		Short: "Secure a new host step by step: an administrator with an SSH key, then no login with a password or as root, then firewall, updates, fail2ban and areas (needs root)",
		Long:  setupLong,
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := requireTerminalPerson(program, "the first setup",
				"Do not run this yourself; ask the person who runs the host to run 'sudo qhost setup' at a terminal."); err != nil {
				return err
			}
			if err := requireRoot("setup"); err != nil {
				return err
			}
			in, out, ok := terminalStreams(c.OutOrStdout())
			if !ok {
				return usageFailure("the first setup needs a terminal on standard input and standard output", "Run 'sudo qhost setup' in a terminal.")
			}
			opts, err := interfaceOptions(newEngineBackend().withVersion(version), in, out)
			if err != nil {
				return err
			}
			opts.FirstSetup = firstSetupSource()
			return startInterface(opts, "sudo qhost setup")
		},
	}
}
