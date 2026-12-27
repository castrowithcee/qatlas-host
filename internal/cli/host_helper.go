package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

func newHostAuthEventsCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var since string
	cmd := &cobra.Command{
		Use:   "auth-events",
		Short: "Show the SSH login attempts of the host since a time",
		Long: "auth-events asks the host service for the finished SSH login attempts since a time and changes nothing. The\n" +
			"host service has no right to read the log of the system, so it asks the root helper: a small locked-down\n" +
			"process that systemd starts as root for this one read and that gives back only these fields and never a log\n" +
			"line. Each attempt shows its time, the user, the address the client came from, the fingerprint of the key of\n" +
			"a key login, whether it succeeded and whether it was for root, and for a login that is still open the ID and\n" +
			"the beginning of its session, as 'qhost host apply session.end' takes them. --since takes a duration back\n" +
			"from now (90m, 6h) or an RFC 3339 time; the default is 24 hours and the most is 31 days. The oldest attempts\n" +
			"come first; if more follow, a warning says so and a later --since continues. The user and address come from\n" +
			"the client and are shown with control characters replaced. Root and administrators in the group qhost may\n" +
			"read; run it without sudo. The root helper is set up by sudo qhost update migrate, which every update runs.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			start, err := parseLogTime("--since", since, time.Now())
			if err != nil {
				return err
			}
			var a control.HostAuthEventsArgs
			if !start.IsZero() {
				a.Since = start.UTC().Format(time.RFC3339)
			}
			var res control.HostAuthEventsResult
			if err := hostCall(c, state, control.HostAuthEventsCommand, a, &res); err != nil {
				return err
			}
			rows := []output.Row{}
			for _, e := range res.Events {
				start := ""
				if !e.SessionStart.IsZero() {
					start = hostchange.SessionStart(e.SessionStart)
				}
				rows = append(rows, output.Row{"time": e.Time.UTC().Format(time.RFC3339), "user": e.User, "from": e.From,
					"fingerprint": e.Fingerprint, "success": e.Success, "root": e.Root, "session": e.Session, "session_start": start})
			}
			if res.Truncated {
				_, _ = fmt.Fprintln(c.ErrOrStderr(), "warning: more attempts follow; run the command again with --since set to the time of the last one")
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{
				Columns: []string{"time", "user", "from", "success", "root", "fingerprint", "session", "session_start"}, Rows: rows})
		},
	}
	cmd.Flags().StringVar(&since, "since", "", "start: a duration back from now or an RFC 3339 time (default 24h, at most 31 days)")
	return cmd
}

func newHostSSHKeysCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	return &cobra.Command{
		Use:   "ssh-keys",
		Short: "Show the fingerprints of the SSH keys the local users may log in with",
		Long: "ssh-keys asks the host service for the fingerprints of the keys in the authorized_keys files of all local\n" +
			"users and changes nothing. Those files are readable by their owners and root only, so the host service asks\n" +
			"the root helper: a small locked-down process that systemd starts as root for this one read and that gives\n" +
			"back the user and the fingerprint of each key and never the key itself. A user whose file cannot be read\n" +
			"safely, such as one behind a link, is named in a warning. Root and administrators in the group qhost may\n" +
			"read; run it without sudo. The root helper is set up by sudo qhost update migrate, which every update runs.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			var res control.HostSSHKeysResult
			if err := hostCall(c, state, control.HostSSHKeysCommand, nil, &res); err != nil {
				return err
			}
			rows := []output.Row{}
			for _, k := range res.Keys {
				rows = append(rows, output.Row{"user": k.User, "fingerprint": k.Fingerprint})
			}
			if len(res.Unreadable) > 0 {
				_, _ = fmt.Fprintf(c.ErrOrStderr(), "warning: the keys of these users could not be read safely: %s\n", strings.Join(res.Unreadable, ", "))
			}
			if res.Truncated {
				_, _ = fmt.Fprintln(c.ErrOrStderr(), "warning: the list is not complete")
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{
				Columns: []string{"user", "fingerprint"}, Rows: rows})
		},
	}
}
