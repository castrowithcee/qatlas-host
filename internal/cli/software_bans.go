package cli

import (
	"fmt"
	"io"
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
		Long: "bans asks the host service for the addresses that the blocking tools of the recipes, fail2ban and CrowdSec,\n" +
			"block now and changes nothing. The socket of fail2ban is open to root only, so the host service asks the root\n" +
			"helper: a small locked-down process that systemd starts as root for this one read and that gives back only the\n" +
			"tool, the jail, the address and the times, never a line of fail2ban. CrowdSec is read from its local API with\n" +
			"the read key of qhost (the bouncer qhost-reader) from the vault of the host service; install and take-over\n" +
			"give qhost that key. Each row shows the tool, the jail, the address, when the ban began and when it ends. For\n" +
			"CrowdSec the jail is the scenario that blocked the address, such as crowdsecurity/ssh-bf, or cscli for a\n" +
			"block made by hand; the address can be a range; the start is empty, because CrowdSec does not tell it. Only\n" +
			"the blocks of this host are listed, not the shared block list that CrowdSec receives from its central service.\n" +
			"A ban without an end has no time in the column Until. A tool that is not installed, not running, or that qhost\n" +
			"has no read key for is named in a warning, and so is a host where fail2ban and CrowdSec both block. A jail,\n" +
			"line or decision that cannot be read safely is left out and counted in a warning. Root and administrators in\n" +
			"the group qhost may read; run it without sudo. The root helper is set up by sudo qhost update migrate, which\n" +
			"every update runs.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			var res control.SoftwareBansResult
			if err := hostCall(c, state, control.HostSoftwareBansCommand, nil, &res); err != nil {
				return err
			}
			rows := []output.Row{}
			for _, b := range res.Bans {
				rows = append(rows, output.Row{"tool": b.Tool, "jail": b.Jail, "address": b.Address,
					"since": banTime(b.Since), "until": banTime(b.Until)})
			}
			warnBans(c.ErrOrStderr(), res)
			return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{
				Columns: []string{"tool", "jail", "address", "since", "until"}, Rows: rows})
		},
	}
}

func banTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// warnBans names on w every tool whose bans are missing from the list, what was left out, and two tools that
// both block.
func warnBans(w io.Writer, res control.SoftwareBansResult) {
	blocking := 0
	for _, t := range res.Tools {
		switch t.State {
		case control.BanStateNotInstalled:
			_, _ = fmt.Fprintf(w, "warning: %s is not installed\n", t.Tool)
		case control.BanStateNotRunning:
			_, _ = fmt.Fprintf(w, "warning: %s is not running or cannot be read\n", t.Tool)
		case control.BanStateNoReadKey:
			_, _ = fmt.Fprintf(w, "warning: qhost has no read key that %s accepts, so its bans are not listed; "+
				"install it with qhost or take it over: sudo qhost software take-over %s\n", t.Tool, t.Tool)
		case control.BanStateVaultLocked:
			_, _ = fmt.Fprintf(w, "warning: the read key for %s is in the vault of the host service, which is locked; "+
				"unlock it with sudo qhost vault unlock\n", t.Tool)
		}
		if t.State != control.BanStateNotInstalled && t.State != control.BanStateNotRunning {
			blocking++
		}
	}
	if blocking > 1 {
		_, _ = fmt.Fprintln(w, "note: fail2ban and CrowdSec both run on this host. Both read the same logins, so both can block "+
			"the same address, and lifting the block in one tool leaves the block of the other.")
	}
	if res.Skipped > 0 {
		_, _ = fmt.Fprintf(w, "warning: %d jails, lines or decisions could not be read and are left out\n", res.Skipped)
	}
	if res.Truncated {
		_, _ = fmt.Fprintln(w, "warning: the list is not complete")
	}
}
