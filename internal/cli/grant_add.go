package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// grantAddFlags say whom 'grant add' gives a grant: a user by the arguments, or the control station of the flags.
type grantAddFlags struct {
	expires, station, key string
	allStacks             bool
}

// check is the positional check of 'grant add', which depends on the flags.
func (f *grantAddFlags) check(c *cobra.Command, args []string) error {
	want, how := 3, "a user, an action and a stack"
	switch {
	case !c.Flags().Changed("station") && (c.Flags().Changed("key") || f.allStacks):
		return usageFailure("--key and --all-stacks are for a control station", "Name it with --station <id>.")
	case f.allStacks:
		want, how = 0, "no action and no stack"
	case c.Flags().Changed("station"):
		want, how = 2, "an action and a stack"
	}
	if len(args) != want {
		return usageFailure("grant add takes "+how+" here",
			"Run 'sudo qhost grant add <user> <action> <stack>' or 'sudo qhost grant add --station <id> --key SHA256:... <action> <stack>'; "+
				"the actions are "+strings.Join(control.GrantActions, ", ")+".")
	}
	if c.Flags().Changed("station") && (f.station == "" || f.key == "") {
		return usageFailure("a grant of a control station needs --station and --key",
			"Give --key the fingerprint the control station shows: station_key in the output of 'qhost control allowed' there.")
	}
	return nil
}

// request is what the flags and the checked arguments ask for.
func (f *grantAddFlags) request(args []string) control.GrantAddArgs {
	req := control.GrantAddArgs{Station: f.station, Key: f.key, AllStacks: f.allStacks, Expires: f.expires, SudoUID: uint32(changeEnv.sudoUID())}
	switch {
	case f.allStacks:
	case f.station != "":
		req.Action, req.Stack = args[0], args[1]
	default:
		req.User, req.Action, req.Stack = args[0], args[1], args[2]
	}
	return req
}

func newGrantAdd(program *cobracli.Program, state *notRunning) *cobra.Command {
	var gate *cobracli.Gate
	var engine string
	flags := &grantAddFlags{}
	cmd := &cobra.Command{
		Use:   "add (<user> <action> <stack> | --station <id> --key SHA256:... (<action> <stack> | --all-stacks))",
		Short: "Allow a user or a control station an action for a stack, or replace the expiry of that grant",
		Long: "add records that the user may take the action for the stack without sudo. The user must exist and be an\n" +
			"administrator in the group qhost, and the stack must exist in the deploy service.\n" +
			"With --station it allows a control station of the role propose the action for the stack without an approval.\n" +
			"--key is the SHA256 fingerprint of its key, read on the control station itself (station_key in the output of\n" +
			"'qhost control allowed' there), never from this host; another key than the one this host holds changes\n" +
			"nothing. --all-stacks, instead of an action and a stack, allows every grantable action on every stack of the\n" +
			"instance, also later ones, and only for a deploy service of a rootless engine (name it with --engine). For\n" +
			"the stacks of the system engine the permission group stacks does that ('qhost control permission add').\n" +
			"An equal grant is not stored twice: a new --expires replaces the old one. --expires is a date YYYY-MM-DD; the\n" +
			"grant holds until the end of that day in UTC, and without it the grant does not expire.\n" +
			"It first shows the plan on standard error: who, the action, the stack, the engine, the expiry and whether the\n" +
			"stack has a backup and a check set up. It then asks; --confirm skips the question. Where nobody can answer, it\n" +
			"changes nothing (exit code 2). Run it with sudo. A grant of a control station is never a proposal.",
		Args: flags.check,
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("grant add"); err != nil {
				return err
			}
			req := flags.request(args)
			if req.AllStacks {
				if err := routeInstance(c, engine); err != nil {
					return err
				}
			} else if err := routeStacks(c, state, engine, req.Stack); err != nil {
				return err
			}
			return addGrant(c, program, state, clitext.ConsentOf(program, gate), req)
		},
	}
	cmd.Flags().StringVar(&flags.expires, "expires", "", "last day the grant holds, as YYYY-MM-DD (UTC); without it the grant does not expire")
	cmd.Flags().StringVar(&flags.station, "station", "", "allow this control station of the role propose instead of a user")
	cmd.Flags().StringVar(&flags.key, "key", "", "SHA256 fingerprint of the key of the station, as 'qhost control allowed' shows it on the control station (required with --station)")
	cmd.Flags().BoolVar(&flags.allStacks, "all-stacks", false, "with --station, every action on every stack of a rootless instance, also later ones")
	addEngineFlag(cmd, &engine, stackEngineUsage, grantEngineNote)
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

// addGrant shows the plan the service makes of req, gets the yes and stores the grant.
func addGrant(c *cobra.Command, program *cobracli.Program, state *notRunning, yes clitext.Consent, req control.GrantAddArgs) error {
	engine := targetOf(c.Context()).id()
	add := func(confirm bool) (res control.GrantAddResult, err error) {
		req.Confirm = confirm
		return res, credentialCall(c, state, control.GrantAddCommand, req, &res)
	}
	look := func() (string, error) {
		res, err := add(false)
		if err != nil {
			return "", err
		}
		var b strings.Builder
		showGrantPlan(&b, engine, res)
		return b.String(), nil
	}
	question := func() string {
		g := control.Grant{User: req.User, Station: req.Station, Action: req.Action, Stack: req.Stack, AllStacks: req.AllStacks}
		without := "without sudo"
		if req.Station != "" {
			without = "without an approval"
		}
		return "Allow the " + grantHolder(g) + " " + grantedAction(g) + " on " + grantedStack(g) + " of the engine " + engine + " " + without + "?"
	}
	return yes.ChangeText(c.ErrOrStderr(), question, look, func() error {
		res, err := add(true)
		if err != nil {
			return err
		}
		return output.Encode(c.OutOrStdout(), program.Format(), grantAddedObject(res, engine))
	})
}

// grantAddedObject is the answer of a stored grant.
func grantAddedObject(res control.GrantAddResult, engine string) output.Object {
	fields := append([]output.Field{{Name: "id", Value: res.Grant.ID}}, grantHolderFields(res.Grant)...)
	fields = append(fields, output.Field{Name: "action", Value: grantedAction(res.Grant)},
		output.Field{Name: "stack", Value: grantedStack(res.Grant)}, output.Field{Name: "engine", Value: engine},
		output.Field{Name: "expires", Value: res.Grant.Expires}, output.Field{Name: "replaced", Value: res.Replaced})
	if !res.Grant.AllStacks {
		fields = append(fields, output.Field{Name: "backup", Value: res.Backup}, output.Field{Name: "check", Value: res.Check})
	}
	return output.Object{Fields: fields}
}

// grantHolder names who has the grant; a control station is never shown as a user.
func grantHolder(g control.Grant) string {
	if g.Station != "" {
		return "control station " + plainText(g.Station)
	}
	return "user " + plainText(g.User)
}

func grantHolderFields(g control.Grant) []output.Field {
	if g.Station != "" {
		return []output.Field{{Name: "holder", Value: grantHolder(g)}, {Name: "station", Value: plainText(g.Station)}, {Name: "all_stacks", Value: g.AllStacks}}
	}
	return []output.Field{{Name: "holder", Value: grantHolder(g)}, {Name: "user", Value: plainText(g.User)}}
}

// grantedAction and grantedStack are what a grant covers, also the words for a grant of all stacks.
func grantedAction(g control.Grant) string {
	if g.AllStacks {
		return "all actions"
	}
	return g.Action
}

func grantedStack(g control.Grant) string {
	if g.AllStacks {
		return "all stacks"
	}
	return plainText(g.Stack)
}
