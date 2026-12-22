package controlcli

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
)

// HostCommands are the commands of the top level of qhost on a host. The program for macOS has none of them: it
// administers no host, it only controls others.
var HostCommands = []string{"agent-guide", "area", "audit", "backup", "container", "credential", "deploy-service", "diagnose", "doctor", "grant",
	"heavy", "hook", "hook-service", "host", "key", "logs", "manpage", "mcp", "network", "notify", "profile", "proposal", "repo", "root-helper",
	"route", "run", "schedule", "security", "service", "setup", "software", "source", "stack", "station-runner", "status", "storage", "tui", "uninstall", "update",
	"vault", "vpn", "window"}

// HostControlCommands are the commands of 'qhost control' that concern the host that is led: its stations, its
// invitations and the forced command of a station.
var HostControlCommands = []string{"list", "invite", "remove", "stacks-access", "permission", "serve", "pair"}

// Run is the program for macOS: 'qhost control' with the own control station of the user, and nothing that administers a
// host. It returns the exit code.
func Run(args []string, stdout, stderr io.Writer, version string) int {
	root := &cobra.Command{
		Use:   "qhost",
		Short: "Control other hosts of qhost from this computer",
		Long: "qhost on this computer is a control station of your own: it couples to hosts with a token from 'qhost control invite' on\n" +
			"that host, asks them for their state and sends them proposals. Everything that administers a host runs on that host.",
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	secrets := &redact.Redactor{}
	program, err := cobracli.New(root, cobracli.Options{Version: version, Redactor: secrets})
	if err != nil {
		return cli.ExitRuntime
	}
	group := &cobra.Command{
		Use:   "control",
		Short: "Couple hosts to your own control station, ask them and propose changes",
		Long: "The control station of your own keeps its keys, the hosts it is coupled to and the backup keys it keeps in a vault in\n" +
			"your home folder, which a passphrase opens, and needs no root. redeem couples a host with a token from 'qhost control\n" +
			"invite' on that host. hosts asks the coupled hosts, group orders them, route\n" +
			"sets how a host is reached, directly or over qrelay, propose, proposals and withdraw send and\n" +
			"follow a proposal, allowed and order show what a host permits without an approval and how such an order stands, rekey swaps the key of the station on every host, backup-keys shows the kept backup keys and\n" +
			"passphrase changes the passphrase of the vault.",
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	group.AddCommand(Commands(program, Env{Secrets: secrets, Terminal: DefaultTerminal()})...)
	for _, name := range HostControlCommands {
		group.AddCommand(lacking("control "+name, name))
	}
	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print the version of qhost",
		RunE: func(c *cobra.Command, _ []string) error {
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "version", Value: version}}})
		},
	}, group)
	for _, name := range HostCommands {
		root.AddCommand(lacking(name, name))
	}
	clitext.ApplyShortHelp(root, ShortHelp)
	return program.Execute(args, stdout, stderr)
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
