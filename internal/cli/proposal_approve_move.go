package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// moveWebPorts are the host ports through which other stacks are usually reached.
var moveWebPorts = []int{80, 443}

// approveSourceMove reviews and applies a proposal of the kind source-move: it works out the preview of the move
// again, refuses when the state is not the one the proposal was bound to or when a block stops the move, asks, looks
// once more and then runs the move the way 'qhost source move' runs it. The proposal holds no value of any file.
func approveSourceMove(c *cobra.Command, program *cobracli.Program, state *notRunning, _ *redact.Redactor,
	first control.ProposalShowResult, o approveOptions) error {
	id := first.ID
	if err := o.onlyForSourceAdd(id); err != nil {
		return err
	}
	content, err := decodeMoveProposal(first)
	if err != nil {
		return err
	}
	notice := c.ErrOrStderr()
	_, _ = fmt.Fprintf(notice, "Proposal %s, kind %s, from %s, submitted %s, expires %s:\n",
		plainText(first.ID), shortText(first.Kind), shortText(first.SubmitterName), proposalTime(first.Submitted), proposalTime(first.Expires))
	res, err := boundMove(c, state, content)
	if err != nil {
		return err
	}
	_, _ = io.WriteString(notice, moveEffect(content))
	if err := showMovePreview(notice, program.Format(), true, res); err != nil {
		return err
	}
	if err := moveStopped(res); err != nil {
		return err
	}
	if err := o.decide(c, "Approve proposal "+first.ID+" and move the project now?"); err != nil {
		return err
	}

	// Last look before anything changes: the proposal, the state and the blocks must be what was shown.
	now, err := loadOpenProposal(c, state, id)
	if err != nil {
		return err
	}
	if now.Fingerprint != first.Fingerprint {
		return usageFailure("the proposal changed since it was shown; nothing was applied",
			"Run 'sudo qhost proposal approve "+id+"' again and review it.")
	}
	if res, err = boundMove(c, state, content); err != nil {
		return err
	}
	if err := moveStopped(res); err != nil {
		return err
	}
	if err := proposalCall(c, state, control.ProposalApproveCommand,
		control.ProposalApproveArgs{ID: id, Fingerprint: first.Fingerprint}, &control.ProposalInfo{}); err != nil {
		return err
	}
	applyErr := executeMove(c, program, state, res)
	if err := keepMoveResult(c, state, first, applyErr); err != nil {
		return err
	}
	if applyErr == nil {
		_, _ = fmt.Fprintf(notice, "Proposal %s is applied.\n", plainText(id))
	}
	return applyErr
}

func decodeMoveProposal(first control.ProposalShowResult) (control.ProposalSourceMove, error) {
	var content control.ProposalSourceMove
	if err := json.Unmarshal(first.Content, &content); err != nil || !filepath.IsAbs(content.Path) || !filepath.IsAbs(content.Into) {
		return content, usageFailure("the content of the proposal cannot be read", "Reject it with 'sudo qhost proposal reject "+first.ID+"'.")
	}
	return content, nil
}

// keepMoveResult keeps the outcome of the move on the proposal; a move that failed is failed for good.
func keepMoveResult(c *cobra.Command, state *notRunning, first control.ProposalShowResult, applyErr error) error {
	result := control.ProposalResultArgs{ID: first.ID, Fingerprint: first.Fingerprint, Applied: applyErr == nil}
	if applyErr != nil {
		result.Message = failureText(applyErr)
	}
	err := proposalCall(c, state, control.ProposalResultCommand, result, &control.ProposalInfo{})
	if err == nil {
		return nil
	}
	note := "the project was moved, but the result could not be kept on the proposal"
	if applyErr != nil {
		note = "the move failed, and its result could not be kept on the proposal"
	}
	return &cli.Failure{Code: output.CodeRuntime, Message: note, NextStep: "Run 'qhost proposal show " + first.ID + "' to see its state.", Cause: err}
}

// boundMove works out the preview of the move as 'qhost source move' does and refuses it when it is not the state
// the proposal was submitted with. It reads and changes nothing.
func boundMove(c *cobra.Command, state *notRunning, content control.ProposalSourceMove) (control.SourceMoveResult, error) {
	res, err := previewMove(c, state, content.Path, content.Into, nil)
	if err != nil {
		return res, err
	}
	if res.Binding() != content.Base {
		remote := control.NewError(control.CodeProposalChanged, "the folder or the source is not in the state the proposal was submitted with")
		return res, &cli.Failure{Code: output.CodeInvalidRequest, Message: remote.Message + "; nothing was applied", Usage: true,
			NextStep: "Reject the proposal with 'sudo qhost proposal reject <id>' and submit it again.", Cause: remote}
	}
	return res, nil
}

// moveStopped fails when a block stops the move, as 'qhost source move --yes' does.
func moveStopped(res control.SourceMoveResult) error {
	if len(res.Blocks) > 0 {
		return moveBlocked(res)
	}
	return nil
}

// moveEffect says in plain words what the approval would do, with the hint on stacks that depend on this one.
func moveEffect(content control.ProposalSourceMove) string {
	var b strings.Builder
	writeWrapped(&b, "  folder:   ", content.Path)
	writeWrapped(&b, "  into:     ", content.Into)
	writeWrapped(&b, "  target:   ", content.Target)
	writeWrapped(&b, "  stack:    ", content.Stack)
	b.WriteString("Effect: the project is stopped, its folder is renamed into the source, committed there and deployed again.\n" +
		"The project is down meanwhile; a failed step takes everything back.\n")
	if slices.ContainsFunc(content.Ports, func(p int) bool { return slices.Contains(moveWebPorts, p) }) {
		b.WriteString("Note: the project publishes port 80 or 443. Other stacks that are reached through it cannot be reached during the move.\n")
	}
	return b.String()
}

// moveBlocked is the refusal of a move that a block stops.
func moveBlocked(res control.SourceMoveResult) error {
	return usageFailure("the move is blocked ("+strings.Join(issueCodesOf(res.Blocks), ", ")+"); nothing was changed",
		"Fix each block as 'qhost source move "+res.Path+" --into "+res.Into+"' names it, then run the command again.")
}

// previewMove is the preview of 'qhost source move': the answer of the service with what only the client on the host
// can tell. into is the path of a source of the engine that answers.
func previewMove(c *cobra.Command, state *notRunning, path, into string, include []string) (control.SourceMoveResult, error) {
	var res control.SourceMoveResult
	if err := credentialCall(c, state, control.SourceMoveCommand, control.SourceMoveArgs{Path: path, Into: into, Include: include}, &res); err != nil {
		return res, err
	}
	res, err := addMoveHost(c.Context(), res, path, into)
	if err != nil {
		return res, err
	}
	return addMoveSecrets(targetOf(c.Context()).inst != nil, res), nil
}
