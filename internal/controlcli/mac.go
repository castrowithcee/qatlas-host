package controlcli

import (
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
)

// HostCommands are the commands of the top level of qhost on a host. The program for macOS has none of them: it
// administers no host, it only controls others. 'update' and 'uninstall' it has for its own installation of one user.
var HostCommands = []string{"agent-guide", "area", "audit", "backup", "container", "credential", "deploy-service", "diagnose", "doctor", "file-check", "grant",
	"heavy", "hook", "hook-service", "host", "key", "logs", "manpage", "mcp", "network", "notify", "profile", "program-check", "proposal", "repo", "root-helper",
	"route", "run", "schedule", "security", "service", "setup", "software", "source", "stack", "station-runner", "break-in-reaction", "status", "storage", "uninstall", "update",
	"vault", "vpn", "window"}

// HostControlCommands are the commands of 'qhost control' that concern the host that is led: its stations, its
// invitations and the forced command of a station.
var HostControlCommands = []string{"list", "invite", "remove", "stacks-access", "permission", "serve", "pair"}

// Run is the program for macOS: 'qhost control' with the own control station of the user, and nothing that administers a
// host. open shows the interface of that station on a terminal. It returns the exit code.
func Run(args []string, stdout, stderr io.Writer, version string, open func(in, out *os.File) error) int {
	_, program, env, err := newMacProgram(stdout, version, open)
	if err != nil {
		return cli.ExitRuntime
	}
	if _, _, ok := env.streams(stdout); ok && len(args) == 0 {
		args = []string{"tui"}
	}
	return program.Execute(args, stdout, stderr)
}

func newMacProgram(stdout io.Writer, version string, open func(in, out *os.File) error) (*cobra.Command, *cobracli.Program, Env, error) {
	root := &cobra.Command{
		Use:   "qhost",
		Short: "Control other hosts of qhost from this computer",
		Long: "qhost on this computer is a control station of your own: it couples to hosts with a token from 'qhost control invite' on\n" +
			"that host, asks them for their state and sends them proposals. Everything that administers a host runs on that host.\n" +
			"Without a command at a terminal it opens the terminal interface, as 'qhost tui' does.\n" +
			"install-user.sh of a release installs it for one user without root and without a service:\n" +
			"curl -fsSL https://github.com/castrowithcee/qatlas-host/releases/latest/download/install-user.sh | sh\n" +
			"'qhost update' updates it, 'qhost uninstall' removes it and keeps the vault unless --delete-vault is given.",
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	secrets := &redact.Redactor{}
	program, err := cobracli.New(root, cobracli.Options{Version: version, Redactor: secrets})
	if err != nil {
		return nil, nil, Env{}, err
	}
	env := Env{Secrets: secrets, Terminal: DefaultTerminal(), agent: program.Agent}
	group := &cobra.Command{
		Use:   "control",
		Short: "Couple hosts to your own control station, ask them and propose changes",
		Long: "The control station of your own keeps its keys, the hosts it is coupled to and the backup keys it keeps in a vault in\n" +
			"your home folder, which a passphrase opens, and needs no root. redeem couples a host with a token from 'qhost control\n" +
			"invite' on that host, device takes over the hosts of another control station. hosts asks the coupled hosts, group orders them, route\n" +
			"sets how a host is reached, directly or over qrelay, propose, proposals and withdraw send and\n" +
			"follow a proposal, allowed and order show what a host permits without an approval and how such an order stands, handover and move lead stacks from one host\n" +
			"to another, rekey swaps the key of the station on every host, backup-keys shows the kept backup keys and\n" +
			"passphrase changes the passphrase of the vault.",
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	group.AddCommand(Commands(program, env)...)
	for _, name := range HostControlCommands {
		group.AddCommand(lacking("control "+name, name))
	}
	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print the version of qhost",
		RunE: func(c *cobra.Command, _ []string) error {
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "version", Value: version}}})
		},
	}, env.newTUICommand(stdout, open), group)
	for _, name := range addUserCommands(root, program, version) {
		root.AddCommand(lacking(name, name))
	}
	clitext.ApplyShortHelp(root, ShortHelp)
	return root, program, env, nil
}

func (e Env) newTUICommand(stdout io.Writer, open func(in, out *os.File) error) *cobra.Command {
	return &cobra.Command{
		Use:   "tui",
		Short: "Open the terminal interface of your own control station",
		Long: "tui opens the terminal interface of your own control station, with the main points Control and Settings. The first start sets\n" +
			"the station up with a passphrase you choose and shows its recovery key once. Every later start asks for the passphrase, and\n" +
			"ctrl+l locks the station again. It asks the hosts only while it is open. ? opens the help, q quits.\n\n" +
			"It needs a terminal on standard input and output, runs as your own user without sudo, and an agent cannot run it.",
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			in, out, ok := e.streams(stdout)
			if !ok {
				return clitext.UsageFailure("the terminal interface needs a terminal on standard input and standard output",
					"Run 'qhost tui' in a terminal, or use the commands of 'qhost control' in scripts.")
			}
			return e.interfaceOn(in, out, open)
		},
	}
}

// streams returns standard input and stdout when both are terminals.
func (e Env) streams(stdout io.Writer) (in, out *os.File, ok bool) {
	in, inOK := e.Terminal.Stdin().(*os.File)
	out, outOK := stdout.(*os.File)
	return in, out, inOK && outOK && e.Terminal.IsTerminal(in) && e.Terminal.IsTerminal(out)
}

// interfaceOn opens the interface for the person whose station it is.
func (e Env) interfaceOn(in, out *os.File, open func(in, out *os.File) error) error {
	if e.euid() == 0 {
		return ownAsRoot()
	}
	if err := e.refuseAgent(); err != nil {
		return err
	}
	if err := open(in, out); err != nil {
		return &cli.Failure{Code: output.CodeRuntime, Message: "the terminal interface failed: " + err.Error(),
			NextStep: "Check ~/.qatlas/qhost and its rights, then run 'qhost' again, or use the commands of 'qhost control'.", Cause: err}
	}
	return nil
}

// lacking is the command name, which this program has not, and which refuses whatever follows it.
func lacking(what, name string) *cobra.Command {
	return &cobra.Command{
		Use:                name,
		Short:              "Not available on macOS",
		Args:               cobra.ArbitraryArgs,
		DisableFlagParsing: true,
		RunE: func(*cobra.Command, []string) error {
			return &cli.Failure{Code: output.CodeUsage, Usage: true, Message: "'qhost " + what + "' is not available on macOS: it concerns a host that is led, and this computer only controls others",
				NextStep: "Run it on that host, or see 'qhost control --help' for what this computer does."}
		},
	}
}
