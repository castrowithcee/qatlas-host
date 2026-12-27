package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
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
	yes     clitext.Consent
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
	return (&hostProposalRun{c: c, program: program, state: state, secrets: secrets, first: first, o: o}).apply()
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
