package cli

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"

	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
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
	"It needs root and a terminal on standard input and output. Only a person runs it: --agent and a process without a\n" +
	"terminal are refused."

// firstSetupSource is what the first setup reads on this host; tests replace it.
var firstSetupSource = func() *tui.FirstSetup {
	host := firstsetup.DefaultHost()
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
	}
}

func newSetupCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "setup",
		Short: "Secure a new host step by step: an administrator with an SSH key, then no login with a password or as root (needs root)",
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
