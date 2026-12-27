package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/host/profilehost"
	"github.com/castrowithcee/qatlas-host/internal/host/profileoffer"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

const stationProfileApplyHelp = "A proposal of the kind station-profile holds a profile of a control station for one layer. The command shows the\n" +
	"profile word for word, the one it replaces with where that came from, the wanted state of the host afterwards with the\n" +
	"layer of each building block, and every change that follows with its number and its exact commands, marked where it\n" +
	"gives or changes access to the host. With --confirm it assigns the profile and runs the changes one after the other,\n" +
	"each with its own journal entry and undo: SSH and the firewall after everything else, and at most one change that is taken\n" +
	"back unless a new login confirms it, as the last one. The first that does not stand ends the run and the ones before it\n" +
	"stay. --without <number> leaves a change out; what is left out or not reached stays a difference that 'qhost profile\n" +
	"compare' shows. The run without --confirm prints an effect fingerprint, as the field effect with --output json. It is bound\n" +
	"to the proposal, the profiles of all layers and the changes. --expect-effect repeats it in place of the question, and a\n" +
	"process without a terminal to ask at needs it; if anything of it changed, nothing runs, the new state is shown and the\n" +
	"command fails with state-changed. The initial password of a new administrator is asked before anything changes, twice at a\n" +
	"terminal, else as one line of standard input. The control station learns only how many changes were made and how many\n" +
	"differences stay open.\n\n" +
	"A proposal that is the rest of a profile comes from an order of the control station, which this host permitted and\n" +
	"which assigned the profile and ran what needs no approval. It shows and runs only the other changes and assigns nothing.\n" +
	"It is refused once the layer has another profile or another origin."

// proposingStation refuses a control station that may not propose any more, as root reads it; tests replace it.
var proposingStation = hostchange.RequireProposingStation

// profileApproval is the approval of one proposal of ProposalKindStationProfile.
type profileApproval struct {
	c       *cobra.Command
	program *cobracli.Program
	state   *notRunning
	first   control.ProposalShowResult
	offer   profileoffer.Offer
	o       hostProposalApproval
	// plans are the plans that a person who is asked said yes to, by the number of the change, 0 for the assignment; nil
	// with --confirm.
	plans map[int]hostchange.Plan
}

// approveStationProfile shows what the profile of the open proposal first does and, once confirmed, assigns it and
// matches the host. What ran is bound to what was shown.
func approveStationProfile(c *cobra.Command, program *cobracli.Program, state *notRunning, secrets *redact.Redactor,
	first control.ProposalShowResult, o hostProposalApproval) error {
	if len(o.replace) > 0 {
		return usageFailure("--replace-changed does not belong to a proposal of a profile", "Run the command without it.")
	}
	if o.reviewed != "" && o.reviewed != first.Fingerprint {
		return notReviewed(o.id)
	}
	a := &profileApproval{c: c, program: program, state: state, first: first, o: o}
	var err error
	if a.offer, err = stationProfileOf(first); err != nil {
		return err
	}
	shown, err := a.look()
	if err != nil {
		return err
	}
	states, err := shown.States(o.without)
	if err != nil {
		return usageFailure("--without: "+err.Error(), "Use the numbers that the command shows without --confirm.")
	}
	asked := shown
	if a.o.yes.Asks() {
		asked = a.lookAtSteps(shown, states)
	}
	a.show(asked, states)
	if err := a.decide(shown); err != nil {
		return err
	}
	// Every input is asked before anything changes, so that a mistyped password changes nothing.
	steps := runningSteps(shown, states)
	inputs, err := stepInputs(c, secrets, steps)
	if err != nil {
		return err
	}
	for i, s := range steps {
		if _, err := changeEnv.registry().Describe(s.Action, s.Args, inputs[i]); err != nil {
			return usageFailure(s.Action+" cannot run with this input: "+err.Error()+"; nothing was applied", "Run the command again.")
		}
	}
	if err := a.lookAgain(shown, states); err != nil {
		return err
	}
	return a.run(shown, states, steps, inputs)
}

// stationProfileOf checks the proposal again as root, which does not take the host service at its word: its fingerprint
// must cover the very content that is shown, and the text must pass the check of its submission.
func stationProfileOf(res control.ProposalShowResult) (profileoffer.Offer, error) {
	refuse := func(why string) (profileoffer.Offer, error) {
		return profileoffer.Offer{}, usageFailure("the proposal does not pass the check of proposals: "+why, rejectProposal(res.ID))
	}
	var content control.ProposalStationProfile
	if !proposals.Bound(res) {
		return refuse("its fingerprint does not belong to its content")
	}
	if proposals.DecodeStrict(res.Content, &content) != nil {
		return profileoffer.Offer{}, unreadableHostProposal(res.ID)
	}
	layer, err := profile.ParseLayer(content.Layer)
	if err != nil {
		return refuse("it names no layer of a profile")
	}
	if err := profile.CheckForeign(layer, content.Profile); err != nil {
		return refuse(shortText(err.Error()))
	}
	return profileoffer.Offer{Proposal: res.ID, Fingerprint: res.Fingerprint, Station: res.Station, Layer: layer, Profile: content.Profile, Order: content.Order}, nil
}

// look works out what the approval does now. It refuses what cannot run now, before anything is shown.
func (a *profileApproval) look() (profileoffer.Preview, error) {
	if err := proposingStation(a.offer.Station); err != nil {
		return profileoffer.Preview{}, &cli.Failure{Code: codeChangeRefused, Message: "refused: " + shortText(err.Error()), Cause: err, NextStep: rejectProposal(a.o.id)}
	}
	if err := refuseBesideDeadline("sudo qhost host apply --proposal " + plainText(a.o.id)); err != nil {
		return profileoffer.Preview{}, err
	}
	p, err := profileoffer.Look(a.c.Context(), profileoffer.Host{Dir: profileDir(), Env: profileEnvOf(), Registry: changeEnv.registry()}, a.offer)
	if errors.Is(err, profileoffer.ErrLayerChanged) {
		return p, &cli.Failure{Code: codeChangeRefused, Message: "refused: " + err.Error() + ", so these changes are out of date", Cause: err,
			NextStep: rejectProposal(a.o.id)}
	}
	if err != nil {
		return p, &cli.Failure{Code: output.CodeRuntime, Message: "the profile cannot be compared with the host: " + plainText(err.Error()), Cause: err,
			NextStep: "Fix or remove the profile the message names with 'sudo qhost profile assign' or 'sudo qhost profile unassign', or reject the proposal."}
	}
	return p, nil
}

// decide asks the person, or takes the effect that an earlier run showed.
func (a *profileApproval) decide(p profileoffer.Preview) error {
	id := plainText(a.o.id)
	switch {
	case a.o.effect != "" && a.o.effect != p.Effect:
		return a.changed(p)
	case !a.o.yes.Given() && !a.o.yes.Asks():
		if err := a.encode(p); err != nil {
			return err
		}
		return a.o.yes.Ask("")
	case a.o.effect != "" && a.o.yes.Given():
		return nil
	case a.o.yes.Given() && !stdinIsTerminal():
		return usageFailure("there is no terminal to ask; pass --expect-effect with the effect fingerprint of the preview you reviewed. Nothing was applied",
			"Run 'sudo qhost host apply --proposal "+id+"' without --confirm, review it and pass the effect fingerprint it prints.")
	}
	question := "Assign this profile and run the changes?"
	if p.Rest() {
		question = "Run these changes of the assigned profile?"
	}
	if a.o.yes.Asks() {
		return a.o.yes.Ask(question)
	}
	return askApproval(a.c, question)
}

// lookAtSteps returns p with the plans as they would run now, for a person who is asked, and keeps them. One that needs a
// change before it is planned without the state of the host.
func (a *profileApproval) lookAtSteps(p profileoffer.Preview, states []profileoffer.State) profileoffer.Preview {
	a.plans = map[int]hostchange.Plan{}
	look := func(key int, c *profileoffer.Change, secret []byte) {
		if !c.Step.ByPerson() { // the plan of a step with keys names them, so it is planned with its input only
			if plan, err := lookOrPreview(a.c.Context(), append([]string{c.Action}, c.Args...), secret, 0); err == nil {
				c.Plan = plan
			}
		}
		a.plans[key] = c.Plan
	}
	if !p.Rest() {
		look(0, &p.Assign, []byte(p.Profile))
	}
	p.Changes = slices.Clone(p.Changes)
	for i := range p.Changes {
		if states[i] == profileoffer.Runs {
			look(p.Changes[i].Number, &p.Changes[i], nil)
		}
	}
	return p
}

// encode prints the preview as a structure where the format holds one; every format has the text on standard error. The
// encoder of the results would leave empty lists out, and a firewall without ports wants them all closed.
func (a *profileApproval) encode(p profileoffer.Preview) error {
	format := a.program.Format()
	if !structuredFormat(format) {
		return nil
	}
	data, err := json.Marshal(p)
	if err == nil && format == output.FormatTOON {
		var value any
		if err = json.Unmarshal(data, &value); err == nil {
			data, err = output.MarshalTOON(value)
		}
	}
	if err != nil {
		return err
	}
	_, err = a.c.OutOrStdout().Write(append(data, '\n'))
	return err
}

func (a *profileApproval) changed(p profileoffer.Preview) error {
	if err := a.encode(p); err != nil {
		return err
	}
	return &cli.Failure{Code: output.Code(codeStateChanged), Message: "the proposal, a profile of this host or a change is not what was shown before; nothing was applied",
		NextStep: "Review the state shown now and confirm its effect fingerprint."}
}

// lookAgain is the last look before anything changes: the proposal and its effect must be what was shown.
func (a *profileApproval) lookAgain(shown profileoffer.Preview, states []profileoffer.State) error {
	now, err := openHostProposal(a.c, a.state, a.o.id)
	if err != nil {
		return err
	}
	if now.Fingerprint != a.first.Fingerprint {
		return notReviewed(a.o.id)
	}
	p, err := a.look()
	if err != nil {
		return err
	}
	if p.Effect == shown.Effect {
		return nil
	}
	_, _ = fmt.Fprintln(a.c.ErrOrStderr(), "\nThe effect changed since it was shown. It is now:")
	if states, err = p.States(nil); err != nil {
		return err
	}
	a.show(p, states)
	return a.changed(p)
}

// runningSteps are the steps of the changes that run, in their order.
func runningSteps(p profileoffer.Preview, states []profileoffer.State) []profile.Step {
	var steps []profile.Step
	for i, c := range p.Changes {
		if states[i] == profileoffer.Runs {
			steps = append(steps, c.Step)
		}
	}
	return steps
}

// runningNumbers are the numbers of the changes that run, in the order of runningSteps.
func runningNumbers(p profileoffer.Preview, states []profileoffer.State) []int {
	var out []int
	for i, c := range p.Changes {
		if states[i] == profileoffer.Runs {
			out = append(out, c.Number)
		}
	}
	return out
}

// run takes the approval, assigns the profile unless it is a rest, runs the steps and tells the host service what became of it.
func (a *profileApproval) run(p profileoffer.Preview, states []profileoffer.State, steps []profile.Step, inputs [][]byte) error {
	journal, err := changeEnv.openJournal()
	if err != nil {
		return changeFailed(fmt.Errorf("host apply: %w", err))
	}
	if err := proposalCallTo(a.c, a.state, true, control.ProposalApproveCommand,
		control.ProposalApproveArgs{ID: a.o.id, Fingerprint: a.first.Fingerprint}, &control.ProposalInfo{}); err != nil {
		return err
	}
	// From here on an interrupt ends the run after the change that runs, so that its end is reported.
	ctx, stop := handoverInterrupt(a.c.Context())
	defer stop()
	runner := changeEnv.liveRunner(journal, a.c.ErrOrStderr())
	run := changeSteps{c: a.c, yes: a.o.yes, runner: runner, shown: a.plans}
	apply := func(key int, s profile.Step, input []byte) (hostchange.Result, error) {
		return run.apply(context.WithoutCancel(ctx), key, append([]string{s.Action}, s.Args...), input)
	}
	var assigned profilehost.StepResult
	if !p.Rest() {
		assigned = profilehost.RunStepsWith(context.WithoutCancel(ctx), runner, []profile.Step{p.Assign.Step}, 0,
			func(_ int, s profile.Step) (hostchange.Result, error) { return apply(0, s, []byte(p.Profile)) })[0]
		if assigned.Result != hostchange.ResultApplied {
			a.report(control.ProposalResultArgs{Message: assigned.Problem})
			if err := a.rows(p, states, assigned, nil); err != nil {
				return err
			}
			return changeFailed(errors.New("the profile was not assigned: " + assigned.Problem))
		}
	}
	a.report(control.ProposalResultArgs{Applied: true})
	keys := runningNumbers(p, states)
	results := profilehost.RunStepsWith(ctx, runner, steps, 0, func(i int, s profile.Step) (hostchange.Result, error) {
		showStepPort(a.c.ErrOrStderr(), s)
		return apply(keys[i], s, inputs[i])
	})
	aligned := len(slices.DeleteFunc(slices.Clone(results), func(r profilehost.StepResult) bool { return r.Result != hostchange.ResultApplied }))
	a.report(control.ProposalResultArgs{Applied: true, Profile: profileOutcome(p, aligned)})
	if err := a.rows(p, states, assigned, results); err != nil {
		return err
	}
	return a.end(states, len(steps), results)
}

// profileOutcome are the numbers for the control station: the changes that were made and the differences that stay.
func profileOutcome(p profileoffer.Preview, aligned int) *control.ProposalProfileOutcome {
	aligned = min(aligned, control.ProfileOutcomeMax)
	return &control.ProposalProfileOutcome{Aligned: aligned, Open: min(len(p.Changes)-aligned+len(p.Open), control.ProfileOutcomeMax-aligned)}
}

// report keeps the result on the proposal. The host is changed by then, so a failure is only a warning.
func (a *profileApproval) report(r control.ProposalResultArgs) {
	r.ID, r.Fingerprint = a.o.id, a.first.Fingerprint
	if err := proposalCallTo(a.c, a.state, true, control.ProposalResultCommand, r, &control.ProposalInfo{}); err != nil {
		_, _ = fmt.Fprintf(a.c.ErrOrStderr(), "warning: the result could not be kept on the proposal: %s\n", plainText(failureText(err)))
	}
}

// end is the end of a run after its report: an error when a step failed or the run was interrupted.
func (a *profileApproval) end(states []profileoffer.State, steps int, results []profilehost.StepResult) error {
	if len(results) > 0 {
		switch last := results[len(results)-1]; {
		case last.Result != hostchange.ResultApplied:
			return changeFailed(fmt.Errorf("the profile is assigned, but the run stopped at change %d of %d that were to run, %s: %s", len(results), steps, last.Step.Action, last.Problem))
		case !last.Entry.RevertAt.IsZero():
			showRevertAt(a.c, last.Entry)
			waiting := slices.DeleteFunc(slices.Clone(states), func(s profileoffer.State) bool { return s != profileoffer.Waits })
			showStepsWait(a.c.ErrOrStderr(), len(waiting))
		}
	}
	if len(results) < steps {
		return changeFailed(errors.New("the profile is assigned, but the run was interrupted before every change ran"))
	}
	return nil
}
