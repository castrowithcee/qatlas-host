package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/admins"
	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/controlserve"
	"github.com/castrowithcee/qatlas-host/internal/service"
)

// stationDeployDir and stationDeployEndpoint name the channels of the deploy services for a control station account,
// and stationUsers the users of the host; tests replace them.
var (
	stationDeployDir      = control.StationAccount.DeployDir
	stationDeployEndpoint = control.StationAccount.DeployEndpoint
	stationUsers          = admins.Database{}
)

// withStationChannels is cfg with the channels for the control stations of its engine, by role.
func withStationChannels(cfg service.Config) service.Config {
	cfg.StationEndpoints = map[string]localipc.ServiceEndpoint{}
	for _, a := range control.StationAccounts() {
		if ep, ok := stationDeployEndpoint(a, cfg.Engine); ok {
			cfg.StationEndpoints[a.Role] = ep
		}
	}
	return cfg
}

// stationStackSources are the deploy services with a channel for account, as their folders name them now. A folder
// that is missing or cannot be read has none, as on a host without a deploy service.
func stationStackSources(account control.StationAccount) []controlserve.StackSource {
	entries, _ := os.ReadDir(stationDeployDir(account))
	var out []controlserve.StackSource
	for _, e := range entries {
		engine, ok := control.StationEngineOf(e.Name())
		if !ok {
			continue
		}
		ep, ok := stationDeployEndpoint(account, engine)
		if !ok {
			continue
		}
		out = append(out, controlserve.StackSource{Engine: engine, Private: privateEngine(engine),
			Ask: func(ctx context.Context) (res control.StationStacksResult, err error) {
				err = client.Do(ctx, ep, controlserve.StacksTimeout, control.StationStacksCommand, nil, &res)
				return res, err
			},
			Call: func(ctx context.Context, command string, args any) (out json.RawMessage, err error) {
				ctx, cancel := context.WithTimeout(ctx, controlserve.AskTimeout)
				defer cancel()
				conn, err := client.Dial(ctx, ep)
				if err != nil {
					return nil, errors.Join(controlserve.ErrNotConnected, err)
				}
				defer conn.Close()
				err = conn.Call(ctx, command, args, &out)
				return out, err
			}})
	}
	return out
}

// privateEngine reports whether engine is the rootless engine of a user who is no administrator; any doubt means yes.
func privateEngine(engine string) bool {
	user, rootless := strings.CutPrefix(engine, control.RootlessEngine)
	if !rootless {
		return false
	}
	admin, err := stationUsers.InAdminGroup(user)
	return err != nil || !admin
}

const stacksAccessEngineNote = "Each deploy service has its own switch. The command reaches " + instanceRule

func newControlStacksAccessCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var gate *cobracli.Gate
	var engine string
	cmd := &cobra.Command{
		Use:   "stacks-access [on|off]",
		Short: "Show or switch whether a deploy service answers control stations about its stacks",
		Long: "A control station of either role may ask for the stacks of this host: name, engine, state, versions, update within\n" +
			"the update rule, and the result and time of the last run. The deploy service of the system engine and the\n" +
			"instance of an administrator always answer. The instance of a user who is no administrator answers only after it\n" +
			"is switched on here; until then a control station does not learn that it exists. Without an argument the command\n" +
			"shows whether the service answers and whether it always does; no sudo is needed for an administrator. on and off\n" +
			"switch it: they first say what changes on standard error, stop without --confirm with exit code 2, and need sudo.",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 1 || len(args) == 1 && args[0] != "on" && args[0] != "off" {
				return usageFailure("control stacks-access takes on, off or nothing",
					"Run 'sudo qhost control stacks-access on --engine rootless:<user>' or the same with off.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			if len(args) == 1 {
				if err := requireRoot("control stacks-access " + args[0]); err != nil {
					return err
				}
			}
			if err := routeInstance(c, engine); err != nil {
				return err
			}
			var res control.StationAccessInfo
			if len(args) == 0 {
				if err := credentialCall(c, state, control.StationAccessShowCommand, nil, &res); err != nil {
					return err
				}
				return showStacksAccess(c, program, res)
			}
			on := args[0] == "on"
			sentence := stacksAccessSentence(targetOf(c.Context()).id(), on)
			show := func() error { _, err := fmt.Fprintln(c.ErrOrStderr(), sentence); return err }
			return clitext.ConsentOf(program, gate).Change(c.ErrOrStderr(), stacksAccessQuestion(targetOf(c.Context()).id(), on), show, func() error {
				if err := credentialCall(c, state, control.StationAccessSetCommand, control.StationAccessArgs{On: &on}, &res); err != nil {
					return err
				}
				return showStacksAccess(c, program, res)
			})
		},
	}
	addEngineFlag(cmd, &engine, instanceEngineUsage, stacksAccessEngineNote)
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func stacksAccessSentence(engine string, on bool) string {
	if on {
		return "Let the deploy service of the engine " + engine + " answer every control station of this host about its stacks: name, state, versions and last run."
	}
	return "Stop the deploy service of the engine " + engine + " from answering control stations; they no longer see that it exists."
}

func stacksAccessQuestion(engine string, on bool) string {
	if on {
		return "Show the stacks of the engine " + engine + " to every control station of this host?"
	}
	return "Hide the stacks of the engine " + engine + " from the control stations of this host?"
}

func showStacksAccess(c *cobra.Command, program *cobracli.Program, res control.StationAccessInfo) error {
	return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
		{Name: "engine", Value: targetOf(c.Context()).id()}, {Name: "answers_control_stations", Value: res.On}, {Name: "always", Value: res.Always}}})
}
