package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/host/profilehost"
	"github.com/castrowithcee/qatlas-host/internal/host/profileoffer"
)

// formOfferPassword asks for the initial password of the administrator that a proposed profile creates.
const formOfferPassword formKind = 998

// confirmProfileOffer runs the approval, after the initial password where a change creates an administrator.
func (m *Model) confirmProfileOffer(o *profileOffer) tea.Cmd {
	if _, ok := o.newAdmin(); !ok {
		return m.startProfileOffer(o, nil)
	}
	f := m.newSettingsForm(formOfferPassword, textTitleDriftPassword, []kittui.FormField{
		maskedField(fieldUserFirst, textFieldInitial, textHintInitial),
		maskedField(fieldUserRepeat, textFieldRepeat, textHintRepeat),
	})
	if f == nil {
		return nil
	}
	f.offer = o
	f.form.SetLead(textLeadDriftPassword)
	return m.openForm(f)
}

// newAdmin is the change that needs an initial password; a profile names one administrator at most.
func (o *profileOffer) newAdmin() (profile.Step, bool) {
	for _, c := range o.running() {
		if c.Password {
			return c.Step, true
		}
	}
	return profile.Step{}, false
}

// submitOfferPassword checks the password as the change will and asks once more before the run.
func (m *Model) submitOfferPassword(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	first := v[fieldUserFirst].Text
	if ps := m.secretProblems(first, v[fieldUserRepeat].Text); len(ps) > 0 {
		f.problems(ps...)
		return nil
	}
	o, password := f.offer, []byte(first)
	step, _ := o.newAdmin()
	input, err := profilehost.Input(step, password)
	if err == nil {
		_, err = m.hostRegistry().Describe(step.Action, step.Args, input)
	}
	clear(input)
	if err != nil {
		clear(password)
		f.problem(err.Error(), m.text.Lookup(textFormFix))
		return nil
	}
	t := m.text
	ask, what := textAskOfferRun, textWhatOffer
	if o.shown.Rest() {
		ask, what = textAskOfferRestRun, textWhatOfferRest
	}
	m.askCommands(textTitleOfferApprove, t.Lookup(ask, o.shown.Station, m.layerLabel(o.shown.Layer), len(o.running())),
		t.Lookup(what), false, o.givesAccess(), nil, []string{sudoCommand(o.args())},
		func() tea.Cmd { return m.startProfileOffer(o, password) }, func() { clear(password) })
	m.dropForm()
	return nil
}

// startProfileOffer runs the approval, after the question about a newer release where a recipe is installed.
func (m *Model) startProfileOffer(o *profileOffer, password []byte) tea.Cmd {
	run := func() tea.Cmd {
		done := func(r sudoRun) tea.Cmd { return m.profileOfferRan(o, r) }
		if password == nil {
			return m.runSudoLive(o.args(), done)
		}
		req := HostRequest{Args: o.args(), Secret: append(slices.Clone(password), '\n')}
		return m.runHostSecret(req, [][]byte{password}, func(out []byte, err error) tea.Cmd {
			return done(sudoRun{out: out, problem: m.sudoProblem(out, err), code: commandCode(err)})
		})
	}
	if slices.ContainsFunc(o.running(), func(c profileoffer.Change) bool { return installsRecipe(hostAsk{id: c.Action}) }) {
		return m.beforeInstall(run, func() { clear(password) })
	}
	return run()
}

// offerRow is what the command reports of the assignment, with the number 0, and of each change.
type offerRow struct {
	Change    int    `json:"change"`
	Result    string `json:"result"`
	JournalID string `json:"journal_id"`
	Error     string `json:"error"`
	RevertAt  string `json:"revert_at"`
}

// profileOfferRan takes the end of the run: its report, or the new state where something changed since it was shown and
// so nothing ran.
func (m *Model) profileOfferRan(o *profileOffer, r sudoRun) tea.Cmd {
	var rows []offerRow
	// A rest without any change left has no row.
	if r.decode(&rows) && (len(rows) > 0 || o.shown.Rest()) {
		m.decided()
		m.showOfferResult(o, rows)
		return m.afterProfileOffer()
	}
	if now, ok := decodeOffer(r, o.info); ok {
		return m.showProfileOffer(o.changed(now))
	}
	m.hostNotice(m.text.Lookup(textHostChangeFailed), []kittui.DialogLine{{Text: r.problem, Style: kittui.StyleWarn}})
	return m.afterProfileOffer()
}

// afterProfileOffer reads the host again. The Profiles page compares anew when it is shown.
func (m *Model) afterProfileOffer() tea.Cmd {
	m.set.profiles.loaded, m.set.profilePage.drift, m.set.profilePage.byRoot = false, nil, false
	// A change can show or hide an area of the interface.
	m.readChoice()
	return tea.Batch(m.loadSystem(true), m.afterHostChange(), m.readRevert())
}

// The results of a change that did not run and is no profileoffer.State.
const offerNotReached = "not-reached"

// showOfferResult tells what was matched, what failed and what stays open, with the way to the Profiles page.
func (m *Model) showOfferResult(o *profileOffer, rows []offerRow) {
	t := m.text
	byChange := map[int]offerRow{}
	for _, r := range rows {
		byChange[r.Change] = r
	}
	matched, failed, open := 0, 0, len(o.shown.Open)
	for _, c := range o.shown.Changes {
		switch byChange[c.Number].Result {
		case hostchange.ResultApplied:
			matched++
		case string(profileoffer.LeftOut), string(profileoffer.Waits), offerNotReached, "":
			open++
		default:
			failed++
		}
	}
	md := &modal{question: t.Lookup(textOfferDone, m.layerLabel(o.shown.Layer), matched, failed, open), consequence: t.Lookup(textOfferDoneRest)}
	if o.shown.Rest() {
		md.question = t.Lookup(textOfferRestDone, m.layerLabel(o.shown.Layer), matched, failed, open)
	}
	switch {
	case !o.shown.Rest() && byChange[0].Result != hostchange.ResultApplied:
		md.question, md.consequence = t.Lookup(textOfferNotAssigned, m.layerLabel(o.shown.Layer)), t.Lookup(textOfferNotAssignedNote)
	case failed+open == 0:
		md.consequence = t.Lookup(textOfferDoneAll)
	}
	md.body = func(width int) []string { return m.offerResultLines(o, byChange, width) }
	md.choose = func() tea.Cmd { return m.openTab(areaPlatform, kittui.TabID(pageProfiles)) }
	m.openOfferSheet(md, kittui.DialogSpec{Title: textTitleOfferDone, Notice: true, Details: dialogLines([]string{md.consequence}),
		Answers: []kittui.Answer{{Action: actChoose, Label: textAnswerOfferProfiles}, {Action: actNo, Label: textAnswerClose}}})
}

func (m *Model) offerResultLines(o *profileOffer, rows map[int]offerRow, width int) []string {
	t := m.text
	var lines []string
	if r := rows[0]; r.Error != "" {
		lines = append(append(lines, ""), m.wrapped(detailIndent, kittui.StyleWarn, r.Error, width)...)
	}
	for _, c := range o.shown.Changes {
		r := rows[c.Number]
		word, tone := t.Lookup(textOfferFailed), kittui.StyleFail
		switch r.Result {
		case hostchange.ResultApplied:
			word, tone = t.Lookup(textOfferMatched), kittui.StyleOK
			if r.RevertAt != "" {
				word, tone = t.Lookup(textOfferConfirm), kittui.StyleWarn
			}
		case string(profileoffer.LeftOut):
			word, tone = t.Lookup(textOfferOpenLeftOut), kittui.StyleHint
		case string(profileoffer.Waits):
			word, tone = t.Lookup(textOfferOpenWaits), kittui.StyleWarn
		case offerNotReached, "":
			word, tone = t.Lookup(textOfferOpenNotReached), kittui.StyleWarn
		}
		lines = append(lines, "", m.pair(detailMargin, t.Lookup(textOfferChange, c.Number, len(o.shown.Changes), c.Block, c.Action), word, tone, width))
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, c.Sentence, width)...)
		if r.Error != "" {
			lines = append(lines, m.wrapped(detailIndent, kittui.StyleWarn, r.Error, width)...)
		}
		if r.JournalID != "" && r.Result == hostchange.ResultApplied {
			style, text := m.offerDone(c, r)
			lines = append(lines, m.wrapped(detailIndent, style, text, width)...)
		}
	}
	return append(lines, m.openLines(o.shown, width)...)
}

// offerDone is how a change that stands is undone, or how one that is taken back is confirmed.
func (m *Model) offerDone(c profileoffer.Change, r offerRow) (kittui.TextStyle, string) {
	t, id := m.text, kittui.Escape(r.JournalID)
	switch {
	case r.RevertAt != "":
		if back := m.offerNotes(c).doneBack; back != nil {
			return kittui.StyleWarn, back(id)
		}
		return kittui.StyleWarn, t.Lookup(textHostDoneBack, id, sshRevertAfter)
	case c.NotReversible != "":
		return kittui.StyleHint, t.Lookup(textHostDoneFinal)
	}
	return kittui.StyleHint, t.Lookup(textHostDoneUndo, id)
}
