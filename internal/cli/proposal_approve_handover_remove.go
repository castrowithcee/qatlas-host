package cli

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// approveHandoverRemove reviews and applies a proposal of the kind stack-handover-remove: it shows the plan of 'qhost stack
// remove' and carries it out as that command does, with the same confirmation.
func approveHandoverRemove(c *cobra.Command, program *cobracli.Program, state *notRunning, _ *redact.Redactor,
	first control.ProposalShowResult, o approveOptions) error {
	var content control.ProposalHandoverRemove
	if json.Unmarshal(first.Content, &content) != nil || !control.ValidHandoverID(content.ID) || !control.ValidStationStackName(content.Stack) {
		return unreadableContent(first.ID)
	}
	if t := targetOf(c.Context()); t.inst != nil {
		return usageFailure("the stack "+content.Stack+" belongs to the engine "+t.id()+"; only stacks of the system engine are removed, nothing was changed",
			"Reject the proposal with 'sudo qhost proposal reject "+first.ID+"' and remove the stack by hand as the user of that engine.")
	}
	a := &handoverApproval{c: c, program: program, state: state, first: first, o: o, id: content.ID, stack: content.Stack}
	r := &stackRemove{c: c, program: program, state: state, stack: content.Stack, flags: stackRemoveFlags{confirm: o.confirmStack, closePorts: o.closePorts}}
	var view stackRemoveView
	var ports []stackRemoveOpening
	a.effect = func() (text string, refused, err error) {
		view, text, refused, err = a.removeEffect(r, content)
		return text, refused, err
	}
	a.confirm = func() (err error) {
		named := c.Flags().Changed("confirm-stack")
		if o.yes.Given() && !named {
			return usageFailure("removing a stack needs its name repeated; nothing was changed", "Run the command again with --confirm-stack "+a.stack+".")
		}
		// At a terminal the typed name is the answer; a name given in advance still needs one.
		if ports, err = r.confirm(view); err == nil && named && !o.asks() && !o.yes.Given() {
			err = o.yes.Ask("Approve proposal " + first.ID + " and remove the stack " + a.stack + " from this host for good?")
		}
		return err
	}
	a.work = func(ctx context.Context, _ control.HandoverWork) handoverReport {
		stop := context.AfterFunc(ctx, func() { a.warn("the removal goes on to its end, since it cannot be taken back") })
		defer stop()
		return a.remove(r, view, ports)
	}
	return a.run()
}

func (a *handoverApproval) removeEffect(r *stackRemove, content control.ProposalHandoverRemove) (view stackRemoveView, text string, refused, err error) {
	info, err := a.openHandover(control.HandoverRemoveProposed)
	if err != nil {
		return view, "", nil, err
	}
	if view, err = r.plan(); err != nil {
		return view, "", nil, err
	}
	var b strings.Builder
	a.partiesText(&b, "target:   ", content.TargetName, info)
	b.WriteString("The target proved that it opened the archive and reported the first run of the stack there. Look at the stack there before\n" +
		"you remove it here. Without this approval it stays on this host, stopped.\n\n")
	b.WriteString(stackRemoveText(view))
	fix := "Resolve what it names and approve the proposal again, or reject it with 'sudo qhost proposal reject " + a.first.ID + "'."
	switch {
	case view.nothing():
		refused = &cli.Failure{Code: codeChangeRefused, Message: "nothing is left of the stack " + a.stack + " to remove", NextStep: "Reject the proposal with 'sudo qhost proposal reject " + a.first.ID + "'."}
	case len(view.Blocked) > 0:
		refused = &cli.Failure{Code: codeChangeRefused, Message: "the stack " + a.stack + " cannot be removed, nothing was changed: " + plainText(strings.Join(view.Blocked, "; ")), NextStep: fix}
	}
	return view, b.String(), refused, nil
}

// remove carries out the plan that was shown. What it began goes on to its end, also after an interrupt.
func (a *handoverApproval) remove(r *stackRemove, view stackRemoveView, ports []stackRemoveOpening) handoverReport {
	res, err := r.carryOut(view, ports)
	if err != nil {
		var remote *control.Error
		if errors.As(err, &remote) {
			// The first call of the removal was refused before anything was removed.
			return notBegun(err)
		}
		return handoverReport{err: err, done: control.HandoverDoneArgs{Outcome: control.HandoverOutcomeFailed, Message: failureText(err)}}
	}
	open := r.unfinishedParts(res)
	if len(open) > 0 {
		text := "the stack " + a.stack + " is not completely removed; not done: " + strings.Join(open, "; ")
		return handoverReport{done: control.HandoverDoneArgs{Outcome: control.HandoverOutcomeFailed, Message: text},
			err: &cli.Failure{Code: output.CodeRuntime, Message: text, NextStep: "Resolve what the parts name, then run 'sudo qhost stack remove " + a.stack + "'; it does only what is left."}}
	}
	parts := slices.DeleteFunc(slices.Clone(res.Parts), func(p control.StackRemovePart) bool { return p.State == control.StackPartNothing })
	return handoverReport{done: control.HandoverDoneArgs{Outcome: control.HandoverOutcomeDone},
		fields: []output.Field{{Name: "commit", Value: res.Commit}, {Name: "parts", Value: structuredParts(a.program.Format(), parts)}}}
}

// structuredParts are the parts of a removal as the format shows them.
func structuredParts(f output.Format, parts []control.StackRemovePart) any {
	if structuredFormat(f) {
		return structured(f, parts)
	}
	var lines []string
	for _, p := range parts {
		lines = append(lines, strings.TrimSpace(p.Part+" "+p.State+" "+plainText(p.Detail)))
	}
	return listValueSep(f, lines, "; ")
}
