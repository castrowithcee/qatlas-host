package cli

import (
	"context"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"

	"github.com/castrowithcee/qatlas-host/internal/areas"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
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
	"6. firewall.enable turns ufw (Debian and Ubuntu) or firewalld (RHEL family) on with SSH open, where no other\n" +
	"   firewall leads, taken back after 10 minutes unless a new login confirms it ('sudo qhost setup' there). With Docker, firewall.containers follows.\n" +
	"   Another firewall (nftables, iptables, Plesk) is not taken over here: see Security > Firewall.\n" +
	"7. On a server without a connected backup target the setup asks whether it replaces another one: it then leads to\n" +
	"   Backups > Restore a host (see 'qhost backup restore-host --help'). Skip it with s.\n" +
	"8. updates.auto-setup sets up automatic security updates without restart, at the time of the schedule.\n" +
	"9. recipe.install fail2ban blocks addresses with repeated failed logins (apt systems; skipped where fail2ban or\n" +
	"   CrowdSec runs).\n" +
	"10. The purpose areas: which of Deployment and Control this host shows (see 'qhost help areas').\n\n" +
	"The setup ends with a list of what is still open and where to do it, and points to backups and the VPN.\n\n" +
	"Setup from a file: --file <path> reads a setup file (a regular file of at most 64 KiB, see 'qhost help profiles'),\n" +
	"and p on the page takes the same text pasted. qhost checks it against the host and shows per entry whether it runs,\n" +
	"is done already, does not fit (with the reason), is not part of the setup (with the place to do it) or is skipped,\n" +
	"with every change and its exact commands. A new administrator without a password in the file gets one typed or a\n" +
	"random one shown once; a password in the file is set and never stored, and the page reminds you that it stands in\n" +
	"plain text in your local file. The recipes of the file are installed, taken over where the tool is there already, or\n" +
	"kept where qhost leads them; a container recipe such as a reverse proxy sets up the deploy service first where none\n" +
	"is, and the ports of the file are opened after them. One confirmation runs all changes this login can run, one after another, with the\n" +
	"steps above as actions of 'qhost host apply'; a change that fails stops the rest. Where a step needs a new login\n" +
	"(the test of the administrator, a new port, the firewall), the run stops there: in the new login the confirmation\n" +
	"of the port or the firewall is asked as usual, then give the file again with --file or paste it. Each time the file\n" +
	"is checked and shown again and needs its own confirmation. The page then lists what the file left open and where to\n" +
	"do it. The file is read into memory only, never written, and overwritten once it is checked.\n\n" +
	"It needs root and a terminal on standard input and output. Only a person runs it: --agent and a process without a\n" +
	"terminal are refused."

// firstSetupSource is what the first setup reads on this host; tests replace it.
var firstSetupSource = func() *tui.FirstSetup {
	host := firstsetup.DefaultHost()
	host.Facts = func(ctx context.Context) firstsetup.Facts {
		f := firstsetup.ReadFacts(ctx)
		readFirewallFacts(ctx, &f)
		f.NoDeploy = !deployInstalled()
		f.RestoreOffer = restoreOfferable()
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
		OpenPorts: setupOpenPorts,
	}
}

// restoreOfferable says that this may be the replacement of another server: nothing of a backup is set up yet.
func restoreOfferable() bool {
	st, err := backuptarget.Read(backupTargetsFile())
	on, onErr := guidedBackupOn()
	return err == nil && onErr == nil && len(st.Targets) == 0 && !on && !restorePending()
}

// setupOpenPorts lists the ports ufw or firewalld opens for everyone, as firewall.open counts them, and says whether firewall.open
// can keep its list of open ports, which lives in the folder of the deploy service.
func setupOpenPorts() ([]string, bool) {
	var open []string
	ctx, env := context.Background(), hostfirewall.SystemEnv()
	rules, _ := hostfirewall.ReadUFWRules(env.FS)
	ports := hostfirewall.OpenPorts(rules)
	if hostfirewall.FirewalldLeads(ctx, env) {
		if zone, err := hostfirewall.FirewalldDefaultZone(ctx, env); err == nil {
			listed, _ := hostfirewall.FirewalldPorts(ctx, env, zone, false)
			ports = hostfirewall.FirewalldOpenPorts(listed, nil)
		}
	}
	for _, p := range ports {
		open = append(open, fmt.Sprintf("%d/%s", p.Port, p.Protocol))
	}
	_, err := os.Stat("/etc/qhost-deploy")
	return open, err == nil
}

// readFirewallFacts reads which firewall leads and whether Docker's ports still pass ufw. The firewall for containers
// needs the folder of the deploy service, as firewall.containers does.
func readFirewallFacts(ctx context.Context, f *firstsetup.Facts) {
	r := firewall.Read(ctx, firewall.SystemEnv(), nil)
	switch r.Kind {
	case firewall.KindNone, firewall.KindUFW:
	case firewall.KindFirewalld:
		f.Firewalld = true
	default:
		f.OtherFirewall = string(r.Kind)
	}
	_, deployDir := os.Stat("/etc/qhost-deploy")
	f.ContainersOff = r.Kind == firewall.KindUFW && r.ContainerFirewall == firewall.ContainersOff &&
		r.DockerBackend == firewall.DockerIptables && deployDir == nil
}

func newSetupCommand(program *cobracli.Program) *cobra.Command {
	var file string
	cmd := &cobra.Command{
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
			if c.Flags().Changed("file") {
				if opts.FirstSetup.File, err = readSetupFile(file); err != nil {
					return err
				}
			}
			return startInterface(opts, "sudo qhost setup")
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "a setup file to check and show on the page; it runs after one confirmation and is never stored")
	return cmd
}

// readSetupFile reads the setup file of --file, a regular file up to the size of a profile. Its errors never carry
// file content.
func readSetupFile(path string) ([]byte, error) {
	if path == "" || path == "-" {
		return nil, usageFailure("--file needs the path of the setup file", "Give the path, for example sudo qhost setup --file setup.yaml.")
	}
	return readProfileFile(path)
}
