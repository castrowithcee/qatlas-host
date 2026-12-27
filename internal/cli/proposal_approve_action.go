package cli

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// approveStackAction reviews and applies a proposal of the kind stack-action: it shows what the action does to
// the stack, asks, checks proposal and stack again and runs the command of the action the way 'qhost stack start',
// 'stop', 'restart', 'deploy' or 'cancel' does. Only the stored, checked content is run.
func approveStackAction(c *cobra.Command, program *cobracli.Program, state *notRunning, _ *redact.Redactor,
	first control.ProposalShowResult, o approveOptions) error {
	id := first.ID
	if err := o.onlyForSourceAdd(id); err != nil {
		return err
	}
	content, err := readActionContent(first)
	if err != nil {
		return err
	}
	notice := c.ErrOrStderr()
	_, _ = fmt.Fprintf(notice, "Proposal %s, kind %s, from %s, submitted %s, expires %s:\n",
		plainText(first.ID), shortText(first.Kind), shortText(submitterOf(first.ProposalInfo)), proposalTime(first.Submitted), proposalTime(first.Expires))
	shownEffect, err := stackActionEffect(c, state, content, first.Reason)
	if err != nil {
		return err
	}
	_, _ = io.WriteString(notice, shownEffect)
	question := "Approve proposal " + first.ID + " and run " + content.Action + " on the stack " + content.Stack + "?"
	if content.Action != control.StackActionCancel {
		question = withObserveNotice(c, question, content.Action, content.Stack)
	}
	if err := o.decide(c, question); err != nil {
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
	again, err := stackActionEffect(c, state, content, first.Reason)
	if err != nil {
		return err
	}
	if again != shownEffect {
		_, _ = fmt.Fprint(notice, "\nThe effect changed since it was shown. It is now:\n", again)
		return usageFailure("the effect of the proposal changed since it was shown; nothing was applied",
			"Run 'sudo qhost proposal approve "+id+"' again and review the new effect.")
	}
	return completeApproval(c, program, state, first, func() ([]output.Field, error) {
		return runStackAction(c, state, first.ID, content)
	})
}

// runStackAction runs the command of the action the way the hand-typed command does.
func runStackAction(c *cobra.Command, state *notRunning, id string, content control.ProposalStackAction) ([]output.Field, error) {
	fields := []output.Field{{Name: "proposal", Value: plainText(id)}, {Name: "stack", Value: content.Stack}, {Name: "action", Value: content.Action}}
	switch content.Action {
	case control.StackActionUpdate:
		var res control.UpdateRunResult
		err := remoteCall(c, state, updateCallLimit, control.UpdateRunCommand, control.UpdateRunArgs{Stacks: []string{content.Stack}}, &res)
		if err == nil {
			err = updateRunFailure(res)
		}
		var result any
		if rows, _, _ := updateRunRows(res, false); len(rows) > 0 {
			result = rows[len(rows)-1]["result"]
		}
		return append(fields, output.Field{Name: "result", Value: result}), err
	case control.StackActionDeploy:
		var res control.DeployResult
		err := credentialCall(c, state, control.DeployCommand, control.DeployArgs{Stack: content.Stack}, &res)
		writeNotice(c, res.Notice)
		return append(fields, output.Field{Name: "run", Value: res.ID}), err
	case control.StackActionCancel:
		var res control.CancelResult
		err := credentialCall(c, state, control.CancelCommand, control.CancelArgs{Stack: content.Stack}, &res)
		return append(fields, output.Field{Name: "run", Value: res.Run}), cancelFailure(err)
	}
	var res control.StackActionResult
	err := callFor(c.Context(), control.StackActionTimeout, targetOf(c.Context()).endpoint(), stackActionCommands[content.Action],
		control.StackActionArgs{Stack: content.Stack, Recreate: content.Action == control.StackActionStart}, &res)
	if errors.Is(err, client.ErrNotRunning) {
		state.seen = true
	}
	if err != nil {
		err = targetFailure(c.Context(), err)
	}
	return append(fields, output.Field{Name: "stopped", Value: res.Stopped}), err
}

// readActionContent reads the content of a stack-action proposal.
func readActionContent(first control.ProposalShowResult) (content control.ProposalStackAction, err error) {
	if json.Unmarshal(first.Content, &content) != nil || !(slices.Contains(control.StackActions, content.Action) || content.Action == control.StackActionUpdate) ||
		!backup.ValidStack(content.Stack) {
		return content, usageFailure("the content of the proposal cannot be read", "Reject it with 'sudo qhost proposal reject "+first.ID+"'.")
	}
	return content, nil
}

// stackActionEffect reads the stacks and renders what the action does to the stack. It refuses a stack that is
// gone. It reads only.
func stackActionEffect(c *cobra.Command, state *notRunning, content control.ProposalStackAction, reason string) (string, error) {
	var st control.StatusResult
	if err := credentialCall(c, state, control.StatusCommand, nil, &st); err != nil {
		return "", err
	}
	if !slices.ContainsFunc(st.Engine.Stacks, func(s control.StackStatus) bool { return s.Name == content.Stack }) {
		return "", usageFailure("the stack "+shortText(content.Stack)+" does not exist; nothing was applied",
			"Reject the proposal with 'sudo qhost proposal reject <id>'.")
	}
	out := "  stack:    " + shortText(content.Stack) + "\n  action:   " + content.Action + "\n"
	if reason = cmp.Or(content.Reason, reason); reason != "" {
		out += "  reason:   " + shortText(reason) + "\n"
	}
	if content.Action == control.StackActionUpdate {
		moves, err := pendingUpdates(c, state, content.Stack)
		if err != nil {
			return "", err
		}
		out += moves
	}
	return out + "Effect: " + stackActionSentence(content.Action) + "\n", nil
}

// pendingUpdates lists the versions an update of the stack takes now according to the stored check, one per line. It
// refuses a stack for which the check offers none. It reads only.
func pendingUpdates(c *cobra.Command, state *notRunning, stack string) (string, error) {
	var list control.UpdatesResult
	if err := credentialCall(c, state, control.UpdatesListCommand, control.UpdatesArgs{Stack: stack}, &list); err != nil {
		return "", err
	}
	var out strings.Builder
	for _, su := range list.Stacks {
		for _, it := range su.Items {
			if it.Status == engine.UpdateAvailable && it.Selected != "" {
				writeWrapped(&out, "  move:     ", shortText(it.Variable)+" "+shortText(it.Current)+" -> "+shortText(it.Selected))
			}
		}
	}
	if out.Len() == 0 {
		return "", usageFailure("the stored update check offers no update within the rule of the stack; nothing was applied",
			"Reject the proposal with 'sudo qhost proposal reject <id>'.")
	}
	return out.String(), nil
}

func stackActionSentence(action string) string {
	switch action {
	case control.StackActionUpdate:
		return "the stack would be updated within its update rule like 'qhost stack update' does: one step per version, each pulls the new version, stops and backs up the stack if it has backup rules, pushes the .env commit, then starts and checks it; a failed step is rolled back."
	case control.StackActionStart:
		return "the stopped containers of the stack would be started, missing ones created from the last rollout, the stopped mark cleared and the check of the stack run. If a network of the stopped stack is gone, its network and containers would be created anew from the last rollout; volumes and data stay. A stack that was never deployed fails."
	case control.StackActionStop:
		return "the containers of the stack would be stopped, not removed, and the stack marked stopped: new commits, the maintenance window and updates leave it stopped until someone starts it. The stack is offline meanwhile."
	case control.StackActionRestart:
		return "the containers of the stack would be restarted, so it is briefly unavailable, and the check of the stack run. A stack stopped through qhost is refused."
	case control.StackActionDeploy:
		return "a run of the stack would start at the commit of the working copy: images are pulled, a deployed stack with backup rules is stopped for its backup, then the new version is started and checked. A failed run is rolled back, with the data restored from the run's backup."
	}
	return "the run in progress would end. A run still waiting or pulling images ends failed and the stack runs unchanged. A run that already stopped the stack or went further is ROLLED BACK: its data is restored from the run's backup and a commit that puts the stack folder back is pushed to the branch. The commit counts as failed, so no automatic run starts for it until someone deploys."
}
