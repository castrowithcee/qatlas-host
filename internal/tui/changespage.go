package tui

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Deployment > Changes lists the uncommitted changes of every stack folder of every engine, one row per group: a stack,
// the stacks that share a changed file, or the files of a folder that belong to no stack. A person ticks the groups
// that are ready, and one command commits and rolls them out one after the other (see rollout.go). Discarding,
// settling a merge and overriding a refusal stay in the view of one folder, which a key on a row opens.

// areaChanges is the screen of the page.
const areaChanges kittui.AreaID = "changes"

// actTickReady ticks every group that is ready.
const actTickReady kittui.ActionID = "tickready"

// changesPage is what the page holds.
type changesPage struct {
	read      part
	gen       int
	groups    []changeGroup
	truncated bool
	// problems are the folders and engines that could not be read, in words.
	problems []string
	list     *kittui.List
	// lang and engines are what the list was built for; another language or number of engines builds it again.
	lang    i18n.Lang
	engines bool
	rows    map[kittui.ItemID]changeRow
	tones   map[string]kittui.TextStyle
	// ticked holds the ticked groups as they were when ticked, opened the groups whose files show, both by key.
	ticked map[string]changeGroup
	opened map[string]bool
	want   *changesWant
	diffPane
	ro changeRollout
}

// changeGroup is one group of changes with the folder and the engine it belongs to.
type changeGroup struct {
	engine, folder string
	control.SourceChangeGroup
}

// key names the group across two reads.
func (g changeGroup) key() string {
	return g.engine + "|" + g.folder + "|" + strings.Join(g.Stacks, ",")
}

// same reports whether the group is still as it was seen. Without a state the files are all there is to compare.
func (g changeGroup) same(o changeGroup) bool {
	return g.State == o.State && (g.State != "" || slices.Equal(g.Files, o.Files))
}

// changeRow is what a row of the list stands for: a group, or a file of it.
type changeRow struct {
	group int
	file  string
}

// changesWant is the stack the page was opened for; commit asks to commit it once the changes are read.
type changesWant struct {
	engine, folder, stack string
	commit                bool
}

// toList shows the list of the page, whatever covers it.
func (c *changesPage) toList() {
	c.diff, c.ro.open = nil, false
	c.diffGen++
}

// openChangesPage shows the page, marks and ticks the stack of want and reads the changes.
func (m *Model) openChangesPage(want *changesWant) tea.Cmd {
	m.chg.toList()
	m.chg.want = want
	return m.showTab(areaDeployment, kittui.TabID(areaChanges), false)
}

// groupName is the name of a group: its stacks, or the files without one.
func (m *Model) groupName(g changeGroup) string {
	if len(g.Stacks) == 0 {
		return m.text.Lookup(textChgOther)
	}
	return strings.Join(g.Stacks, ", ")
}

// changesAllMsg carries the groups of every engine.
type changesAllMsg struct {
	gen       int
	groups    []changeGroup
	truncated bool
	folders   []changesProblem
	err       error
}

// changesProblem is a folder, or with an empty folder an engine, whose changes could not be read.
type changesProblem struct {
	engine, folder string
	err            error
	text           string
}

// readChangesPage reads the changes of every engine. A service that does not answer leaves the others as they are; only
// when none answers is that the failure of the page.
func (m *Model) readChangesPage() tea.Cmd {
	c := &m.chg
	cb, can := m.backend.(ChangesBackend)
	if !can {
		return nil
	}
	c.gen++
	c.read.loading = true
	gen, engines := c.gen, m.engines()
	if len(engines) == 0 {
		engines = []string{""}
	}
	ctxs := make([]context.Context, len(engines))
	for i, e := range engines {
		ctxs[i] = m.engineCtx(e)
	}
	return func() tea.Msg {
		msg := changesAllMsg{gen: gen}
		failed := 0
		for i, e := range engines {
			res, err := cb.SourceChangesAll(ctxs[i])
			if err != nil {
				failed, msg.err = failed+1, err
				msg.folders = append(msg.folders, changesProblem{engine: e, err: err})
				continue
			}
			msg.take(e, res)
		}
		if failed < len(engines) {
			msg.err = nil
		}
		return msg
	}
}

func (msg *changesAllMsg) take(engine string, res control.SourceChangesAllResult) {
	msg.truncated = msg.truncated || res.Truncated
	for _, f := range res.Folders {
		if f.Error != "" {
			msg.folders = append(msg.folders, changesProblem{engine: engine, folder: f.Path, text: f.Error})
		}
		for _, g := range f.Groups {
			msg.groups = append(msg.groups, changeGroup{engine: engine, folder: f.Path, SourceChangeGroup: g})
		}
	}
}

func (msg changesAllMsg) step(m *Model) tea.Cmd {
	c := &m.chg
	if msg.gen != c.gen {
		return nil
	}
	c.read = part{loaded: c.read.loaded || msg.err == nil, err: msg.err}
	if msg.err != nil {
		return nil
	}
	c.groups, c.truncated, c.problems = msg.groups, msg.truncated, nil
	for _, p := range msg.folders {
		if p.err != nil {
			c.problems = append(c.problems, m.text.Lookup(textEngineNotChecked, p.engine, m.serviceText(p.err)))
			continue
		}
		c.problems = append(c.problems, m.text.Lookup(textChgUnread, p.folder, p.text))
	}
	m.keepChangeTicks(msg.folders)
	m.fillChangesPage()
	return m.takeChangesWant()
}

// changesRefreshed reads the page again after a refresh of the service while the page is shown. A commit under way
// refreshes often and is followed by a read of its own.
func (m *Model) changesRefreshed() tea.Cmd {
	if m.area != areaChanges || m.chg.read.loading || m.chg.ro.running {
		return nil
	}
	return m.readChangesPage()
}

// keepChangeTicks drops the ticks of the groups that are gone, changed or no longer ready, and says so for one that is
// still there: what is committed is what the person ticked. What could not be read this time keeps its ticks.
func (m *Model) keepChangeTicks(unread []changesProblem) {
	c := &m.chg
	var lost []string
	for key, was := range c.ticked {
		if slices.ContainsFunc(unread, func(p changesProblem) bool {
			return p.engine == was.engine && (p.folder == "" || p.folder == was.folder)
		}) {
			continue
		}
		i := slices.IndexFunc(c.groups, func(g changeGroup) bool { return g.key() == key })
		switch {
		case i < 0:
			delete(c.ticked, key)
		case !c.groups[i].Ready || !c.groups[i].same(was):
			delete(c.ticked, key)
			lost = append(lost, m.groupName(was))
		}
	}
	if len(lost) > 0 {
		slices.Sort(lost)
		m.warn(m.text.Lookup(textChgUnticked, strings.Join(lost, ", ")))
	}
	maps.DeleteFunc(c.opened, func(key string, _ bool) bool {
		return !slices.ContainsFunc(c.groups, func(g changeGroup) bool { return g.key() == key })
	})
}

// takeChangesWant marks and ticks the stack the page was opened for, and asks to commit it where that was asked.
func (m *Model) takeChangesWant() tea.Cmd {
	c := &m.chg
	want := c.want
	c.want = nil
	if want == nil || c.list == nil {
		return nil
	}
	in := func(g changeGroup) bool { return g.folder == want.folder && inEngine(g.engine, want.engine) }
	i := slices.IndexFunc(c.groups, func(g changeGroup) bool { return in(g) && slices.Contains(g.Stacks, want.stack) })
	if i < 0 {
		// The changes are of other stacks of the folder, which hold this one back all the same.
		if i = slices.IndexFunc(c.groups, in); i >= 0 {
			c.list.Select(groupRowID(c.groups[i]))
		}
		return nil
	}
	g := c.groups[i]
	c.list.Select(groupRowID(g))
	if !g.Ready {
		m.warn(m.text.Lookup(textChgNotReady, m.groupName(g), m.changeState(g)))
		return nil
	}
	c.ticked[g.key()] = g
	m.setChangeTicks()
	if want.commit {
		m.askRollout([]changeGroup{g})
	}
	return nil
}

func groupRowID(g changeGroup) kittui.ItemID { return kittui.ItemID("g" + kittui.Escape(g.key())) }

// changeReasons are the words for why a group is not ready.
var changeReasons = map[string]kittui.TextID{
	control.ChangesHeldConflict: textChgConflict, control.ChangesHeldRun: textChgRun, control.ChangesHeldUnreadable: textChgUnreadable,
	control.ChangesHeldNotRegular: textChgNotRegular, control.ChangesHeldSecret: textChgSecretLike, control.ChangesHeldTooMany: textChgTooMany,
}

// changeState is the word of the state column: ready, or why not.
func (m *Model) changeState(g changeGroup) string {
	if g.Ready {
		return m.text.Lookup(textChgReady)
	}
	if id, ok := changeReasons[g.Reason]; ok {
		return m.text.Lookup(id)
	}
	return g.Reason
}

// newChangesList builds the list for the language and the number of engines shown.
func (m *Model) newChangesList() (*kittui.List, error) {
	c := &m.chg
	cols := []kittui.Column{{Title: textColStack}, {Title: textColMultiFolder, Flex: true, Optional: true}}
	if c.engines {
		cols = append(cols, kittui.Column{Title: textColMultiEngine, Optional: true})
	}
	cols = append(cols, kittui.Column{Title: textColChgFiles},
		kittui.Column{Title: textColState, Tone: func(cell string) kittui.TextStyle {
			if s, ok := c.tones[cell]; ok {
				return s
			}
			return kittui.StyleText
		}})
	return kittui.NewList(kittui.ListSpec{Columns: cols, Keys: stackListKeys(), Search: kittui.SearchByKey, Ticks: true,
		Empty: textChangesNone}, m.keys.Page(onChanges), m.text)
}

// fillChangesPage sets the rows: each group, and below an opened one its files. The marked row stays marked.
func (m *Model) fillChangesPage() {
	c, t := &m.chg, m.text
	marked := kittui.ItemID("")
	if multi := m.multiEngine(); c.list == nil || c.lang != m.lang || c.engines != multi {
		c.lang, c.engines = m.lang, multi
		if c.list != nil {
			marked, _ = c.list.Selected()
		}
		l, err := m.newChangesList()
		if err != nil {
			m.failure = t.Lookup(kittui.TextError, err.Error())
			return
		}
		c.list = l
	}
	if c.ticked == nil {
		c.ticked, c.opened = map[string]changeGroup{}, map[string]bool{}
	}
	c.rows, c.tones = map[kittui.ItemID]changeRow{}, map[string]kittui.TextStyle{}
	var items []kittui.ListItem
	add := func(id kittui.ItemID, row changeRow, name, folder, engine, files, state string) {
		cells := []string{name, folder, files, state}
		if c.engines {
			cells = []string{name, folder, engine, files, state}
		}
		c.rows[id] = row
		items = append(items, kittui.ListItem{ID: id, Cells: cells, SearchText: m.groupName(c.groups[row.group])})
	}
	for i, g := range c.groups {
		state, tone, glyph := m.changeState(g), kittui.StyleOK, kittui.GlyphCollapsed
		if !g.Ready {
			tone = kittui.StyleWarn
		}
		if c.opened[g.key()] {
			glyph = kittui.GlyphExpanded
		}
		c.tones[state] = tone
		add(groupRowID(g), changeRow{group: i}, m.styles.Glyph(glyph)+" "+m.groupName(g), g.folder, engineName(g.engine), strconv.Itoa(len(g.Files)), state)
		if c.opened[g.key()] {
			for _, f := range g.Files {
				id := kittui.ItemID("f" + kittui.Escape(g.key()+"|"+f.Path))
				add(id, changeRow{group: i, file: f.Path}, "    "+f.Path, "", "", "", changeKind(t, f.Kind))
			}
		}
	}
	if err := c.list.SetItems(items); err != nil {
		m.failure = t.Lookup(kittui.TextError, err.Error())
	}
	if marked != "" {
		c.list.Select(marked)
	}
	m.setChangeTicks()
}

// setChangeTicks shows the ticks: a file has the one of its group, which is only committed whole.
func (m *Model) setChangeTicks() {
	c := &m.chg
	var ids []kittui.ItemID
	for id, row := range c.rows {
		if _, ok := c.ticked[c.groups[row.group].key()]; ok {
			ids = append(ids, id)
		}
	}
	if err := c.list.SetTicked(ids); err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
	}
}

// takeChangeTicks takes the tick the list changed, by key or click, for the whole group; a group that is not ready
// gets none and says why.
func (m *Model) takeChangeTicks() {
	c := &m.chg
	on := map[kittui.ItemID]bool{}
	for _, id := range c.list.Ticked() {
		on[id] = true
	}
	for id, row := range c.rows {
		g := c.groups[row.group]
		if _, was := c.ticked[g.key()]; on[id] == was {
			continue
		}
		switch {
		case !on[id]:
			delete(c.ticked, g.key())
		case g.Ready:
			c.ticked[g.key()] = g
		default:
			m.warn(m.text.Lookup(textChgNotReady, m.groupName(g), m.changeState(g)))
		}
		m.setChangeTicks()
		return
	}
}

// tickReadyChanges ticks every group that is ready.
func (m *Model) tickReadyChanges() {
	c := &m.chg
	for _, g := range c.groups {
		if g.Ready {
			c.ticked[g.key()] = g
		}
	}
	if len(c.ticked) == 0 {
		m.warn(m.text.Lookup(textChgNoneReady))
	}
	m.setChangeTicks()
}

// selectedChangeRow is the marked row with its group.
func (m *Model) selectedChangeRow() (changeGroup, changeRow, bool) {
	c := &m.chg
	if c.list == nil {
		return changeGroup{}, changeRow{}, false
	}
	id, ok := c.list.Selected()
	row, known := c.rows[id]
	if !ok || !known {
		return changeGroup{}, changeRow{}, false
	}
	return c.groups[row.group], row, true
}

// chosenChanges are the groups a commit takes: the ticked ones in the order of the list, else the marked one.
func (m *Model) chosenChanges() []changeGroup {
	c := &m.chg
	var out []changeGroup
	for _, g := range c.groups {
		if _, ok := c.ticked[g.key()]; ok {
			out = append(out, g)
		}
	}
	if len(out) == 0 {
		if g, _, ok := m.selectedChangeRow(); ok && g.Ready {
			out = append(out, g)
		}
	}
	return out
}
