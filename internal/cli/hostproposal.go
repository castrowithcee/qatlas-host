package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// controllingTerminal reports whether the process has a terminal of its own. Approving a proposal of the host
// needs one even when standard input carries the initial password, as when the terminal interface runs the
// command; tests replace it.
var controllingTerminal = func() bool {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

// requireHostPerson refuses an agent and a process without a terminal. Root is checked before.
func requireHostPerson(program *cobracli.Program) error {
	return requireTerminalPerson(program, "applying a proposal of the host",
		"Ask the person who runs the host to review the proposal and run 'sudo qhost host apply --proposal <id>'.")
}

// requireTerminalPerson refuses an agent and a process without a terminal for what. agentNext is the next step
// shown to an agent.
func requireTerminalPerson(program *cobracli.Program, what, agentNext string) error {
	if program.Agent() {
		return &cli.Failure{Code: output.CodePermission, Message: what + " is for a person at a terminal, not for an agent", NextStep: agentNext}
	}
	if !stdinIsTerminal() && !controllingTerminal() {
		return &cli.Failure{Code: output.CodePermission, Message: what + " needs a terminal; there is no way around it",
			NextStep: "Run the command at a terminal with sudo."}
	}
	return nil
}

func stdinIsTerminal() bool {
	f, ok := stdinStream().(*os.File)
	return ok && isTerminal(f)
}

// openHostProposal reads a proposal from the host service and refuses one that is not open.
func openHostProposal(c *cobra.Command, state *notRunning, id string) (res control.ProposalShowResult, err error) {
	if err := proposalCallTo(c, state, true, control.ProposalShowCommand, control.ProposalIDArgs{ID: id}, &res); err != nil {
		return res, err
	}
	res.ID = id
	if res.State != control.ProposalOpen {
		return res, usageFailure("the proposal is "+plainText(res.State)+", not open", "List the proposals with 'qhost proposal list'.")
	}
	return res, nil
}

// hostChangeOf decodes the content of a proposal of a kind of hostChangeKind strictly.
func hostChangeOf(res control.ProposalShowResult, id string) (content control.ProposalHostChange, err error) {
	if res.Kind == control.ProposalKindCommand {
		return content, runInstead(id)
	}
	if !hostChangeKind(res.Kind) {
		return content, usageFailure("the proposal is of the kind "+shortText(res.Kind)+", not "+control.ProposalKindHostChange, rejectProposal(id))
	}
	if proposals.DecodeStrict(res.Content, &content) != nil {
		return content, unreadableHostProposal(id)
	}
	return content, nil
}

func rejectProposal(id string) string {
	return "Reject it with 'sudo qhost proposal reject " + plainText(id) + "'."
}

func unreadableHostProposal(id string) error {
	return usageFailure("the content of the proposal cannot be read", rejectProposal(id))
}

// hostProposalApproval are the flags of 'host apply' that belong to --proposal.
type hostProposalApproval struct {
	id string
	// reviewed is the fingerprint of the proposal as the person reviewed it.
	reviewed string
	// replace are the arguments that give up changes made by hand to files of a recipe.
	replace []string
	// effect and without belong to a profile: the effect that the preview showed and the changes to leave out.
	effect  string
	without []int
	// unconfirmed is the error of the missing --confirm; nil when it was given.
	unconfirmed error
}

// applyHostProposal applies an open proposal of the host by the rules of its kind.
func applyHostProposal(c *cobra.Command, program *cobracli.Program, state *notRunning, secrets *redact.Redactor, o hostProposalApproval) error {
	if err := requireHostPerson(program); err != nil {
		return err
	}
	if !hostProposalID(o.id) {
		return usageFailure("host apply --proposal takes a proposal of the host, whose id starts with "+control.HostProposalIDPrefix,
			"Approve any other proposal with 'sudo qhost proposal approve <id>'.")
	}
	first, err := openHostProposal(c, state, o.id)
	if err != nil {
		return err
	}
	if first.Kind == control.ProposalKindStationProfile {
		return approveStationProfile(c, program, state, secrets, first, o)
	}
	if o.effect != "" || len(o.without) > 0 {
		return usageFailure("--expect-effect and --without belong to a proposal of the kind "+control.ProposalKindStationProfile, "Run the command without them.")
	}
	return applyProposal(c, program, state, secrets, first, o.reviewed, o.replace, o.unconfirmed)
}

// applyProposal applies the open proposal first, which holds one action of the host: the same check as when it was
// submitted, the sentence and the commands shown, the approval bound to the fingerprint that was shown, and the change
// made by the runner of 'host apply' with its journal, protection rules and report. The result is kept on the proposal.
//
// replace are the arguments that give up changes made by hand to files of a recipe; only a person gives them, never
// the proposal. A refusal for such a change is found before the approval, so the proposal stays open.
//
// A non-nil unconfirmed (no --confirm) makes it a preview: the proposal is checked and shown, then that error ends
// the command before any question, the password on standard input, the journal or the approval.
func applyProposal(c *cobra.Command, program *cobracli.Program, state *notRunning, secrets *redact.Redactor, first control.ProposalShowResult, reviewed string, replace []string, unconfirmed error) error {
	id := first.ID
	again := "Review it with 'qhost proposal show " + plainText(id) + "' and run the command again."
	changed := func() error {
		return &cli.Failure{Code: output.CodeInvalidRequest, Usage: true, NextStep: again,
			Message: "the proposal is not the one that was shown; nothing was applied"}
	}
	content, err := hostChangeOf(first, id)
	if err != nil {
		return err
	}
	if reviewed != "" && reviewed != first.Fingerprint {
		return changed()
	}
	check := hostproposal.New(changeEnv.registry())
	keys, err := checkHostProposal(check, first, content)
	if err == nil && !slices.Equal(keys, content.Keys) {
		err = errors.New("its SSH keys are not in canonical form")
	}
	if err != nil {
		return usageFailure("the proposal does not pass the check of proposals: "+shortText(err.Error()),
			"Reject it with 'sudo qhost proposal reject "+plainText(id)+"'.")
	}
	password, err := proposalPassword(content.Action, id, reviewed, secrets, unconfirmed)
	if err != nil {
		return err
	}
	plan, secret, err := check.Plan(content.Action, content.Args, keys, password)
	defer clear(secret)
	if err != nil {
		var arg *hostchange.ArgumentError
		if errors.As(err, &arg) && password != "" {
			return usageFailure(err.Error(), "Provide a valid initial password on standard input.")
		}
		return usageFailure("the proposal cannot be applied: "+shortText(err.Error()), "Reject it with 'sudo qhost proposal reject "+plainText(id)+"'.")
	}
	showHostProposal(c.ErrOrStderr(), first.ProposalInfo, content.Action, plan, keys)
	showLabelNote(c, append([]string{content.Action}, content.Args...))
	if unconfirmed != nil {
		return unconfirmed
	}
	if reviewed == "" {
		if !stdinIsTerminal() {
			return usageFailure("there is no terminal to ask; pass --fingerprint of the proposal you reviewed",
				"Review the proposal with 'qhost proposal show "+plainText(id)+"', then pass its fingerprint with --fingerprint.")
		}
		if err := askApproval(c, "Apply proposal "+plainText(id)+" to the host?"); err != nil {
			return err
		}
	}
	journal, err := changeEnv.openJournal()
	if err != nil {
		return changeFailed(fmt.Errorf("host apply: %w", err))
	}

	// Last look before anything changes: the proposal must be the one that was shown.
	now, err := openHostProposal(c, state, id)
	if err != nil {
		return err
	}
	if now.Fingerprint != first.Fingerprint {
		return changed()
	}
	args := append(slices.Clone(content.Args), replace...)
	if err := refuseChangedProposal(c, program, journal, content.Action, args, secret, id); err != nil {
		return err
	}
	// The host service takes the approval before anything is applied, and only for the fingerprint that was shown.
	if err := proposalCallTo(c, state, true, control.ProposalApproveCommand,
		control.ProposalApproveArgs{ID: id, Fingerprint: first.Fingerprint}, &control.ProposalInfo{}); err != nil {
		return err
	}
	res, applyErr := changeEnv.liveRunner(journal, c.ErrOrStderr()).Apply(c.Context(), content.Action, args, secret)
	result := proposalResult(first.ProposalInfo, res, applyErr)
	resultErr := proposalCallTo(c, state, true, control.ProposalResultCommand, result, &control.ProposalInfo{})

	extra := output.Field{Name: "proposal_id", Value: id}
	var reportErr error
	if result.Moot {
		reportErr = finishMoot(c, program, content.Action, result.Message, extra)
	} else if applyErr != nil {
		if refused, ok := refusedChange(c, program, content.Action, applyErr, extra); ok {
			reportErr = refused
		} else {
			reportErr = changeFailed(fmt.Errorf("host apply: %w", applyErr))
		}
	} else {
		reportErr = finishChange(c, program, res, extra)
	}
	if resultErr != nil {
		note := "the change did not stand, and its result could not be kept on the proposal"
		if result.Applied {
			note = "the change was applied, but its result could not be kept on the proposal"
		}
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "warning: %s\n", note)
		if reportErr == nil {
			return &cli.Failure{Code: output.CodeRuntime, Message: note, Cause: resultErr,
				NextStep: "Run 'qhost proposal show " + plainText(id) + "' to see its state."}
		}
	}
	return reportErr
}

// proposalResult is what the host service keeps of the run of a proposal. Where nothing is left to do, a proposal that qhost
// made by itself is over without a failure: its other proposals may have done it already.
func proposalResult(p control.ProposalInfo, res hostchange.Result, applyErr error) control.ProposalResultArgs {
	result := control.ProposalResultArgs{ID: p.ID, Fingerprint: p.Fingerprint, Applied: applyErr == nil && res.Entry.Result == hostchange.ResultApplied}
	var refusal *hostchange.RefusedError
	switch {
	case errors.As(applyErr, &refusal) && refusal.Moot && p.Origin == control.ProposalOriginQhost:
		result.Moot, result.Message = true, refusal.Msg
	case errors.As(applyErr, &refusal):
		result.Message = proposalRefusal(refusal)
	case applyErr != nil:
		result.Message = applyErr.Error()
	case !result.Applied:
		result.Message = res.Entry.Error
	}
	return result
}

// finishMoot reports a proposal that had nothing left to change.
func finishMoot(c *cobra.Command, program *cobracli.Program, action, why string, extra output.Field) error {
	return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "journal_id", Value: ""},
		{Name: "action", Value: action}, {Name: "result", Value: hostchange.ResultUnchanged}, {Name: "error", Value: ""},
		{Name: "warning", Value: why}, extra}})
}

// proposalPassword is the initial password of the proposal where its action takes one: a placeholder for the
// preview, else read from standard input.
func proposalPassword(action, id, reviewed string, secrets *redact.Redactor, unconfirmed error) (string, error) {
	switch {
	case !hostproposal.NeedsPassword(action):
		return "", nil
	case unconfirmed != nil:
		return hostchange.DefaultPreviewSecret, nil
	case reviewed == "":
		return "", usageFailure("the initial password comes on standard input, so there is no question here; pass --fingerprint",
			"Review the proposal with 'qhost proposal show "+plainText(id)+"', then pass its fingerprint with --fingerprint.")
	}
	return readProposalPassword(secrets)
}

// refuseChangedProposal is the refusal of a proposal that would lose a change made by hand; nil otherwise. It is
// found before the approval, so the proposal stays open.
func refuseChangedProposal(c *cobra.Command, program *cobracli.Program, journal *hostchange.Journal, action string, args []string,
	secret []byte, id string) error {
	refused := changeEnv.liveRunner(journal, c.ErrOrStderr()).ChangedByHand(c.Context(), action, args, secret)
	if refused == nil {
		return nil
	}
	refusal, _ := refusedChange(c, program, action, refused, output.Field{Name: "proposal_id", Value: id})
	return refusal
}

// readProposalPassword reads the initial password of user.create from standard input, as {"password": "..."}.
// The keys come from the proposal, so standard input may not name any.
func readProposalPassword(secrets *redact.Redactor) (string, error) {
	raw, err := readChangeSecret(stdinStream())
	if err != nil {
		return "", err
	}
	defer clear(raw)
	secrets.Add(string(raw))
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var in hostchange.CreateInput
	if err := dec.Decode(&in); err != nil {
		return "", usageFailure("standard input must hold the initial password as {\"password\": \"...\"}",
			"Provide the initial password as JSON on standard input.")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return "", usageFailure("standard input has data after the JSON object", "Provide the initial password as JSON on standard input.")
	}
	if in.Password != "" {
		secrets.Add(in.Password)
	}
	if len(in.Keys) > 0 {
		return "", usageFailure("the SSH keys come from the proposal; standard input holds the initial password only",
			"Provide only {\"password\": \"...\"} on standard input.")
	}
	return in.Password, nil
}

// showHostProposal prints what applying the proposal does, as the confirmation of a change by hand shows it.
func showHostProposal(w io.Writer, p control.ProposalInfo, action string, plan hostchange.Plan, keys []string) {
	_, _ = fmt.Fprintf(w, "Proposal %s, action %s, from %s, submitted %s, expires %s:\n",
		plainText(p.ID), shortText(action), shortText(submitterOf(p)), proposalTime(p.Submitted), proposalTime(p.Expires))
	if p.Origin == control.ProposalOriginQhost {
		_, _ = fmt.Fprintf(w, "  Reason: %s\n", plainText(p.Reason))
	}
	_, _ = fmt.Fprintf(w, "  %s\n", plainText(plan.Sentence))
	for _, cmd := range plan.Commands {
		_, _ = fmt.Fprintf(w, "    %s\n", plainText(cmd.Display()))
	}
	for _, k := range keyDetails(keys) {
		_, _ = fmt.Fprintf(w, "  SSH key: %s\n", plainText(k))
	}
	_, _ = fmt.Fprintf(w, "  Fingerprint of the proposal: %s\n", plainText(p.Fingerprint))
}

// keyDetails names each key by type, fingerprint and comment.
func keyDetails(keys []string) []string {
	out := make([]string, 0, len(keys))
	for _, text := range keys {
		k, err := hostchange.ParseKey(text)
		if err != nil {
			out = append(out, "(not a valid key)")
			continue
		}
		line := k.Type + " " + k.Fingerprint
		if k.Comment != "" {
			line += " " + k.Comment
		}
		out = append(out, line)
	}
	return out
}

// hostChangeFields are the sentence, the commands and the keys of a proposal of the host for show. A proposal this
// version cannot plan shows why instead.
func hostChangeFields(program *cobracli.Program, res control.ProposalShowResult) []output.Field {
	format := program.Format()
	var content control.ProposalHostChange
	if err := json.Unmarshal(res.Content, &content); err != nil {
		return []output.Field{{Name: "plan_error", Value: "the content cannot be read"}}
	}
	plan, err := hostproposal.New(changeEnv.registry()).View(content.Action, content.Args, content.Keys)
	if err != nil {
		return []output.Field{{Name: "plan_error", Value: text(format, err.Error())}}
	}
	commands := make([]string, len(plan.Commands))
	for i, cmd := range plan.Commands {
		commands[i] = text(format, cmd.Display())
	}
	details := keyDetails(content.Keys)
	for i := range details {
		details[i] = text(format, details[i])
	}
	return append(deviceProposalFields(format, res.Kind, content.Args),
		output.Field{Name: "sentence", Value: text(format, plan.Sentence)},
		output.Field{Name: "commands", Value: listValueSep(program.Format(), commands, "; ")},
		output.Field{Name: "ssh_keys", Value: listValueSep(program.Format(), details, "; ")})
}
