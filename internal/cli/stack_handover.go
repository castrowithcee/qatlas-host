package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/handover"
)

// The outcomes 'stack handover resolve' takes.
const (
	handoverRuns = "imported"
	handoverGone = "failed"
)

func newStackHandoverCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	group := &cobra.Command{
		Use:   "handover",
		Short: "List the handovers of stacks to and from other hosts and end one that needs an administrator",
		Long: "A control station of the role propose can lead the handover of a stack from this host to another one or the other way\n" +
			"round. Each step on a host is a proposal, approved with 'sudo qhost proposal approve <id>'. The archive goes through\n" +
			"the control station encrypted for a key of the target, so the station cannot read it. See 'qhost help stack-move'.",
	}
	group.AddCommand(newHandoverListCommand(program, state), newHandoverResolveCommand(program))
	return group
}

func newHandoverListCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the handovers of stacks to or from this host, newest first",
		Long: "list shows each handover with its side (source gives the stack away, target takes it), its state, the stack, the peer\n" +
			"(the name the control station has for the other host), the control station, the fingerprint of the key the archive is\n" +
			"encrypted for, the SHA-256 checksum and the size of the archive, how much of it arrived, its latest proposal, when it\n" +
			"ends at the latest and a note for the administrators. The fingerprint and the checksum must be the same on both\n" +
			"hosts: compare them before you approve a proposal. The state needs-admin waits for a person: on the source, find out\n" +
			"whether the stack runs on the target, and start it here with 'sudo qhost stack start <stack>' only when it does not;\n" +
			"on the target, see 'qhost stack handover resolve'. It shows no key, receipt or path and needs no sudo for an\n" +
			"administrator in the group qhost.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error { return listHandovers(c, program, state, engine) },
	}
	addEngineFlag(cmd, &engine, "Docker engine whose handovers are shown: "+engineIDs+" (default: all)",
		"Every deploy service of the host keeps the handovers of its own engine. Without --engine all are listed; one that cannot be asked is named in a warning.")
	return cmd
}

func listHandovers(c *cobra.Command, program *cobracli.Program, state *notRunning, engine string) error {
	var replies []engineReply[control.HandoverListResult]
	if engine != "" {
		t, err := folders.namedEngine(engine)
		if err != nil {
			return err
		}
		c.SetContext(withEngine(c.Context(), t))
		one := engineReply[control.HandoverListResult]{target: t}
		if err := credentialCall(c, state, control.HandoverListCommand, control.HandoverListArgs{}, &one.value); err != nil {
			return err
		}
		replies = append(replies, one)
	} else {
		var err error
		if replies, err = askOverviewWith[control.HandoverListResult](c, state, control.HandoverListCommand, control.HandoverListArgs{}, client.CallTimeout); err != nil {
			return err
		}
	}
	f := program.Format()
	list := output.Collection{Columns: []string{"id", "engine", "side", "state", "stack", "peer", "station", "fingerprint", "sha256", "size", "received", "proposal", "created", "expires", "note"}}
	for _, r := range replies {
		for _, h := range r.value.Handovers {
			list.Rows = append(list.Rows, output.Row{"id": h.ID, "engine": r.target.id(), "side": h.Side, "state": h.State, "stack": text(f, h.Stack), "peer": text(f, h.Peer),
				"station": text(f, h.Station), "fingerprint": h.Fingerprint, "sha256": h.SHA256, "size": h.Size, "received": h.Received, "proposal": h.Proposal,
				"created": proposalTime(h.Created), "expires": proposalTime(h.Expires), "note": text(f, h.Note)})
		}
		for _, u := range r.value.Unreadable {
			_, _ = fmt.Fprintf(c.ErrOrStderr(), "warning: the deploy service of the %s engine has a handover that cannot be read: %s\n", r.target.id(), plainText(u.Error))
		}
	}
	return output.Encode(c.OutOrStdout(), f, list)
}

const handoverResolveLong = "resolve tells the deploy service of the target how an import ended that nobody reported: it broke off, could not be\n" +
	"taken back, or the deploy service did not answer at its end. Such a handover has the state needs-admin, right after the\n" +
	"import also importing, and the old host waits for it with the stack stopped.\n" +
	"--outcome imported says that the stack runs rightly on this host: look at it and its data first. The old host may then\n" +
	"be asked to remove it there. It is refused when the stack is not set up here or is stopped.\n" +
	"--outcome failed says that nothing of the stack is left here: the old host then starts it again when the control station\n" +
	"ends the handover. It is refused as long as the stack is set up here, so that it never runs on both hosts. Remove it\n" +
	"first with 'sudo qhost stack remove <stack>'; for a rootless engine see 'qhost help stack-move'.\n" +
	"On the source a handover in needs-admin ends by itself once the stack is started or removed there.\n" +
	"It says what it would do and asks a terminal once; scripts give --confirm and --yes instead. Without both, where\n" +
	"nobody can answer, it changes nothing (exit code 2). An agent cannot run it."

func newHandoverResolveCommand(program *cobracli.Program) *cobra.Command {
	var gate *cobracli.Gate
	var outcome, engine string
	cmd := &cobra.Command{
		Use:     "resolve <id> --outcome imported|failed",
		Short:   "Say on the target how an import ended that nobody reported (needs root)",
		Long:    handoverResolveLong,
		Example: "  sudo qhost stack handover resolve <id> --outcome imported",
		Args:    exactlyOne("id of the handover"),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("stack handover resolve"); err != nil {
				return err
			}
			if program.Agent() {
				return &cli.Failure{Code: output.CodePermission, Message: "a person decides what became of a stack that was handed over",
					NextStep: "Ask the person who runs the host to run 'sudo qhost stack handover resolve'."}
			}
			if outcome != handoverRuns && outcome != handoverGone {
				return usageFailure("--outcome must be "+handoverRuns+" or "+handoverGone, "Run 'qhost stack handover resolve --help' for what each means.")
			}
			t, h, err := folders.locateHandover(c.Context(), c.ErrOrStderr(), engine, args[0])
			if err != nil {
				return err
			}
			c.SetContext(withEngine(c.Context(), t))
			return resolveHandover(c, program, gate, h, outcome)
		},
	}
	cmd.Flags().StringVar(&outcome, "outcome", "", "imported: the stack runs rightly on this host; failed: nothing of it is left here")
	gate = program.AddGate(cmd, cobracli.Gates{Question: true, Change: true})
	addEngineFlag(cmd, &engine, "Docker engine the stack went into: "+engineIDs+" (default: the one that has the handover)", "The id is unique on the host, so --engine is rarely needed.")
	return cmd
}

// locateHandover finds the deploy service that keeps the handover id; a service that cannot be asked is named.
func (h folderHost) locateHandover(ctx context.Context, warn io.Writer, engine, id string) (engineTarget, control.HandoverInfo, error) {
	none := control.HandoverInfo{}
	targets, err := h.engineTargets()
	if engine != "" {
		var t engineTarget
		t, err = h.namedEngine(engine)
		targets = []engineTarget{t}
	}
	if err != nil {
		return engineTarget{}, none, err
	}
	for _, r := range askEach[control.HandoverListResult](ctx, client.CallTimeout, targets, control.HandoverListCommand, control.HandoverListArgs{ID: id}) {
		switch {
		case r.err == nil && len(r.value.Handovers) == 1:
			return r.target, r.value.Handovers[0], nil
		case r.err != nil && !answered(r.err, control.CodeNotFound):
			_, _ = fmt.Fprintf(warn, "warning: the deploy service of the %s engine cannot be asked: %s\n", r.target.id(), plainText(failureText(targetFailure(withEngine(ctx, r.target), r.err))))
		}
	}
	return engineTarget{}, none, &cli.Failure{Code: output.CodeNotFound, Message: "no such handover: " + shortText(id), NextStep: "List the handovers with 'qhost stack handover list'."}
}

// resolveHandover reports the outcome of the import for the person, unless the import still works or the host says otherwise.
func resolveHandover(c *cobra.Command, program *cobracli.Program, gate *cobracli.Gate, h control.HandoverInfo, outcome string) error {
	switch {
	case h.Side != control.HandoverTarget:
		return usageFailure("this host is the source of the handover "+h.ID+", which ends by itself; nothing was changed",
			"If the stack does not run on "+shortText(h.Peer)+", start it here with 'sudo qhost stack start "+h.Stack+"'; if it does, remove it here with 'sudo qhost stack remove "+h.Stack+"'.")
	case h.State != control.HandoverNeedsAdmin && h.State != control.HandoverImporting:
		return usageFailure("the handover "+h.ID+" is "+h.State+" and needs no administrator; nothing was changed", "List the handovers with 'qhost stack handover list'.")
	}
	if h.State == control.HandoverImporting {
		release, err := holdImport(c.Context(), h)
		if err != nil {
			return err
		}
		defer release()
	}
	if err := checkResolved(c.Context(), h, outcome); err != nil {
		return err
	}
	says := "The stack " + h.Stack + " runs rightly on this host. " + shortText(h.Peer) + " never starts it again by itself, and the control station may propose to remove it there."
	if outcome == handoverGone {
		says = "Nothing of the stack " + h.Stack + " is left on this host. " + shortText(h.Peer) + " starts it again once the control station ends the handover."
	}
	yes, w := clitext.ConsentOf(program, gate), c.ErrOrStderr()
	show := func() error { _, err := fmt.Fprintln(w, "You say: "+says); return err }
	if yes.Given() {
		_ = show()
	}
	return yes.Change(w, "Report this and end the handover?", show, func() error {
		if !yes.Given() {
			if err := stillResolvable(c.Context(), h, outcome); err != nil {
				return err
			}
		}
		done := control.HandoverDoneArgs{ID: h.ID, Stack: h.Stack, Outcome: control.HandoverOutcomeDone}
		if outcome == handoverGone {
			done.Outcome, done.Message = control.HandoverOutcomeFailed, "an administrator said that nothing of the stack is left here"
		}
		var info control.HandoverInfo
		if err := callFor(c.Context(), control.HandoverDoneTimeout, targetOf(c.Context()).endpoint(), control.HandoverDoneCommand, done, &info); err != nil {
			return targetFailure(c.Context(), err)
		}
		return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "handover", Value: info.ID}, {Name: "stack", Value: info.Stack},
			{Name: "state", Value: info.State}, {Name: "engine", Value: targetOf(c.Context()).id()}}})
	})
}

// stillResolvable looks again after the person took time to answer: the handover must be as it was, and nothing may
// contradict the outcome by now.
func stillResolvable(ctx context.Context, h control.HandoverInfo, outcome string) error {
	var now control.HandoverListResult
	if err := callFor(ctx, client.CallTimeout, targetOf(ctx).endpoint(), control.HandoverListCommand, control.HandoverListArgs{ID: h.ID}, &now); err != nil {
		return targetFailure(ctx, err)
	}
	if len(now.Handovers) != 1 || now.Handovers[0].Side != h.Side || now.Handovers[0].State != h.State || now.Handovers[0].Stack != h.Stack {
		return usageFailure("the handover "+h.ID+" changed while you were asked; nothing was changed", "List the handovers with 'qhost stack handover list'.")
	}
	return checkResolved(ctx, h, outcome)
}

// holdImport takes the lock of an import nobody reported, which an import that still works holds.
func holdImport(ctx context.Context, h control.HandoverInfo) (release func(), err error) {
	var archive control.HandoverArchive
	if err := callFor(ctx, client.CallTimeout, targetOf(ctx).endpoint(), control.HandoverOpenCommand, control.HandoverArgs{ID: h.ID, Stack: h.Stack}, &archive); err != nil {
		return nil, targetFailure(ctx, err)
	}
	if release, err = handover.Hold(archive.Dir); err != nil {
		return nil, usageFailure("the import still works; nothing was changed", "Wait until it ended; it reports itself.")
	}
	return release, nil
}

// checkResolved refuses an outcome that the stacks of the engine contradict.
func checkResolved(ctx context.Context, h control.HandoverInfo, outcome string) error {
	var res control.StacksResult
	err := callFor(ctx, client.CallTimeout, targetOf(ctx).endpoint(), control.StacksListCommand, nil, &res)
	var remote *control.Error
	if err != nil && !(errors.As(err, &remote) && remote.Code == control.CodeNoRepo) {
		return targetFailure(ctx, err)
	}
	i := slices.IndexFunc(res.Stacks, func(s control.StackInfo) bool { return s.Name == h.Stack })
	switch {
	case outcome == handoverRuns && i < 0:
		return usageFailure("the stack "+h.Stack+" is not set up on this host; nothing was changed", "If nothing of it is left here, use --outcome "+handoverGone+".")
	case outcome == handoverRuns && (res.Stacks[i].Stopped != nil || res.Stacks[i].StoppedOutside.AsAWhole()):
		return usageFailure("the stack "+h.Stack+" is stopped on this host; nothing was changed", "Start it with 'sudo qhost stack start "+h.Stack+"' and check it first, or remove it and use --outcome "+handoverGone+".")
	case outcome == handoverGone && i >= 0:
		return usageFailure("the stack "+h.Stack+" is still set up on this host, so it could run on both hosts; nothing was changed", "Remove it first with 'sudo qhost stack remove "+h.Stack+"', or use --outcome "+handoverRuns+" when it runs rightly here.")
	}
	return nil
}
