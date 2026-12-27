package cli

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

const grantEngineNote = "Every deploy service keeps its own grants: the one of the system engine and the instance of each " +
	"rootless engine. add reaches the deploy service of the engine that has the stack; list with --stack does the same, " +
	"and list without it and remove reach " + instanceRule

func newGrantCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	group := &cobra.Command{
		Use:   "grant",
		Short: "Allow a user or a control station an action for a stack, list the grants, or remove one",
		Long: "A standing grant lets a person with root allow a user or a control station one action for one stack of a\n" +
			"deploy service. The grantable actions are " + strings.Join(control.GrantActions, ", ") + ".\n" +
			"On a deploy service of a rootless engine, a control station can also be allowed all of them on all stacks.\n" +
			"list needs no sudo for an administrator in the group qhost; add and remove need sudo. See 'qhost help grants'.",
	}
	group.AddCommand(newGrantAdd(program, state), newGrantList(program, state), newGrantRemove(program, state))
	return group
}

// showGrantPlan prints what a grant would do and what the stack has set up, on standard error.
func showGrantPlan(w io.Writer, engine string, res control.GrantAddResult) {
	g := res.Grant
	switch {
	case g.AllStacks:
		_, _ = fmt.Fprintf(w, "Allow the control station %s (key %s) every action (%s) on every stack of the engine %s, also later ones, without an approval.\n",
			plainText(g.Station), plainText(g.Key), strings.Join(control.GrantActions, ", "), engine)
	case g.Station != "":
		_, _ = fmt.Fprintf(w, "Allow the control station %s (key %s) the action %s for the stack %s on the engine %s, without an approval.\n",
			plainText(g.Station), plainText(g.Key), g.Action, plainText(g.Stack), engine)
	default:
		_, _ = fmt.Fprintf(w, "Allow user %s (uid %d) the action %s for the stack %s on the engine %s, without sudo.\n",
			plainText(g.User), g.UID, g.Action, plainText(g.Stack), engine)
	}
	if g.Expires == "" {
		_, _ = fmt.Fprintln(w, "  expires: never")
	} else {
		_, _ = fmt.Fprintf(w, "  expires: after the end of %s (UTC)\n", plainText(g.Expires))
	}
	if res.Replaced {
		_, _ = fmt.Fprintf(w, "  replaces the expiry of the equal grant %s\n", g.ID)
	}
	if g.AllStacks {
		_, _ = fmt.Fprintln(w, "  an update started with this grant commits and pushes to the source of the stack")
		return
	}
	_, _ = fmt.Fprintf(w, "  backup: %s\n", setUpText(res.Backup))
	_, _ = fmt.Fprintf(w, "  check: %s\n", setUpText(res.Check))
	if !res.Settings {
		_, _ = fmt.Fprintln(w, "  the stack has no settings that can be read, so it has neither backup nor check")
	}
	if g.Action == control.GrantActionUpdateRun {
		_, _ = fmt.Fprintln(w, "  an update started with this grant commits and pushes to the source of the stack")
	}
}

func setUpText(on bool) string {
	if on {
		return "set up"
	}
	return "not set up"
}

func newGrantList(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine, stack, user, station string
	cmd := &cobra.Command{
		Use:   "list [--stack <stack>] [--user <user>] [--station <id>]",
		Short: "List the grants with their state",
		Long: "list shows the standing grants of one deploy service, of users and of control stations: id, holder (the\n" +
			"user or the control station), action, stack, expiry, who made it and when, and the state. The state is valid,\n" +
			"or the reason the grant is not applied: expired, stack-missing (the stack no longer exists), user-changed (the\n" +
			"user ID belongs to another name today), key-changed (the control station holds another key now) or\n" +
			"not-coupled (no control station of the role propose has the id). A grant that is\n" +
			"not valid stays listed until it is removed. If the grants file of the service cannot be read, no grant is\n" +
			"listed, every grant counts as invalid and the command ends with exit code 1.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if stack != "" {
				if err := routeStacks(c, state, engine, stack); err != nil {
					return err
				}
			} else if err := routeInstance(c, engine); err != nil {
				return err
			}
			var res control.GrantListResult
			if err := credentialCall(c, state, control.GrantListCommand, control.GrantListArgs{Stack: stack, User: user, Station: station}, &res); err != nil {
				return err
			}
			rows := make([]output.Row, 0, len(res.Grants))
			for _, g := range res.Grants {
				rows = append(rows, grantRow(g))
			}
			columns := []string{"id", "holder", "user", "uid", "station", "all_stacks", "action", "stack", "expires", "state", "created_at", "created_by"}
			if err := output.Encode(c.OutOrStdout(), program.Format(), output.Collection{Columns: columns, Rows: rows}); err != nil {
				return err
			}
			if res.Problem != "" {
				return &cli.Failure{Code: output.CodeRuntime, Message: "the grants file cannot be read, so no grant counts: " + plainText(res.Problem),
					NextStep: "Run 'sudo qhost doctor' to set the grants file aside; qhost never rewrites it."}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&stack, "stack", "", "only the grants for this stack")
	cmd.Flags().StringVar(&user, "user", "", "only the grants of this user name")
	cmd.Flags().StringVar(&station, "station", "", "only the grants of this control station")
	addEngineFlag(cmd, &engine, optionalStackEngineUsage, grantEngineNote)
	return cmd
}

func grantRow(g control.GrantInfo) output.Row {
	state := g.Invalid
	if state == "" {
		state = "valid"
	}
	row := output.Row{"id": g.ID, "action": grantedAction(g.Grant), "stack": grantedStack(g.Grant),
		"expires": g.Expires, "state": state, "created_at": g.CreatedAt.UTC().Format(time.RFC3339), "created_by": g.CreatedBy}
	for _, f := range grantHolderFields(g.Grant) {
		row[f.Name] = f.Value
	}
	// A control station has no user and no user ID: 0 would read as root.
	if g.Station == "" {
		row["uid"] = g.UID
	}
	return row
}

func newGrantRemove(program *cobracli.Program, state *notRunning) *cobra.Command {
	var gate *cobracli.Gate
	var engine string
	cmd := &cobra.Command{
		Use:   "remove <id>",
		Short: "Remove a grant by its ID",
		Long: "remove withdraws the grant with that ID, also one that is no longer valid. 'qhost grant list' shows the\n" +
			"IDs. It first shows the grant on standard error, then asks; --confirm skips the question, for scripts and\n" +
			"agents. Where nobody can answer, it changes nothing (exit code 2). Run it with sudo.",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageFailure("grant remove takes exactly one argument, the ID of the grant", "Run 'sudo qhost grant remove <id>'; 'qhost grant list' shows the IDs.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("grant remove"); err != nil {
				return err
			}
			if err := routeInstance(c, engine); err != nil {
				return err
			}
			var g control.Grant
			look := func() (text string, err error) { g, text, err = grantRemoval(c, state, args[0]); return text, err }
			question := func() string { return "Take the grant " + args[0] + " away from the " + grantHolder(g) + "?" }
			return clitext.ConsentOf(program, gate).ChangeText(c.ErrOrStderr(), question, look, func() error {
				var res control.GrantRemoveResult
				if err := credentialCall(c, state, control.GrantRemoveCommand, control.GrantRemoveArgs{ID: args[0]}, &res); err != nil {
					return err
				}
				fields := append([]output.Field{{Name: "id", Value: res.Grant.ID}}, grantHolderFields(res.Grant)...)
				fields = append(fields, output.Field{Name: "action", Value: grantedAction(res.Grant)},
					output.Field{Name: "stack", Value: grantedStack(res.Grant)}, output.Field{Name: "engine", Value: targetOf(c.Context()).id()},
					output.Field{Name: "removed", Value: true})
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: fields})
			})
		},
	}
	addEngineFlag(cmd, &engine, instanceEngineUsage, grantEngineNote)
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

// grantRemoval is the grant id and what its removal means.
func grantRemoval(c *cobra.Command, state *notRunning, id string) (control.Grant, string, error) {
	var list control.GrantListResult
	if err := credentialCall(c, state, control.GrantListCommand, control.GrantListArgs{}, &list); err != nil {
		return control.Grant{}, "", err
	}
	i := slices.IndexFunc(list.Grants, func(g control.GrantInfo) bool { return g.ID == id })
	if i < 0 {
		return control.Grant{}, "", &cli.Failure{Code: output.CodeNotFound, Message: "no grant has this ID",
			NextStep: "Check the IDs with 'qhost grant list' and the engine with --engine."}
	}
	g := list.Grants[i].Grant
	without := "without sudo"
	if g.Station != "" {
		without = "without an approval"
	}
	what := "the action " + g.Action + " for the stack " + plainText(g.Stack)
	if g.AllStacks {
		what = "any action on the stacks by this grant"
	}
	return g, fmt.Sprintf("Remove the grant %s: %s may no longer take %s on the engine %s %s.\n",
		g.ID, grantHolder(g), what, targetOf(c.Context()).id(), without), nil
}
