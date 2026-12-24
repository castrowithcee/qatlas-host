package tui

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/host/profileoffer"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// A control station proposes a profile for one layer of this host. The view shows the profile. Approving reads through
// sudo what the profile would do, with the same command that runs it later, and shows every change, which a person can
// leave out one by one. The run is bound to what was shown: when it changed since, the command shows the new state in
// place of running, and so does the interface.

// offerContent checks the profile of the proposal, which comes from another host, for its view. The command that applies
// it checks everything again as root.
func offerContent(res control.ProposalShowResult) (c control.ProposalStationProfile, err error) {
	if !proposals.Bound(res) {
		return c, errors.New("its fingerprint does not belong to its content")
	}
	if proposals.DecodeStrict(res.Content, &c) != nil {
		return c, errors.New("the content cannot be read")
	}
	layer, err := profile.ParseLayer(c.Layer)
	if err != nil {
		return c, errors.New("it names no layer of a profile")
	}
	return c, profile.CheckForeign(layer, c.Profile)
}

// applyProfileOffer opens the view of the proposal or goes on to its approval.
func (m *Model) applyProfileOffer(res control.ProposalShowResult, approve bool) tea.Cmd {
	content, err := offerContent(res)
	open := res.State == control.ProposalOpen
	if approve {
		switch {
		case !open:
			m.warn(m.text.Lookup(textPropNotOpen))
			return nil
		case err != nil:
			m.failure = m.text.Lookup(kittui.TextError, m.text.Lookup(textHostPropBad, err.Error()))
			return nil
		}
		return m.approveProfileOffer(res.ProposalInfo)
	}
	t := m.text
	question := m.askedWithReason(res.Reason, t.Lookup(textHostPropQuestion, proposalShort(res.ID), m.proposalSubmitter(res.ProposalInfo, false)))
	consequence, yes := t.Lookup(textHostPropNotApprovable), (func() tea.Cmd)(nil)
	if open && err == nil {
		what := textOfferWhat
		if content.Order != "" {
			what = textOfferRestView
		}
		consequence, yes = t.Lookup(what), func() tea.Cmd { return m.approveProfileOffer(res.ProposalInfo) }
	}
	body := func(width int) []string { return m.offerViewLines(res.ProposalInfo, content, err, width) }
	answers := []kittui.Answer{{Action: actYes, Label: textKeyApprove}, {Action: actNo, Label: textAnswerClose}}
	m.askSheet(textTitleOffer, question, consequence, body, answers, yes)
	return nil
}

func (m *Model) offerViewLines(info control.ProposalInfo, c control.ProposalStationProfile, bad error, width int) []string {
	t := m.text
	lines := append(m.proposalHeader(info, "", width), "")
	if bad != nil {
		return append(lines, m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(textHostPropBad, bad.Error()), width)...)
	}
	return append(lines, m.offeredText(profile.Layer(c.Layer), c.Profile, width)...)
}

// offeredText is the profile word for word, with a mark in front of every line.
func (m *Model) offeredText(l profile.Layer, text string, width int) []string {
	lines := []string{m.line(detailMargin, kittui.StyleActive, m.text.Lookup(textOfferText, m.layerLabel(l)), width)}
	return append(lines, m.offeredLines(text, width)...)
}

func (m *Model) offeredLines(text string, width int) []string {
	return m.quotedLines(kittui.StyleText, strings.ReplaceAll(strings.TrimRight(text, "\r\n"), "\t", "    "), width)
}

// profileOffer is an approval under way: the proposal as the interface read it, what the approval does as root read it,
// and the numbers of the changes to leave out.
type profileOffer struct {
	info    control.ProposalInfo
	shown   profileoffer.Preview
	without []int
	// over says that the stacks of the recipes go over a limit, again that the state changed since it was shown.
	over  []kittui.DialogLine
	again bool
}

// approveProfileOffer reads as root what the approval does. It changes nothing, so no question comes first.
func (m *Model) approveProfileOffer(info control.ProposalInfo) tea.Cmd {
	m.decide(propRef{host: true, id: info.ID})
	if len(m.rev.list) > 0 {
		m.warn(m.text.Lookup(textOfferOrderOpen))
		return m.readRevert()
	}
	args := []string{"host", "apply", "--proposal", info.ID, "--fingerprint", info.Fingerprint, "--output", "json"}
	return m.runSudo(args, func(r sudoRun) tea.Cmd {
		// The command ends with a failure after it printed the state, because nothing was confirmed.
		if p, ok := decodeOffer(r, info); ok {
			return m.showProfileOffer(&profileOffer{info: info, shown: p})
		}
		m.hostNotice(m.text.Lookup(textHostReadFailed), []kittui.DialogLine{{Text: r.problem, Style: kittui.StyleWarn}})
		return nil
	})
}

func decodeOffer(r sudoRun, info control.ProposalInfo) (p profileoffer.Preview, ok bool) {
	return p, r.decode(&p) && p.Effect != "" && p.Proposal == info.ID && p.Fingerprint == info.Fingerprint
}

// showProfileOffer opens the sheet, after a read of the limits for new stacks where a recipe brings one.
func (m *Model) showProfileOffer(o *profileOffer) tea.Cmd {
	var brings []recipe.Recipe
	for _, c := range o.shown.Changes {
		if c.Action == hostchange.ActionRecipeInstall && len(c.Args) > 0 {
			rec, _ := recipes.Default().Get(c.Args[0])
			brings = append(brings, rec)
		}
	}
	return m.withRecipesOver(brings, func(over []kittui.DialogLine) tea.Cmd {
		o.over = over
		m.openProfileOffer(o)
		return nil
	})
}

func (m *Model) openProfileOffer(o *profileOffer) {
	t := m.text
	if m.modal != nil || m.set.form != nil || m.settingsBusy() {
		m.warn(t.Lookup(textActionBusy))
		return
	}
	ask, what := textAskOffer, textWhatOffer
	if o.shown.Rest() {
		ask, what = textAskOfferRest, textWhatOfferRest
	}
	md := &modal{question: t.Lookup(ask, o.shown.Station, m.layerLabel(o.shown.Layer)), consequence: t.Lookup(what),
		yes: func() tea.Cmd { return m.confirmProfileOffer(o) }}
	if len(o.shown.Changes) > 0 {
		md.picks = &sheetPicks{at: -1, toggle: o.toggle, next: textKeyOfferNext}
	}
	md.body = func(width int) []string { return m.offerLines(o, md.picks, width) }
	spec := kittui.DialogSpec{Title: textTitleOfferApprove,
		Answers: []kittui.Answer{{Action: actYes, Label: textAnswerRunChange}, {Action: actNo, Label: textAnswerCancel}}}
	if o.givesAccess() {
		spec.Danger = actYes
	}
	m.openOfferSheet(md, spec)
}

// openOfferSheet opens md as a sheet with the answers of spec.
func (m *Model) openOfferSheet(md *modal, spec kittui.DialogSpec) {
	spec.Question, spec.Consequence, spec.Default, spec.Keys = md.question, md.consequence, actNo, kittui.DialogKeys{Enter: actEnter}
	dialog, err := m.newDialog(spec)
	if err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return
	}
	md.kind, md.screen, md.dialog = modalSheet, titleScreen(spec.Title), dialog
	m.modal = md
}

func (o *profileOffer) givesAccess() bool {
	return slices.ContainsFunc(o.shown.Changes, func(c profileoffer.Change) bool { return c.Access })
}

// toggle leaves the change at i out, or takes it back in.
func (o *profileOffer) toggle(i int) {
	number := o.shown.Changes[i].Number
	if at := slices.Index(o.without, number); at >= 0 {
		o.without = slices.Delete(o.without, at, at+1)
		return
	}
	o.without = append(o.without, number)
	slices.Sort(o.without)
}

// states are what becomes of each change; the numbers in without are always those of a change.
func (o *profileOffer) states() []profileoffer.State {
	states, _ := o.shown.States(o.without)
	return states
}

// running are the changes that run.
func (o *profileOffer) running() []profileoffer.Change {
	states, out := o.states(), []profileoffer.Change(nil)
	for i, c := range o.shown.Changes {
		if states[i] == profileoffer.Runs {
			out = append(out, c)
		}
	}
	return out
}

// args are the arguments after qhost that run the approval as it is shown.
func (o *profileOffer) args() []string {
	args := []string{"host", "apply", "--proposal", o.info.ID, "--fingerprint", o.info.Fingerprint, "--expect-effect", o.shown.Effect}
	for _, n := range o.without {
		args = append(args, "--without", strconv.Itoa(n))
	}
	return append(args, "--confirm", "--output", "json")
}

// changed is the approval after its state changed. A change that was left out before stays so, whatever its number is now.
func (o *profileOffer) changed(now profileoffer.Preview) *profileOffer {
	next := &profileOffer{info: o.info, shown: now, again: true}
	for _, c := range now.Changes {
		if slices.ContainsFunc(o.without, func(n int) bool {
			was := o.shown.Changes[n-1]
			return was.Block == c.Block && was.Action == c.Action && slices.Equal(was.Args, c.Args)
		}) {
			next.without = append(next.without, c.Number)
		}
	}
	return next
}
