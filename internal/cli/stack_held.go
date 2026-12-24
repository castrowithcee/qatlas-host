package cli

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const (
	heldEngineUsage = "Docker engine whose deploy service is meant: " + engineIDs + "; without it every deploy service is asked"
	heldEngineNote  = "Every deploy service holds back stacks of its own sources; --engine asks one of them."
)

// heldReplies asks for the stacks held back: the deploy service of the engine when one is named, else all.
func heldReplies(c *cobra.Command, state *notRunning, engine string) ([]engineReply[control.HeldStacksResult], error) {
	if engine == "" {
		return askOverview[control.HeldStacksResult](c, state, control.HeldStacksCommand)
	}
	if err := routeInstance(c, engine); err != nil {
		return nil, err
	}
	var res control.HeldStacksResult
	if err := remoteCall(c, state, remoteCallLimit, control.HeldStacksCommand, nil, &res); err != nil {
		return nil, err
	}
	return []engineReply[control.HeldStacksResult]{{target: targetOf(c.Context()), value: res}}, nil
}

func newStackHeldCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine string
	cmd := &cobra.Command{
		Use:   "held",
		Short: "List the new stacks a limit holds back",
		Long: "held lists the new stacks of each source that wait for a decision, because they would go over a limit of\n" +
			"'qhost stack limits'. None of them runs. count is how many the source holds back and limits names the limits\n" +
			"they go over. blocked names what would keep a stack from running even when it is let in. Decide with\n" +
			"'sudo qhost stack admit' or raise the limit with 'sudo qhost stack limits set'. It needs no sudo for an\n" +
			"administrator in the group qhost.\n\n" + wrapHelp(overviewEngineNote),
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			replies, err := heldReplies(c, state, engine)
			if err != nil {
				return err
			}
			rows := []output.Row{}
			for _, r := range replies {
				for _, src := range r.value.Sources {
					rows = append(rows, heldRows(r.target.id(), src)...)
					if src.Truncated {
						_, _ = fmt.Fprintf(c.ErrOrStderr(), "warning: source %s holds %d stacks back, only %d are listed\n",
							src.Source, src.Count, len(src.Stacks))
					}
				}
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{
				Columns: []string{"stack", "engine", "source", "path", "folder", "blocked", "count", "limits", "since"}, Rows: rows})
		},
	}
	addEngineFlag(cmd, &engine, heldEngineUsage, heldEngineNote)
	return cmd
}

func heldRows(engine string, src control.HeldSource) []output.Row {
	rows := make([]output.Row, 0, len(src.Stacks))
	for _, s := range src.Stacks {
		rows = append(rows, output.Row{"stack": s.Name, "engine": engine, "source": src.Source, "path": src.Path, "folder": s.Folder,
			"blocked": s.Blocked, "count": int64(src.Count), "limits": strings.Join(src.Limits, ", "), "since": src.Since.UTC().Format(time.RFC3339)})
	}
	return rows
}

// admission is what one call of stacks.admit lets in.
type admission struct {
	target engineTarget
	args   control.AdmitStacksArgs
	// count and starts are the stacks let in and those a run starts for.
	count, starts int
}

func newStackAdmitCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var source, engine, digest string
	var all bool
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "admit (<stack>... | --all) [--source <id|path>] [--yes]",
		Short: "Let new stacks that a limit holds back start once (needs root)",
		Long: "admit lets the named stacks of 'qhost stack held', or with --all every one of them, past the limits once;\n" +
			"a run starts for them at the next poll. The limits stay as they are. --source narrows it to one source, which\n" +
			"is needed when several hold a stack of that name. It asks first (default no) and says how many stacks start;\n" +
			"without a terminal it refuses unless --yes is given. With --all nothing is let in when the list changed\n" +
			"meanwhile. --expect-digest is how the terminal interface binds --all to the list it showed: when the stacks\n" +
			"held back are other ones by then, the command stops with the code held-changed.",
		Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			if all == (len(args) > 0) {
				return usageFailure("name the stacks to let in, or give --all", "List them with 'qhost stack held'.")
			}
			replies, err := heldReplies(c, state, engine)
			if err != nil {
				return err
			}
			list, err := admissions(replies, source, args)
			if err != nil {
				return err
			}
			if digest != "" {
				if !all || len(list) != 1 {
					return usageFailure("--expect-digest belongs to --all with the stacks of one source", "Name the source with --source.")
				}
				list[0].args.Digest = digest
			}
			return gate.Run(cobracli.Request{Question: admitQuestion(list)}, func() error { return admit(c, program, state, list) })
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "let in every stack held back")
	cmd.Flags().StringVar(&source, "source", "", "id or path of the source whose stacks are meant")
	cmd.Flags().StringVar(&digest, "expect-digest", "", "with --all and --source: let the stacks in only while they are the ones of this digest")
	addEngineFlag(cmd, &engine, heldEngineUsage, heldEngineNote)
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}

// admitQuestion is what the person confirms: how many stacks are let in and how many of them start.
func admitQuestion(list []admission) string {
	count, starts := 0, 0
	for _, a := range list {
		count, starts = count+a.count, starts+a.starts
	}
	return fmt.Sprintf("Let %s in past the limits? A run starts for %d of them.", newStackCount(count), starts)
}

func admit(c *cobra.Command, program *cobracli.Program, state *notRunning, list []admission) error {
	rows := make([]output.Row, 0, len(list))
	for _, a := range list {
		c.SetContext(withEngine(c.Context(), a.target))
		var res control.AdmitStacksResult
		if err := remoteCall(c, state, remoteCallLimit, control.AdmitStacksCommand, a.args, &res); err != nil {
			return err
		}
		rows = append(rows, output.Row{"source": res.Source, "engine": a.target.id(), "admitted": int64(res.Admitted),
			"starts": int64(res.Starts), "left": int64(res.Left)})
	}
	return output.Encode(c.OutOrStdout(), program.Format(),
		output.Collection{Columns: []string{"source", "engine", "admitted", "starts", "left"}, Rows: rows})
}

type heldAt struct {
	target engineTarget
	src    control.HeldSource
}

// admissions picks, per source, what to let in: all its stacks, or the named ones it holds.
func admissions(replies []engineReply[control.HeldStacksResult], source string, names []string) ([]admission, error) {
	var sources []heldAt
	for _, r := range replies {
		for _, src := range r.value.Sources {
			if source == "" || src.Source == source || src.Path == source {
				sources = append(sources, heldAt{r.target, src})
			}
		}
	}
	if len(sources) == 0 {
		return nil, usageFailure("no stack is held back there; nothing was let in", "Look with 'qhost stack held'.")
	}
	if len(names) > 0 {
		return namedAdmissions(sources, names)
	}
	out := make([]admission, len(sources))
	for i, h := range sources {
		out[i] = admission{target: h.target, args: control.AdmitStacksArgs{Source: h.src.Source, Digest: h.src.Digest},
			count: h.src.Count, starts: h.src.Starts}
	}
	return out, nil
}

// namedAdmissions lets in the named stacks; each must be held back by exactly one of the sources.
func namedAdmissions(sources []heldAt, names []string) ([]admission, error) {
	var out []admission
	found := map[string]int{}
	for _, h := range sources {
		a := admission{target: h.target, args: control.AdmitStacksArgs{Source: h.src.Source}}
		for _, s := range h.src.Stacks {
			if !slices.Contains(names, s.Name) || slices.Contains(a.args.Stacks, s.Name) {
				continue
			}
			a.args.Stacks, found[s.Name] = append(a.args.Stacks, s.Name), found[s.Name]+1
			if s.Blocked == "" {
				a.starts++
			}
		}
		if a.count = len(a.args.Stacks); a.count > 0 {
			out = append(out, a)
		}
	}
	for _, name := range names {
		switch {
		case found[name] == 0:
			return nil, usageFailure("the stack "+name+" is not held back; nothing was let in", "Look with 'qhost stack held'.")
		case found[name] > 1:
			return nil, usageFailure("several sources hold a stack "+name+" back; nothing was let in", "Name one with --source or --engine.")
		}
	}
	return out, nil
}
