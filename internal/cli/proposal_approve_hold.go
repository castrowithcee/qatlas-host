package cli

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// holdCommands maps the action of a stack-hold proposal to the command the hand-typed 'qhost stack' command of
// the same name calls.
var holdCommands = map[string]string{
	control.HoldActionPause:   control.PauseCommand,
	control.HoldActionUnpause: control.UnpauseCommand,
	control.HoldActionPin:     control.PinCommand,
	control.HoldActionUnpin:   control.UnpinCommand,
	control.HoldActionResume:  control.ResumeCommand,
}

// approveStackHold reviews and applies a proposal of the kind stack-hold: it shows what the action does to the
// stack as it is now, asks, checks proposal and state again and runs the command of the action the way
// 'qhost stack pause', 'unpause', 'pin', 'unpin' or 'resume' does. A stack whose mark changed since the
// proposal was submitted is refused.
func approveStackHold(c *cobra.Command, program *cobracli.Program, state *notRunning, _ *redact.Redactor,
	first control.ProposalShowResult, o approveOptions) error {
	id := first.ID
	if err := o.onlyForSourceAdd(id); err != nil {
		return err
	}
	content, command, err := readHoldContent(first)
	if err != nil {
		return err
	}
	notice := c.ErrOrStderr()
	_, _ = fmt.Fprintf(notice, "Proposal %s, kind %s, from %s, submitted %s, expires %s:\n",
		plainText(first.ID), shortText(first.Kind), shortText(first.SubmitterName), proposalTime(first.Submitted), proposalTime(first.Expires))
	shownEffect, err := holdEffect(c, state, content)
	if err != nil {
		return err
	}
	_, _ = io.WriteString(notice, shownEffect)
	if err := o.decide(c, "Approve proposal "+first.ID+" and run "+content.Action+" on the stack "+content.Stack+"?"); err != nil {
		return err
	}

	// Last look before anything changes: the proposal and its effect must be what was shown.
	now, err := loadOpenProposal(c, state, id)
	if err != nil {
		return err
	}
	if now.Fingerprint != first.Fingerprint {
		return usageFailure("the proposal changed since it was shown; nothing was applied",
			"Run 'sudo qhost proposal approve "+id+"' again and review it.")
	}
	again, err := holdEffect(c, state, content)
	if err != nil {
		return err
	}
	if again != shownEffect {
		_, _ = fmt.Fprint(notice, "\nThe effect changed since it was shown. It is now:\n", again)
		return usageFailure("the effect of the proposal changed since it was shown; nothing was applied",
			"Run 'sudo qhost proposal approve "+id+"' again and review the new effect.")
	}

	return applyStackHold(c, program, state, first, content, command)
}

// applyStackHold runs the command of the action as the apply step of an approval.
func applyStackHold(c *cobra.Command, program *cobracli.Program, state *notRunning, first control.ProposalShowResult,
	content control.ProposalStackHold, command string) error {
	return completeApproval(c, program, state, first, func() ([]output.Field, error) {
		changed := true
		var err error
		if content.Action == control.HoldActionResume {
			err = credentialCall(c, state, command, control.ResumeArgs{Stack: content.Stack}, &control.ResumeResult{})
		} else {
			var res control.HoldResult
			if err = credentialCall(c, state, command, control.HoldArgs{Stack: content.Stack}, &res); err == nil {
				changed = res.Changed
			}
		}
		return []output.Field{{Name: "proposal", Value: plainText(first.ID)}, {Name: "stack", Value: content.Stack},
			{Name: "action", Value: content.Action}, {Name: "changed", Value: changed}}, err
	})
}

// completeApproval takes the approval at the service, only for the fingerprint that was shown, runs apply and
// keeps its result on the proposal. It prints the fields apply returns when it succeeded.
func completeApproval(c *cobra.Command, program *cobracli.Program, state *notRunning, first control.ProposalShowResult,
	apply func() ([]output.Field, error)) error {
	id := first.ID
	if err := proposalCall(c, state, control.ProposalApproveCommand,
		control.ProposalApproveArgs{ID: id, Fingerprint: first.Fingerprint}, &control.ProposalInfo{}); err != nil {
		return err
	}
	fields, applyErr := apply()
	result := control.ProposalResultArgs{ID: id, Fingerprint: first.Fingerprint, Applied: applyErr == nil}
	if applyErr != nil {
		result.Message = failureText(applyErr)
	}
	if err := proposalCall(c, state, control.ProposalResultCommand, result, &control.ProposalInfo{}); err != nil {
		note := "the change was applied, but its result could not be kept on the proposal"
		if applyErr != nil {
			note = "the change failed, and its result could not be kept on the proposal"
		}
		return &cli.Failure{Code: output.CodeRuntime, Message: note, NextStep: "Run 'qhost proposal show " + id + "' to see its state.", Cause: err}
	}
	if applyErr != nil {
		return applyErr
	}
	return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: fields})
}

// readHoldContent reads the content of a stack-hold proposal and the command of its action.
func readHoldContent(first control.ProposalShowResult) (content control.ProposalStackHold, command string, err error) {
	known := false
	if json.Unmarshal(first.Content, &content) == nil {
		command, known = holdCommands[content.Action]
	}
	if !known || !backup.ValidStack(content.Stack) {
		return content, "", usageFailure("the content of the proposal cannot be read", "Reject it with 'sudo qhost proposal reject "+first.ID+"'.")
	}
	return content, command, nil
}

// holdEffect reads the stack and renders what the action does to it now. It refuses a stack that is gone and a
// mark that is no longer in the state the proposal was submitted for. For resume it names the reason of the pause.
// It reads only.
func holdEffect(c *cobra.Command, state *notRunning, content control.ProposalStackHold) (string, error) {
	var st control.StatusResult
	if err := credentialCall(c, state, control.StatusCommand, nil, &st); err != nil {
		return "", err
	}
	for _, s := range st.Engine.Stacks {
		if s.Name != content.Stack {
			continue
		}
		if control.HoldBase(content.Action, s) != content.Base {
			return "", usageFailure("the state of the stack changed since the proposal was submitted; nothing was applied",
				"Reject the proposal with 'sudo qhost proposal reject <id>'.")
		}
		out := "  stack:    " + shortText(content.Stack) + "\n  action:   " + content.Action + "\n"
		if content.Reason != "" {
			out += "  reason:   " + shortText(content.Reason) + "\n"
		}
		if p := s.Paused; p != nil && content.Action == control.HoldActionResume {
			out += "  paused:   " + shortText(p.Reason) + " (run " + shortText(p.Run) + ")\n"
		}
		return out + "Effect: " + holdEffectSentence(content.Action) + "\n", nil
	}
	return "", usageFailure("the stack "+shortText(content.Stack)+" does not exist; nothing was applied",
		"Reject the proposal with 'sudo qhost proposal reject <id>'.")
}

func holdEffectSentence(action string) string {
	switch action {
	case control.HoldActionPause:
		return "the maintenance window would start no more runs of the stack until someone unpauses it."
	case control.HoldActionUnpause:
		return "the maintenance window could run the stack again."
	case control.HoldActionPin:
		return "the image versions of the stack would be held: no automatic update until someone unpins it."
	case control.HoldActionUnpin:
		return "the image versions of the stack could change again by the maintenance window or an update."
	}
	return "the pause after a failed rollback and the halt of the automatic repair would be cleared; nothing is started."
}
