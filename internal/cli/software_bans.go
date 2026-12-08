package cli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func newSoftwareBansCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	return &cobra.Command{
		Use:   "bans",
		Short: "List the addresses the blocking tools currently block (reads only)",
		Long: "bans asks the host service for the addresses that the blocking tools of the recipes block now and changes\n" +
			"nothing. Today that tool is fail2ban. The socket of fail2ban is open to root only, so the host service asks\n" +
			"the root helper: a small locked-down process that systemd starts as root for this one read and that gives\n" +
			"back only the tool, the jail, the address and the times, never a line of fail2ban. Each row shows the tool,\n" +
			"the jail that blocked the address, the address, when the ban began and when it ends; a ban without an end\n" +
			"has no time in the column Until. A tool that is not installed or not running is named in a warning. A jail or\n" +
			"line that cannot be read safely is left out and counted in a warning. Root and administrators in the group\n" +
			"qhost may read; run it without sudo. The root helper is set up by sudo qhost update migrate, which every\n" +
			"update runs.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			var res control.SoftwareBansResult
			if err := hostCall(c, state, control.HostSoftwareBansCommand, nil, &res); err != nil {
				return err
			}
			rows := []output.Row{}
			for _, b := range res.Bans {
				until := ""
				if b.Until != nil {
					until = b.Until.UTC().Format(time.RFC3339)
				}
				rows = append(rows, output.Row{"tool": b.Tool, "jail": b.Jail, "address": b.Address,
					"since": b.Since.UTC().Format(time.RFC3339), "until": until})
			}
			errOut := c.ErrOrStderr()
			for _, t := range res.Tools {
				switch t.State {
				case control.BanStateNotInstalled:
					_, _ = fmt.Fprintf(errOut, "warning: %s is not installed\n", t.Tool)
				case control.BanStateNotRunning:
					_, _ = fmt.Fprintf(errOut, "warning: %s is not running or cannot be read\n", t.Tool)
				}
			}
			if res.Skipped > 0 {
				_, _ = fmt.Fprintf(errOut, "warning: %d jails or lines could not be read and are left out\n", res.Skipped)
			}
			if res.Truncated {
				_, _ = fmt.Fprintln(errOut, "warning: the list is not complete")
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{
				Columns: []string{"tool", "jail", "address", "since", "until"}, Rows: rows})
		},
	}
}
