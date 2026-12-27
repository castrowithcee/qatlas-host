package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The automatic updates on Host > Updates: the page shows what is set up, and e sets them up or takes over what
// the system already runs. The change goes through host apply with a question in plain words; the package is
// installed only when the person confirmed that question.

// formAutoUpdates is the form that chooses the updates and the restart.
const formAutoUpdates formKind = formControl + 1

const (
	fieldAutoSelect = "select"
	fieldAutoReboot = "reboot"
)

// autoPage is what the updates page holds about the automatic updates and the schedule place they run in.
type autoPage struct {
	auto  pkgmgr.AutoUpdates
	sched ScheduleInfo
	err   error
}

// autoReader reads the automatic updates and the schedule beside the updates; the closure is for the goroutine
// of the read and takes what it needs off the model now.
func (m *Model) autoReader() func(ctx context.Context) autoPage {
	src, backend := m.autoSrc, m.backend
	if src == nil {
		src = func(ctx context.Context) (pkgmgr.AutoUpdates, error) { return pkgmgr.ReadAuto(ctx, pkgmgr.SystemEnv()) }
	}
	return func(ctx context.Context) autoPage {
		var p autoPage
		p.auto, p.err = src(ctx)
		if backend != nil {
			p.sched = readSchedule(ctx, backend)
		}
		return p
	}
}

// autoPlace is the place of the updates of the host in the schedule; false when the schedule has none to give.
func (p autoPage) autoPlace() (SchedulePlace, bool) {
	if p.sched.Problem != "" {
		return SchedulePlace{}, false
	}
	i := slices.IndexFunc(p.sched.Places, func(pl SchedulePlace) bool { return pl.Name == placeHostUpdates })
	if i < 0 {
		return SchedulePlace{}, false
	}
	return p.sched.Places[i], true
}

// autoReady says the page can set the automatic updates up: they were read and a package manager knows them.
func (m *Model) autoReady() bool {
	p := &m.sys.upd
	return p.read && p.ov.Supported && p.auto.err == nil && p.auto.auto.Supported
}

func (m *Model) onOff(on bool) string {
	if on {
		return m.text.Lookup(textAutoOn)
	}
	return m.text.Lookup(textAutoOff)
}

func (m *Model) selectWord(sel string) string {
	if sel == pkgmgr.SelectAll {
		return m.text.Lookup(textAutoSelAll)
	}
	return m.text.Lookup(textAutoSelSec)
}

// askBootWord is the restart as the question of the setup names it.
func (m *Model) askBootWord(on bool) string {
	if on {
		return m.text.Lookup(textAskAutoBootOn)
	}
	return m.text.Lookup(textAskAutoBootOff)
}

func (m *Model) rebootWord(on bool) string {
	if on {
		return m.text.Lookup(textAutoRebootOn)
	}
	return m.text.Lookup(textAutoRebootOff)
}

// autoCards are what is wrong with the automatic updates: their setting or the schedule cannot be read, or those qhost
// set up do not run.
func (m *Model) autoCards() []tuiparts.Card {
	t, p := m.text, m.sys.upd.auto
	switch {
	case p.err != nil:
		return []tuiparts.Card{m.failedCard("auto.failed", t.Lookup(textCardAutoFailed), p.err.Error(), false)}
	case !p.auto.Supported:
		return nil
	}
	var cards []tuiparts.Card
	if p.off() {
		cards = append(cards, tuiparts.Card{ID: "auto.off", Kind: kittui.NoticeWarning, Title: t.Lookup(textAutoStOwnOff),
			Text: t.Lookup(textCardAutoOffDo), Button: pageButton(actEdit, textKeyAutoUpdates)})
	}
	if _, placed := p.autoPlace(); !placed {
		text := t.Lookup(textCardAutoNoPlDo)
		if p.sched.Problem != "" {
			text += "\n" + p.sched.Problem
		}
		cards = append(cards, tuiparts.Card{ID: "auto.noplace", Kind: kittui.NoticeWarning, Title: t.Lookup(textCardAutoNoPlace), Text: text, Button: reloadButton()})
	}
	return cards
}

// off says that qhost set the automatic updates up and they do not run.
func (p autoPage) off() bool { return p.auto.Own != nil && !p.auto.Active }

// autoLines is what was found in one sentence; none where a card says it.
func (m *Model) autoLines(width int) []string {
	t, p := m.text, m.sys.upd.auto
	switch {
	case p.err != nil, p.auto.Supported && p.off():
		return nil
	case !p.auto.Supported:
		return []string{m.line(detailMargin, kittui.StyleText, t.Lookup(textAutoNone), width)}
	}
	found := m.autoFound()
	text := t.Lookup(found.short, found.shortArgs...)
	if a := p.auto; a.Own != nil {
		if place, placed := p.autoPlace(); placed {
			days := m.dayPhrase(place.Days)
			text = t.Lookup(textAutoLineOwn, m.selectWord(a.Own.Select), days, place.Start, p.sched.Zone, m.restartWord(a.Own.Reboot))
			if detailMargin+lipgloss.Width(text) > width {
				text = t.Lookup(textAutoLineOwnShort, days, place.Start, p.sched.Zone)
			}
		}
	}
	return []string{m.line(detailMargin, kittui.StyleText, text, width)}
}

// autoLead is everything found, for the form of the automatic updates: the state, the time of their place and what
// was set before where qhost did not set it.
func (m *Model) autoLead() kittui.TextID {
	t, p := m.text, m.sys.upd.auto
	a, found := p.auto, m.autoFound()
	parts := []string{t.Lookup(found.full, found.args...)}
	if place, ok := p.autoPlace(); ok {
		id := textAutoTimeWill
		if a.Own != nil {
			id = textAutoTime
		}
		parts = append(parts, t.Lookup(id, m.dayPhrase(place.Days), place.Start, p.sched.Zone))
	}
	if a.Own == nil && a.Installed {
		parts = append(parts, t.Lookup(textAutoBefore, m.periodicWord(a), m.runTimer(a).Unit, m.timerWord(m.runTimer(a))))
	}
	return dataLabel(kittui.Escape(strings.Join(parts, " ")))
}

// autoState is what was found, as the line of the page and the sentences of the form.
type autoState struct {
	short, full     kittui.TextID
	shortArgs, args []any
}

// autoFound tells who runs the automatic updates of a host that supports them.
func (m *Model) autoFound() autoState {
	a := m.sys.upd.auto.auto
	pkg := []any{a.Package}
	switch {
	case a.Own != nil && a.Active:
		return autoState{textAutoStOwn, textAutoOwn, nil, []any{m.selectWord(a.Own.Select), m.rebootWord(a.Own.Reboot)}}
	case a.Own != nil:
		return autoState{textAutoStOwnOff, textAutoOwnOff, nil, []any{m.selectWord(a.Own.Select), m.rebootWord(a.Own.Reboot)}}
	case !a.Installed:
		return autoState{textAutoStMissing, textAutoMissing, nil, pkg}
	case a.Active:
		return autoState{textAutoStForeign, textAutoForeign, pkg, pkg}
	}
	return autoState{textAutoStIdle, textAutoIdle, nil, pkg}
}

func (m *Model) restartWord(on bool) string {
	if on {
		return m.text.Lookup(textAutoRestartOn)
	}
	return m.text.Lookup(textAutoRestartOff)
}

// runTimer is the timer that starts the run, the last of the timers the backend lists. Where that one does not
// run but a variant of it does, the variant is the one in use.
func (m *Model) runTimer(a pkgmgr.AutoUpdates) pkgmgr.TimerState {
	if len(a.Timers) == 0 {
		return pkgmgr.TimerState{}
	}
	run := a.Timers[len(a.Timers)-1]
	for _, v := range a.Variants {
		if run.Active != "active" && v.Active == "active" {
			return v
		}
	}
	return run
}

// periodicWord is whether the system's own setting switches the daily run on.
func (m *Model) periodicWord(a pkgmgr.AutoUpdates) string {
	on, known := a.RunSwitch()
	if !known {
		return m.text.Lookup(textAutoUnknown)
	}
	return m.onOff(on)
}

func (m *Model) timerWord(s pkgmgr.TimerState) string {
	if s.Active == "" {
		return m.text.Lookup(textAutoUnknown)
	}
	return s.Active
}

// autoAction is e on the updates page, the setup of the automatic updates; nil for another key or while they
// cannot be set up.
func (m *Model) autoAction(id kittui.ActionID) func() tea.Cmd {
	if id != actEdit || !m.autoReady() {
		return nil
	}
	return m.openAutoForm
}

// autoButtons is the button of the setup of the automatic updates, while they can be set up.
func (m *Model) autoButtons() []kittui.Hint {
	if m.autoReady() {
		return []kittui.Hint{pageButton(actEdit, textKeyAutoUpdates)}
	}
	return nil
}

// openAutoForm opens the form with what is set now, or with the safe start: security updates, no restart.
func (m *Model) openAutoForm() tea.Cmd {
	p := m.sys.upd.auto
	if _, ok := p.autoPlace(); !ok {
		m.warn(m.text.Lookup(textAutoNoPlace, p.sched.Problem))
		return nil
	}
	sel, reboot := pkgmgr.SelectSecurity, choiceNo
	if p.auto.Own != nil {
		sel = p.auto.Own.Select
		if p.auto.Own.Reboot {
			reboot = choiceYes
		}
	}
	form := m.newSettingsForm(formAutoUpdates, textTitleAuto, []kittui.FormField{
		choiceField(fieldAutoSelect, textFieldAutoSel, textHintAutoSel,
			[]kittui.Choice{choice(pkgmgr.SelectSecurity, textAutoSelSec), choice(pkgmgr.SelectAll, textAutoSelAll)}, sel),
		choiceField(fieldAutoReboot, textFieldAutoBoot, textHintAutoBoot, yesNoChoices(), reboot),
	})
	if form == nil {
		return nil
	}
	form.form.SetLead(m.autoLead())
	return m.openForm(form)
}

// autoAskLead are the notes of the question of the setup: when it runs, which files it writes and what it installs
// or keeps.
func (m *Model) autoAskLead(auto pkgmgr.AutoUpdates, place SchedulePlace, req hostchange.AutoSetupRequest) []kittui.DialogLine {
	t := m.text
	lead := []kittui.DialogLine{{Text: t.Lookup(textAskAutoWhen, m.dayPhrase(place.Days), place.Start, req.Zone)},
		{Text: t.Lookup(textAskAutoFiles)}}
	for _, path := range pkgmgr.AutoPathsOf(auto.Backend) {
		lead = append(lead, kittui.DialogLine{Prefix: "  ", Text: path, Style: kittui.StyleHint})
	}
	for _, v := range auto.Variants {
		if v.Active == "active" || v.Enabled == "enabled" {
			lead = append(lead, kittui.DialogLine{Text: t.Lookup(textAskAutoVariant, v.Unit), Style: kittui.StyleWarn})
		}
	}
	switch {
	case req.Install:
		lead = append(lead, kittui.DialogLine{Text: t.Lookup(textAskAutoInstall, auto.Package), Style: kittui.StyleWarn})
	case auto.Own == nil:
		lead = append(lead, kittui.DialogLine{Text: t.Lookup(textAskAutoKeep, auto.Package)})
	}
	return lead
}

// submitAutoUpdates asks for the setup of the chosen updates. The question names the files, what stays and, where it
// applies, the installation and the restart; only y passes install and runs it.
func (m *Model) submitAutoUpdates(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	t, p := m.text, m.sys.upd.auto
	place, ok := p.autoPlace()
	if !ok {
		f.problem(t.Lookup(textAutoNoPlace, p.sched.Problem), t.Lookup(textFormFix))
		return nil
	}
	var hour, minute int
	if _, err := fmt.Sscanf(place.Start, "%d:%d", &hour, &minute); err != nil {
		f.problem(t.Lookup(textAutoNoPlace, place.Start), t.Lookup(textFormFix))
		return nil
	}
	req := hostchange.AutoSetupRequest{Select: string(v[fieldAutoSelect].Choice), Reboot: v[fieldAutoReboot].Choice == choiceYes,
		Days: place.Days, Start: hour*60 + minute, Zone: p.sched.Zone, Install: !p.auto.Installed}
	lead := m.autoAskLead(p.auto, place, req)
	a := hostAsk{id: hostchange.ActionUpdatesAutoSetup, args: hostchange.AutoSetupArgs(req), lead: lead,
		question: t.Lookup(textAskAuto, m.selectWord(req.Select), m.askBootWord(req.Reboot)),
		then:     func(bool) tea.Cmd { return m.readUpdates() }}
	if req.Reboot {
		a.risk = t.Lookup(textRiskAutoReboot)
	}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}
