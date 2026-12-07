package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// serviceCmdApproval is the approval of a proposal whose change is one command of a service: effect reads what the
// command would do now and renders it, and apply runs the command. effect only reads.
type serviceCmdApproval struct {
	question string
	effect   func() (string, error)
	apply    func() ([]output.Field, error)
}

// approveServiceCmd shows the proposal and its effect, asks, checks proposal and effect again and then runs apply
// through completeApproval, with the field proposal first. A proposal or an effect that differs from what was shown applies nothing.
func approveServiceCmd(c *cobra.Command, program *cobracli.Program, state *notRunning, first control.ProposalShowResult,
	o approveOptions, a serviceCmdApproval) error {
	id := first.ID
	if err := o.onlyForSourceAdd(id); err != nil {
		return err
	}
	notice := c.ErrOrStderr()
	_, _ = fmt.Fprintf(notice, "Proposal %s, kind %s, from %s, submitted %s, expires %s:\n",
		plainText(first.ID), shortText(first.Kind), shortText(first.SubmitterName), proposalTime(first.Submitted), proposalTime(first.Expires))
	if first.Reason != "" {
		_, _ = fmt.Fprintf(notice, "  reason:   %s\n", shortText(first.Reason))
	}
	shown, err := a.effect()
	if err != nil {
		return err
	}
	_, _ = io.WriteString(notice, shown)
	if err := o.decide(c, a.question); err != nil {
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
	again, err := a.effect()
	if err != nil {
		return err
	}
	if again != shown {
		_, _ = fmt.Fprint(notice, "\nThe effect changed since it was shown. It is now:\n", again)
		return usageFailure("the effect of the proposal changed since it was shown; nothing was applied",
			"Run 'sudo qhost proposal approve "+id+"' again and review the new effect.")
	}
	return completeApproval(c, program, state, first, func() ([]output.Field, error) {
		fields, err := a.apply()
		return append([]output.Field{{Name: "proposal", Value: plainText(id)}}, fields...), err
	})
}

// unreadableContent is the refusal of a proposal whose content this version cannot read.
func unreadableContent(id string) error {
	return usageFailure("the content of the proposal cannot be read", "Reject it with 'sudo qhost proposal reject "+id+"'.")
}
