package tui

import (
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The changed system files of the Unusual activity page: a row for each group of one folder and kind, under it a row for
// each file the host service names, and the state of the last look for them.

// fileGroupWhat is the word for a group of this kind in the column "what happened".
func (m *Model) fileGroupWhat(kind string) string { return m.anomalyKindText(textAnoFileKind, kind) }

// fileGroupCells are the cells of the row of a group.
func (m *Model) fileGroupCells(g control.HostFileGroup) []string {
	count := m.text.Lookup(textAnoFileCount, g.Count)
	if g.Count == 1 {
		count = m.text.Lookup(textAnoOneFile)
	}
	return []string{g.Since.In(m.loc).Format("2006-01-02 15:04"), m.fileGroupWhat(g.Kind), "", g.Folder + " " + count, ""}
}

// fileRows are the rows of the files of g, and a note on those that the host service does not name.
func (m *Model) fileRows(g *control.HostFileGroup, add func(kittui.ItemID, anomalyRow)) {
	for i := range g.Files {
		add(kittui.ItemID("ff:"+g.Files[i].ID), anomalyRow{file: &g.Files[i]})
	}
	if rest := g.Count - len(g.Files); rest > 0 {
		add(kittui.ItemID("fm:"+g.ID), anomalyRow{more: rest})
	}
}

// fileGroupSubject says what accepting g takes, for the question and the message after it.
func (m *Model) fileGroupSubject(g control.HostFileGroup) string {
	if g.Count == 1 && len(g.Files) == 1 {
		return g.Files[0].Path
	}
	return m.text.Lookup(textAnoFileSubject+kittui.TextID(g.Kind), g.Count, g.Folder)
}

// askAcceptFiles asks to take a file (f12) or a group (g3) into the stored state.
func (m *Model) askAcceptFiles(id, what string) {
	t, key := m.text, "accept:"+id
	m.askSudo(sudoAsk{title: textTitleAccept, question: t.Lookup(textAskAccept, kittui.Escape(what)), consequence: t.Lookup(textWhatAcceptFiles),
		args: []string{"host", "security", "accept", id, "--output", "json"},
		done: func(r sudoRun) tea.Cmd {
			var res struct {
				ID string `json:"accepted"`
			}
			if !r.decode(&res) || res.ID != id {
				m.failAs(key, r.problem)
				return m.readAnomalies()
			}
			m.msgs.Settle(key)
			m.done(t.Lookup(textAnoAcceptedFiles, kittui.Escape(what)))
			return m.readAnomalies()
		}})
}

// askFileCheck asks to start the look for changed system files now.
func (m *Model) askFileCheck() tea.Cmd {
	m.askCheck("filecheck", "check-files", textTitleFileCheck, textAskFileCheck, textWhatFileCheck,
		[3]kittui.TextID{textAnoFilesStarted, textAnoFilesWaiting, textAnoFilesRunning})
	return nil
}

// fileCheckLines say when the system files were looked at last and how it ended. What makes that result untrustworthy
// stands on a card.
func (m *Model) fileCheckLines(width int) []string {
	c, t := m.sec.an.res.FileCheck, m.text
	if c == nil || c.Unreadable {
		return nil
	}
	switch c.Outcome {
	case "started":
		return m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textFilesStarted, m.fileCheckStamp(c)), width)
	case "complete":
		text := t.Lookup(textFilesComplete, m.fileCheckStamp(c), strconv.Itoa(c.Compared), strconv.Itoa(c.Explained))
		return m.wrapped(detailMargin, kittui.StyleHint, text, width)
	}
	return nil
}

// fileCheckCards are what makes the last look for changed system files untrustworthy.
func (m *Model) fileCheckCards() []tuiparts.Card {
	c, t := m.sec.an.res.FileCheck, m.text
	if c == nil || !m.sec.an.read {
		return nil
	}
	hints := m.anomalyHints()
	card := func(id string, kind kittui.NoticeKind, title kittui.TextID, text string) tuiparts.Card {
		return offer(m.pageCard(id, kind, title, text), hints, actFileCheck)
	}
	switch {
	case c.Unreadable:
		return []tuiparts.Card{reloadable(m.pageCard("files.unreadable", kittui.NoticeError, textFilesUnreadable, t.Lookup(textCardChkReadDo)))}
	case c.Outcome == "":
		return []tuiparts.Card{card("files.never", kittui.NoticeWarning, textFilesNever, t.Lookup(textFilesNeverDo))}
	}
	reason := c.Reason
	if id := textFilesReason + kittui.TextID(c.Reason); m.knowsText(id) {
		reason = t.Lookup(id)
	}
	ran := t.Lookup(textCardChkRanDo, m.fileCheckStamp(c), kittui.Escape(reason))
	var cards []tuiparts.Card
	switch c.Outcome {
	case "started", "complete":
	case "incomplete":
		cards = append(cards, card("files.incomplete", kittui.NoticeWarning, textFilesIncomplete, ran))
	default:
		cards = append(cards, card("files.failed", kittui.NoticeError, textFilesFailed, ran))
	}
	if c.Stale {
		cards = append(cards, card("files.stale", kittui.NoticeWarning, textFilesStale, t.Lookup(textFilesStaleDo, int(time.Duration(c.AgeSeconds)*time.Second/time.Hour))))
	}
	return cards
}

// fileCheckStamp is when the look ended, or started while it has not.
func (m *Model) fileCheckStamp(c *control.HostFileCheck) string {
	at := c.Finished
	if at.IsZero() {
		at = c.Started
	}
	return at.In(m.loc).Format("2006-01-02 15:04")
}
