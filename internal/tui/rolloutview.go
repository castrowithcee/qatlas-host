package tui

import (
	"fmt"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// rolloutRow is what a row of the progress stands for: a stack of a group with its run, or the files without a stack.
type rolloutRow struct {
	item int
	name string
	run  rolloutRun
}

// shownRollout is the progress of the commit while the page shows it, nil otherwise.
func (m *Model) shownRollout() *changeRollout {
	r := &m.chg.ro
	if m.area != areaChanges || !r.open || r.list == nil {
		return nil
	}
	return r
}

// rolloutWords are the words and tones of the states and the results of a group or a stack.
var rolloutWords = map[string]struct {
	id   kittui.TextID
	tone kittui.TextStyle
}{
	"":                 {textProgressWaiting, kittui.StyleHint},
	rollChecking:       {textRollChecking, kittui.StyleActive},
	rollCommitting:     {textRollCommitting, kittui.StyleActive},
	rollRunning:        {textStateRunning, kittui.StyleActive},
	rollSucceeded:      {textResultSucceeded, kittui.StyleOK},
	rollNoRun:          {textRollNoRun, kittui.StyleWarn},
	rollRolledBack:     {textResultRolledBack, kittui.StyleFail},
	rollNotReady:       {textResultNotReady, kittui.StyleWarn},
	rollFailed:         {textResultFailed, kittui.StyleFail},
	rollRollbackFailed: {textResultRollbackFailed, kittui.StyleFail},
	rollUnknown:        {textRollUnknown, kittui.StyleWarn},
	rollInterrupted:    {textRollInterrupted, kittui.StyleWarn},
	rollNotStarted:     {textRollNotStarted, kittui.StyleWarn},
}

// rolloutRows are the rows of the progress: one per stack, and one for the files of a folder without a stack.
func (m *Model) rolloutRows() []rolloutRow {
	var out []rolloutRow
	for i, it := range m.chg.ro.items {
		if len(it.group.Stacks) == 0 {
			out = append(out, rolloutRow{item: i, name: m.groupName(it.group)})
		}
		for _, s := range it.group.Stacks {
			row := rolloutRow{item: i, name: s}
			if j := slices.IndexFunc(it.runs, func(r rolloutRun) bool { return r.Stack == s }); j >= 0 {
				row.run = it.runs[j]
			}
			out = append(out, row)
		}
	}
	return out
}

// rolloutWord is the state of a row in a word, its tone and the reason the command gave. A stack has the result of its
// own run where there is one, else that of its group.
func (m *Model) rolloutWord(row rolloutRow) (word string, tone kittui.TextStyle, reason string) {
	it := m.chg.ro.items[row.item]
	state := it.state
	switch {
	case it.result != "":
		state, reason = it.result, it.reason
		if row.run.Result != "" {
			state, reason = row.run.Result, row.run.Reason
		}
	case state == rollDone:
		state = rollUnknown
	}
	w, ok := rolloutWords[state]
	if !ok {
		return state, kittui.StyleText, reason
	}
	return m.text.Lookup(w.id), w.tone, reason
}

// fillRollout sets the rows of the progress and marks the group the command works on.
func (m *Model) fillRollout() {
	r, t := &m.chg.ro, m.text
	if r.list == nil {
		keys := listKeys()
		keys.Search = "" // the search is the one of the log
		l, err := kittui.NewList(kittui.ListSpec{Menu: true, Columns: []kittui.Column{{Title: textColStack}, {Title: textColResult, Tone: func(cell string) kittui.TextStyle {
			return r.tones[cell]
		}}, {Title: textColReason, Flex: true}}, Keys: keys, Search: kittui.SearchNone, Empty: textChangesNone}, m.keys.Page(onChanges), t)
		if err != nil {
			m.fail(err.Error())
			return
		}
		r.list = l
	}
	r.rows, r.tones = map[kittui.ItemID]rolloutRow{}, map[string]kittui.TextStyle{}
	var items []kittui.ListItem
	at := kittui.ItemID("")
	for i, row := range m.rolloutRows() {
		word, tone, reason := m.rolloutWord(row)
		id := kittui.ItemID(fmt.Sprintf("r%d", i))
		if r.running && row.item == r.at && at == "" {
			at = id
		}
		r.rows[id], r.tones[word] = row, tone
		items = append(items, kittui.ListItem{ID: id, Cells: []string{row.name, word, reason}})
	}
	if err := r.list.SetItems(items); err != nil {
		m.fail(err.Error())
	}
	if at != "" {
		r.list.Select(at)
	}
}

// rolloutLabel names the commit: the group it works on while it runs, what it was about once it ended.
func (m *Model) rolloutLabel() string {
	r, t := &m.chg.ro, m.text
	word := []rune(t.Lookup(textKeyCommit))
	word[0] = unicode.ToUpper(word[0])
	switch {
	case len(r.items) == 1:
		return t.Lookup(textWorkAction, string(word), m.groupName(r.items[0].group))
	case r.running:
		return t.Lookup(textBusyRun, string(word), r.at+1, len(r.items), m.groupName(r.items[r.at].group))
	}
	return t.Lookup(textWorkAction, string(word), t.Lookup(textRollGroups, len(r.items)))
}

// rolloutCounts counts the groups by how they ended: succeeded, and every other way.
func (r *changeRollout) counts() (ok, other int) {
	for _, it := range r.items {
		if it.result == rollSucceeded {
			ok++
		} else {
			other++
		}
	}
	return ok, other
}

// rolloutView draws the progress: the groups with their state, what the marked one came to, and the log of the run
// under way below.
func (m *Model) rolloutView(r *changeRollout, width, height int) string {
	t := m.text
	state := t.Lookup(textProgressRunning, r.at+1, len(r.items))
	if !r.running {
		ok, other := r.counts()
		state = t.Lookup(textRollDone, ok, other)
	}
	head := []string{"  " + m.styles.TitleLine(t.Lookup(textTitleRollout), state, max(width-2, 1)), ""}
	if r.problem != "" {
		c := m.pageCard("rollout.problem", kittui.NoticeError, textCardRollout, r.problem)
		head = append(m.cardsAbove(nil, []tuiparts.Card{c}, nil, width, max(height-minProgressLog, 0)), head...)
	}
	foot := m.rolloutPanel(r, width)
	rows := len(r.rows) + listHead
	log := r.shown.id != ""
	if room := height - len(head) - len(foot); !log || rows+minProgressLog > room {
		rows = room
		if log {
			rows = max(room-minProgressLog, min(minListRows, room))
		}
	}
	rows = max(rows, 1)
	r.list.SetFocused(m.focus() == kittui.ZoneRows)
	lines := append(head, strings.Split(m.listView(r.list, width, rows, len(head)), "\n")...)
	lines = append(lines, foot...)
	if room := height - len(lines) - 1; log && room > 0 {
		lines = append(lines, m.line(detailMargin, kittui.StyleActive, t.Lookup(textProgressLog, r.shown.id), width))
		view, targets := r.view.View(m.styles, width, room)
		m.logPart(r.view, targets, width, room, len(lines))
		lines = append(lines, view)
	}
	out := strings.Split(strings.Join(lines, "\n"), "\n")
	return strings.Join(out[:min(len(out), height)], "\n")
}

// rolloutPanel is the marked row in full: its folder, its commit and run, and the whole reason.
func (m *Model) rolloutPanel(r *changeRollout, width int) []string {
	row, ok := m.selectedRolloutRow()
	if !ok {
		return nil
	}
	it := r.items[row.item]
	word, tone, reason := m.rolloutWord(row)
	return m.framed(row.name, word, width, 0, func(width int) []string {
		lines := []string{m.line(detailIndent, kittui.StyleHint, it.group.folder, width)}
		if it.commit != "" {
			lines = append(lines, m.line(detailIndent, kittui.StyleText, m.text.Lookup(textRollCommit, short(it.commit)), width))
		}
		if row.run.Run != "" {
			lines = append(lines, m.line(detailIndent, kittui.StyleText, m.text.Lookup(textRollRun, row.run.Run), width))
		}
		if reason != "" {
			lines = append(lines, m.wrapped(detailIndent, tone, reason, width)...)
		}
		return lines
	})
}

func (m *Model) selectedRolloutRow() (rolloutRow, bool) {
	r := &m.chg.ro
	id, ok := r.list.Selected()
	row, known := r.rows[id]
	return row, ok && known
}

// rolloutHints are the keys of the progress: enter for the log of the marked run in Runs, the keys of the log below,
// and back to close it. The commit runs on.
func (m *Model) rolloutHints() []kittui.Hint {
	r := &m.chg.ro
	if r.view.Searching() {
		return r.view.Hints()
	}
	var out []kittui.Hint
	if row, ok := m.selectedRolloutRow(); ok && row.run.Run != "" {
		out = append(out, kittui.Hint{Action: actEnter, Label: textKeyLog, Priority: 1})
	}
	if r.shown.id != "" {
		out = append(out, r.view.Hints()...)
	}
	if !slices.ContainsFunc(out, func(h kittui.Hint) bool { return h.Action == actBack }) {
		out = append(out, kittui.Hint{Action: actBack, Label: textAnswerClose, Priority: 1})
	}
	return out
}

// rolloutTyped gives a key to the list of the progress, and to the log below what the list leaves; enter opens the log
// of the run of the marked row in Runs.
func (m *Model) rolloutTyped(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	r := &m.chg.ro
	if r.view.Input() == kittui.InputText {
		return nil, r.view.Update(msg)
	}
	open, handled := r.list.Update(msg)
	if open == "" {
		return nil, handled || r.shown.id != "" && !m.pageKeys().Is(msg, actUp, kittui.InputNavigation) && r.view.Update(msg)
	}
	if row := r.rows[open]; row.run.Run != "" {
		return m.showRuns([]runRef{{id: row.run.Run, stack: row.name, engine: r.items[row.item].group.engine}}), true
	}
	return nil, true
}

// tellRollout says how the commit ended where its progress is not in front: a message with the result of each stack that
// leads to the progress, or over another question a line, so that question keeps its answers.
func (m *Model) tellRollout() {
	if m.shownRollout() != nil && m.modal == nil {
		return
	}
	r, t := &m.chg.ro, m.text
	ok, other := r.counts()
	text := t.Lookup(textRollNotice, ok, other)
	if m.modal != nil {
		m.done(text)
		return
	}
	var details []kittui.DialogLine
	rows := m.rolloutRows()
	for i, row := range rows {
		if i == maxListedTargets {
			details = append(details, kittui.DialogLine{Text: t.Lookup(textTargetsMore, len(rows)-i)})
			break
		}
		word, tone, _ := m.rolloutWord(row)
		if tone == kittui.StyleOK {
			tone = kittui.StyleText // a dialog marks only what went wrong
		}
		details = append(details, kittui.DialogLine{Text: t.Lookup(textProgressNoticeStack, row.name, word), Style: tone})
	}
	dialog, err := m.newDialog(kittui.DialogSpec{Title: textTitleRolloutDone, Question: text, Notice: true, Details: details,
		Answers: []kittui.Answer{{Action: actNo, Label: textAnswerClose}, {Action: actShowLog, Label: textAnswerResult}}, Default: actNo,
		Keys: kittui.DialogKeys{Enter: actEnter}})
	if err != nil {
		m.fail(err.Error())
		return
	}
	m.modal = &modal{kind: modalAsk, screen: titleScreen(textTitleRolloutDone), dialog: dialog,
		on: map[kittui.ActionID]func() tea.Cmd{actShowLog: func() tea.Cmd {
			cmd := m.showTab(areaDeployment, kittui.TabID(areaChanges), false)
			m.chg.ro.open = true
			return cmd
		}}}
}
