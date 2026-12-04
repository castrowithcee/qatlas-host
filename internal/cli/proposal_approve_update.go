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

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// approveUpdateVersion reviews and applies a proposal of the kind update-version: it shows the move of the
// variable, asks, checks proposal and binding again and runs the update the way 'qhost stack update --version
// --var' does. The proposal is bound to the version of the variable and the head of the repository at its
// submission; when either differs, nothing is applied and the answer is proposal-changed.
func approveUpdateVersion(c *cobra.Command, program *cobracli.Program, state *notRunning, _ *redact.Redactor, first control.ProposalShowResult, o approveOptions) error {
	id := first.ID
	if err := o.onlyForSourceAdd(id); err != nil {
		return err
	}
	var content control.ProposalUpdateVersion
	if err := json.Unmarshal(first.Content, &content); err != nil || !backup.ValidStack(content.Stack) ||
		content.Variable == "" || content.Version == "" {
		return usageFailure("the content of the proposal cannot be read", "Reject it with 'sudo qhost proposal reject "+id+"'.")
	}
	notice := c.ErrOrStderr()
	_, _ = fmt.Fprintf(notice, "Proposal %s, kind %s, from %s, submitted %s, expires %s:\n",
		plainText(first.ID), shortText(first.Kind), shortText(first.SubmitterName), proposalTime(first.Submitted), proposalTime(first.Expires))
	shown, err := updateVersionEffect(c, state, content, first.Reason)
	if err != nil {
		return err
	}
	_, _ = io.WriteString(notice, shown)
	if err := o.decide(c, "Approve proposal "+id+" and run this update?"); err != nil {
		return err
	}

	// Last look before anything changes: the proposal and its binding must be what was shown.
	now, err := loadOpenProposal(c, state, id)
	if err != nil {
		return err
	}
	if now.Fingerprint != first.Fingerprint {
		return usageFailure("the proposal changed since it was shown; nothing was applied",
			"Run 'sudo qhost proposal approve "+id+"' again and review it.")
	}
	if _, err := updateVersionEffect(c, state, content, first.Reason); err != nil {
		return err
	}

	res, applyErr := applyUpdateProposal(c, state, first, content)
	if applyErr != nil {
		return applyErr
	}
	rows, _, _ := updateRunRows(res, program.Format() == output.FormatTable)
	fields := []output.Field{{Name: "proposal", Value: plainText(id)}, {Name: "stack", Value: plainText(content.Stack)},
		{Name: "variable", Value: plainText(content.Variable)}, {Name: "version", Value: plainText(content.Version)},
		{Name: "result", Value: rows[len(rows)-1]["result"]}}
	return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: fields})
}

// updateRunFailure turns a run that did not end with the version in place into a failure. A step that ends
// not-ready is updated and counts as done, as for 'qhost stack update'.
func updateRunFailure(res control.UpdateRunResult) error {
	if _, failed, _ := updateRunRows(res, false); failed > 0 {
		msg := "the update did not complete"
		for _, s := range res.Stacks {
			if s.Error != "" {
				msg = "the update was refused: " + s.Error
			}
		}
		return &cli.Failure{Code: output.CodeRuntime, Message: msg,
			NextStep: "Find out why with 'qhost stack runs <stack>' and 'qhost stack log <run>'."}
	}
	return nil
}

// updateVersionEffect reads the update state and the head now, refuses with proposal-changed when either is not
// what the proposal was bound to, and renders the move. It changes nothing.
func updateVersionEffect(c *cobra.Command, state *notRunning, content control.ProposalUpdateVersion, reason string) (string, error) {
	var list control.UpdatesResult
	if err := credentialCall(c, state, control.UpdatesListCommand, control.UpdatesArgs{Stack: content.Stack}, &list); err != nil {
		return "", err
	}
	var item *control.UpdateInfo
	if len(list.Stacks) == 1 {
		for i := range list.Stacks[0].Items {
			if list.Stacks[0].Items[i].Variable == content.Variable {
				item = &list.Stacks[0].Items[i]
			}
		}
	}
	if item == nil || item.Current != content.Base.Version {
		return "", proposalChanged("the version of " + shortText(content.Variable) + " is not the one the proposal was made for")
	}
	var st control.StatusResult
	if err := credentialCall(c, state, control.StatusCommand, nil, &st); err != nil {
		return "", err
	}
	if head, ok := stackHead(st, content.Stack); !ok || head != content.Base.Head {
		return "", proposalChanged("the repository is not at the commit the proposal was made for")
	}
	var out strings.Builder
	writeWrapped(&out, "  stack:    ", content.Stack)
	writeWrapped(&out, "  variable: ", content.Variable)
	writeWrapped(&out, "  move:     ", content.Base.Version+" -> "+content.Version)
	if content.Version != item.Selected {
		out.WriteString("  This is above the stack's ceiling. qhost does not detect changes in how the app is built or\n" +
			"  configured between these versions; read its release notes first.\n")
	}
	writeWrapped(&out, "  reason, text of the submitter: ", fmt.Sprintf("%q", shortText(reason)))
	out.WriteString("Effect: the stack would be updated to this version like 'qhost stack update --version' does:\n" +
		"the new version is pulled, the stack is stopped and backed up if it has backup rules, the .env commit is\n" +
		"pushed, and the stack is started and checked; a failed step is rolled back.\n")
	return out.String(), nil
}

// stackHead is the head of the repository that holds the stack, from the status of the deploy service.
func stackHead(st control.StatusResult, stack string) (string, bool) {
	for _, s := range st.Engine.Stacks {
		if s.Name != stack {
			continue
		}
		for _, src := range st.Engine.Sources {
			if src.ID == s.Source {
				return src.Head, src.Head != ""
			}
		}
	}
	return "", false
}

// proposalChanged refuses an approval whose binding no longer holds, with the code of a changed proposal.
func proposalChanged(what string) error {
	remote := control.NewError(control.CodeProposalChanged, what+"; the proposal is not the one that was shown")
	return &cli.Failure{Code: output.CodeInvalidRequest, Message: remote.Message + "; nothing was applied", Usage: true,
		NextStep: "Reject the proposal with 'sudo qhost proposal reject <id>' and ask for a new one.", Cause: remote}
}

// The help of the kind update-version for 'qhost proposal submit' and 'qhost proposal approve'.
const (
	updateVersionSubmitHelp = "The kind update-version asks for one image version variable to move to a version, also above the\n" +
		"stack's ceiling: {\"stack\": \"name\", \"variable\": \"APP_VERSION\", \"version\": \"2.1.0\"}, variable optional for a stack\n" +
		"with exactly one. The version must be one 'qhost stack updates' offers for it, the newest within the ceiling or a\n" +
		"newer major version; the stored check is used, no registry is asked. The proposal is bound to the current version\n" +
		"and to the commit of the repository."
	updateVersionApproveHelp = "A proposal of the kind update-version shows the stack, the variable, the move from the current to the\n" +
		"proposed version, a notice when it is above the stack's ceiling, and the reason as text of the submitter. It runs\n" +
		"the update the way 'sudo qhost stack update --version --var' does. When the version of the variable or the commit of\n" +
		"the repository differs from the submission, nothing is applied and the answer is proposal-changed. The result has\n" +
		"the fields proposal, stack, variable, version and result."
)

// applyUpdateProposal takes the approval, runs the update and keeps its outcome on the proposal. It returns the
// failure of the run, if any, after the result is kept.
func applyUpdateProposal(c *cobra.Command, state *notRunning, first control.ProposalShowResult, content control.ProposalUpdateVersion) (control.UpdateRunResult, error) {
	id := first.ID
	var res control.UpdateRunResult
	if err := proposalCall(c, state, control.ProposalApproveCommand,
		control.ProposalApproveArgs{ID: id, Fingerprint: first.Fingerprint}, &control.ProposalInfo{}); err != nil {
		return res, err
	}
	applyErr := remoteCall(c, state, updateCallLimit, control.UpdateRunCommand,
		control.UpdateRunArgs{Stacks: []string{content.Stack}, Version: content.Version, Variable: content.Variable}, &res)
	if applyErr == nil {
		applyErr = updateRunFailure(res)
	}
	result := control.ProposalResultArgs{ID: id, Fingerprint: first.Fingerprint, Applied: applyErr == nil}
	if applyErr != nil {
		result.Message, result.Retry = failureText(applyErr), control.TurnedAwayForNow(applyErr)
	}
	if err := proposalCall(c, state, control.ProposalResultCommand, result, &control.ProposalInfo{}); err != nil {
		note := "the update ran, but the result could not be kept on the proposal"
		if applyErr != nil {
			note = "the update failed, and its result could not be kept on the proposal"
		}
		return res, &cli.Failure{Code: output.CodeRuntime, Message: note, NextStep: "Run 'qhost proposal show " + id + "' to see its state.", Cause: err}
	}
	return res, applyErr
}
