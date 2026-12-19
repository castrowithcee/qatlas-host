package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// rollbackApproveHelp is the part of the help of 'proposal approve' about the kind rollback.
const rollbackApproveHelp = "A proposal of the kind rollback names a stack and an update run and holds no choice about the data: you give\n" +
	"exactly one of --keep-data and --restore-data, which the other kinds refuse, and it is never kept on the\n" +
	"proposal. The command shows the versions the stack goes back to; --restore-data also shows a warning that\n" +
	"everything written to the data since that update is lost. Right before the return runs the way back is\n" +
	"checked again as 'qhost stack rollback' checks it; when the head of the stack's repository or the way back\n" +
	"differs from the submission, nothing is applied and the command fails with proposal-changed. Then the stack\n" +
	"is returned as 'qhost stack rollback' does and stays pinned; the result has the fields of that command and proposal."

// rollbackSubmitHelp is the part of the help of 'proposal submit' about the kind rollback.
const rollbackSubmitHelp = "The kind rollback asks to set a stack back to the versions before an update run: {\"stack\": \"name\",\n" +
	"\"run\": \"<update run id>\"}. It is checked as 'qhost stack rollback' checks it and bound to the run and to the head\n" +
	"of the stack's repository. It has no field for the data: the person who approves chooses --keep-data or\n" +
	"--restore-data, and a proposal that names one is refused. "

// addChoiceFlags adds the flags of 'proposal approve' that belong to one kind: the expiry of a grant and the
// data choice of a rollback.
func addChoiceFlags(c *cobra.Command, o *approveOptions) {
	c.Flags().StringVar(&o.expires, "expires", "", "grant: last day the grant holds, YYYY-MM-DD (UTC); may keep or shorten the requested expiry, never extend it")
	c.Flags().BoolVar(&o.keepData, "keep-data", false, "rollback: leave the data as it is")
	c.Flags().BoolVar(&o.restoreData, "restore-data", false, "rollback: restore the backup the update made; the data written since is lost")
	c.Flags().StringVar(&o.folder, "folder", "", "stack-handover-import: folder the import makes for the stack; /srv/<stack> without it")
	c.Flags().StringVar(&o.into, "into", "", "stack-handover-import: id or folder of a source the stack joins as a new folder, instead of a source of its own")
	c.Flags().StringVar(&o.confirmStack, "confirm-stack", "", "stack-handover-remove: repeat the name of the stack to confirm the removal without a question")
	c.Flags().StringArrayVar(&o.closePorts, "close-port", nil, "stack-handover-remove: close this port in the firewall, as <port>/<tcp|udp>; repeat it for each port")
}

// forKind refuses the flags that belong to another kind than the proposal's.
func (o approveOptions) forKind(id, kind string) error {
	fix := "Run 'sudo qhost proposal approve " + id + "' without it."
	switch {
	case o.expires != "" && kind != control.ProposalKindGrant:
		return usageFailure("--expires applies to proposals of the kind grant only", fix)
	case (o.keepData || o.restoreData) && kind != control.ProposalKindRollback:
		return usageFailure("--keep-data and --restore-data apply to proposals of the kind rollback only", fix)
	case o.folder+o.into != "" && kind != control.ProposalKindStackHandoverImport:
		return usageFailure("--folder and --into apply to proposals of the kind "+control.ProposalKindStackHandoverImport+" only", fix)
	case (o.confirmStack != "" || len(o.closePorts) > 0) && kind != control.ProposalKindStackHandoverRemove:
		return usageFailure("--confirm-stack and --close-port apply to proposals of the kind "+control.ProposalKindStackHandoverRemove+" only", fix)
	}
	return nil
}

// approveRollback reviews and applies a proposal of the kind rollback. The proposal holds no data choice: the
// person gives exactly one of --keep-data and --restore-data, which is used for this approval only and never
// stored. The way back is checked again right before the return runs, and a head or a way back other than the
// one at submission refuses the approval with proposal-changed. The return then runs as 'qhost stack rollback'
// runs it.
func approveRollback(c *cobra.Command, program *cobracli.Program, state *notRunning, _ *redact.Redactor,
	first control.ProposalShowResult, o approveOptions) error {
	id := first.ID
	if err := o.onlyForSourceAdd(id); err != nil {
		return err
	}
	if o.keepData == o.restoreData {
		return usageFailure("a proposal of the kind rollback needs exactly one of --keep-data and --restore-data",
			"--restore-data puts back the data from before the update; --keep-data leaves the data as it is.")
	}
	var content control.ProposalRollback
	if err := json.Unmarshal(first.Content, &content); err != nil {
		return usageFailure("the content of the proposal cannot be read", "Reject it with 'sudo qhost proposal reject "+id+"'.")
	}
	args := control.ReturnArgs{Stack: content.Stack, Run: content.Run, Data: control.ReturnKeepData}
	if o.restoreData {
		args.Data = control.ReturnRestoreData
	}
	notice := c.ErrOrStderr()
	_, _ = fmt.Fprintf(notice, "Proposal %s, kind %s, from %s, submitted %s, expires %s:\n  reason, text of the submitter: %q\n",
		plainText(id), shortText(first.Kind), shortText(first.SubmitterName), proposalTime(first.Submitted),
		proposalTime(first.Expires), shortText(first.Reason))
	plan, shown, err := rollbackPlan(c, state, content, args)
	if err != nil {
		return err
	}
	_, _ = io.WriteString(notice, shown)
	if err := o.decide(c, "Approve proposal "+id+" and return stack "+plainText(content.Stack)+"? The stack is pinned afterwards."); err != nil {
		return err
	}
	if err := rollbackLastLook(c, state, first, content, args, plan, shown); err != nil {
		return err
	}
	return applyRollback(c, program, state, first, args)
}

// rollbackLastLook is the check right before anything changes: the proposal, the head and the way back must be
// what was shown.
func rollbackLastLook(c *cobra.Command, state *notRunning, first control.ProposalShowResult, content control.ProposalRollback,
	args control.ReturnArgs, plan control.ReturnCheckResult, shown string) error {
	id := first.ID
	now, err := loadOpenProposal(c, state, id)
	if err != nil {
		return err
	}
	if now.Fingerprint != first.Fingerprint {
		return usageFailure("the proposal changed since it was shown; nothing was applied",
			"Run 'sudo qhost proposal approve "+id+"' again and review it.")
	}
	again, text, err := rollbackPlan(c, state, content, args)
	if err != nil {
		return err
	}
	if text != shown || again.Head != plan.Head {
		_, _ = fmt.Fprint(c.ErrOrStderr(), "\nThe way back changed since it was shown. It is now:\n", text)
		return rollbackChanged("the way back changed since it was shown; nothing was applied")
	}
	return nil
}

// applyRollback takes the approval, runs the return as 'qhost stack rollback' does and keeps the result on the
// proposal.
func applyRollback(c *cobra.Command, program *cobracli.Program, state *notRunning, first control.ProposalShowResult, args control.ReturnArgs) error {
	id := first.ID
	if err := proposalCall(c, state, control.ProposalApproveCommand,
		control.ProposalApproveArgs{ID: id, Fingerprint: first.Fingerprint}, &control.ProposalInfo{}); err != nil {
		return err
	}
	var res control.ReturnRunResult
	applyErr := remoteCall(c, state, updateCallLimit, control.ReturnRunCommand, args, &res)
	result := control.ProposalResultArgs{ID: id, Fingerprint: first.Fingerprint, Applied: applyErr == nil && returnStarted(res)}
	switch {
	case applyErr != nil:
		result.Message = failureText(applyErr)
	case !result.Applied:
		result.Message = "the return did not succeed: " + plainText(res.Result)
	}
	if err := proposalCall(c, state, control.ProposalResultCommand, result, &control.ProposalInfo{}); err != nil {
		note := "the return was run, but its result could not be kept on the proposal"
		if applyErr != nil {
			note = "the return failed, and its result could not be kept on the proposal"
		}
		return &cli.Failure{Code: output.CodeRuntime, Message: note, NextStep: "Run 'qhost proposal show " + id + "' to see its state.", Cause: err}
	}
	if applyErr != nil {
		return applyErr
	}
	return showReturn(c, program, state, res, output.Field{Name: "proposal", Value: plainText(id)})
}

// returnStarted says the return ran to its end or started the stack: the cases in which the stack is pinned.
func returnStarted(res control.ReturnRunResult) bool {
	return res.Result == engine.ResultSucceeded || res.Result == engine.ResultNotReady
}

// rollbackChanged is the refusal of an approval whose proposal is no longer what was submitted, with the code
// the service answers in that case.
func rollbackChanged(message string) error {
	return &cli.Failure{Code: output.CodeInvalidRequest, Message: message, Usage: true,
		NextStep: "Reject the proposal and ask for a new one that starts from the stack as it is now.",
		Cause:    control.NewError(control.CodeProposalChanged, message)}
}

// rollbackPlan asks return.check for the way back with the chosen data and refuses a way back that is not the
// one the proposal was bound to when it was submitted. It returns the plan and the text shown to the person.
func rollbackPlan(c *cobra.Command, state *notRunning, content control.ProposalRollback, args control.ReturnArgs) (control.ReturnCheckResult, string, error) {
	var plan control.ReturnCheckResult
	if err := remoteCall(c, state, updateCallLimit, control.ReturnCheckCommand, args, &plan); err != nil {
		return plan, "", err
	}
	if plan.Stack != content.Stack || plan.Run != content.Run || control.RollbackBase(plan) != content.Base {
		return plan, "", rollbackChanged("the stack or the way back changed since the proposal was submitted; nothing was applied")
	}
	var out strings.Builder
	fmt.Fprintf(&out, "  stack: %s\n  update run: %s\n", shortText(plan.Stack), shortText(plan.Run))
	for _, s := range plan.Steps {
		fmt.Fprintf(&out, "  version: %s %s -> %s\n", shortText(s.Variable), shortText(s.From), shortText(s.To))
	}
	if args.Data == control.ReturnRestoreData {
		fmt.Fprintf(&out, "  data: restore backup %s\n"+
			"WARNING: restoring the data discards everything written to the data directories and volumes since that update.\n",
			shortText(plan.Backup))
	} else {
		out.WriteString("  data: keep as it is; the older version may not understand data a newer one migrated\n")
	}
	out.WriteString("Effect: the stack is set back to these versions and pinned there until 'qhost stack unpin'.\n")
	return plan, out.String(), nil
}
