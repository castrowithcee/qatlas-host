package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// endBatch shows what became of every proposal and reads the lists again; no proposal opens by itself.
func (m *Model) endBatch(b *propBatch, problem string) tea.Cmd {
	m.batch, m.decision = nil, nil
	m.set.finish()
	m.showBatchResult(b, problem)
	cmds := []tea.Cmd{m.reloadNow(), m.rereadHostProposals()}
	if b.page == anomaliesTickPage {
		cmds = append(cmds, m.readAnomalies())
	}
	if b.host {
		cmds = append(cmds, m.loadSystem(true), m.afterHostChange())
	}
	return tea.Batch(cmds...)
}

func (m *Model) showBatchResult(b *propBatch, problem string) {
	t := m.text
	done := textBatchApproved
	if b.reject {
		done = textBatchRejected
	}
	count := map[kittui.TextID]int{}
	type entry struct {
		group kittui.TextID
		text  string
		style kittui.TextStyle
	}
	var entries []entry
	for _, it := range b.items {
		e := entry{group: textBatchNotTried, text: m.batchName(it), style: kittui.StyleText}
		switch it.verdict {
		case batchDone:
			e.group = done
		case batchFailed:
			e.group, e.style = textBatchFailed, kittui.StyleFail
		case batchRefused:
			e.group, e.style = textBatchRefused, kittui.StyleFail
		case batchSkipped:
			e.group, e.style = textBatchSkipped, kittui.StyleWarn
		case batchExcluded:
			e.group, e.style = textBatchExcluded, kittui.StyleWarn
		}
		if it.why != "" {
			e.text = t.Lookup(textBatchLeftOut, e.text, kittui.Escape(it.why))
		}
		count[e.group]++
		entries = append(entries, e)
	}
	groups := []kittui.TextID{done, textBatchRefused, textBatchFailed, textBatchSkipped, textBatchExcluded, textBatchNotTried}
	body := func(width int) []string {
		var lines []string
		for _, note := range []string{problem, b.waiting} {
			if note != "" {
				lines = append(lines, m.wrapped(detailMargin, kittui.StyleWarn, kittui.Escape(note), width)...)
			}
		}
		for _, g := range groups {
			for _, e := range entries {
				if e.group == g {
					lines = append(lines, m.wrapped(detailMargin, e.style, t.Lookup(g, e.text), width)...)
				}
			}
		}
		return lines
	}
	sum := t.Lookup(textBatchSum, count[done], count[textBatchFailed]+count[textBatchRefused],
		count[textBatchSkipped]+count[textBatchExcluded], count[textBatchNotTried])
	m.askSheet(textTitleBatchResult, t.Lookup(textBatchFinished), sum, body,
		[]kittui.Answer{{Action: actNo, Label: textAnswerClose}}, nil)
}
