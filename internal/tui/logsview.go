package tui

import (
	"strconv"
	"strings"
	"time"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostlogs"
)

// fillLogs builds the lists of the page from what was read last, with the translator of now, and keeps cursor and
// search of a list that was there before.
func (m *Model) fillLogs() {
	p, t := &m.sys.logs, m.text
	groups, err := kittui.NewList(kittui.ListSpec{Columns: []kittui.Column{
		{Title: textColService}, {Title: textColErrors, Right: true}, {Title: textColWarnings, Right: true},
		{Title: textColLast, Optional: true}, {Title: textColMeaning, Flex: true, Optional: true}},
		Keys: listKeys(), Search: kittui.SearchByKey, Empty: textLogsNoGroups}, m.keys.Page(onLogs), t)
	if err == nil {
		var items []kittui.ListItem
		if p.sum != nil {
			for _, g := range p.sum.Groups {
				items = append(items, kittui.ListItem{ID: kittui.ItemID(g.Service), Cells: []string{g.Service,
					strconv.Itoa(g.Errors), strconv.Itoa(g.Warnings), m.logsTime(g.Last, false), m.logsMeaning(g)}})
			}
		}
		err = refill(&p.groups, groups, items)
	}
	if err != nil {
		m.failure = t.Lookup(kittui.TextError, err.Error())
		return
	}
	failed, warned := t.Lookup(textLogsLvlError), t.Lookup(textLogsLvlWarning)
	tone := func(cell string) kittui.TextStyle {
		switch cell {
		case failed:
			return kittui.StyleFail
		case warned:
			return kittui.StyleWarn
		}
		return kittui.StyleText
	}
	entries, err := kittui.NewList(kittui.ListSpec{Columns: []kittui.Column{
		{Title: textColTime}, {Title: textColLevel, Tone: tone}, {Title: textColService, Optional: true},
		{Title: textColMessage, Flex: true}},
		Keys: listKeys(), Search: kittui.SearchByKey, Empty: textLogsNoEntries}, m.keys.Page(onLogs), t)
	if err == nil {
		var items []kittui.ListItem
		if p.full != nil {
			for i, e := range p.full.Entries {
				items = append(items, kittui.ListItem{ID: kittui.ItemID(strconv.Itoa(i)), Cells: []string{m.logsTime(e.Time, true),
					m.logsLevel(e), e.Service, e.Message}})
			}
		}
		err = refill(&p.entries, entries, items)
	}
	if err != nil {
		m.failure = t.Lookup(kittui.TextError, err.Error())
	}
}

// refill puts fresh in the place of *l with items, keeping the cursor and search of the list it replaces.
func refill(l **kittui.List, fresh *kittui.List, items []kittui.ListItem) error {
	fresh.SetFocused(true)
	if err := fresh.SetItems(items); err != nil {
		return err
	}
	if *l != nil {
		remember(*l).restore(fresh)
	}
	*l = fresh
	return nil
}

// logsTime is a time of the journal in the time zone of the interface, with seconds for an entry.
func (m *Model) logsTime(at time.Time, seconds bool) string {
	if seconds {
		return at.In(m.loc).Format("2006-01-02 15:04:05")
	}
	return at.In(m.loc).Format("2006-01-02 15:04")
}

var logsLevels = map[string]kittui.TextID{"error": textLogsLvlError, "warning": textLogsLvlWarning,
	"notice": textLogsLvlNotice, "info": textLogsLvlInfo, "debug": textLogsLvlDebug}

func (m *Model) logsLevel(e hostlogs.Entry) string { return m.text.Lookup(logsLevels[e.Level()]) }

// logsMeaning is the titles of the explanations of a group in the language of the interface.
func (m *Model) logsMeaning(g hostlogs.Group) string {
	var titles []string
	for _, e := range g.Explanations {
		titles = append(titles, e.Title.In(string(m.lang)))
	}
	if len(titles) == 0 {
		return m.text.Lookup(textNoValue)
	}
	return strings.Join(titles, "; ")
}

// selectedLogsGroup is the group under the cursor of the summary.
func (m *Model) selectedLogsGroup() (hostlogs.Group, bool) {
	p := &m.sys.logs
	if p.showFull || p.sum == nil {
		return hostlogs.Group{}, false
	}
	id, ok := p.groups.Selected()
	for _, g := range p.sum.Groups {
		if ok && kittui.ItemID(g.Service) == id {
			return g, true
		}
	}
	return hostlogs.Group{}, false
}

// selectedLogsEntry is the entry under the cursor of the full view.
func (m *Model) selectedLogsEntry() (hostlogs.Entry, bool) {
	p := &m.sys.logs
	if !p.showFull || p.full == nil {
		return hostlogs.Entry{}, false
	}
	id, ok := p.entries.Selected()
	i, err := strconv.Atoi(string(id))
	if !ok || err != nil || i < 0 || i >= len(p.full.Entries) {
		return hostlogs.Entry{}, false
	}
	return p.full.Entries[i], true
}

// logsCommand is the command the page reads with, as it runs.
func (m *Model) logsCommand(full bool) string {
	cmd := sudoCommand(m.sys.logs.filter.args(full))
	if m.euid() == 0 {
		cmd = strings.TrimPrefix(cmd, "sudo ")
	}
	return cmd
}

// logsView draws the page: before a read the way to read it, then the summary or the full view, each with the
// command it was read with, its list and the marked row in full below it.
func (m *Model) logsView(width, height int) string {
	p, t := &m.sys.logs, m.text
	l := p.shown()
	if l == nil {
		text := t.Lookup(textLogsHint, int(m.sudoLimit().Minutes()))
		switch {
		case p.reading:
			text = t.Lookup(textLogsReading)
		case m.euid() == 0:
			text = t.Lookup(textLogsHintRoot)
		}
		lines := m.wrapped(detailMargin, kittui.StyleHint, text, width)
		return strings.Join(lines[:min(len(lines), height)], "\n")
	}
	head, detail := m.logsHead(width), []string(nil)
	head = head[:min(len(head), max(height-minListRows, 0))]
	if room := height - len(head) - minListRows; room >= 3 {
		if g, ok := m.selectedLogsGroup(); ok {
			detail = m.framed(g.Service, "", width, room, func(w int) []string { return m.logsGroupLines(g, w) })
		}
		if e, ok := m.selectedLogsEntry(); ok {
			detail = m.framed(e.Service, m.logsTime(e.Time, true), width, room, func(w int) []string { return m.logsEntryLines(e, w) })
		}
	}
	view := m.listView(l, width, max(height-len(head)-len(detail), 1), len(head))
	return strings.Join(append(append(head, view), detail...), "\n")
}

// logsHead are the lines above the list: what it shows, read with which command, and whether entries were left out.
func (m *Model) logsHead(width int) []string {
	p, t := &m.sys.logs, m.text
	var lines []string
	truncated := false
	if p.showFull {
		f := p.full
		lines = m.wrapped(detailMargin, kittui.StyleText, t.Lookup(textLogsFullHead, f.Page.Page, f.Pages, f.Total, m.logsFilterText()), width)
		truncated = f.Truncated
	} else {
		s := p.sum
		lines = m.wrapped(detailMargin, kittui.StyleText, t.Lookup(textLogsSumHead, s.Errors, s.Warnings,
			m.logsTime(s.Since, false), m.logsTime(s.Until, false)), width)
		truncated = s.Truncated
	}
	lines = append(lines, m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textLogsReadWith, m.logsCommand(p.showFull)), width)...)
	if truncated {
		lines = append(lines, m.wrapped(detailMargin, kittui.StyleWarn, t.Lookup(textLogsTruncated), width)...)
	}
	return append(lines, "")
}

// logsFilterText names the filter of the full view in words.
func (m *Model) logsFilterText() string {
	f, t := m.sys.logs.filter, m.text
	or := func(v string, none kittui.TextID) string {
		if v == "" {
			return t.Lookup(none)
		}
		return v
	}
	level := t.Lookup(textLogsAll)
	if id, ok := logsLevelChoices[f.level]; ok && f.level != "" {
		level = t.Lookup(id)
	}
	return t.Lookup(textLogsFilterLine, or(f.service, textLogsAll), level, or(f.since, textLogsSinceDefault),
		or(f.until, textLogsNow), or(f.text, textNoValue))
}

// logsGroupLines describe a group of the summary: its times, its example and what its known patterns mean.
func (m *Model) logsGroupLines(g hostlogs.Group, width int) []string {
	t := m.text
	lines := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textLogsFirstLast, m.logsTime(g.First, true), m.logsTime(g.Last, true)), width)
	lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textLogsExample, m.logsLevel(g.Example), g.Example.Message), width)...)
	lines = append(lines, m.logsExplanationLines(g.Explanations, width)...)
	if len(g.Explanations) == 0 {
		lines = append(lines, "")
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textLogsNoPattern), width)...)
	}
	return lines
}

// logsEntryLines are the whole message of an entry and what a known pattern in it means.
func (m *Model) logsEntryLines(e hostlogs.Entry, width int) []string {
	lines := m.wrapped(detailIndent, kittui.StyleText, m.logsLevel(e)+": "+e.Message, width)
	return append(lines, m.logsExplanationLines(hostlogs.Explain([]string{e.Message}), width)...)
}

func (m *Model) logsExplanationLines(es []hostlogs.Explanation, width int) []string {
	var lines []string
	lang := string(m.lang)
	for _, e := range es {
		lines = append(lines, "")
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleWarn, e.Title.In(lang), width)...)
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, e.Text.In(lang), width)...)
	}
	return lines
}

// logsFooter is the key line of the page.
func (m *Model) logsFooter(own, common, nav []kittui.Hint) []kittui.Hint {
	p := &m.sys.logs
	l := p.shown()
	if l == nil {
		return append(own, common...)
	}
	own = append(own, m.logsHints()...)
	if !p.showFull {
		return m.listFooter(l, len(p.sum.Groups), textKeyLogsEntries, append(own, common...), nav)
	}
	switch {
	case l.Searching():
		return []kittui.Hint{{Action: actEnter, Label: textFilterKeep}, {Action: actBack, Label: textFilterClear}}
	case l.Query() != "":
		own = append(own, kittui.Hint{Action: actBack, Label: textFilterClear})
	default:
		own = append(own, kittui.Hint{Action: actBack, Label: textKeyLogsSummary, Priority: 1})
	}
	own = append(own, kittui.Hint{Action: actSearch, Label: kittui.TextKeySearch, Priority: 1})
	return append(append(own, common...), nav...)
}

// logsHints are the keys of the page that act now: the filter, and the pages of the full view.
func (m *Model) logsHints() []kittui.Hint {
	var hints []kittui.Hint
	for _, b := range m.logsBarActions() {
		hints = append(hints, kittui.Hint{Action: b.Action, Label: b.Label, Priority: 2})
	}
	return hints
}

func (m *Model) logsBarActions() []kittui.BarAction {
	p := &m.sys.logs
	if p.shown() == nil {
		return nil
	}
	out := []kittui.BarAction{barButton(actStackOnly, textKeyLogsFilter)}
	if p.showFull && p.full.Page.Page > 1 {
		out = append(out, barButton(actLogsPrev, textKeyPrevPage))
	}
	if p.showFull && p.full.Page.Page < p.full.Pages {
		out = append(out, barButton(actLogsNext, textKeyNextPage))
	}
	return out
}
