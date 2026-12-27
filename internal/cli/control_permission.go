package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/stationgate"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// permissionGate reads the permissions of this host; tests replace it.
var permissionGate = stationgate.System

func init() {
	tools.Register("host.control.permission.list", func(context.Context, json.RawMessage) (json.RawMessage, error) {
		if err := hostEnv.requireAdmin(); err != nil {
			return nil, err
		}
		return encodeResult(listPermissions())
	})
}

func newControlPermissionCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	group := &cobra.Command{
		Use:   "permission",
		Short: "Allow a control station groups of actions without an approval, list the permissions, or take one back",
		Long: "A permission lets one control station of the role propose run a group of fixed actions on this host without an\n" +
			"approval. A host allows nothing until an administrator adds a permission; everything without one stays a\n" +
			"proposal. The groups are part of the program:\n\n" + permissionGroups() + "\n" +
			"Administrators, users, SSH keys and settings, the firewall, the VPN, secrets, control stations, free commands\n" +
			"and the restart of the host are in no group and always need an approval. A permission holds for one key of the\n" +
			"station: when its key is swapped, or when it is removed and invited again, it starts without one, and an undo of\n" +
			"a removal brings it back without one. 'qhost control invite --own-server' gives a new station of your own its\n" +
			"permissions with the invitation; they then hold for the key it couples. The permissions are the file " + stationperms.FilePath + ",\n" +
			"which only root writes; a file that is damaged or that others can write allows nothing.\n" +
			"A service is restarted without an approval only while it runs or after it failed, and at most once a minute or in\n" +
			"the time in which systemd counts its starts. One that is stopped, that runs once and ends, whose restart can\n" +
			"restart the host, that opens a console or a session on it or that belongs to SSH, a VPN, the firewall, fail2ban\n" +
			"or CrowdSec needs an approval all the same, and so does one whose restart reaches such a service. The services of\n" +
			"qhost cannot be restarted this way. Updates never restart the host. A recipe runs without an approval only when it\n" +
			"has no secret and changes neither the firewall, a VPN, bans nor who is worth root (tmux, mc, fzf, micro, restic, borg,\n" +
			"traefik and caddy); it opens no port and never replaces a file that was changed by hand. The group profiles lets the\n" +
			"station assign a profile and match the host to its updates, recipes and areas, which sets up automatic security updates,\n" +
			"installs recipes of this list also where the group recipes is not allowed, and shows the area deploy. What the\n" +
			"profile wants of admin, ssh and firewall, of any other recipe or of the setup of the deploy service always needs an\n" +
			"approval, and nothing of a profile runs while a change waits for its confirmation. Updates, recipes and profiles run as\n" +
			"root with the network, so give them only to a station you trust with that. The group stacks holds for every stack of\n" +
			"the system engine, also for later ones, and its deploy service runs these orders: a restart of a stack or of one of\n" +
			"its containers, an update check, and an update within the update rule of the stack, never to a chosen version. A\n" +
			"stack of a rootless engine is no part of it: an admin with sudo on that instance allows it with 'qhost grant add --station'. These runs are in the action log of the\n" +
			"deploy service; each run of another group is in the action log of the host and the journal, with the id of the station,\n" +
			"and the channels of the host tell of it (event station-action). list needs no sudo for an administrator in the group\n" +
			"qhost; add and remove need sudo and cannot be proposed.",
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	group.AddCommand(newPermissionList(program), newPermissionAdd(program, secrets), newPermissionRemove(program, secrets))
	return group
}

func permissionGroups() string {
	var b strings.Builder
	for _, g := range stationperms.Groups() {
		fmt.Fprintf(&b, "  %s: %s\n", g, strings.Join(stationperms.Actions(g), ", "))
	}
	return b.String()
}

func newPermissionList(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List what control stations may run on this host without an approval",
		Long: "Lists each permission with the id of the station, the SHA256 fingerprint of the key it holds for, the group, its\n" +
			"actions, the last day (UTC, empty for no end) and the state. Only a permission in the state valid allows\n" +
			"anything: invited waits for the station to redeem its invitation (it has no fingerprint until then), expired is past\n" +
			"its last day, key-changed means that the station holds another key now, and not-coupled that no station of the role\n" +
			"propose has the id, also after an invitation that ended unused. It stays listed until it is removed or added again;\n" +
			"what is left of an unused invitation goes with the next change of the permissions.\n" +
			"A file that cannot be used allows nothing, and the command then fails and says why.",
		Args:    cobra.NoArgs,
		PreRunE: func(*cobra.Command, []string) error { return hostEnv.requireAdmin() },
		RunE: func(c *cobra.Command, _ []string) error {
			out, err := listPermissions()
			if err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), out)
		},
	}
}

func listPermissions() (output.Collection, error) {
	out := output.Collection{Columns: []string{"id", "group", "actions", "expires", "state", "fingerprint"}}
	list, err := permissionGate().List()
	if err != nil {
		return out, &cli.Failure{Code: output.CodeRuntime, Message: "the permissions cannot be read: " + err.Error(), Cause: err,
			NextStep: "Repeat the command with sudo. If it still fails, look at " + stationperms.FilePath + " as root and move it aside or repair it."}
	}
	for _, p := range list {
		out.Rows = append(out.Rows, output.Row{"id": p.Station, "group": p.Group, "actions": strings.Join(stationperms.Actions(p.Group), ", "),
			"expires": p.Expires, "state": p.State, "fingerprint": p.Key})
	}
	return out, nil
}

func newPermissionAdd(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var key, expires string
	cmd := &cobra.Command{
		Use:   "add <station-id> <group> --key SHA256:... [--expires YYYY-MM-DD]",
		Short: "Allow a control station a group of actions without an approval (needs root)",
		Long: "Runs the action control.permission-add of 'qhost host apply' as root. The station must be coupled with the role\n" +
			"propose. The permission holds for the key whose SHA256 fingerprint --key names, and only if this host holds that\n" +
			"key of the station; with another one nothing is changed. Take the fingerprint from the control station: it is\n" +
			"station_key in the output of 'qhost control allowed' there. Do not take it from 'qhost control list' on this\n" +
			"host, which shows only the key this host holds now, whoever put it there. --expires is the last day of the\n" +
			"permission in UTC; without it the permission holds until it is removed. Adding a permission again replaces its\n" +
			"last day and its key. It first shows the sentence and the exact commands on standard error; without --confirm\n" +
			"it stops there with exit code 2.\n" +
			"'qhost host undo' takes the change back while the permissions are unchanged since. An agent cannot run it.",
		Args:    permissionArgs("add", " --key SHA256:..."),
		PreRunE: func(*cobra.Command, []string) error { return hostEnv.requireAdmin() },
		RunE: func(c *cobra.Command, args []string) error {
			if !stationperms.ValidKey(key) {
				return usageFailure("--key with the fingerprint of the key of the control station (SHA256:...) is missing or has another form", hostchange.PermissionKeySource)
			}
			action := []string{hostchange.ActionPermissionAdd, args[0], args[1], key}
			if c.Flags().Changed("expires") {
				action = append(action, expires)
			}
			return changePermission(c, program, secrets, gate, "control permission add",
				"Let the control station "+args[0]+" run the group "+args[1]+" on this host without an approval?", action)
		},
	}
	cmd.Flags().StringVar(&key, "key", "", "SHA256 fingerprint of the key of the station, as 'qhost control allowed' shows it on the control station (required)")
	cmd.Flags().StringVar(&expires, "expires", "", "last day the permission holds, as YYYY-MM-DD (UTC); without it the permission does not end")
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func newPermissionRemove(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "remove <station-id> <group>",
		Short: "Take a group of actions from a control station again (needs root)",
		Long: "Runs the action control.permission-remove of 'qhost host apply' as root: the next order of the station needs an\n" +
			"approval again, also over a connection that is open; an action that runs already ends as usual. It first shows\n" +
			"the sentence and the exact commands on standard error; without --confirm it stops there with exit code 2. To end\n" +
			"the access of the station as a whole, use 'sudo qhost control remove <station-id>', which also removes its\n" +
			"permissions.",
		Args:    permissionArgs("remove", ""),
		PreRunE: func(*cobra.Command, []string) error { return hostEnv.requireAdmin() },
		RunE: func(c *cobra.Command, args []string) error {
			return changePermission(c, program, secrets, gate, "control permission remove",
				"Take the group "+args[1]+" from the control station "+args[0]+"?", []string{hostchange.ActionPermissionRemove, args[0], args[1]})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func permissionArgs(verb, more string) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		if len(args) != 2 {
			return usageFailure("control permission "+verb+" takes the id of a control station and a group",
				"Run 'sudo qhost control permission "+verb+" <station-id> <group>"+more+"'; the groups are "+strings.Join(stationperms.Groups(), ", ")+".")
		}
		return nil
	}
}

// changePermission runs the action, whose first argument is the id of a station, as root.
func changePermission(c *cobra.Command, program *cobracli.Program, secrets *redact.Redactor, gate *cobracli.Gate, line, question string, action []string) error {
	if err := requireRoot(line); err != nil {
		return err
	}
	if !control.ValidStationID(action[1]) {
		return usageFailure("the id of a control station has 1 to 32 lowercase letters, digits and dashes", "List the stations with 'qhost control list'.")
	}
	return applyChange(c, program, secrets, clitext.ConsentOf(program, gate), hostChange{args: action, question: question})
}
