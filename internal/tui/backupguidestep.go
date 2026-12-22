package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore/guided"
)

// The page of a step that restores something: its entries to choose among before it runs, and what became of each
// afterwards. The entries are always read anew from the snapshot and this server, so a step that was cut off or done
// before shows what is left.

// guideStep is what the page of the open step holds. It is empty when the page opens.
type guideStep struct {
	gen     int
	loading bool
	// problem is why the last command of this page gave no answer.
	problem string
	// entries are what the step presets, read says that they are there. unclear are parts the plan leaves out that no
	// entry stands for.
	entries []hostrestore.Entry
	read    bool
	unclear []string
	// list is the list of the page in the language it was built for.
	list *kittui.List
	lang i18n.Lang
	// target and snaps are the snapshots read on the page that chooses one.
	target string
	snaps  []control.HostBackupSnapshot
	others []string
}

// noSnapshots are the snapshots of a target that holds none.
var noSnapshots = []control.HostBackupSnapshot{}

// ticks says that the page shows entries to choose among.
func (s *guideStep) ticks() bool { return s.read && s.list != nil }

// openGuideStep shows the page of a step, or the overview for no step. The entries of a step that is open or left out
// are read at once; one that failed or is done shows that first.
func (m *Model) openGuideStep(id guided.ID) tea.Cmd {
	g := &m.bk.guide
	g.open, g.step = id, guideStep{gen: g.step.gen + 1}
	m.setZone(kittui.ZoneRows)
	if id == "" {
		m.fillGuide()
		return nil
	}
	m.fillGuideStep()
	s := m.guideStepView(id)
	step, _ := guided.Lookup(id)
	if step.Command != "" && g.view.Snapshot != "" && (s.State == guided.Open || s.State == guided.Skipped) {
		return m.loadGuideStep()
	}
	return nil
}

// loadGuideStep reads the entries of the step shown.
func (m *Model) loadGuideStep() tea.Cmd {
	g := &m.bk.guide
	step, _ := guided.Lookup(g.open)
	gen := g.step.gen
	cmd := m.runGuide(step.Args(g.view.Target, g.view.Snapshot, hostrestore.Selection{}, false, "--list", "--output", "json"), func(r sudoRun) tea.Cmd {
		if g.step.gen != gen {
			return nil
		}
		g.step.loading = false
		entries, err := hostrestore.ParseEntries(r.out)
		if err != nil || r.code != "" {
			g.step.problem = r.problem
			return nil
		}
		m.showGuideEntries(entries)
		return nil
	})
	if cmd != nil {
		g.step.loading, g.step.problem = true, ""
	}
	return cmd
}

// showGuideEntries shows the entries with the choice of the last run, else with the one of the plan.
func (m *Model) showGuideEntries(entries []hostrestore.Entry) {
	g := &m.bk.guide
	s := m.guideStepView(g.open)
	choice, unclear := s.Choice, []string(nil)
	if len(choice.Skip)+len(choice.Add) == 0 && len(s.Results) == 0 {
		choice, unclear = guided.FromPlan(g.open, m.guideStepView(guided.StepCompare).Choice, entries)
	}
	g.step.entries, g.step.read, g.step.unclear = entries, true, unclear
	m.fillGuideStep()
	if g.step.list != nil {
		_ = g.step.list.SetTicked(guideItemIDs(guideChosen(entries, choice)))
	}
}

func guideItemIDs(ids []string) []kittui.ItemID {
	out := make([]kittui.ItemID, len(ids))
	for i, id := range ids {
		out[i] = kittui.ItemID(id)
	}
	return out
}

// guideChosen are the entries taken over with a choice. An entry the choice names and the snapshot has no more counts
// for nothing.
func guideChosen(entries []hostrestore.Entry, choice hostrestore.Selection) []string {
	gone := func(id string) bool {
		return !slices.ContainsFunc(entries, func(e hostrestore.Entry) bool { return e.ID == id && e.State == hostrestore.New })
	}
	choice.Skip, choice.Add = slices.DeleteFunc(slices.Clone(choice.Skip), gone), slices.DeleteFunc(slices.Clone(choice.Add), gone)
	chosen, err := choice.Apply(entries)
	if err != nil {
		chosen = entries
	}
	return hostrestore.Chosen(chosen)
}

// guideTicked are the ticked entries that can be taken over. A tick on any other row goes again.
func (m *Model) guideTicked() []string {
	s := &m.bk.guide.step
	if !s.ticks() {
		return nil
	}
	ticked := s.list.Ticked()
	var ids []string
	for _, e := range s.entries {
		if e.State == hostrestore.New && slices.Contains(ticked, kittui.ItemID(e.ID)) {
			ids = append(ids, e.ID)
		}
	}
	if len(ids) != len(ticked) {
		_ = s.list.SetTicked(guideItemIDs(ids))
	}
	return ids
}

// news says that the step has something left to take over.
func (s *guideStep) news() bool {
	return slices.ContainsFunc(s.entries, func(e hostrestore.Entry) bool { return e.State == hostrestore.New })
}

// The groups of the entries that no tick changes.
const (
	guideGroupHere = "~here"
	guideGroupNot  = "~not"
)

// fillGuideStep builds the list of the page: the entries to choose among, the result of the last run, or the choice of
// the snapshot. A page without one has no list.
func (m *Model) fillGuideStep() {
	g := &m.bk.guide
	s := &g.step
	s.list = nil
	step, _ := guided.Lookup(g.open)
	switch {
	case g.open == guided.StepSnapshot && g.view.Snapshot == "":
		m.fillGuideSnapshots()
	case s.read && len(s.entries) > 0:
		m.fillGuideEntries()
	case step.Command != "" && !s.read && len(m.guideStepView(g.open).Results) > 0:
		m.fillGuideResults()
	}
}

// newGuideList is a list of a page; nil where the kit refused it.
func (m *Model) newGuideList(spec kittui.ListSpec) *kittui.List {
	spec.Keys, spec.Search, spec.Empty = listKeys(), kittui.SearchNone, textGdNothing
	if spec.Ticks {
		spec.Keys = stackListKeys()
	}
	l, err := kittui.NewList(spec, m.keys, m.text)
	if err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
	}
	return l
}

func (m *Model) setGuideItems(l *kittui.List, items []kittui.ListItem) {
	if err := l.SetItems(items); err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return
	}
	m.bk.guide.step.list, m.bk.guide.step.lang = l, m.lang
}

// guideStepList is the list of the page, built again with its ticks when the language changed.
func (m *Model) guideStepList() *kittui.List {
	s := &m.bk.guide.step
	if s.list != nil && s.lang != m.lang {
		ticked := s.list.Ticked()
		m.fillGuideStep()
		if s.list != nil {
			_ = s.list.SetTicked(ticked)
		}
	}
	return s.list
}

func (m *Model) fillGuideEntries() {
	s := &m.bk.guide.step
	l := m.newGuideList(kittui.ListSpec{Ticks: true, Outline: true, Columns: []kittui.Column{{Title: textColGdEntry}, {Title: textColGdKnow, Flex: true}}})
	if l == nil {
		return
	}
	var groups []kittui.ListGroup
	items := make([]kittui.ListItem, len(s.entries))
	for i, e := range s.entries {
		key, title := e.Kind, m.guideKind(e.Kind)
		switch e.State {
		case hostrestore.New:
		case hostrestore.Present:
			key, title = guideGroupHere, m.text.Lookup(textGdGroupHere)
		default:
			key, title = guideGroupNot, m.text.Lookup(textGdGroupNot)
		}
		if !slices.ContainsFunc(groups, func(g kittui.ListGroup) bool { return g.Key == key }) {
			groups = append(groups, kittui.ListGroup{Key: key, Title: title})
		}
		items[i] = kittui.ListItem{ID: kittui.ItemID(e.ID), Group: key, Cells: []string{kittui.Escape(m.guideName(e.ID, e.Kind, e.Name)), kittui.Escape(m.guideKnow(e))}}
	}
	// What can be chosen comes first, what stays out last.
	rank := map[string]int{guideGroupHere: 1, guideGroupNot: 2}
	slices.SortStableFunc(groups, func(a, b kittui.ListGroup) int { return rank[a.Key] - rank[b.Key] })
	if err := l.SetGroups(groups); err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return
	}
	m.setGuideItems(l, items)
	l.SetGrouped(true)
	for _, e := range s.entries {
		if e.State == hostrestore.New && l.Select(kittui.ItemID(e.ID)) {
			break
		}
	}
}

// guideMissed says that an entry was chosen and is not here now.
func guideMissed(r guided.Result) bool { return r.Chosen && r.Status == hostchange.RestoreSkipped }

func (m *Model) fillGuideResults() {
	results := slices.Clone(m.guideStepView(m.bk.guide.open).Results)
	l := m.newGuideList(kittui.ListSpec{Columns: []kittui.Column{{Title: textColGdEntry}, {Title: textColGdResult}, {Title: textColGdKnow, Flex: true}}})
	if l == nil {
		return
	}
	rank := func(r guided.Result) int {
		switch {
		case guideMissed(r):
			return 0
		case r.Status == hostchange.RestoreApplied:
			return 1
		case r.Status == hostchange.RestorePresent:
			return 2
		}
		return 3
	}
	slices.SortStableFunc(results, func(a, b guided.Result) int { return rank(a) - rank(b) })
	items := make([]kittui.ListItem, len(results))
	for i, r := range results {
		items[i] = kittui.ListItem{ID: kittui.ItemID(r.ID), Cells: []string{kittui.Escape(m.guideName(r.ID, r.Kind, r.Name)), m.guideResultText(r), kittui.Escape(m.guideFirst(r.Reason))}}
	}
	m.setGuideItems(l, items)
}

// guideResultText is what became of an entry.
func (m *Model) guideResultText(r guided.Result) string {
	glyph, word := " ", textGdResLeft
	switch {
	case guideMissed(r):
		glyph, word = m.styles.Glyph(kittui.GlyphWarning), textGdResMissed
	case r.Status == hostchange.RestoreApplied:
		glyph, word = m.styles.Glyph(kittui.GlyphOK), textGdResApplied
	case r.Status == hostchange.RestorePresent:
		word = textGdResPresent
	}
	return glyph + " " + m.text.Lookup(word)
}
