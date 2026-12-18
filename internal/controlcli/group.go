package controlcli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const groupNote = "A group only orders the hosts on this control station: it is never sent to a host and grants nothing."

func newGroupCommand(program *cobracli.Program, env Env) *cobra.Command {
	group := &cobra.Command{
		Use:   "group",
		Short: "Put the coupled hosts into groups on this control station, or rename a group (needs root, but not for your own control station)",
		Long: "Groups order the hosts this host is coupled to as a control station: 'qhost control hosts' shows them by group and\n" +
			"filters with --group. " + groupNote + " A group exists as long as a host belongs to it. set, clear and rename need\n" +
			"sudo and change nothing on any host, so they ask for no confirmation." + ownHelp,
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	group.AddCommand(newGroupSetCommand(program, env), newGroupClearCommand(program, env), newGroupRenameCommand(program, env))
	return group
}

func newGroupSetCommand(program *cobracli.Program, env Env) *cobra.Command {
	var hosts []string
	cmd := &cobra.Command{
		Use:   "set <group> --host <name> [--host <name>]",
		Short: "Put coupled hosts into a group, named as 'qhost control hosts' names them (needs root, but not for your own control station)",
		Long: "Puts each host named with --host into the group; a group that does not exist yet is made, and a host that was in\n" +
			"another group moves. The name has 1 to 40 characters, none a control character; space at its ends is cut. " + groupNote + "\n" +
			"If a host is not coupled, nothing changes.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return changeGroups(c, program, env, "control group set", args[0], hosts)
		},
	}
	cmd.Flags().StringArrayVar(&hosts, "host", nil, "name of a coupled host as 'qhost control hosts' shows it; repeat for more hosts")
	_ = cmd.MarkFlagRequired("host")
	return cmd
}

func newGroupClearCommand(program *cobracli.Program, env Env) *cobra.Command {
	var hosts []string
	cmd := &cobra.Command{
		Use:   "clear --host <name> [--host <name>]",
		Short: "Take coupled hosts out of their group (needs root, but not for your own control station)",
		Long: "Takes each host named with --host out of its group. A group without a host is gone. " + groupNote + "\n" +
			"If a host is not coupled, nothing changes.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return changeGroups(c, program, env, "control group clear", "", hosts)
		},
	}
	cmd.Flags().StringArrayVar(&hosts, "host", nil, "name of a coupled host as 'qhost control hosts' shows it; repeat for more hosts")
	_ = cmd.MarkFlagRequired("host")
	return cmd
}

func newGroupRenameCommand(program *cobracli.Program, env Env) *cobra.Command {
	return &cobra.Command{
		Use:   "rename <old> <new>",
		Short: "Give a group a new name (needs root, but not for your own control station)",
		Long: "Renames the group <old> for all its hosts. It is refused if no host belongs to <old> or if another group has the\n" +
			"name <new>; 'qhost control hosts' shows the groups. " + groupNote,
		Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			b, err := env.open(c, "group", "control group rename", true)
			if err != nil {
				return err
			}
			defer b.Close()
			if err := b.Open(c, false); err != nil {
				return err
			}
			if err := b.Run(c.Context(), control.GroupTimeout, control.ControlGroupRenameCommand, control.GroupRenameArgs{From: args[0], To: args[1]}, nil); err != nil {
				return groupFailure(b, err)
			}
			return groupDone(c, program, "renamed", args[0]+" -> "+args[1])
		},
	}
}

func changeGroups(c *cobra.Command, program *cobracli.Program, env Env, what, group string, hosts []string) error {
	b, err := env.open(c, "group", what, true)
	if err != nil {
		return err
	}
	defer b.Close()
	if err := b.Open(c, false); err != nil {
		return err
	}
	if err := b.Run(c.Context(), control.GroupTimeout, control.ControlGroupSetCommand, control.GroupSetArgs{Hosts: hosts, Group: group}, nil); err != nil {
		return groupFailure(b, err)
	}
	if group == "" {
		return groupDone(c, program, "cleared", strings.Join(hosts, ", "))
	}
	return groupDone(c, program, "set", group+": "+strings.Join(hosts, ", "))
}

func groupDone(c *cobra.Command, program *cobracli.Program, result, detail string) error {
	_, _ = fmt.Fprintf(c.ErrOrStderr(), "Group %s: %s. 'qhost control hosts' shows the groups.\n", result, detail)
	return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "result", Value: result}, {Name: "detail", Value: detail}}})
}

// groupFailure names the next step of a refused group change; a code of another command is left to hostFailure.
func groupFailure(b Backend, err error) error {
	var remote *control.Error
	if !errors.As(err, &remote) {
		return b.Failure(err)
	}
	f := &cli.Failure{Code: output.CodeUsage, Message: remote.Message, Usage: true, Cause: err}
	switch remote.Code {
	case control.CodeNotCoupled:
		f.NextStep = "Name the hosts as the column name of 'qhost control hosts' shows them; nothing was changed."
	case control.CodeGroupInvalid:
		f.NextStep = "Use 1 to 40 characters without control characters."
	case control.CodeNoSuchGroup:
		f.NextStep = "'qhost control hosts' shows the groups that exist."
	case control.CodeGroupTaken:
		f.NextStep = onThisHost(b, "Pick a name no other group has, or put the hosts into that group with 'sudo qhost control group set'.")
	default:
		return b.Failure(err)
	}
	return f
}
