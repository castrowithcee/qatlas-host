package cli

import (
	"fmt"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/filecheck"
)

func newHostSecurityCommand(program *cobracli.Program, secrets *redact.Redactor, state *notRunning) *cobra.Command {
	group := &cobra.Command{
		Use:   "security",
		Short: "Show what the security watch of the host service found, mark an origin or a finding as known or clear a suspicion",
		Long: "The host service looks every minute for logins from an address it does not know, bursts of failed logins,\n" +
			"logins as root, new administrators, new SSH keys and newly opened ports. The first look on a host only learns\n" +
			"what is there and raises no alarm. show lists what it found, newest first, and whether the origin of a login\n" +
			"from a new address is known now. known marks an address as a known origin, so that a later login from it is\n" +
			"no longer a new origin. A successful login from an address that failed at least 10 times or was banned in the\n" +
			"24 hours before is a suspicion of a break-in: show lists the open ones first, and clear closes one with a reason.\n" +
			"For each the host service proposes countermeasures by itself, and nothing runs before a person approves it: show\n" +
			"lists them below the suspicion with the ID and state of the proposal, in the order they are best applied, and names\n" +
			"those it did not propose with the reason. clear withdraws the open ones. See 'qhost help proposals'.\n" +
			"Every few minutes it also looks for new or changed services, timers and cron jobs that neither a package nor\n" +
			"qhost brought, further accounts with UID 0 and entries in /etc/ld.so.preload. show lists the open findings after\n" +
			"the suspicions, and accept marks one as known for this content of the file.\n" +
			"Once a day the programs, libraries and kernel modules are compared with the checksums of their packages. show\n" +
			"lists those that differ as program-changed, with their package, and the last comparison as program-check, and\n" +
			"accept marks one as known. check starts the comparison now. It finds the usual changes, not every attack: who\n" +
			"has the rights of root can change the checksums of the packages too.\n" +
			"With the software recipe aide, all system files are compared with a stored state once a day. show lists the changes\n" +
			"that neither an update nor qhost made as system-files-changed, one row for a folder with the ID of the group and one\n" +
			"for each of its first files, and the last run as file-check. accept takes a file (f12) or a group (g3) into the stored\n" +
			"state, and check-files starts the look now. The stored state is on this host, so root can change it too.\n" +
			"reaction shows and switches the automatic reaction: with it on, Qatlas Host ends the login of a suspicion and blocks its\n" +
			"address for a while without asking. It is off until an administrator switches it on. show then lists what it did in the\n" +
			"rows reaction, with the change that lifts a block.\n" +
			"show needs no sudo for an administrator in the group qhost; known, clear, accept, check and check-files need sudo.",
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
			return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{
				Columns: []string{"id", "time", "kind", "user", "address", "detail", "count", "known"}, Rows: securityRows(res)})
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
	group.AddCommand(show, known, newHostSecurityClearCommand(program, state), newHostSecurityAcceptCommand(program, state), newHostSecurityCheckCommand(program), newHostSecurityCheckFilesCommand(program), newHostSecurityReactionCommand(program, secrets))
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

// findingRow is the row of an open finding of host security show, its kind named as the event it was reported as.
func findingRow(x control.HostTraceFinding) output.Row {
	kind, detail := "autostart-added", x.Path
	if x.Kind == "root-account" || x.Kind == "preload" {
		kind = "root-access-added"
	}
	if x.Target != "" {
		detail += " -> " + x.Target
	}
	if x.Gone {
		detail += " (no longer there)"
	}
	return output.Row{"id": x.ID, "time": x.Time.UTC().Format(time.RFC3339), "kind": kind, "user": x.User, "address": "",
		"detail": detail, "count": 0, "known": false}
}

func newHostSecurityAcceptCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	return &cobra.Command{
		Use:   "accept <id>",
		Short: "Mark a finding as known, such as a changed file or a new program that starts by itself (needs root)",
		Long: "accept marks one finding of show as known: a changed program file or a new program that starts by itself by its number.\n" +
			"For changed system files the ID is that of one file, such as f12, or of a whole group, such as g3. accept then takes\n" +
			"exactly what the last run of the check saw into the stored state. A file that changed again since gets a new ID with the\n" +
			"next run and stays open.",
		Args: exactlyOne("id"),
		RunE: func(c *cobra.Command, args []string) error {
			if filecheck.IsID(args[0]) {
				return acceptFiles(c, program, args[0])
			}
			id, err := strconv.ParseInt(args[0], 10, 64)
			if err != nil {
				return fmt.Errorf("the ID is what 'qhost host security show' lists, such as 12, f12 or g3")
			}
			var res control.HostSecurityAcceptResult
			if err := hostCall(c, state, control.HostSecurityAcceptCommand, control.HostSecurityAcceptArgs{ID: id}, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "accepted", Value: res.ID}}})
		},
	}
}
