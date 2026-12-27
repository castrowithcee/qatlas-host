package controlcli

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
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

func newHostsCommand(program *cobracli.Program, env Env) *cobra.Command {
	var refresh bool
	var group string
	cmd := &cobra.Command{
		Use:   "hosts",
		Short: "Show the hosts this host is coupled to as a control station, with their state and load",
		Long: "Lists each host this host is coupled to (see 'qhost control redeem') with the result of the latest query of the host\n" +
			"service: reachable or not and why, waiting for a host of 'qhost control device import' that has not admitted this one, the version, the load (CPU, memory, disk of /) and the time of the query.\n" +
			"Alerts lists the processes the host ended for lack of memory in the last 24 hours, each with time, program and service\n" +
			"('none' when there were no such processes), or '" + notAvailable + "' when the host does not answer the question, for instance\n" +
			"an older version. last_backup is 'off' when the regular backup is switched off, 'none yet' when it has not run, or the end of\n" +
			"its last run (RFC 3339) with its result: ok, failed, or incomplete (saved, but dumps of databases failed), followed by\n" +
			"'too old' when the run is older than expected. open_updates is the number of open updates, how many of them are security\n" +
			"updates and whether a restart is needed, or 'unsupported' when qhost does not know the package manager of the host. Neither\n" +
			"shows a target, an error text or a package name. The host reads the package manager at most every 5 minutes; while a slow reading\n" +
			"runs, open_updates is the count before it, or '" + notAvailable + "' without one, and the next round has the new one.\n" +
			"backup_keys is 'off' when the host was coupled without letting this host keep its backup keys, 'no target' when it has\n" +
			"none, or how many keys this host keeps and, as open, the targets whose key it does not keep; for those run\n" +
			"'sudo qhost backup target keep-keys' on that host. 'sudo qhost control backup-keys' shows the kept keys.\n" +
			"stacks is the number of stacks the host has and how many of them are failing, or '" + notAvailable + "' for a host that does\n" +
			"not answer the question, for instance an older version; 'qhost control stacks' lists them.\n" +
			"The host service logs in to each host over SSH every 5 minutes, but only while the purpose area control is on\n" +
			"('sudo qhost area on control'), and sends it the fixed read questions only. --refresh asks the hosts now and waits\n" +
			"up to 30 seconds for the answers. key_swap is open for a host that does not hold the current key of this host yet after\n" +
			"'sudo qhost control rekey'; the host service moves it at its next contact. group is the group of the host on this\n" +
			"control station ('sudo qhost control group set'): the rows are ordered by group, hosts without one last, and --group\n" +
			"shows one group only, or with --group \"\" the hosts without a group. relay is the way to the host over qrelay as\n" +
			"person/machine/service, empty without one ('sudo qhost control route set'), and route is the way the latest query that came\n" +
			"through took: direct or relay. When qrelay does not connect, reason says what it answered, and the next step follows on\n" +
			"standard error. The host service answers; an administrator\n" +
			"in the group qhost needs no sudo. Your own control station keeps the answers in the memory of the process only, so it always asks\n" +
			"the hosts now, with or without --refresh." + ownHelp,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error { return showHosts(c, program, env, refresh, group) },
	}
	cmd.Flags().BoolVar(&refresh, "refresh", false, "Ask the hosts now instead of showing the latest result")
	cmd.Flags().StringVar(&group, "group", "", "Show only the hosts of this group; an empty name shows the hosts without a group")
	return cmd
}

func showHosts(c *cobra.Command, program *cobracli.Program, env Env, refresh bool, group string) error {
	b, err := env.open(c, "hosts", "control hosts", false)
	if err != nil {
		return err
	}
	defer b.Close()
	if err := b.Open(c, false); err != nil {
		return err
	}
	var res control.HostsResult
	if err := b.Run(c.Context(), control.HostsTimeout, control.HostsCommand, control.HostsArgs{Refresh: refresh}, &res); err != nil {
		return b.Failure(err)
	}
	if !res.AreaOn {
		return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
			{Name: "area_control", Value: "off"},
			{Name: "next_step", Value: "Run 'sudo qhost area on control' to ask the coupled hosts."}}})
	}
	hosts := res.Hosts
	if c.Flags().Changed("group") {
		if hosts, err = inGroup(hosts, strings.TrimSpace(group)); err != nil {
			return err
		}
	}
	relayHints(c.ErrOrStderr(), b, hosts)
	return output.Encode(c.OutOrStdout(), program.Format(), hostsCollection(hosts))
}

// relayHints writes the next step for each host that qrelay does not connect.
func relayHints(w io.Writer, b Backend, hosts []control.HostEntry) {
	for _, h := range hosts {
		if r, ok := relaySteps[h.Reason]; ok {
			fmt.Fprintf(w, "%s: %s\n", h.Name, onThisHost(b, r.next))
		}
	}
}

// inGroup returns the hosts of group, or those without one when it is empty. A group no host has is an error that names
// the groups there are.
func inGroup(hosts []control.HostEntry, group string) ([]control.HostEntry, error) {
	var out []control.HostEntry
	names := map[string]bool{}
	for _, h := range hosts {
		names[h.Group] = true
		if h.Group == group {
			out = append(out, h)
		}
	}
	if group != "" && !names[group] {
		have := "no host is in a group yet"
		if delete(names, ""); len(names) > 0 {
			have = "the groups are " + strings.Join(slices.Sorted(maps.Keys(names)), ", ")
		}
		return nil, clitext.UsageFailure("no host belongs to the group "+group, "Name a group that exists: "+have+".")
	}
	return out, nil
}

// byGroup orders the hosts by group, those without one last; within a group the order of the pairings stays.
func byGroup(hosts []control.HostEntry) []control.HostEntry {
	return slices.SortedStableFunc(slices.Values(hosts), func(a, b control.HostEntry) int {
		switch {
		case a.Group == b.Group:
			return 0
		case a.Group == "":
			return 1
		case b.Group == "":
			return -1
		}
		return strings.Compare(a.Group, b.Group)
	})
}

func hostsCollection(hosts []control.HostEntry) output.Collection {
	hosts = byGroup(hosts)
	out := output.Collection{Columns: []string{"name", "group", "state", "reason", "version", "cpu", "memory", "disk", "alerts", "last_backup", "open_updates", "backup_keys", "stacks", "checked", "key_swap", "route", "relay"}}
	for _, h := range hosts {
		row := output.Row{"name": h.Name, "group": h.Group, "state": h.State, "reason": "", "version": notAvailable, "cpu": notAvailable, "memory": notAvailable,
			"disk": notAvailable, "alerts": notAvailable, "last_backup": notAvailable, "open_updates": notAvailable, "backup_keys": notAvailable, "stacks": notAvailable, "checked": "never", "key_swap": "", "route": h.Route, "relay": relayCell(h.Relay)}
		if h.KeySwapOpen {
			row["key_swap"] = "open"
		}
		switch h.State {
		case control.HostNotChecked:
			row["state"] = "not checked yet"
		case control.HostWaiting:
			row["reason"] = waitingReason(h.Admission)
		case control.HostUnreachable:
			row["reason"] = cmp.Or(unreachableReasons[h.Reason], control.RelayText(h.Reason, h.ReasonDetail, h.Address != ""))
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
