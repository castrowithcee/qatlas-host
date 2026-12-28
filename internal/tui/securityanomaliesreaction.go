package tui

import (
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/breakin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The Unusual activity page holds the switch of the automatic reaction to a suspicion of a break-in, and shows below a
// suspicion what Qatlas Host did by itself.

// formReaction is the form that switches the automatic reaction and sets how long it blocks.
const formReaction formKind = 977

const (
	fieldReactionOn   = "reaction"
	fieldReactionTime = "blocktime"
)

// shortDuration writes d in the largest unit that holds it whole, as the form takes it back.
func shortDuration(d time.Duration) string {
	switch {
	case d%time.Hour == 0:
		return strconv.Itoa(int(d/time.Hour)) + "h"
	case d%time.Minute == 0:
		return strconv.Itoa(int(d/time.Minute)) + "m"
	}
	return strconv.Itoa(int(d/time.Second)) + "s"
}

// spokenDuration is d for a person, such as "1 h" or "90 min".
func spokenDuration(d time.Duration) string {
	s := shortDuration(d)
	n, unit := s[:len(s)-1], s[len(s)-1:]
	if unit == "m" {
		unit = "min"
	}
	return n + " " + unit
}

// reactionCards say that the switch cannot be read.
func (m *Model) reactionCards() []tuiparts.Card {
	if !m.sec.an.read || m.sec.an.res.Reaction != nil {
		return nil
	}
	return []tuiparts.Card{reloadable(m.pageCard("reaction.unreadable", kittui.NoticeWarning, textReactionUnread, m.text.Lookup(textReactionUnreadDo)))}
}

// reactionLines say whether the automatic reaction is on; empty while it cannot be read, which stands on a card.
func (m *Model) reactionLines(width int) []string {
	r := m.sec.an.res.Reaction
	switch {
	case r == nil:
		return nil
	case r.On:
		return m.wrapped(detailMargin, kittui.StyleText, m.text.Lookup(textReactionOn, spokenDuration(time.Duration(r.BlockSeconds)*time.Second)), width)
	}
	return m.wrapped(detailMargin, kittui.StyleHint, m.text.Lookup(textReactionOff), width)
}

// openReactionForm asks whether the reaction is on and how long it blocks an address.
func (m *Model) openReactionForm() tea.Cmd {
	r := m.sec.an.res.Reaction
	if r == nil {
		return nil
	}
	block := time.Duration(r.BlockSeconds) * time.Second
	if block <= 0 {
		block = breakin.DefaultBlockTime
	}
	f := m.newSettingsForm(formReaction, textTitleReaction, []kittui.FormField{
		tuiparts.ChoiceField(fieldReactionOn, textFieldReaction, textHintReaction,
			[]kittui.Choice{choice("off", textReactionChoiceOff), choice("on", textReactionChoiceOn)}, onOff(r.On)),
		textField(fieldReactionTime, textFieldReactionTime, textHintReactionTime, shortDuration(block)),
	})
	if f != nil {
		f.form.SetLead(textLeadReaction)
	}
	return m.openForm(f)
}

// submitReaction turns the form into the question of the root command.
func (m *Model) submitReaction(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	set := breakin.Setting{On: v[fieldReactionOn].Choice == "on"}
	t := m.text
	a := hostAsk{id: hostchange.ActionSecurityReaction, then: func(bool) tea.Cmd { return m.readAnomalies() }}
	if set.On {
		d, err := recipe.ParseDuration(strings.TrimSpace(v[fieldReactionTime].Text))
		if err != nil || breakin.CheckBlockTime(d) != nil {
			f.problems(m.bad(fieldReactionTime, textProblemReactionTime))
			return nil
		}
		set.BlockTime = d
		a.question, a.danger = t.Lookup(textAskReactionOn), true
		a.lead = []kittui.DialogLine{
			{Text: t.Lookup(textReactionDoes, spokenDuration(d))},
			{Text: t.Lookup(textReactionLockout), Style: kittui.StyleWarn},
			{Text: t.Lookup(textReactionLimits, breakin.MaxPerHour)},
		}
	} else {
		a.question = t.Lookup(textAskReactionOff)
		a.lead = []kittui.DialogLine{{Text: t.Lookup(textReactionStops)}}
	}
	a.args = hostchange.SecurityReactionArgs(set)[1:]
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}

// reactionCells are the cells of a change Qatlas Host made by itself, below its suspicion.
func (m *Model) reactionCells(r control.HostReaction) []string {
	return []string{"", m.text.Lookup(textAnoDone), "", m.reactionText(r), ""}
}

// reactionText says what Qatlas Host did.
func (m *Model) reactionText(r control.HostReaction) string {
	arg := ""
	if len(r.Args) > 0 {
		arg = r.Args[0]
	}
	switch r.Action {
	case hostchange.ActionSessionEnd:
		return m.text.Lookup(textAnoDidSession, arg)
	case hostchange.ActionAddressBlock:
		if r.Until.IsZero() {
			return m.text.Lookup(textAnoDidBlock, arg)
		}
		return m.text.Lookup(textAnoDidBlockUntil, arg, r.Until.In(m.loc).Format("2006-01-02 15:04"))
	}
	return r.Action
}

// reactionNext says how to lift a block, or that there is nothing to take back.
func (m *Model) reactionNext(r control.HostReaction) string {
	switch {
	case r.Action == hostchange.ActionSessionEnd:
		return m.text.Lookup(textAnoNextSession)
	case r.Action != hostchange.ActionAddressBlock:
		return ""
	case !r.Until.IsZero() && !r.Until.After(m.now()):
		return m.text.Lookup(textAnoBlockOver)
	case r.JournalID == "":
		return ""
	}
	return m.text.Lookup(textAnoLift, r.JournalID)
}

// reactedLines say what was done for a suspicion and what comes next.
func (m *Model) reactedLines(reactions []control.HostReaction, width int) (lines []string) {
	for _, r := range reactions {
		text := m.reactionText(r) + ". " + m.reactionNext(r)
		lines = append(lines, m.wrapped(detailMargin, kittui.StyleWarn, kittui.Escape(strings.TrimSpace(text)), width)...)
	}
	return lines
}
