package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/approval"
	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/handover"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// The approval of the proposals of a handover. The export, the import and the removal have the same frame: the effect is
// shown and worked out again before anything begins, then root tells the deploy service that the work begins, holds its
// lock while it works and reports the end. What breaks off in between ends in the deploy service, which sees the lock free.

const handoverApproveHelp = "The kinds of a handover of a stack to another host come from a control station only. stack-handover-export shows the\n" +
	"move check, the other host and the fingerprint of its key, and exports the stack for that key; the stack then stands\n" +
	"still until the handover ends. stack-handover-import shows the whole preview of 'qhost stack import' and imports the\n" +
	"archive, as a source of its own (--folder, /srv/<stack> without it) or into a source that exists (--into).\n" +
	"stack-handover-remove shows the plan of 'qhost stack remove' and removes the stack like it, with the name of the stack\n" +
	"typed back (--confirm-stack) and the same choice of ports (--close-port). With --fingerprint the command prints the\n" +
	"fingerprint of the effect, which --expect-effect must repeat with --confirm: another effect is refused with\n" +
	"state-changed. An interrupt takes an export or an import back and reports it; a removal goes on to its end. Compare the\n" +
	"fingerprint of the key and the checksum of the archive on both hosts with 'qhost stack handover list'."

func init() {
	proposalApprovers[control.ProposalKindStackHandoverExport] = approveHandoverExport
	proposalApprovers[control.ProposalKindStackHandoverImport] = approveHandoverImport
	proposalApprovers[control.ProposalKindStackHandoverRemove] = approveHandoverRemove
}

var (
	// handoverReportFor is how long the end of the work is reported again while the deploy service does not answer.
	handoverReportFor   = 2 * time.Minute
	handoverReportEvery = 2 * time.Second
	// handoverInterrupt returns a context that ends with a signal, which then no longer ends the program; tests replace it.
	handoverInterrupt = func(ctx context.Context) (context.Context, context.CancelFunc) {
		return signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	}
)

// handoverApproval is the approval of one proposal of a handover.
type handoverApproval struct {
	c       *cobra.Command
	program *cobracli.Program
	state   *notRunning
	first   control.ProposalShowResult
	o       approveOptions

	// id, stack and recipient are those of the content; a removal names no recipient.
	id, stack, recipient string
	question             string
	// effect reads what the approval does now and renders it; refused says why it cannot be approved as it is. It only reads.
	effect func() (text string, refused, err error)
	// confirm asks in place of the question.
	confirm func() error
	// receipt is the receipt of the archive an import begins with.
	receipt func() string
	// work does the work. Its context ends with an interrupt.
	work func(ctx context.Context, w control.HandoverWork) handoverReport
}

// handoverReport is what became of the work: the report for the deploy service, the fields of the result and what failed.
// Without an Outcome nothing is reported, so the deploy service asks an administrator.
type handoverReport struct {
	done   control.HandoverDoneArgs
	fields []output.Field
	err    error
	// retry leaves the proposal open, since nothing was changed.
	retry bool
}

// notBegun is the report of work that changed nothing because of err.
func notBegun(err error) handoverReport {
	return handoverReport{err: err, retry: true, done: control.HandoverDoneArgs{Outcome: control.HandoverOutcomeRetry, Restarted: true, Message: failureText(err)}}
}

func (a *handoverApproval) run() error {
	for _, set := range []bool{a.o.url != "", a.o.hostKey != "", a.o.expectState != "", a.o.expectCommit != "", len(a.o.include) > 0} {
		if set {
			return usageFailure("--url, --include, --host-key-fingerprint, --expect-state and --expect-commit apply to proposals of the kind source-add only",
				"Run 'sudo qhost proposal approve "+a.first.ID+"' without them.")
		}
	}
	notice := a.c.ErrOrStderr()
	_, _ = fmt.Fprintf(notice, "Proposal %s, kind %s, from %s, submitted %s, expires %s:\n",
		plainText(a.first.ID), shortText(a.first.Kind), shortText(submitterOf(a.first.ProposalInfo)), proposalTime(a.first.Submitted), proposalTime(a.first.Expires))
	shown, refused, err := a.effect()
	_, _ = io.WriteString(notice, shown)
	if err == nil {
		err = refused
	}
	if err != nil {
		return err
	}
	if err := a.decide(shown); err != nil {
		return err
	}

	// Last look before anything changes: the proposal and its effect must be what was shown.
	now, err := loadOpenProposal(a.c, a.state, a.first.ID)
	if err != nil {
		return err
	}
	if now.Fingerprint != a.first.Fingerprint {
		return notReviewed(a.first.ID)
	}
	again, refused, err := a.effect()
	if err != nil {
		return err
	}
	if again != shown {
		_, _ = fmt.Fprint(notice, "\nThe effect changed since it was shown. It is now:\n", again)
		return a.effectChanged()
	}
	if refused != nil {
		return refused
	}
	return a.complete()
}

func (a *handoverApproval) effectChanged() error {
	return &cli.Failure{Code: output.Code(codeStateChanged), Message: "the effect of the proposal changed since it was shown; nothing was applied",
		NextStep: "Run 'sudo qhost proposal approve " + a.first.ID + "' again and review the new effect."}
}

// decide asks the person, or, bound to a reviewed fingerprint with --confirm, takes the effect the person saw in an earlier
// run.
func (a *handoverApproval) decide(shown string) error {
	if a.o.asks() {
		if a.confirm != nil {
			return a.confirm()
		}
		return askApproval(a.c, a.question)
	}
	effect, err := approval.Fingerprint(effectLabel, shown)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(a.c.ErrOrStderr(), "Effect fingerprint: %s\n", effect)
	switch {
	case a.o.expectEffect != "" && a.o.expectEffect != effect:
		return a.effectChanged()
	case !a.o.yes.Given() && (a.confirm == nil || !a.o.yes.Asks()):
		return a.o.yes.Ask(a.question)
	case a.o.yes.Given() && a.o.expectEffect == "":
		return usageFailure("with --fingerprint and --confirm a proposal of a handover also needs --expect-effect; nothing was applied",
			"Run the command without --confirm, review the effect and pass the effect fingerprint it prints.")
	case a.confirm != nil:
		return a.confirm()
	}
	return nil
}

// call asks the deploy service of the handover. It does not end with an interrupt.
func (a *handoverApproval) call(limit time.Duration, command string, args, result any) error {
	return callFor(a.c.Context(), limit, targetOf(a.c.Context()).endpoint(), command, args, result)
}

// complete takes the approval, does the work, reports it and keeps the result on the proposal.
func (a *handoverApproval) complete() error {
	// From here on an interrupt ends the work in an orderly way and no longer this program.
	ctx, stop := handoverInterrupt(a.c.Context())
	defer stop()
	id := a.first.ID
	if err := proposalCall(a.c, a.state, control.ProposalApproveCommand,
		control.ProposalApproveArgs{ID: id, Fingerprint: a.first.Fingerprint}, &control.ProposalInfo{}); err != nil {
		return err
	}
	rep, info := a.workOn(ctx, time.Now())
	result := control.ProposalResultArgs{ID: id, Fingerprint: a.first.Fingerprint, Applied: rep.err == nil, Retry: rep.retry}
	if rep.err != nil {
		result.Message = failureText(rep.err)
	}
	if err := proposalCall(a.c, a.state, control.ProposalResultCommand, result, &control.ProposalInfo{}); err != nil {
		a.warn("the result could not be kept on the proposal: " + failureText(err))
	}
	if rep.err != nil {
		return rep.err
	}
	fields := []output.Field{{Name: "proposal", Value: plainText(id)}, {Name: "handover", Value: a.id}, {Name: "stack", Value: a.stack}, {Name: "state", Value: info.State}}
	return output.Encode(a.c.OutOrStdout(), a.program.Format(), output.Object{Fields: append(fields, rep.fields...)})
}

func (a *handoverApproval) warn(text string) {
	_, _ = fmt.Fprintf(a.c.ErrOrStderr(), "warning: %s\n", plainText(text))
}

// workOn begins the work, does it under its lock and reports its end.
func (a *handoverApproval) workOn(ctx context.Context, approved time.Time) (handoverReport, control.HandoverInfo) {
	args := control.HandoverArgs{ID: a.id, Stack: a.stack, Proposal: a.first.ID}
	if a.receipt != nil {
		args.Receipt = a.receipt()
	}
	var w control.HandoverWork
	if err := a.call(control.HandoverDoneTimeout+time.Minute, control.HandoverBeginCommand, args, &w); err != nil {
		return a.refused(err), control.HandoverInfo{}
	}
	release, err := handover.Hold(w.Dir)
	if err != nil {
		rep := notBegun(a.failed("the work on the handover could not begin: " + err.Error()))
		return a.report(rep, approved)
	}
	// The lock goes only after the report: work whose lock is free counts as broken off.
	defer release()
	rep := handoverReport{}
	switch {
	case a.recipient != "" && w.Fingerprint != control.HandoverFingerprint(a.recipient):
		rep = notBegun(a.failed("the key of the handover is not the one that was shown"))
	case ctx.Err() != nil:
		rep = notBegun(a.failed("interrupted before anything was changed"))
	default:
		rep = a.work(ctx, w)
	}
	if rep.done.Outcome == "" {
		return rep, w.HandoverInfo
	}
	return a.report(rep, approved)
}

// refused is the report of work the deploy service did not let begin. Only a stack that is not as it was ends the handover;
// every other answer leaves the proposal open.
func (a *handoverApproval) refused(err error) handoverReport {
	retry := answered(err, control.CodeBusy, control.CodeInternal, control.CodeRunActive)
	return handoverReport{err: targetFailure(a.c.Context(), err), retry: retry}
}

func (a *handoverApproval) failed(text string) error {
	return &cli.Failure{Code: output.CodeRuntime, Message: text,
		NextStep: "Look at the handover with 'qhost stack handover list'."}
}

// report tells the deploy service how the work ended, again and again while it does not answer.
func (a *handoverApproval) report(rep handoverReport, approved time.Time) (handoverReport, control.HandoverInfo) {
	rep.done.ID, rep.done.Stack = a.id, a.stack
	if rep.retry && time.Since(approved) > control.ProposalApprovalWindow-time.Minute {
		// The proposal counts as failed by then, so it cannot be opened again.
		rep.retry, rep.done.Outcome = false, control.HandoverOutcomeFailed
	}
	info, err := a.send(rep.done)
	if err == nil {
		if a.first.Kind == control.ProposalKindStackHandoverExport && rep.err == nil && info.State != control.HandoverReady && info.State != control.HandoverDelivered {
			a.warn("the control station ended the handover meanwhile, so the archive is deleted; the stack starts again if it ran before")
		}
		return rep, info
	}
	if a.first.Kind == control.ProposalKindStackHandoverExport && rep.err == nil && answered(err, handoverRefusals...) {
		// The archive does not count, so the stack must not stand still for it.
		rep.err = a.failed("the stack was exported, but the deploy service does not take the archive: " + err.Error() + "; the handover ends and the stack runs again if it ran before")
		rep.done = control.HandoverDoneArgs{ID: a.id, Stack: a.stack, Outcome: control.HandoverOutcomeFailed, Message: err.Error(), Restarted: answered(err, control.CodeHandoverStarted)}
		if info, err = a.send(rep.done); err == nil {
			return rep, info
		}
	}
	return a.unreported(rep, err), info
}

// handoverRefusals are the answers by which the deploy service refuses the report of an export for good.
var handoverRefusals = []string{control.CodeHandoverStarted, control.CodeInvalid, control.CodeInternal, control.CodeHandoverState}

func (a *handoverApproval) send(done control.HandoverDoneArgs) (info control.HandoverInfo, err error) {
	for deadline := time.Now().Add(handoverReportFor); ; time.Sleep(handoverReportEvery) {
		err = a.call(control.HandoverDoneTimeout+time.Minute, control.HandoverDoneCommand, done, &info)
		var remote *control.Error
		if err == nil || errors.As(err, &remote) || time.Now().After(deadline) {
			return info, err
		}
	}
}

// unreported says what becomes of work whose end the deploy service does not know.
func (a *handoverApproval) unreported(rep handoverReport, err error) handoverReport {
	done := "ended well"
	if rep.err != nil {
		done = "failed: " + failureText(rep.err)
	}
	text, next := "", "Run 'qhost doctor' to find out why the deploy service does not answer, then look at 'qhost stack handover list'."
	switch a.first.Kind {
	case control.ProposalKindStackHandoverExport:
		text = "the export " + done + ", but the deploy service could not be told (" + err.Error() + "); as soon as it runs it ends the handover and starts the stack again if it ran before"
	case control.ProposalKindStackHandoverImport:
		text = "the import " + done + ", but the deploy service could not be told (" + err.Error() + ")"
		if rep.err == nil {
			text += "; the stack stays on this host"
			next = "Once the deploy service runs, tell it with 'sudo qhost stack handover resolve " + a.id + " --outcome " + handoverRuns + " --confirm'."
		}
	default:
		text = "the removal " + done + ", but the deploy service could not be told (" + err.Error() + "); the handover then ends with the stack kept on this host"
	}
	rep.err, rep.retry = &cli.Failure{Code: output.CodeRuntime, Message: text, NextStep: next, Cause: err}, false
	return rep
}

// runHandoverAction runs an action of the host for the handover as 'qhost host apply' does, with its journal, its place in
// the action log and its way back. An error means that nothing was changed.
func (a *handoverApproval) runHandoverAction(ctx context.Context, h *hostchange.StackHandover, action []string, input []byte) (hostchange.Result, error) {
	journal, err := changeEnv.openJournal()
	if err != nil {
		return hostchange.Result{}, err
	}
	res, err := changeEnv.liveRunner(journal, a.c.ErrOrStderr()).Apply(hostchange.WithStackHandover(ctx, h), action[0], action[1:], input)
	if err == nil && res.Warning != "" {
		a.warn(res.Warning)
	}
	return res, err
}

// handoverProposalFields is what 'proposal show' adds to a proposal of a handover, nothing for other kinds.
func handoverProposalFields(res control.ProposalShowResult) []output.Field {
	if !slices.Contains(control.HandoverProposalKinds(), res.Kind) {
		return nil
	}
	fields := []output.Field{{Name: "full_effect", Value: "sudo qhost proposal approve " + plainText(res.ID)}}
	var content struct {
		Recipient string `json:"recipient"`
	}
	if json.Unmarshal(res.Content, &content) == nil && content.Recipient != "" {
		fields = append(fields, output.Field{Name: "key_fingerprint", Value: control.HandoverFingerprint(content.Recipient)})
	}
	return fields
}

// openHandover reads the handover as the administrators see it and refuses one that does not wait for this proposal.
func (a *handoverApproval) openHandover(state string) (control.HandoverInfo, error) {
	var list control.HandoverListResult
	if err := proposalCall(a.c, a.state, control.HandoverListCommand, control.HandoverListArgs{ID: a.id}, &list); err != nil {
		return control.HandoverInfo{}, err
	}
	if len(list.Handovers) != 1 || list.Handovers[0].State != state || list.Handovers[0].Proposal != a.first.ID || list.Handovers[0].Stack != a.stack {
		return control.HandoverInfo{}, usageFailure("the handover does not wait for this proposal any more; nothing was applied", "Look at it with 'qhost stack handover list'.")
	}
	return list.Handovers[0], nil
}
