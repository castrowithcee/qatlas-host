package tui

import (
	"slices"
	"strconv"
	"strings"
	"time"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// anomalyRow is one row of the page; exactly one of suspicion, finding, program, anomaly, measure, reaction, files, file
// and more is set.
type anomalyRow struct {
	suspicion *control.HostSuspicion
	// measure is a proposal for the suspicion of.
	measure *control.HostCountermeasure
	// reaction is a change Qatlas Host made by itself for the suspicion of.
	reaction *control.HostReaction
	of       *control.HostSuspicion
	finding  *control.HostTraceFinding
	program  *control.HostProgramFinding
	// files is a group of changed system files, file one of them, more the number that are not named.
	files   *control.HostFileGroup
	file    *control.HostFileChange
	more    int
	anomaly *control.HostAnomaly
}

// The ID prefixes keep the rows of the four lists apart, whose numbers are independent.
func rowID(prefix string, id int64) kittui.ItemID {
	return kittui.ItemID(prefix + strconv.FormatInt(id, 10))
}

// setAnomalyRows fills the list: the open suspicions, then the open findings newest first, then the history. The host
// service answers each of them newest first.
func (m *Model) setAnomalyRows() {
	p := &m.sec.an
	clear(p.byID)
	var items []kittui.ListItem
	add := func(id kittui.ItemID, r anomalyRow) {
		p.byID[id] = r
		items = append(items, kittui.ListItem{ID: id, Cells: m.anomalyCells(r)})
	}
	for i := range p.res.Suspicions {
		s := &p.res.Suspicions[i]
		add(rowID("s", s.ID), anomalyRow{suspicion: s})
		for j := range s.Reactions {
			add(kittui.ItemID("x:"+strconv.FormatInt(s.ID, 10)+":"+strconv.Itoa(j)), anomalyRow{reaction: &s.Reactions[j], of: s})
		}
		for j := range s.Proposals {
			add(kittui.ItemID("m:"+s.Proposals[j].ID), anomalyRow{measure: &s.Proposals[j], of: s})
		}
	}
	type open struct {
		at time.Time
		id kittui.ItemID
		r  anomalyRow
	}
	var findings []open
	for i := range p.res.Findings {
		f := &p.res.Findings[i]
		findings = append(findings, open{f.Time, rowID("f", f.ID), anomalyRow{finding: f}})
	}
	for i := range p.res.Programs {
		f := &p.res.Programs[i]
		findings = append(findings, open{f.Time, rowID("p", f.ID), anomalyRow{program: f}})
	}
	for i := range p.res.FileGroups {
		g := &p.res.FileGroups[i]
		findings = append(findings, open{g.Since, kittui.ItemID("g:" + g.ID), anomalyRow{files: g}})
	}
	slices.SortStableFunc(findings, func(a, b open) int { return b.at.Compare(a.at) })
	for _, f := range findings {
		add(f.id, f.r)
		if f.r.files != nil {
			m.fileRows(f.r.files, add)
		}
	}
	for i := range p.res.Anomalies {
		add(rowID("a", p.res.Anomalies[i].ID), anomalyRow{anomaly: &p.res.Anomalies[i]})
	}
	if err := p.list.SetItems(items); err != nil {
		m.fail(err.Error())
	}
}

// anomalyCells are the cells of a row: time, what happened, user, where from or what, and whether the origin is known.
func (m *Model) anomalyCells(r anomalyRow) []string {
	t := m.text
	stamp := func(at time.Time) string { return at.In(m.loc).Format("2006-01-02 15:04") }
	switch {
	case r.measure != nil:
		return m.measureCells(*r.measure)
	case r.reaction != nil:
		return m.reactionCells(*r.reaction)
	case r.suspicion != nil:
		s := r.suspicion
		return []string{stamp(s.Time), t.Lookup(textAnoSuspicion), s.User, s.Address + " " + m.suspicionReason(*s), ""}
	case r.finding != nil:
		f := r.finding
		return []string{stamp(f.Time), m.anomalyKindText(textAnoFinding, f.Kind), f.User, m.findingDetail(*f), ""}
	case r.files != nil:
		return m.fileGroupCells(*r.files)
	case r.file != nil:
		return []string{"", t.Lookup(textAnoFileRow), "", r.file.Path, ""}
	case r.more > 0:
		return []string{"", "", "", t.Lookup(textAnoFilesMore, r.more), ""}
	case r.program != nil:
		f := r.program
		return []string{stamp(f.Time), t.Lookup(textAnoProgram), "", m.programFindingDetail(*f), ""}
	}
	a := r.anomaly
	var from []string
	for _, s := range []string{a.Address, a.Detail} {
		if s != "" {
			from = append(from, s)
		}
	}
	if a.Count > 0 {
		from = append(from, t.Lookup(textAnoAttempts, a.Count))
	}
	known := ""
	if a.Address != "" {
		known = t.Lookup(textNo)
		if a.Known {
			known = t.Lookup(textYes)
		}
	}
	return []string{stamp(a.Time), m.anomalyKindText(textAnoKind, a.Kind), a.User, strings.Join(from, " "), known}
}

// anomalyKindText is the text of kind under prefix; an unknown kind stays as the service names it.
func (m *Model) anomalyKindText(prefix kittui.TextID, kind string) string {
	if _, ok := m.text.Find(prefix + kittui.TextID(kind)); ok {
		return m.text.Lookup(prefix + kittui.TextID(kind))
	}
	return kind
}

// suspicionReason says why a login is suspicious.
func (m *Model) suspicionReason(s control.HostSuspicion) string {
	var why []string
	if s.Failures > 0 {
		why = append(why, m.text.Lookup(textAnoAfterFailures, s.Failures))
	}
	if s.BannedBy != "" {
		why = append(why, m.text.Lookup(textAnoBannedBy, s.BannedBy))
	}
	if len(why) == 0 {
		return s.Reason
	}
	return "(" + strings.Join(why, ", ") + ")"
}

// findingDetail is the file of a finding, where its link leads and whether it is gone.
func (m *Model) findingDetail(f control.HostTraceFinding) string {
	detail := f.Path
	if f.Target != "" {
		detail += " -> " + f.Target
	}
	if f.Gone {
		detail += " " + m.text.Lookup(textAnoGone)
	}
	return detail
}

// programFindingDetail is the changed file, its package and whether it differs no longer.
func (m *Model) programFindingDetail(f control.HostProgramFinding) string {
	pkg := m.text.Lookup(textAnoNoPackage)
	if f.Package != "" {
		pkg = m.text.Lookup(textAnoPackage, f.Package)
	}
	detail := f.Path + " " + pkg
	if f.Gone {
		detail += " " + m.text.Lookup(textAnoSame)
	}
	return detail
}

// markedAnomalyLines show the marked row whole, as the list cuts long paths.
func (m *Model) markedAnomalyLines(width int) []string {
	r, ok := m.markedAnomalyRow()
	if !ok {
		return nil
	}
	c := m.anomalyCells(r)
	words := c[1]
	if c[2] != "" {
		words += " " + c[2]
	}
	lines := m.wrapped(detailMargin, kittui.StyleText, kittui.Escape(words+": "+c[3]), width)
	if r.suspicion != nil {
		lines = append(lines, m.reactedLines(r.suspicion.Reactions, width)...)
		lines = append(lines, m.gapLines(*r.suspicion, width)...)
	}
	if next := r.reaction; next != nil && m.reactionNext(*next) != "" {
		lines = append(lines, m.wrapped(detailMargin, kittui.StyleHint, kittui.Escape(m.reactionNext(*next)), width)...)
	}
	return lines
}
