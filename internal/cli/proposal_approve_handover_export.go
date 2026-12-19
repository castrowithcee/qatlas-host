package cli

import (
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
	"github.com/castrowithcee/qatlas-host/internal/handover"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/stackmove"
)

// approveHandoverExport reviews and applies a proposal of the kind stack-handover-export: it shows the move check, the
// other host and its key, and exports the stack for that key with the action stack.export.
func approveHandoverExport(c *cobra.Command, program *cobracli.Program, state *notRunning, secrets *redact.Redactor,
	first control.ProposalShowResult, o approveOptions) error {
	var content control.ProposalHandoverExport
	if json.Unmarshal(first.Content, &content) != nil || !control.ValidHandoverID(content.ID) || !control.ValidStationStackName(content.Stack) ||
		!control.ValidHandoverRecipient(content.Recipient) {
		return unreadableContent(first.ID)
	}
	a := &handoverApproval{c: c, program: program, state: state, first: first, o: o, id: content.ID, stack: content.Stack, recipient: content.Recipient,
		question: "Approve proposal " + first.ID + ", stop the stack " + content.Stack + " and export it for " + shortText(content.TargetName) + "?"}
	a.effect = func() (string, error, error) { return a.exportEffect(content) }
	a.work = func(ctx context.Context, w control.HandoverWork) handoverReport { return a.export(ctx, w, secrets) }
	return a.run()
}

// partiesText is the head every effect of a handover has.
func (a *handoverApproval) partiesText(b *strings.Builder, role, peer string, info control.HandoverInfo) {
	writeWrapped(b, "  handover: ", a.id)
	writeWrapped(b, "  stack:    ", shortText(a.stack))
	writeWrapped(b, "  station:  ", shortText(info.Station)+" leads the handover and carries the archive, which it cannot read")
	writeWrapped(b, "  "+role, shortText(peer)+" (the name the control station gives it; nothing proves it)")
}

func (a *handoverApproval) exportEffect(content control.ProposalHandoverExport) (text string, refused, err error) {
	info, err := a.openHandover(control.HandoverExportProposed)
	if err != nil {
		return "", nil, err
	}
	var check control.StackMoveCheckResult
	if err := remoteCall(a.c, a.state, remoteCallLimit, control.StackMoveCheckCommand, control.StackMoveCheckArgs{Stack: a.stack}, &check); err != nil {
		return "", nil, err
	}
	check = stackmove.System(readHooks).Add(check)
	var b strings.Builder
	a.partiesText(&b, "target:   ", content.TargetName, info)
	writeWrapped(&b, "  its key:  ", control.HandoverFingerprint(content.Recipient))
	b.WriteString("Compare this fingerprint with the one 'qhost stack handover list' shows on the target. If they differ, reject the\n" +
		"proposal: the archive, with every secret and all data of the stack, would be for another host.\n")
	b.WriteString("Move check:\n")
	for _, row := range moveCheckRows(check) {
		name, _ := row["name"].(string)
		detail, _ := row["detail"].(string)
		_, _ = fmt.Fprintf(&b, "  %s: %s\n", row["part"], strings.TrimSuffix(plainText(name+": "+detail), ": "))
	}
	parts, checkErr := a.exportCheck()
	switch {
	case !check.CanExport() || checkErr != nil:
		why := "the move check names what stands against it"
		if checkErr != nil {
			why = checkErr.Error()
		}
		refused = &cli.Failure{Code: codeChangeRefused, Message: "the stack " + a.stack + " cannot be exported: " + plainText(why) + "; nothing was changed", Cause: checkErr,
			NextStep: "Resolve what it names and approve the proposal again, or reject it with 'sudo qhost proposal reject " + a.first.ID + "'."}
	case parts.Running:
		b.WriteString("Effect: the stack stops now, its databases are dumped, and all of it is encrypted for this key. It stays stopped until it\n" +
			"runs on the target. It starts again by itself when the export fails, the handover is ended, or it runs out before the\n" +
			"target can have the archive; this approval covers that start.\n")
	default:
		b.WriteString("Effect: the stack, which does not run, is encrypted for this key. It stays stopped, also when the handover ends.\n")
	}
	if refused == nil {
		b.WriteString("The handover ends " + proposalTime(info.Expires) + " at the latest. If the target could have the whole archive by then and nobody said whether\n" +
			"the stack runs there, it stays stopped until an administrator decides here.\n")
	}
	return b.String(), refused, nil
}

// engine is the rootless engine of the handover as the actions name it, empty for the system engine.
func (a *handoverApproval) engine() string {
	if t := targetOf(a.c.Context()); t.inst != nil {
		return t.id()
	}
	return ""
}

// exportCheck runs every check of the export, for a rootless engine also that of the owner of every file.
func (a *handoverApproval) exportCheck() (control.StackExportParts, error) {
	ctx, rootless, err := stepEngine(a.c.Context(), a.engine())
	if err != nil {
		return control.StackExportParts{}, err
	}
	return checkExport(ctx, hostchange.StackExportRequest{Stack: a.stack, Recipient: a.recipient, Engine: a.engine(), Rootless: rootless})
}

// export writes the archive of the handover with the action stack.export.
func (a *handoverApproval) export(ctx context.Context, w control.HandoverWork, secrets *redact.Redactor) handoverReport {
	receipt := handover.NewReceipt()
	secrets.Add(receipt)
	input, err := json.Marshal(hostchange.StackExportInput{Receipt: receipt})
	if err != nil {
		return notBegun(err)
	}
	action := []string{hostchange.ActionStackExport, a.stack, w.File, hostchange.StackExportRecipient + w.Recipient}
	if e := a.engine(); e != "" {
		action = append(action, hostchange.StackExportEngine+e)
	}
	_, _ = fmt.Fprintln(a.c.ErrOrStderr(), "Stopping and exporting the stack "+a.stack+" ...")
	h := &hostchange.StackHandover{MaxBytes: w.MaxBytes}
	res, err := a.runHandoverAction(ctx, h, action, input)
	if err != nil {
		return notBegun(a.failed("the export did not begin: " + secrets.Apply(err.Error())))
	}
	if res.Entry.Result != hostchange.ResultApplied {
		return handoverReport{err: a.failed("the export of the stack " + a.stack + " failed and the handover ends: " + res.Entry.Error),
			done: control.HandoverDoneArgs{Outcome: control.HandoverOutcomeFailed, Restarted: h.Restored, Message: res.Entry.Error}}
	}
	return handoverReport{
		done: control.HandoverDoneArgs{Outcome: control.HandoverOutcomeDone, Size: h.Size, SHA256: h.SHA256, ReceiptSHA256: handover.ReceiptSum(receipt)},
		fields: []output.Field{{Name: "size", Value: h.Size}, {Name: "sha256", Value: h.SHA256},
			{Name: "key_fingerprint", Value: control.HandoverFingerprint(w.Recipient)}, {Name: "journal_id", Value: res.Entry.ID}}}
}
