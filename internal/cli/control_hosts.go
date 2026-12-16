package cli

import (
	"errors"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

const notAvailable = "not available"

// unreachableReasons say in plain words why a host did not answer; the keys are the reasons of the host service.
var unreachableReasons = map[string]string{
	"no-connection":  "no connection to the address and port",
	"host-key":       "the host key is not the one of the pairing, nothing was sent",
	"rejected":       "the host does not accept the key of this instance (access removed?)",
	"invalid-answer": "the host sent no valid answer",
	"timeout":        "the host did not answer in time",
}

func newControlHostsCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var refresh bool
	cmd := &cobra.Command{
		Use:   "hosts",
		Short: "Show the hosts this host is coupled to as a control station, with their state and load",
		Long: "Lists each host this host is coupled to (see 'qhost control redeem') with the result of the latest query of the host\n" +
			"service: reachable or not and why, the version, the load (CPU, memory, disk of /) and the time of the query.\n" +
			"Alerts lists the processes the host ended for lack of memory in the last 24 hours, each with time, program and service\n" +
			"('none' when there were no such processes), or '" + notAvailable + "' when the host does not answer the question, for instance\n" +
			"an older version. last_backup is 'off' when the regular backup is switched off, 'none yet' when it has not run, or the end of\n" +
			"its last run (RFC 3339) with its result: ok, failed, or incomplete (saved, but dumps of databases failed), followed by\n" +
			"'too old' when the run is older than expected. open_updates is the number of open updates, how many of them are security\n" +
			"updates and whether a restart is needed, or 'unsupported' when qhost does not know the package manager of the host. Neither\n" +
			"shows a target, an error text or a package name. The host reads the package manager at most every 5 minutes; while a slow reading\n" +
			"runs, open_updates is the count before it, or '" + notAvailable + "' without one, and the next round has the new one.\n" +
			"The host service logs in to each host over SSH every 5 minutes, but only while the purpose area control is on\n" +
			"('sudo qhost area on control'), and sends it the fixed read questions only. --refresh asks the hosts now and waits\n" +
			"up to 30 seconds for the answers. key_swap is open for a host that does not hold the current key of this host yet after\n" +
			"'sudo qhost control rekey'; the host service moves it at its next contact. The host service answers; an administrator\n" +
			"in the group qhost needs no sudo.",
		Args:    cobra.NoArgs,
		PreRunE: func(*cobra.Command, []string) error { return hostEnv.requireAdmin() },
		RunE: func(c *cobra.Command, _ []string) error {
			var res control.HostsResult
			err := callFor(c.Context(), control.HostsTimeout, hostEndpoint(), control.HostsCommand, control.HostsArgs{Refresh: refresh}, &res)
			if errors.Is(err, client.ErrNotRunning) {
				state.seen = true
			}
			if err != nil {
				return hostFailure(err)
			}
			if !res.AreaOn {
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
					{Name: "area_control", Value: "off"},
					{Name: "next_step", Value: "Run 'sudo qhost area on control' to ask the coupled hosts."}}})
			}
			return output.Encode(c.OutOrStdout(), program.Format(), hostsCollection(res.Hosts))
		},
	}
	cmd.Flags().BoolVar(&refresh, "refresh", false, "Ask the hosts now instead of showing the latest result")
	return cmd
}

func hostsCollection(hosts []control.HostEntry) output.Collection {
	out := output.Collection{Columns: []string{"name", "state", "reason", "version", "cpu", "memory", "disk", "alerts", "last_backup", "open_updates", "checked", "key_swap"}}
	for _, h := range hosts {
		row := output.Row{"name": h.Name, "state": h.State, "reason": "", "version": notAvailable, "cpu": notAvailable, "memory": notAvailable,
			"disk": notAvailable, "alerts": notAvailable, "last_backup": notAvailable, "open_updates": notAvailable, "checked": "never", "key_swap": ""}
		if h.KeySwapOpen {
			row["key_swap"] = "open"
		}
		switch h.State {
		case control.HostNotChecked:
			row["state"] = "not checked yet"
		case control.HostUnreachable:
			row["reason"] = unreachableReasons[h.Reason]
		}
		if h.CheckedAt != nil {
			row["checked"] = h.CheckedAt.UTC().Format(time.RFC3339)
		}
		fillReadings(row, h)
		out.Rows = append(out.Rows, row)
	}
	return out
}

// alertsCell is the alerts of a host in one cell, newest first.
func alertsCell(alerts []control.StationAlert) string {
	if len(alerts) == 0 {
		return "none"
	}
	parts := make([]string, 0, len(alerts))
	for i := len(alerts) - 1; i >= 0; i-- {
		a := alerts[i]
		p := a.Time.UTC().Format(time.RFC3339) + " " + a.Program
		if a.Service != "" {
			p += " (" + a.Service + ")"
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, "; ")
}
