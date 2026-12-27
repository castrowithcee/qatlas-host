package cli

import (
	"errors"
	"fmt"
	"slices"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
)

// hostProposalRun applies one open proposal that holds one action of the host: the same check as when it was submitted,
// the sentence and the commands shown, the approval bound to the fingerprint that was shown, and the change made by the
// runner of 'host apply' with its journal, protection rules and report. The result is kept on the proposal.
//
// o.replace are the arguments that give up changes made by hand to files of a recipe; only a person gives them, never
// the proposal. A refusal for such a change is found before the approval, so the proposal stays open.
type hostProposalRun struct {
	c       *cobra.Command
	program *cobracli.Program
	state   *notRunning
	secrets *redact.Redactor
	first   control.ProposalShowResult
	o       hostProposalApproval

	check   hostproposal.Checker
	content control.ProposalHostChange
	keys    []string
	// shown is the plan the person said yes to by the question of the command; nil with --confirm.
	shown *hostchange.Plan
	// typed is the initial password once it was read.
	typed string
}

// apply shows the proposal and applies it. Without --confirm the person at the terminal is asked once; where nobody can
// answer, the proposal is checked and shown, and the command ends before the password on standard input, the journal or
// the approval. With --confirm the review is proved by --fingerprint, else by a question of its own.
func (p *hostProposalRun) apply() error {
	id := p.first.ID
	var err error
	if p.content, err = hostChangeOf(p.first, id); err != nil {
		return err
	}
	if p.o.reviewed != "" && p.o.reviewed != p.first.Fingerprint {
		return p.changed()
	}
	p.check = hostproposal.New(changeEnv.registry())
	p.keys, err = checkHostProposal(p.check, p.first, p.content)
	if err == nil && !slices.Equal(p.keys, p.content.Keys) {
		err = errors.New("its SSH keys are not in canonical form")
	}
	if err != nil {
		return usageFailure("the proposal does not pass the check of proposals: "+shortText(err.Error()),
			"Reject it with 'sudo qhost proposal reject "+plainText(id)+"'.")
	}
	question := "Apply proposal " + plainText(id) + " to the host?"
	return p.o.yes.Change(p.c.ErrOrStderr(), question, p.show, func() error { return p.run(question) })
}

func (p *hostProposalRun) changed() error {
	return &cli.Failure{Code: output.CodeInvalidRequest, Usage: true, Message: "the proposal is not the one that was shown; nothing was applied",
		NextStep: "Review it with 'qhost proposal show " + plainText(p.first.ID) + "' and run the command again."}
}

// show prints the proposal with its plan, for a person who is asked the one that would run now.
func (p *hostProposalRun) show() error {
	password := ""
	if hostproposal.NeedsPassword(p.content.Action) {
		password = hostchange.DefaultPreviewSecret
	}
	plan, secret, err := p.plan(password)
	if err != nil {
		return err
	}
	if p.o.yes.Asks() {
		if plan, err = lookAtChange(p.c.Context(), p.args(), secret, 0); err != nil {
			return p.notBegun(err)
		}
	}
	p.shown = &plan
	p.print(plan)
	if p.o.yes.Asks() {
		showDeadline(p.c.ErrOrStderr(), plan)
	}
	return nil
}

func (p *hostProposalRun) print(plan hostchange.Plan) {
	showHostProposal(p.c.ErrOrStderr(), p.first.ProposalInfo, p.content.Action, plan, p.keys)
	showLabelNote(p.c, append([]string{p.content.Action}, p.content.Args...))
}

// args are the action and its arguments, with what only the person adds.
func (p *hostProposalRun) args() []string {
	return slices.Concat([]string{p.content.Action}, p.content.Args, p.o.replace)
}

func (p *hostProposalRun) plan(password string) (hostchange.Plan, []byte, error) {
	plan, secret, err := p.check.Plan(p.content.Action, p.content.Args, p.keys, password)
	var arg *hostchange.ArgumentError
	switch {
	case err == nil:
		return plan, secret, nil
	case errors.As(err, &arg) && password != "":
		return plan, secret, usageFailure(err.Error(), "Provide a valid initial password on standard input.")
	}
	return plan, secret, usageFailure("the proposal cannot be applied: "+shortText(err.Error()), "Reject it with 'sudo qhost proposal reject "+plainText(p.first.ID)+"'.")
}

// notBegun reports a change that was refused or failed before the approval, so the proposal stays open.
func (p *hostProposalRun) notBegun(err error) error {
	if why, ok := p.moot(err); ok {
		return finishMoot(p.c, p.program, p.content.Action, why, output.Field{Name: "proposal_id", Value: p.first.ID})
	}
	if refused, ok := refusedChange(p.c, p.program, p.content.Action, err, output.Field{Name: "proposal_id", Value: p.first.ID}); ok {
		return refused
	}
	return changeFailed(fmt.Errorf("host apply: %w", err))
}

// run applies the confirmed proposal. With --confirm it shows the proposal here and asks question unless --fingerprint
// proves the review.
func (p *hostProposalRun) run(question string) error {
	password, err := p.password()
	if err != nil {
		return err
	}
	plan, secret, err := p.plan(password)
	defer clear(secret)
	if err != nil {
		return err
	}
	if p.shown == nil {
		p.print(plan)
		if err := p.review(question); err != nil {
			return err
		}
	}
	journal, err := changeEnv.openJournal()
	if err != nil {
		return changeFailed(fmt.Errorf("host apply: %w", err))
	}
	if err := p.lastLook(journal, secret); err != nil {
		return err
	}
	// The host service takes the approval before anything is applied, and only for the fingerprint that was shown.
	if err := proposalCallTo(p.c, p.state, true, control.ProposalApproveCommand,
		control.ProposalApproveArgs{ID: p.first.ID, Fingerprint: p.first.Fingerprint}, &control.ProposalInfo{}); err != nil {
		return err
	}
	res, err := applyAsShown(p.c.Context(), changeEnv.liveRunner(journal, p.c.ErrOrStderr()), p.args(), secret, p.shown)
	return p.report(res, err)
}

// password is the initial password from standard input where the action takes one. With --confirm and no --fingerprint
// it is refused, because standard input then has to answer the question.
func (p *hostProposalRun) password() (_ string, err error) {
	switch {
	case !hostproposal.NeedsPassword(p.content.Action) || p.typed != "":
		return p.typed, nil
	case p.shown == nil && p.o.reviewed == "":
		return "", usageFailure("the initial password comes on standard input, so there is no question here; pass --fingerprint",
			"Review the proposal with 'qhost proposal show "+plainText(p.first.ID)+"', then pass its fingerprint with --fingerprint.")
	}
	p.typed, err = readProposalPassword(p.secrets)
	return p.typed, err
}

func (p *hostProposalRun) review(question string) error {
	switch {
	case p.o.reviewed != "":
		return nil
	case !stdinIsTerminal():
		return usageFailure("there is no terminal to ask; pass --fingerprint of the proposal you reviewed",
			"Review the proposal with 'qhost proposal show "+plainText(p.first.ID)+"', then pass its fingerprint with --fingerprint.")
	}
	return askApproval(p.c, question)
}

// lastLook is the last look before the approval: the proposal must be the one that was shown, and so must its plan.
func (p *hostProposalRun) lastLook(journal *hostchange.Journal, secret []byte) error {
	now, err := openHostProposal(p.c, p.state, p.first.ID)
	if err != nil {
		return err
	}
	if now.Fingerprint != p.first.Fingerprint {
		return p.changed()
	}
	args := p.args()
	if p.shown == nil {
		if refused := changeEnv.liveRunner(journal, p.c.ErrOrStderr()).ChangedByHand(p.c.Context(), args[0], args[1:], secret); refused != nil {
			return p.notBegun(refused)
		}
		return nil
	}
	plan, err := lookAtChange(p.c.Context(), args, secret, 0)
	switch {
	case err != nil:
		return p.notBegun(err)
	case !hostchange.SameShown(plan, *p.shown):
		return clitext.ErrShownChanged
	}
	return nil
}

// report keeps the result on the proposal and prints the report of the change.
func (p *hostProposalRun) report(res hostchange.Result, applyErr error) error {
	id := p.first.ID
	result := control.ProposalResultArgs{ID: id, Fingerprint: p.first.Fingerprint, Applied: applyErr == nil && res.Entry.Result == hostchange.ResultApplied}
	var refusal *hostchange.RefusedError
	why, moot := p.moot(applyErr)
	switch {
	case moot:
		result.Moot, result.Message = true, why
	case errors.As(applyErr, &refusal):
		result.Message = proposalRefusal(refusal)
	case applyErr != nil:
		result.Message = applyErr.Error()
	case !result.Applied:
		result.Message = res.Entry.Error
	}
	resultErr := proposalCallTo(p.c, p.state, true, control.ProposalResultCommand, result, &control.ProposalInfo{})
	var reportErr error
	if applyErr != nil {
		reportErr = p.notBegun(applyErr)
	} else {
		reportErr = finishChange(p.c, p.program, res, output.Field{Name: "proposal_id", Value: id})
	}
	if resultErr == nil {
		return reportErr
	}
	note := "the change was applied, but its result could not be kept on the proposal"
	if !result.Applied {
		note = "the change did not stand, and its result could not be kept on the proposal"
	}
	_, _ = fmt.Fprintf(p.c.ErrOrStderr(), "warning: %s\n", note)
	if reportErr != nil {
		return reportErr
	}
	return &cli.Failure{Code: output.CodeRuntime, Message: note, Cause: resultErr,
		NextStep: "Run 'qhost proposal show " + plainText(id) + "' to see its state."}
}

// moot tells whether nothing is left to change, and why. A proposal that qhost made by itself is then over without a
// failure: its other proposals may have done it already.
func (p *hostProposalRun) moot(err error) (why string, ok bool) {
	var refusal *hostchange.RefusedError
	if p.first.Origin != control.ProposalOriginQhost || !errors.As(err, &refusal) || !refusal.Moot {
		return "", false
	}
	return refusal.Msg, true
}

// finishMoot reports a proposal that had nothing left to change.
func finishMoot(c *cobra.Command, program *cobracli.Program, action, why string, extra output.Field) error {
	return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "journal_id", Value: ""},
		{Name: "action", Value: action}, {Name: "result", Value: hostchange.ResultUnchanged}, {Name: "error", Value: ""},
		{Name: "warning", Value: why}, extra}})
}
