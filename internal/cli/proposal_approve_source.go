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
)

// The help of the kind source-changes, kept here so the commands that show it stay small.
const (
	sourceChangesSubmitHelp = "The kind source-changes proposes to commit or discard local changes of a stack folder without sudo:\n" +
		"{\"source\": \"/absolute/stack/folder\", \"action\": \"commit\", \"files\": [\"web/compose.yaml\"]}, action commit or\n" +
		"discard, one to 4000 files as 'qhost source changes' lists them. It names paths only, never file contents, and\n" +
		"the service checks the files as 'qhost source commit' or 'qhost source discard' would and binds the proposal to the\n" +
		"head and to a hash of each file as it is now; the reason goes in --reason. "
	sourceChangesApproveHelp = "\nA proposal of the kind source-changes shows the folder, the action and the files, and for discard marks that\n" +
		"the local changes are deleted and cannot be brought back. It never shows file contents: read the diff of a file with\n" +
		"'sudo qhost source diff'. The commit, with its push and secret scan, or the discard is made by the service as 'qhost\n" +
		"source commit' or 'qhost source discard' make it, only when the head and every file are still as they were when the\n" +
		"proposal was submitted; otherwise nothing is changed and the approval fails with proposal-changed. The result has\n" +
		"the fields proposal, path and commit for commit, proposal, path and discarded for discard."
)

// decodeSourceChanges reads the content of a proposal of kind source-changes and refuses one that has not the shape
// the service gives it.
func decodeSourceChanges(first control.ProposalShowResult) (control.ProposalSourceChanges, error) {
	var content control.ProposalSourceChanges
	if err := json.Unmarshal(first.Content, &content); err != nil || !content.Valid() {
		return content, usageFailure("the content of the proposal cannot be read", "Reject it with 'sudo qhost proposal reject "+plainText(first.ID)+"'.")
	}
	return content, nil
}

// sourceChangesText shows the proposal. Paths are text of the submitter and shown as such; no content is named.
func sourceChangesText(first control.ProposalShowResult, content control.ProposalSourceChanges) string {
	var out strings.Builder
	fmt.Fprintf(&out, "Proposal %s, kind %s, from %s, submitted %s, expires %s:\n",
		plainText(first.ID), shortText(first.Kind), shortText(first.SubmitterName), proposalTime(first.Submitted), proposalTime(first.Expires))
	fmt.Fprintf(&out, "  folder: %s\n  action: %s\n", shortText(content.Source), content.Action)
	if content.Action == control.SourceChangesDiscard {
		out.WriteString("  WARNING: this DELETES the local changes of these files. They cannot be brought back.\n")
	} else {
		out.WriteString("  This commits exactly these files and pushes the commit when the source has a remote.\n")
	}
	fmt.Fprintf(&out, "  head: %s\n  files (%d):\n", plainText(content.Head), len(content.Files))
	for _, f := range content.Files {
		fmt.Fprintf(&out, "    %s\n", shortText(f))
	}
	if first.Reason != "" {
		fmt.Fprintf(&out, "  reason, text of the submitter: %q\n", shortText(first.Reason))
	}
	fmt.Fprintf(&out, "  The diff of a file: sudo qhost source diff %s <file>\n", shortText(content.Source))
	return out.String()
}

// approveSourceChanges reviews and applies a proposal of the kind source-changes: it shows the proposal, asks,
// reads the proposal again and has the service commit or discard with the same commands as 'qhost source commit'
// and 'qhost source discard', bound to the head and the file hashes of the proposal. The service checks the binding
// right before the change.
func approveSourceChanges(c *cobra.Command, program *cobracli.Program, state *notRunning, _ *redact.Redactor,
	first control.ProposalShowResult, o approveOptions) error {
	id := first.ID
	if err := o.onlyForSourceAdd(id); err != nil {
		return err
	}
	content, err := decodeSourceChanges(first)
	if err != nil {
		return err
	}
	_, _ = io.WriteString(c.ErrOrStderr(), sourceChangesText(first, content))
	question := "Approve proposal " + id + " and commit these files?"
	if content.Action == control.SourceChangesDiscard {
		question = "Approve proposal " + id + " and DELETE the local changes of these files?"
	}
	if err := o.decide(c, question); err != nil {
		return err
	}
	// Last look before anything changes: the proposal must be what was shown.
	now, err := loadOpenProposal(c, state, id)
	if err != nil {
		return err
	}
	if now.Fingerprint != first.Fingerprint {
		return usageFailure("the proposal changed since it was shown; nothing was applied",
			"Run 'sudo qhost proposal approve "+id+"' again and review it.")
	}
	if err := proposalCall(c, state, control.ProposalApproveCommand,
		control.ProposalApproveArgs{ID: id, Fingerprint: first.Fingerprint}, &control.ProposalInfo{}); err != nil {
		return err
	}
	fields, applyErr := applySourceChanges(c, program, state, content)
	if err := keepSourceChangesResult(c, state, id, first.Fingerprint, applyErr); err != nil {
		return err
	}
	if applyErr != nil {
		return applyErr
	}
	return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: append([]output.Field{{Name: "proposal", Value: plainText(id)}}, fields...)})
}

// applySourceChanges makes the change of the proposal with the command of 'source commit' or 'source discard'.
func applySourceChanges(c *cobra.Command, program *cobracli.Program, state *notRunning, content control.ProposalSourceChanges) ([]output.Field, error) {
	binding := content.Binding()
	if content.Action == control.SourceChangesDiscard {
		var res control.SourceDiscardResult
		if err := credentialCall(c, state, control.SourceDiscardCommand,
			control.SourceDiscardArgs{Path: content.Source, Files: content.Files, Binding: &binding}, &res); err != nil {
			return nil, err
		}
		return append([]output.Field{{Name: "path", Value: res.Path}}, listFields(program.Format(), "discarded", res.Discarded)...), nil
	}
	var res control.SourceCommitResult
	args := control.SourceCommitArgs{Path: content.Source, Files: content.Files, Head: content.Head,
		SudoUID: uint32(changeEnv.sudoUID()), Binding: &binding}
	if err := credentialCall(c, state, control.SourceCommitCommand, args, &res); err != nil {
		return nil, err
	}
	return append([]output.Field{{Name: "path", Value: res.Path}, {Name: "commit", Value: res.Commit}},
		listFields(program.Format(), "committed", res.Committed)...), nil
}

// listFields lists names as one structured field or as numbered fields, like 'source commit' prints them.
func listFields(format output.Format, name string, list []string) []output.Field {
	if list == nil {
		list = []string{}
	}
	if structuredFormat(format) {
		return []output.Field{{Name: name, Value: structured(format, list)}}
	}
	fields := make([]output.Field, len(list))
	for i, p := range list {
		fields[i] = output.Field{Name: fmt.Sprintf("%s.%d", name, i+1), Value: p}
	}
	return fields
}

// keepSourceChangesResult keeps the outcome on the proposal. A refusal that may pass later, such as an active
// run, leaves the proposal open, so it can be approved again; a changed folder is final.
func keepSourceChangesResult(c *cobra.Command, state *notRunning, id, fingerprint string, applyErr error) error {
	result := control.ProposalResultArgs{ID: id, Fingerprint: fingerprint, Applied: applyErr == nil}
	if applyErr != nil {
		result.Message, result.Retry = failureText(applyErr), control.TurnedAwayForNow(applyErr)
	}
	if err := proposalCall(c, state, control.ProposalResultCommand, result, &control.ProposalInfo{}); err != nil {
		note := "the change was made, but its result could not be kept on the proposal"
		if applyErr != nil {
			note = "the change failed, and its result could not be kept on the proposal"
		}
		return &cli.Failure{Code: output.CodeRuntime, Message: note, NextStep: "Run 'qhost proposal show " + id + "' to see its state.", Cause: err}
	}
	return nil
}
