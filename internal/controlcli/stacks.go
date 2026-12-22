package controlcli

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// engineIDs is how the commands name a Docker engine; engineUsage is the usage of --engine.
const (
	engineIDs   = control.EngineSystem + " or " + control.RootlessEngine + "<user>"
	engineUsage = "Docker engine of the stack: " + engineIDs + "; needed only when several engines have a stack of that name"
)

func newStacksCommand(program *cobracli.Program, env Env) *cobra.Command {
	var host string
	var refresh bool
	c := &cobra.Command{
		Use:   "stacks",
		Short: "List the stacks of a host this host is coupled to, with their state and versions",
		Long: "stacks lists the stacks the deploy services of a coupled host have, as the latest query of the host service showed them: name,\n" +
			"engine (" + engineIDs + "), state (running, pending, failing, blocked, stopped, paused, busy, removed or not-deployed),\n" +
			"the version of each image variable, the update within the update rule of the stack that the last check found, and the result and time of the\n" +
			"last run; direct names the actions this station may run on the stack without an approval. It shows no path, address, log or error text. For a host that does not answer the question, for instance an older\n" +
			"version, the stacks are '" + notAvailable + "'; the host stays reachable. A deploy service of a user who is no administrator of\n" +
			"that host answers only after an administrator there allows it. --refresh asks the host now and waits up to 30 seconds.\n" +
			"--host is the name 'qhost control hosts' shows." + ownHelp,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error { return showStacks(c, program, env, host, refresh) },
	}
	addCoupledHostFlag(c, &host)
	c.Flags().BoolVar(&refresh, "refresh", false, "Ask the host now instead of showing the latest result")
	return c
}

func showStacks(c *cobra.Command, program *cobracli.Program, env Env, host string, refresh bool) error {
	b, err := env.openCoupled(c, "stacks", host, nil)
	if err != nil {
		return err
	}
	defer b.Close()
	var res control.HostsResult
	if err := b.Run(c.Context(), control.HostsTimeout, control.HostsCommand, control.HostsArgs{Refresh: refresh}, &res); err != nil {
		return b.Failure(err)
	}
	if !res.AreaOn {
		return coupledFailure(b, control.NewError(control.CodeControlAreaOff, "the purpose area control is off on this host"), host)
	}
	h, ok := hostNamed(res.Hosts, host)
	if !ok {
		return coupledFailure(b, control.NewError(control.CodeNotCoupled, "this host is not coupled to a host of this name"), host)
	}
	w := c.ErrOrStderr()
	switch {
	case h.State != control.HostReachable:
		fmt.Fprintf(w, "%s was not reachable in the latest query, so its stacks are %s. 'qhost control hosts' shows why.\n", clitext.Plain(h.Name), notAvailable)
	case !h.Stacks.Available:
		fmt.Fprintf(w, "%s does not answer the question for its stacks, as a host of an earlier release; they are %s.\n", clitext.Plain(h.Name), notAvailable)
	case h.Stacks.Value.Unanswered:
		fmt.Fprintln(w, "A deploy service did not answer in time, so its stacks may be missing.")
	}
	if h.Stacks.Available && h.Stacks.Value.More {
		fmt.Fprintln(w, "More stacks than shown are left out.")
	}
	var allowed control.StationStackAllowedResult
	if h.Role == control.StationRolePropose && h.State == control.HostReachable && len(h.Stacks.Value.Stacks) > 0 {
		allowed = allowedStacks(c, b, h.Name)
	}
	return output.Encode(c.OutOrStdout(), program.Format(), stacksCollection(program.Format(), h.Stacks.Value.Stacks, allowed))
}

func hostNamed(hosts []control.HostEntry, name string) (control.HostEntry, bool) {
	i := slices.IndexFunc(hosts, func(h control.HostEntry) bool { return h.Name == name })
	if i < 0 {
		return control.HostEntry{}, false
	}
	return hosts[i], true
}

func stacksCollection(format output.Format, stacks []control.StationStack, allowed control.StationStackAllowedResult) output.Collection {
	out := output.Collection{Columns: []string{"name", "engine", "state", "versions", "update", "last_run", "direct"}}
	for _, s := range stacks {
		var versions, updates []string
		for _, v := range s.Versions {
			versions = append(versions, v.Variable+"="+v.Version)
			if v.Update != "" {
				updates = append(updates, v.Variable+"="+v.Update)
			}
		}
		last := clitext.Text(format, s.LastResult)
		if s.LastRun != nil {
			last = strings.TrimSpace(clitext.Time(*s.LastRun) + " " + last)
		}
		var direct []string
		for _, a := range allowed.Stacks {
			if a.Engine == s.Engine && a.Stack == s.Name {
				direct = a.Actions
			}
		}
		out.Rows = append(out.Rows, output.Row{"name": clitext.Text(format, s.Name), "engine": clitext.Text(format, s.Engine), "state": clitext.Text(format, s.State),
			"versions": clitext.ListValue(format, clitextAll(format, versions), "; "), "update": clitext.ListValue(format, clitextAll(format, updates), "; "), "last_run": last,
			"direct": clitext.ListValue(format, clitextAll(format, direct), " ")})
	}
	return out
}

func clitextAll(format output.Format, in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = clitext.Text(format, s)
	}
	return out
}

// stackEngine is the engine for a stack named stack: engine when it is given, else the system engine when it, or no
// engine, has the stack. When it lies in several engines or in one rootless engine only, there is no guess: the error
// names the engines the stacks last read show. A host whose stacks are not available has no stack to name, so the
// system engine is meant and the host refuses a stack it does not have.
func stackEngine(ctx context.Context, b Backend, host, stack, engine string) (string, error) {
	if engine != "" {
		if !control.ValidStationEngine(engine) {
			return "", clitext.UsageFailure("--engine is not valid: "+clitext.Plain(engine), "Give "+engineIDs+".")
		}
		return engine, nil
	}
	var res control.HostsResult
	if err := b.Run(ctx, control.HostsTimeout, control.HostsCommand, control.HostsArgs{}, &res); err != nil {
		return "", b.Failure(err)
	}
	h, ok := hostNamed(res.Hosts, host)
	if !ok || !h.Stacks.Available {
		return control.EngineSystem, nil
	}
	var have []string
	for _, s := range h.Stacks.Value.Stacks {
		if s.Name == stack {
			have = append(have, s.Engine)
		}
	}
	if len(have) == 0 || (len(have) == 1 && have[0] == control.EngineSystem) {
		return control.EngineSystem, nil
	}
	return "", clitext.UsageFailure("the stack "+clitext.Plain(stack)+" lies in "+strings.Join(have, " and ")+" on "+clitext.Plain(host)+", so the engine is not clear",
		"Name it with --engine, one of "+strings.Join(have, ", ")+".")
}
