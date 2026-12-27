package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/profilehost"
	"github.com/castrowithcee/qatlas-host/internal/host/profileoffer"
)

// What the approval of a profile shows. Every text of the profile, the proposal and the host passes plainText.

// accessNote marks a change that can let somebody into the host or keep somebody out.
const accessNote = "ACCESS: this change decides who gets into this host."

// show prints the preview on standard error, with what profile apply says of its steps.
func (a *profileApproval) show(p profileoffer.Preview, states []profileoffer.State) {
	w, info := a.c.ErrOrStderr(), a.first.ProposalInfo
	_, _ = fmt.Fprintf(w, "Proposal %s, kind %s, from %s, submitted %s, expires %s:\n",
		plainText(a.o.id), shortText(info.Kind), shortText(submitterOf(info)), proposalTime(info.Submitted), proposalTime(info.Expires))
	if info.Reason != "" {
		_, _ = fmt.Fprintf(w, "  Reason, as text of the submitter: %s\n", plainText(info.Reason))
	}
	showWantedProfile(w, p)
	if p.Rest() {
		_, _ = fmt.Fprintf(w, "\nThe order of the control station %s assigned this profile already and ran what needs no approval. Only the\n"+
			"changes that need one are below. Nothing is assigned again.\n", plainText(p.Station))
	} else {
		_, _ = fmt.Fprintf(w, "\nAssign the profile, %s. This runs first and cannot be left out.\n", p.Assign.Action)
		showChangePlan(w, p.Assign.Plan, false)
	}

	steps := runningSteps(p, states)
	changes := make([][]string, len(steps))
	for i, s := range steps {
		changes[i] = append([]string{s.Action}, s.Args...)
	}
	noteRecipesOver(a.c, changes...)
	if slices.ContainsFunc(steps, installsARecipe) {
		hintNewerRelease(a.c.Context(), w)
	}
	for i, c := range p.Changes {
		showOfferedChange(w, c, len(p.Changes), states[i])
	}
	if len(p.Changes) == 0 {
		_, _ = fmt.Fprintln(w, "\nNo other change of the host follows from it.")
	} else {
		_, _ = fmt.Fprintln(w, "\nLeave a change out with --without <number>. The changes can bring up further differences, such as the ports of a firewall that\n"+
			"was off. They do not run with this approval: 'qhost profile compare' shows them and 'sudo qhost profile apply' runs them.")
	}
	for i, o := range p.Open {
		if i == 0 {
			_, _ = fmt.Fprintln(w, "\nThese differences stay, qhost has no change for them:")
		}
		_, _ = fmt.Fprintf(w, "  %s: %s\n", plainText(o.Block), plainText(o.Message))
	}
	_, _ = fmt.Fprintf(w, "\nFingerprint of the proposal: %s\nEffect fingerprint: %s\n", plainText(a.first.Fingerprint), p.Effect)
}

// showWantedProfile prints the profile, the one it replaces and the wanted state of the host with it.
func showWantedProfile(w io.Writer, p profileoffer.Preview) {
	title := "proposed"
	if p.Rest() {
		title = "assigned"
	}
	_, _ = fmt.Fprintf(w, "\nThe %s profile for the layer %s, word for word:\n", title, p.Layer)
	clitext.QuoteLines(w, strings.Split(strings.TrimSuffix(p.Profile, "\n"), "\n"))
	switch r := p.Replaces; {
	case p.Rest():
	case r == nil:
		_, _ = fmt.Fprintf(w, "\nThe layer %s has no profile yet.\n", p.Layer)
	case len(r.Diff) == 0:
		_, _ = fmt.Fprintf(w, "\nIt replaces the profile of the layer %s, which has the same text and was %s.\n", p.Layer, replacedOrigin(*r))
	default:
		_, _ = fmt.Fprintf(w, "\nIt replaces the profile of the layer %s, which was %s. What changes (- before, + after):\n", p.Layer, replacedOrigin(*r))
		clitext.QuoteLines(w, r.Diff)
	}
	_, _ = fmt.Fprint(w, "\nThe wanted state of this host then, each building block with its layer, compared with the host now:\n")
	for _, b := range p.Blocks {
		value, _ := json.Marshal(b.Value)
		found := string(b.Status) + ": " + strings.TrimPrefix(b.Message, string(b.Status)+"; ")
		if b.Message == string(b.Status) {
			found = b.Message
		}
		_, _ = fmt.Fprintf(w, "  %s, from %s: %s\n    %s\n", plainText(b.Name), b.Layer, plainText(string(value)), plainText(found))
	}
}

// replacedOrigin says how the profile came to its layer.
func replacedOrigin(r profileoffer.Replaced) string {
	switch {
	case r.Station != "":
		return "proposed by the control station " + plainText(r.Station)
	case r.Path != "":
		return fmt.Sprintf("taken from %s of the profile source at commit %s", plainText(r.Path), plainText(r.Commit))
	}
	return "assigned by hand"
}

func showOfferedChange(w io.Writer, c profileoffer.Change, all int, state profileoffer.State) {
	_, _ = fmt.Fprintf(w, "\nChange %d of %d, %s, %s\n", c.Number, all, plainText(c.Block), c.Action)
	switch state {
	case profileoffer.LeftOut:
		_, _ = fmt.Fprintln(w, "LEFT OUT: this change does not run and stays a difference.")
	case profileoffer.Waits:
		_, _ = fmt.Fprintln(w, "NOT IN THIS APPROVAL: a change before it is taken back unless a new login confirms it, and only one of that kind "+
			"runs at a time. It stays a difference for 'sudo qhost profile apply'. It runs now when every such change before it is left out.")
	}
	if c.Access {
		_, _ = fmt.Fprintln(w, accessNote)
	}
	showChangePlan(w, c.Plan, false)
	showStepInput(w, c.Step)
}

// The results of a change that did not run, beside those of the journal.
const (
	resultLeftOut    = "left-out"
	resultWaits      = "waits"
	resultNotReached = "not-reached"
)

// rows prints one row for the assignment and one for each change, also for those that did not run.
func (a *profileApproval) rows(p profileoffer.Preview, states []profileoffer.State, assigned profilehost.StepResult, results []profilehost.StepResult) error {
	row := func(c profileoffer.Change, r profilehost.StepResult) output.Row {
		return output.Row{"change": c.Number, "block": c.Block, "action": c.Action, "result": r.Result, "journal_id": r.Entry.ID,
			"error": text(a.program.Format(), r.Problem), "revert_at": timeField(r.Entry.RevertAt)}
	}
	rows := []output.Row{}
	if !p.Rest() {
		rows = append(rows, row(p.Assign, assigned))
	}
	for i, c := range p.Changes {
		r := profilehost.StepResult{Result: map[profileoffer.State]string{profileoffer.LeftOut: resultLeftOut, profileoffer.Waits: resultWaits,
			profileoffer.Runs: resultNotReached}[states[i]]}
		if states[i] == profileoffer.Runs && len(results) > 0 {
			r, results = results[0], results[1:]
		}
		rows = append(rows, row(c, r))
	}
	return output.Encode(a.c.OutOrStdout(), a.program.Format(), output.Collection{
		Columns: []string{"change", "block", "action", "result", "journal_id", "error", "revert_at"}, Rows: rows})
}

// showProposedProfile prints the profile of a proposal line by line below its fields; a structured format holds it in the
// content.
func showProposedProfile(w io.Writer, format output.Format, res control.ProposalShowResult) {
	var content control.ProposalStationProfile
	if res.Kind != control.ProposalKindStationProfile || structuredFormat(format) || json.Unmarshal(res.Content, &content) != nil {
		return
	}
	_, _ = fmt.Fprintln(w, "\nprofile, as text of the submitter:")
	clitext.QuoteLines(w, strings.Split(strings.TrimSuffix(content.Profile, "\n"), "\n"))
}

// stationProfileFields say what 'proposal show' cannot work out without root; empty for every other kind.
func stationProfileFields(res control.ProposalShowResult) []output.Field {
	if res.Kind != control.ProposalKindStationProfile {
		return nil
	}
	warning := "approving this assigns a profile and changes the host, also who gets into it; see every change first"
	var content control.ProposalStationProfile
	if json.Unmarshal(res.Content, &content) == nil && content.Order != "" {
		warning = "this is what an order for a profile left waiting; approving changes the host, also who gets into it; see every change first"
	}
	return []output.Field{
		{Name: "warning", Value: warning},
		{Name: "full_effect", Value: "sudo qhost host apply --proposal " + plainText(res.ID)},
	}
}
