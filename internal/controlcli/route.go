package controlcli

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

const routeNote = "With both ways the direct one is tried first, for 5 seconds, and qrelay only when no connection comes about; a direct way that\n" +
	"failed is then left out for 10 minutes. The host key is checked on each way, and a wrong one ends the connection without a try of\n" +
	"the other way. So an address that another machine answers in your network, such as a private one, belongs out: --relay-only."

// relayFlags are the flags that name the way over qrelay.
type relayFlags struct {
	person, machine, service string
	only                     bool
}

func (f *relayFlags) add(cmd *cobra.Command, only string) {
	cmd.Flags().StringVar(&f.person, "relay-person", "", "person in qrelay whose machine the host is, as 'qrelay right list' shows it")
	cmd.Flags().StringVar(&f.machine, "relay-machine", "", "machine of that person in qrelay that is the host")
	cmd.Flags().StringVar(&f.service, "relay-service", "ssh", "name under which that machine shares its SSH server in qrelay")
	cmd.Flags().BoolVar(&f.only, "relay-only", false, only)
}

// relay is the way the flags of c name, nil when they name none.
func (f *relayFlags) relay(c *cobra.Command) (*control.Relay, error) {
	person, machine := c.Flags().Changed("relay-person"), c.Flags().Changed("relay-machine")
	switch {
	case person && machine:
		return &control.Relay{Service: f.service, Person: f.person, Machine: f.machine}, nil
	case person || machine || c.Flags().Changed("relay-service"):
		return nil, clitext.UsageFailure("the way over qrelay needs a person and a machine", "Give --relay-person and --relay-machine together.")
	}
	return nil, nil
}

func newRouteCommand(program *cobracli.Program, env Env) *cobra.Command {
	route := &cobra.Command{
		Use:   "route",
		Short: "Change how this control station reaches a coupled host: directly, over qrelay or both (needs root, but not for your own control station)",
		Long: "This host reaches a coupled host directly at its address, over qrelay, or both. qrelay connects machines that cannot reach each\n" +
			"other, such as a host behind a home router; its client runs on both. " + routeNote + "\n" +
			"Nothing is sent to the host, so set and clear ask for no confirmation. 'qhost control hosts' shows the ways and the one used last." + ownHelp,
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	route.AddCommand(newRouteSetCommand(program, env), newRouteClearCommand(program, env))
	return route
}

func newRouteSetCommand(program *cobracli.Program, env Env) *cobra.Command {
	var host, address string
	var flags relayFlags
	cmd := &cobra.Command{
		Use:   "set --host <name> [--relay-person <person> --relay-machine <machine> [--relay-service <service>]] [--relay-only | --address <host[:port]>]",
		Short: "Set the way over qrelay or the direct address of a coupled host (needs root, but not for your own control station)",
		Long: "Sets what the flags name and leaves the rest: the way over qrelay, the direct address with its SSH port (22 without one), or, with\n" +
			"--relay-only, no direct address. " + routeNote + "\n" +
			"A host without an address is named after its machine and person in qrelay, so the name may change; the output shows it.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			relay, err := flags.relay(c)
			if err != nil {
				return err
			}
			a := control.RouteSetArgs{Host: host, Relay: relay, RelayOnly: flags.only}
			if c.Flags().Changed("address") {
				if a.Address, a.Port, err = splitAddress(address); err != nil {
					return err
				}
			}
			if a.Relay == nil && !a.RelayOnly && a.Address == "" {
				return clitext.UsageFailure("nothing to change is named", "Give --relay-person with --relay-machine, --relay-only or --address.")
			}
			return changeRoute(c, program, env, "control route set", control.ControlRouteSetCommand, a)
		},
	}
	cmd.Flags().StringVar(&host, "host", "", "name of a coupled host as 'qhost control hosts' shows it")
	flags.add(cmd, "take the direct address of the host away, so that it is reached over qrelay only")
	cmd.Flags().StringVar(&address, "address", "", "address at which this host reaches the other one directly: a host name or an IP address, with the SSH port unless it is 22")
	cmd.MarkFlagsMutuallyExclusive("relay-only", "address")
	_ = cmd.MarkFlagRequired("host")
	return cmd
}

func newRouteClearCommand(program *cobracli.Program, env Env) *cobra.Command {
	var host string
	cmd := &cobra.Command{
		Use:   "clear --host <name>",
		Short: "Take the way over qrelay away from a coupled host (needs root, but not for your own control station)",
		Long: "Takes the way over qrelay away, so that the host is reached directly only. It is refused for a host without a direct address; set one\n" +
			"first with 'sudo qhost control route set --address'.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return changeRoute(c, program, env, "control route clear", control.ControlRouteClearCommand, control.RouteClearArgs{Host: host})
		},
	}
	cmd.Flags().StringVar(&host, "host", "", "name of a coupled host as 'qhost control hosts' shows it")
	_ = cmd.MarkFlagRequired("host")
	return cmd
}

// splitAddress reads <host[:port]>; an IPv6 address with a port stands in brackets.
func splitAddress(s string) (string, int, error) {
	host, port := strings.TrimSuffix(strings.TrimPrefix(s, "["), "]"), "22"
	if h, p, err := net.SplitHostPort(s); err == nil {
		host, port = h, p
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 || !control.ValidHostAddress(host) {
		return "", 0, clitext.UsageFailure("--address is no host name or IP address with an optional port", "Give it like 203.0.113.7, host.example.org:2222 or [2001:db8::7]:2222.")
	}
	return host, n, nil
}

func changeRoute(c *cobra.Command, program *cobracli.Program, env Env, what, command string, args any) error {
	b, err := env.open(c, "route", what, true)
	if err != nil {
		return err
	}
	defer b.Close()
	if program.Agent() {
		return &cli.Failure{Code: output.CodePermission, Message: "the way to a host is set by a person, not by an agent",
			NextStep: onThisHost(b, "Ask the person who runs this host to run 'sudo qhost control route set'.")}
	}
	if err := b.Open(c, false); err != nil {
		return err
	}
	var res control.RouteResult
	if err := b.Run(c.Context(), control.GroupTimeout, command, args, &res); err != nil {
		return routeFailure(b, err)
	}
	address := ""
	if res.Address != "" {
		address = net.JoinHostPort(res.Address, strconv.Itoa(res.Port))
	}
	fmt.Fprintf(c.ErrOrStderr(), "The host %s is reached %s from now on.\n", res.Name, waysText(address, res.Relay))
	return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "name", Value: res.Name},
		{Name: "address", Value: address}, {Name: "relay", Value: relayCell(res.Relay)}}})
}

func waysText(address string, relay *control.Relay) string {
	switch {
	case relay == nil:
		return "directly at " + address
	case address == "":
		return "over qrelay only"
	}
	return "directly at " + address + " and, when that fails, over qrelay"
}

// relayCell is the way over qrelay in one cell, empty without one.
func relayCell(r *control.Relay) string {
	if r == nil {
		return ""
	}
	return r.Person + "/" + r.Machine + "/" + r.Service
}

// routeFailure names the next step of a refused route; a code of another command is left to the backend.
func routeFailure(b Backend, err error) error {
	var remote *control.Error
	if !errors.As(err, &remote) {
		return b.Failure(err)
	}
	f := &cli.Failure{Code: output.CodeUsage, Message: remote.Message, Usage: true, Cause: err}
	switch remote.Code {
	case control.CodeNotCoupled:
		f.NextStep = "Name the host as the column name of 'qhost control hosts' shows it; nothing was changed."
	case control.CodeRouteInvalid:
		f.NextStep = "Correct it and run the command again; nothing was changed. 'qrelay right list' shows the names in qrelay."
	case control.CodeRouteLast:
		f.NextStep = onThisHost(b, "Name the way that stays: 'sudo qhost control route set' takes --address, or --relay-person with --relay-machine. Nothing was changed.")
	case control.CodeRouteTaken:
		f.NextStep = "Two hosts need two names; nothing was changed. 'qhost control hosts' shows the other host."
	default:
		return b.Failure(err)
	}
	return f
}

// What the user of a control station needs where the client of qrelay runs as a service of the system.
const (
	serviceRight = "The host service connects as the user qhost: add it to the group with 'sudo usermod -aG qrelay-users qhost', assign the right to it " +
		"with 'sudo qrelay right assign', then run 'sudo systemctl restart qhost'."
	ownRight = "Your own user connects: join the group qrelay-users, log in again and have the right assigned to your user with 'sudo qrelay right assign'."
)

// relaySteps are the next steps of a way over qrelay that did not come about, by its code.
var relaySteps = map[string]refusal{
	control.CodeRelayMissing:  {code: output.CodeUnreachable, next: "Install qrelay on this computer and set up its client."},
	control.CodeRelayDenied:   {code: output.CodePermission, next: serviceRight},
	control.CodeRelayNotFound: {code: output.CodeNotFound, next: "Check the service, the person and the machine with 'qrelay right list'; the owner of the host shares its SSH server there."},
	control.CodeRelayUnreachable: {code: output.CodeUnreachable, next: "Check with 'qrelay status' that the client of qrelay runs on this computer and is connected, " +
		"and that the other host is on."},
}
