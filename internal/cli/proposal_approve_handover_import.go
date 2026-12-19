package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/stackimport"
)

// handoverImport is the import of a handover: the proposal, where the person puts the stack, and the archive as it was
// read last with the key that opens it.
type handoverImport struct {
	*handoverApproval
	content  control.ProposalHandoverImport
	to       stackImportFlags
	secrets  *redact.Redactor
	preview  stackimport.Preview
	identity string
}

// approveHandoverImport reviews and applies a proposal of the kind stack-handover-import: it opens the archive with the
// key of this handover, shows the preview of 'qhost stack import' and imports it with the action stack.import.
func approveHandoverImport(c *cobra.Command, program *cobracli.Program, state *notRunning, secrets *redact.Redactor,
	first control.ProposalShowResult, o approveOptions) error {
	var content control.ProposalHandoverImport
	if json.Unmarshal(first.Content, &content) != nil || !control.ValidHandoverID(content.ID) || !control.ValidStationStackName(content.Stack) ||
		!control.ValidHandoverRecipient(content.Recipient) || !control.ValidHandoverSum(content.SHA256) {
		return unreadableContent(first.ID)
	}
	a := &handoverApproval{c: c, program: program, state: state, first: first, o: o, id: content.ID, stack: content.Stack, recipient: content.Recipient,
		question: "Approve proposal " + first.ID + ", import the stack " + content.Stack + " and let it do on this host what the preview lists?"}
	i := &handoverImport{handoverApproval: a, content: content, secrets: secrets,
		to: stackImportFlags{folder: o.folder, into: o.into, engine: targetOf(c.Context()).id()}}
	if err := i.to.resolveInto(c.Context()); err != nil {
		return err
	}
	a.effect, a.work, a.receipt = i.show, i.importStack, func() string { return i.preview.Receipt }
	return a.run()
}

// show opens the archive and renders the preview of its import.
func (i *handoverImport) show() (text string, refused, err error) {
	info, err := i.openHandover(control.HandoverImportProposed)
	if err != nil {
		return "", nil, err
	}
	if err := i.read(); err != nil {
		return "", nil, &cli.Failure{Code: output.CodeRuntime, Message: "the archive of the handover cannot be imported: " + err.Error() + "; nothing was changed", Cause: err,
			NextStep: "Reject the proposal with 'sudo qhost proposal reject " + i.first.ID + "'; the stack then starts again on the old host."}
	}
	var b strings.Builder
	i.partiesText(&b, "source:   ", i.content.SourceName, info)
	writeWrapped(&b, "  its key:  ", control.HandoverFingerprint(i.content.Recipient))
	b.WriteString("Compare the SHA-256 checksum of the archive below with the one 'qhost stack handover list' shows on the source. If they\n" +
		"differ, reject the proposal: the archive does not come from there.\n\n")
	b.WriteString(importText(i.preview))
	switch {
	case i.preview.Blocked():
		refused = &cli.Failure{Code: codeChangeRefused, Message: refusedImport(i.preview, true).Error(),
			NextStep: "Resolve what the preview names or choose another place with --folder or --into, then approve the proposal again; or reject it with 'sudo qhost proposal reject " + i.first.ID + "'."}
	case !i.preview.HostChecked:
		refused = &cli.Failure{Code: codeChangeRefused, Message: "the deploy service does not answer, so nobody knows what stands against the import; nothing was changed",
			NextStep: "Run 'qhost doctor' to find the cause, then run the command again."}
	default:
		b.WriteString("\nEffect: the stack is set up on this host and starts. Once its first run succeeded, the control station learns it and may\n" +
			"propose to remove the stack from the source. If a step before that fails or you interrupt it, everything the import made\n" +
			"is taken back, the handover ends, and the stack starts again on the source if it ran there.\n")
	}
	return b.String(), refused, nil
}

// read reads the whole archive and refuses one that is not that of the handover.
func (i *handoverImport) read() error {
	var archive control.HandoverArchive
	if err := proposalCall(i.c, i.state, control.HandoverOpenCommand, control.HandoverArgs{ID: i.id, Stack: i.stack}, &archive); err != nil {
		return err
	}
	i.identity = archive.Identity
	i.secrets.Add(archive.Identity)
	_, _ = fmt.Fprintln(i.c.ErrOrStderr(), "Reading and checking the archive ...")
	p, err := readImportPreview(i.c.Context(), stackimport.Options{File: archive.File, Identity: archive.Identity, Folder: i.to.folder, Into: i.to.into, Engine: importEngine(i.c.Context(), i.to.engine)})
	if err != nil {
		return err
	}
	i.secrets.Add(p.Receipt)
	switch {
	case p.SHA256 != i.content.SHA256:
		return fmt.Errorf("its checksum is %s, not the %s of the proposal", p.SHA256, i.content.SHA256)
	case p.Stack != i.stack:
		return fmt.Errorf("it holds the stack %s, not the stack %s of the handover", shortText(p.Stack), i.stack)
	case !control.ValidHandoverSum(p.Receipt):
		return fmt.Errorf("no export of a handover wrote it, since it has no receipt")
	}
	i.preview = p
	return nil
}

// importStack imports the archive that was shown with the action stack.import.
func (i *handoverImport) importStack(ctx context.Context, w control.HandoverWork) handoverReport {
	p := i.preview
	if w.File != p.File {
		return notBegun(i.failed("the archive does not lie where it was read"))
	}
	input, err := json.Marshal(hostchange.StackImportInput{Identity: i.identity})
	if err != nil {
		return notBegun(err)
	}
	action := append(append([]string{hostchange.ActionStackImport}, p.ActionArgs(false)...), hostchange.StackImportHandover)
	var setup []hostchange.StackImportSetup
	h := &hostchange.StackHandover{}
	res, err := i.runHandoverAction(hostchange.WithStackImportSetup(ctx, &setup), h, action, input)
	switch {
	case err != nil:
		return notBegun(i.failed("the import did not begin: " + i.secrets.Apply(err.Error())))
	case res.Entry.Result != hostchange.ResultApplied && h.Stuck:
		// Nobody may tell the source that the stack is not here.
		return handoverReport{err: &cli.Failure{Code: output.CodeRuntime, Message: "the import of the stack " + i.stack + " failed: " + res.Entry.Error,
			NextStep: "Remove what the message names. The handover needs an administrator in about a minute; then run 'sudo qhost stack handover resolve " + i.id + " --outcome " + handoverGone + " --confirm', and the stack can start again on the source."}}
	case res.Entry.Result != hostchange.ResultApplied:
		return handoverReport{err: i.failed("the import of the stack " + i.stack + " failed and the handover ends: " + res.Entry.Error),
			done: control.HandoverDoneArgs{Outcome: control.HandoverOutcomeFailed, Message: res.Entry.Error}}
	}
	return handoverReport{
		done: control.HandoverDoneArgs{Outcome: control.HandoverOutcomeDone, Receipt: p.Receipt},
		fields: []output.Field{{Name: "folder", Value: p.Folder}, {Name: "source", Value: cmp.Or(p.Into.Path, p.Folder)}, {Name: "engine", Value: p.Engine},
			{Name: "sha256", Value: p.SHA256}, {Name: "journal_id", Value: res.Entry.ID}, importSetupField(i.program.Format(), setup)}}
}
