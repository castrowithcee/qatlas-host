package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// promotePreview is the source as read and what the service of the target says a promotion from it would set,
// with the text that shows it.
type promotePreview struct {
	src  control.PromoteSource
	plan control.PromoteCheckResult
	text string
}

// approveStackPromote reviews and applies a proposal of the kind stack-promote: it reads the source and the
// preview now, shows the versions and the full commit of the source, asks, checks proposal and preview again and
// runs the promotion bound to the commit that was shown, the way 'qhost stack promote --confirm --source-commit'
// does. The proposal holds no commit: what the person sees is what is set, and a source that deployed another
// commit since is refused.
func approveStackPromote(c *cobra.Command, program *cobracli.Program, state *notRunning, _ *redact.Redactor,
	first control.ProposalShowResult, o approveOptions) error {
	id := first.ID
	if err := o.onlyForSourceAdd(id); err != nil {
		return err
	}
	content, err := readPromoteContent(first)
	if err != nil {
		return err
	}
	notice := c.ErrOrStderr()
	_, _ = fmt.Fprintf(notice, "Proposal %s, kind %s, from %s, submitted %s, expires %s:\n", plainText(first.ID),
		shortText(first.Kind), shortText(first.SubmitterName), proposalTime(first.Submitted), proposalTime(first.Expires))
	shown, err := previewPromotion(c, state, content)
	if err != nil {
		return err
	}
	_, _ = io.WriteString(notice, shown.text)
	question := withObserveNotice(c, "Approve proposal "+first.ID+" and promote the versions of "+content.Source+" to the stack "+content.Stack+"?",
		"promote", content.Stack)
	if err := o.decide(c, question); err != nil {
		return err
	}

	// Last look before anything changes: the proposal and the preview, with the commit of the source, must be what was shown.
	now, err := loadOpenProposal(c, state, id)
	if err != nil {
		return err
	}
	if now.Fingerprint != first.Fingerprint {
		return usageFailure("the proposal changed since it was shown; nothing was applied",
			"Run 'sudo qhost proposal approve "+id+"' again and review it.")
	}
	again, err := previewPromotion(c, state, content)
	if err != nil {
		return err
	}
	if again.text != shown.text {
		_, _ = fmt.Fprint(notice, "\nThe effect changed since it was shown. It is now:\n", again.text)
		return usageFailure("the effect of the proposal changed since it was shown; nothing was applied",
			"Run 'sudo qhost proposal approve "+id+"' again and review the new effect.")
	}
	return completeApproval(c, program, state, first, func() ([]output.Field, error) {
		return runPromotion(c, state, id, content, again.src, shown.plan.SourceCommit)
	})
}

// runPromotion runs the promotion bound to commit, as 'qhost stack promote --confirm --source-commit' does, and
// fails for a run that did not succeed.
func runPromotion(c *cobra.Command, state *notRunning, id string, content control.ProposalStackPromote, src control.PromoteSource, commit string) ([]output.Field, error) {
	var res control.PromoteRunResult
	err := remoteCall(c, state, updateCallLimit, control.PromoteRunCommand, control.PromoteArgs{Stack: content.Stack, Source: src, Commit: commit}, &res)
	fields := []output.Field{{Name: "proposal", Value: plainText(id)}, {Name: "stack", Value: content.Stack},
		{Name: "source", Value: content.Source}, {Name: "source_commit", Value: commit},
		{Name: "run", Value: res.Run}, {Name: "result", Value: res.Result}, {Name: "commit", Value: res.Commit}}
	switch {
	case err != nil:
		return fields, err
	case res.Result == engine.ResultNotReady:
		return fields, notReadyFailure(state, "the promotion started the stack but it is not ready", "Watch it with 'qhost stack runs "+content.Stack+"'.")
	case res.Result != engine.ResultSucceeded:
		return fields, &cli.Failure{Code: output.CodeRuntime, Message: "the promotion did not succeed: " + res.Result,
			NextStep: "Find out why with 'qhost stack log " + res.Run + "'."}
	}
	return fields, nil
}

// readPromoteContent reads the content of a stack-promote proposal.
func readPromoteContent(first control.ProposalShowResult) (content control.ProposalStackPromote, err error) {
	if json.Unmarshal(first.Content, &content) != nil || !backup.ValidStack(content.Stack) || !backup.ValidStack(content.Source) ||
		content.Stack == content.Source {
		return content, usageFailure("the content of the proposal cannot be read", "Reject it with 'sudo qhost proposal reject "+first.ID+"'.")
	}
	return content, nil
}

// previewPromotion reads the source and asks the service for the versions a promotion would set, and renders them.
// It refuses when there is nothing to set. It reads only.
func previewPromotion(c *cobra.Command, state *notRunning, content control.ProposalStackPromote) (promotePreview, error) {
	var p promotePreview
	if err := remoteCall(c, state, remoteCallLimit, control.PromoteSourceCommand, control.PromoteSourceArgs{Stack: content.Source}, &p.src); err != nil {
		return p, err
	}
	if err := remoteCall(c, state, updateCallLimit, control.PromoteCheckCommand, control.PromoteArgs{Stack: content.Stack, Source: p.src}, &p.plan); err != nil {
		return p, err
	}
	if len(p.plan.Steps) == 0 {
		return p, usageFailure("the stack "+shortText(content.Stack)+" already has the versions of "+shortText(content.Source)+"; nothing was applied",
			"Reject the proposal with 'sudo qhost proposal reject <id>'.")
	}
	out := "  stack:    " + shortText(content.Stack) + "\n  source:   " + shortText(content.Source) + " at commit " + shortText(p.plan.SourceCommit) + "\n"
	for _, s := range p.plan.Steps {
		out += "  set:      " + shortText(s.Variable) + " " + shortText(s.From) + " -> " + shortText(s.To) + "\n"
	}
	for _, s := range p.plan.Skipped {
		out += "  skipped:  " + shortText(s.Variable) + " (" + shortText(s.Reason) + ")\n"
	}
	if o := p.plan.Observe; o != nil {
		out += "  note:     the source is under observation until " + o.Until.Local().Format(time.DateTime) + ": its update is not settled yet\n"
	}
	if !p.plan.Compare {
		out += "  note:     the image fingerprints are not compared (promote.compare_images is off)\n"
	}
	if content.Reason != "" {
		out += "  reason:   " + shortText(content.Reason) + "\n"
	}
	p.text = out + "Effect: a run of the stack starts that sets the versions above, taken from the commit of the source shown, not from its working copy. " +
		"The new images are pulled first while the stack keeps running. A stack with backup rules is then stopped and backed up, and is offline meanwhile. " +
		"All versions are committed to its .env in one commit and pushed, the stack is started and checked, and a failing run is rolled back. " +
		"If the source deployed another commit meanwhile, nothing is applied.\n"
	return p, nil
}
