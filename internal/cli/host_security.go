package cli

import (
	"fmt"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func newHostSecurityCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	group := &cobra.Command{
		Use:   "security",
		Short: "Show what the security watch of the host service found, mark an origin as known or clear a suspicion",
		Long: "The host service looks every minute for logins from an address it does not know, bursts of failed logins,\n" +
			"logins as root, new administrators, new SSH keys and newly opened ports. The first look on a host only learns\n" +
			"what is there and raises no alarm. show lists what it found, newest first, and whether the origin of a login\n" +
			"from a new address is known now. known marks an address as a known origin, so that a later login from it is\n" +
			"no longer a new origin. A successful login from an address that failed at least 10 times or was banned in the\n" +
			"24 hours before is a suspicion of a break-in: show lists the open ones first, and clear closes one with a reason.\n" +
			"show needs no sudo for an administrator in the group qhost; known and clear need sudo.",
	}
	var limit int
	show := &cobra.Command{
		Use:   "show [--limit <n>]",
		Short: "List the anomalies the security watch found, newest first",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			var res control.HostSecurityResult
			if err := hostCall(c, state, control.HostSecurityCommand, control.HostSecurityArgs{Limit: limit}, &res); err != nil {
				return err
			}
			rows := []output.Row{}
			for _, x := range res.Suspicions {
				rows = append(rows, output.Row{"id": x.ID, "time": x.Time.UTC().Format(time.RFC3339), "kind": "break-in-suspicion",
					"user": x.User, "address": x.Address, "detail": x.Reason, "count": x.Failures, "known": false})
			}
			for _, a := range res.Anomalies {
				rows = append(rows, output.Row{"id": a.ID, "time": a.Time.UTC().Format(time.RFC3339), "kind": a.Kind, "user": a.User,
					"address": a.Address, "detail": a.Detail, "count": a.Count, "known": a.Known})
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{
				Columns: []string{"id", "time", "kind", "user", "address", "detail", "count", "known"}, Rows: rows})
		},
	}
	show.Flags().IntVar(&limit, "limit", 0, "the most anomalies to list, 1 to 1000 (default 200)")
	known := &cobra.Command{
		Use:   "known <address>",
		Short: "Mark a client address as a known origin of SSH logins (needs root)",
		Args:  exactlyOne("address"),
		RunE: func(c *cobra.Command, args []string) error {
			var res control.HostSecurityKnownResult
			if err := hostCall(c, state, control.HostSecurityKnownCommand, control.HostSecurityKnownArgs{Address: args[0]}, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
				{Name: "address", Value: res.Address}, {Name: "changed", Value: res.Changed}}})
		},
	}
	group.AddCommand(show, known, newHostSecurityClearCommand(program, state))
	return group
}

func newHostSecurityClearCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	return &cobra.Command{
		Use:   "clear <id> <reason>",
		Short: "Clear a suspicion of a break-in with a reason (needs root)",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			id, err := strconv.ParseInt(args[0], 10, 64)
			if err != nil {
				return fmt.Errorf("the ID is the number that 'qhost host security show' lists")
			}
			var res control.HostSecurityClearResult
			if err := hostCall(c, state, control.HostSecurityClearCommand, control.HostSecurityClearArgs{ID: id, Reason: args[1]}, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "cleared", Value: res.ID}}})
		},
	}
}
