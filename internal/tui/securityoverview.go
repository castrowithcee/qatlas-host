package tui

import (
	"strconv"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The security watch in the Overview: each open suspicion of a break-in as a line of its own, the newest first, and
// the open findings as one number. They lead to the Unusual activity page.

const (
	// overviewSuspicions is the most suspicions the overview lists.
	overviewSuspicions = 3
	ovSuspicionKey     = "sec:suspicion:"
	ovFindingsKey      = "sec:findings"
)

func (m *Model) securityWatchLines() []ovLine {
	p, t := &m.sec.an, m.text
	if !p.read {
		return nil
	}
	var out []ovLine
	line := func(key, label, word string, tone kittui.TextStyle) {
		out = append(out, ovLine{key: key, label: label, word: m.styles.Glyph(kittui.GlyphWarning) + " " + word, tone: tone, area: areaSecurity})
	}
	list := p.res.Suspicions
	for _, s := range list[:min(len(list), overviewSuspicions)] {
		line(ovSuspicionKey+strconv.FormatInt(s.ID, 10), t.Lookup(textOvBreakIn),
			t.Lookup(textOvBreakInWho, kittui.Escape(s.User), kittui.Escape(s.Address)), kittui.StyleFail)
	}
	if more := len(list) - overviewSuspicions; more > 0 {
		line(ovSuspicionKey+"more", t.Lookup(textOvBreakIn), t.Lookup(textOvBreakInMore, more), kittui.StyleFail)
	}
	if n := len(p.res.Findings) + len(p.res.Programs) + len(p.res.FileGroups); n > 0 {
		line(ovFindingsKey, t.Lookup(textOvFindings), strconv.Itoa(n), kittui.StyleWarn)
	}
	return out
}

// readSecurityWatch reads the watch for the overview unless a read is under way.
func (m *Model) readSecurityWatch() tea.Cmd {
	if _, ok := m.hostProps.(AnomalyReader); !ok || m.sec.an.reading {
		return nil
	}
	return m.readAnomalies()
}
