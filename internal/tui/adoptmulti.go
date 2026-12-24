package tui

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Several foreign projects move into one source in one go: a table of every foreign project with what the move
// into the chosen source would meet, a tick per project that can move, one question and one run of
// `qhost source move <folder>... --into <source> --yes`. The previews of the table are one run of the same command
// without --yes, so the table asks for at most one password.

// actAdoptMulti opens the table from the Containers list; actAdoptAll ticks every project that can move and
// actAdoptRun asks to move the ticked ones.
const (
	actAdoptMulti kittui.ActionID = "adoptmulti"
	actAdoptAll   kittui.ActionID = "adoptall"
	actAdoptRun   kittui.ActionID = "adoptrun"
)

// The operations of the table: the previews and the move.
const (
	opMultiPreview settingOp = opNetwork + 1 + iota
	opMultiMove
)

// formAdoptMulti chooses the source the table is for.
const formAdoptMulti formKind = 974

func adoptMultiKeys() []kittui.Action {
	return []kittui.Action{act(actAdoptMulti, kittui.LevelLetter, textKeyMultiOpen, "M"),
		act(actAdoptAll, kittui.LevelLetter, textKeyMultiAll, "x"), act(actAdoptRun, kittui.LevelLetter, textKeyMultiRun, "Z")}
}

// multiRow is one foreign project of the table. prev is its preview for the target, nil where the project cannot
// go there before a preview is asked; lock then says why.
type multiRow struct {
	src     foreignSource
	running int
	prev    *control.SourceMoveResult
	lock    func(m *Model) string
}

// id is the ID of the row: its folder, or for a project without one its name, as the folder is empty.
func (r multiRow) id() kittui.ItemID {
	if r.src.dir == "" {
		return kittui.ItemID("?" + r.src.project)
	}
	return kittui.ItemID(r.src.dir)
}

// adoptMulti is the table while open: the target source, its engine, the rows and the tick list.
type adoptMulti struct {
	open         bool
	into, engine string
	rows         []multiRow
	list         *kittui.List
	tones        map[string]kittui.TextStyle
}

// multiPreviewed is the answer of the previews for one target.
type multiPreviewed struct {
	into, engine string
	rows         []multiRow
	previews     []control.SourceMoveResult
}

// admShown reports whether the Containers area shows the table.
func (m *Model) admShown() bool { return m.adm.open && m.area == areaContainers }

// foreignSources are the foreign projects the containers list shows, in the order of the list.
func (m *Model) foreignSources() []multiRow {
	var out []multiRow
	for _, g := range m.ct.groups {
		if g.Kind != control.ContainerKindForeign {
			continue
		}
		src := foreignSource{project: g.Name, dir: g.WorkingDir, composeFiles: g.ConfigFiles, envFiles: g.EnvFiles}
		if len(m.ct.secs) > 0 {
			src.engine = ctGroupEngine(g)
		}
		row := multiRow{src: src}
		for _, c := range g.Containers {
			if c.State != control.ContainerStopped {
				row.running++
			}
		}
		if g.ReadOnly {
			row.lock = func(m *Model) string { return m.text.Lookup(textMultiReadOnly) }
		}
		out = append(out, row)
	}
	return out
}

// multiTargets are the sources a project can move into, as moveTargets names them, over every engine.
func (m *Model) multiTargets() []control.SourceStatus {
	return m.moveTargets(foreignSource{})
}

// adoptMultiAction takes the keys of the table and the one that opens it; ok is false where they mean nothing.
func (m *Model) adoptMultiAction(id kittui.ActionID) (cmd tea.Cmd, ok bool) {
	if m.area != areaContainers || m.clogShown() {
		return nil, false
	}
	switch {
	case id == actAdoptMulti && !m.adm.open && !m.ctv.open:
		return m.beginAdoptMulti(), true
	case id == actAdoptAll && m.adm.open:
		m.tickMovable()
		return nil, true
	case id == actAdoptRun && m.adm.open:
		m.askMultiMove()
		return nil, true
	}
	return nil, false
}

// beginAdoptMulti asks for the target source, or goes on at once where only one can take a project.
func (m *Model) beginAdoptMulti() tea.Cmd {
	switch {
	case m.busy() || m.settingsBusy():
		m.warn(m.text.Lookup(textActionBusy))
		return nil
	case m.folders == nil && m.euid() == 0:
		m.warn(m.text.Lookup(textFoldersNone))
		return nil
	case len(m.foreignSources()) == 0:
		m.warn(m.text.Lookup(textMultiNone))
		return nil
	}
	targets := m.multiTargets()
	switch len(targets) {
	case 0:
		m.warn(m.text.Lookup(textMultiNoTarget))
		return nil
	case 1:
		return m.previewMulti(targets[0])
	}
	field := kittui.FormField{ID: "target", Kind: kittui.FieldChoice, Label: textFieldMultiTarget, Hint: textHintMultiTarget,
		Value: kittui.FormValue{Choice: kittui.ChoiceID(targets[0].Path)}}
	for _, s := range targets {
		field.Choices = append(field.Choices, choice(s.Path, kittui.TextID(kittui.Escape(s.Path))))
	}
	return m.openForm(m.newSettingsForm(formAdoptMulti, textTitleMulti, []kittui.FormField{field}))
}

// submitAdoptMulti takes the chosen source and asks for the previews.
func (m *Model) submitAdoptMulti(v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	path := string(v["target"].Choice)
	for _, s := range m.multiTargets() {
		if s.Path == path {
			return m.previewMulti(s)
		}
	}
	m.dropForm()
	return nil
}

// multiLocks sets the lock of every row the move into target cannot meet before a preview: another engine, the
// same target folder as an earlier row, and what the labels already reject. It returns the folders to preview.
func (m *Model) multiLocks(rows []multiRow, target control.SourceStatus) (dirs []string) {
	byBase := map[string]string{}
	for i := range rows {
		r := &rows[i]
		src := r.src
		if r.lock != nil {
			continue
		}
		if p, bad := adoptRejection(src, nil); bad {
			r.lock = func(m *Model) string { return m.text.Lookup(p.id, p.args...) }
			continue
		}
		if !inEngine(target.Engine, src.engine) {
			engine := src.engine
			r.lock = func(m *Model) string {
				return m.text.Lookup(textMultiOtherEngine, engineName(engine), engineName(target.Engine))
			}
			continue
		}
		if other, dup := byBase[filepath.Base(src.dir)]; dup {
			r.lock = func(m *Model) string { return m.text.Lookup(textMultiSameName, other) }
			continue
		}
		byBase[filepath.Base(src.dir)] = src.dir
		dirs = append(dirs, src.dir)
	}
	return dirs
}

// previewMulti runs the command once for every folder that can go to target, without --yes and with a standard
// input that is none, so it only shows the previews and changes nothing.
func (m *Model) previewMulti(target control.SourceStatus) tea.Cmd {
	rows := m.foreignSources()
	dirs := m.multiLocks(rows, target)
	gen := m.beginSetting()
	done := func(previews []control.SourceMoveResult, err error) tea.Cmd {
		msg := settingMsg{gen: gen, op: opMultiPreview, name: target.Path, err: err}
		if err == nil {
			msg.res = multiPreviewed{into: target.Path, engine: target.Engine, rows: rows, previews: previews}
		}
		return m.applySetting(msg)
	}
	if len(dirs) == 0 {
		return done(nil, nil)
	}
	args := slices.Concat([]string{"source", "move", "--into", target.Path, "--output", "json", "--"}, dirs)
	return m.runSudoInput(args, []byte("\n"), func(r sudoRun) tea.Cmd {
		var got struct {
			control.SourceMoveResult
			Projects []control.SourceMoveResult `json:"projects"`
		}
		if !r.decode(&got) || (got.Path == "" && len(got.Projects) == 0) {
			return done(nil, sudoProblem(r.problem))
		}
		if len(got.Projects) == 0 {
			got.Projects = []control.SourceMoveResult{got.SourceMoveResult}
		}
		return done(got.Projects, nil)
	})
}

// openMulti shows the table for the answer of the previews.
func (m *Model) openMulti(res multiPreviewed) {
	l, err := kittui.NewList(kittui.ListSpec{Columns: m.multiColumns(), Keys: multiListKeys(), Search: kittui.SearchByKey, Ticks: true,
		Empty: textMultiEmpty}, m.keys.Page(onContainers), m.text)
	if err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return
	}
	l.SetFocused(true)
	for i := range res.rows {
		for j := range res.previews {
			if res.previews[j].Path == res.rows[i].src.dir {
				res.rows[i].prev = &res.previews[j]
			}
		}
	}
	m.adm = adoptMulti{open: true, into: res.into, engine: res.engine, rows: res.rows, list: l, tones: map[string]kittui.TextStyle{}}
	m.fillMulti()
}

// multiListKeys are the keys of the table, which ticks projects.
func multiListKeys() kittui.ListKeys {
	k := listKeys()
	k.Toggle = actToggle
	return k
}

func (m *Model) multiColumns() []kittui.Column {
	tone := func(cell string) kittui.TextStyle {
		if s, ok := m.adm.tones[cell]; ok {
			return s
		}
		return kittui.StyleText
	}
	return []kittui.Column{{Title: textColMultiFolder}, {Title: textColMultiEngine, Optional: true},
		{Title: textColMultiRunning, Optional: true, Right: true}, {Title: textColState, Flex: true, Tone: tone}}
}

// multiState is the word of the state column and whether the project can move: movable, movable with downtime, or
// why it cannot with what to change.
func (m *Model) multiState(r multiRow) (word string, movable bool, tone kittui.TextStyle) {
	t := m.text
	switch {
	case r.lock != nil:
		return t.Lookup(textMultiNo, r.lock(m)), false, kittui.StyleFail
	case r.prev == nil:
		return t.Lookup(textMultiNo, t.Lookup(textMultiNotChecked)), false, kittui.StyleFail
	case len(r.prev.Blocks) > 0:
		var parts []string
		for _, b := range r.prev.Blocks {
			parts = append(parts, strings.TrimSuffix(t.Lookup(textMultiBlocked, b.Code, b.Reason, b.Fix), "."))
		}
		return strings.Join(parts, ". "), false, kittui.StyleFail
	case multiDowntime(*r.prev):
		return t.Lookup(textMultiDowntime), true, kittui.StyleWarn
	}
	return t.Lookup(textMultiMovable), true, kittui.StyleOK
}

// multiDowntime says the preview found containers that the move takes down.
func multiDowntime(p control.SourceMoveResult) bool {
	return len(p.Running) > 0 || slices.ContainsFunc(p.Warnings, func(w control.SourceMoveIssue) bool { return w.Code == control.MoveDowntime })
}

// fillMulti sets the rows of the table from the projects held, keeping the ticks of those that still stand.
func (m *Model) fillMulti() {
	a := &m.adm
	clear(a.tones)
	items := make([]kittui.ListItem, len(a.rows))
	for i, r := range a.rows {
		word, _, tone := m.multiState(r)
		a.tones[word] = tone
		dir := r.src.dir
		if dir == "" {
			dir = m.text.Lookup(textNoValue)
		}
		items[i] = kittui.ListItem{ID: r.id(), Cells: []string{dir, engineName(r.src.engine), countCell(r.running), word}}
	}
	if err := a.list.SetItems(items); err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
	}
}

func countCell(n int) string { return strconv.Itoa(n) }

// pruneMulti drops the projects the last read no longer lists as foreign, such as one that was moved.
func (m *Model) pruneMulti() {
	if !m.adm.open {
		return
	}
	now := map[string]bool{}
	for _, r := range m.foreignSources() {
		now[r.src.dir+"\x00"+r.src.project] = true
	}
	n := len(m.adm.rows)
	m.adm.rows = slices.DeleteFunc(m.adm.rows, func(r multiRow) bool { return !now[r.src.dir+"\x00"+r.src.project] })
	if len(m.adm.rows) != n {
		m.fillMulti()
	}
}

// movableRows are the rows that can move, in the order of the table.
func (m *Model) movableRows() []multiRow {
	return slices.DeleteFunc(slices.Clone(m.adm.rows), func(r multiRow) bool { _, ok, _ := m.multiState(r); return !ok })
}

// tickedRows are the ticked rows that can move, in the order of the table.
func (m *Model) tickedRows() []multiRow {
	ticked := m.adm.list.Ticked()
	return slices.DeleteFunc(m.movableRows(), func(r multiRow) bool { return !slices.Contains(ticked, r.id()) })
}

// tickMovable ticks every project that can move.
func (m *Model) tickMovable() {
	var ids []kittui.ItemID
	for _, r := range m.movableRows() {
		ids = append(ids, r.id())
	}
	if err := m.adm.list.SetTicked(ids); err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
	}
}

// keepTicksMovable unticks what cannot move: a project with a block stays visible and is never chosen. A tick it
// takes back is said in the message line.
func (m *Model) keepTicksMovable() {
	if !m.adm.open {
		return
	}
	ticked := m.adm.list.Ticked()
	var keep []kittui.ItemID
	for _, r := range m.tickedRows() {
		keep = append(keep, r.id())
	}
	if len(keep) != len(ticked) {
		if err := m.adm.list.SetTicked(keep); err != nil {
			m.failure = m.text.Lookup(kittui.TextError, err.Error())
		}
		m.warn(m.text.Lookup(textMultiLocked))
	}
}

// multiUpdate gives a key to the table.
func (m *Model) multiUpdate(msg tea.KeyPressMsg) (open kittui.ItemID, handled bool) {
	open, handled = m.adm.list.Update(msg)
	m.keepTicksMovable()
	return open, handled
}

// multiOpen shows the preview of the project of the row the table opened, as the single takeover shows it, for a
// project that has a preview; any other says in the message line why it cannot move.
func (m *Model) multiOpen(id kittui.ItemID) tea.Cmd {
	if id == "" {
		return nil
	}
	for _, r := range m.adm.rows {
		if r.id() != id {
			continue
		}
		if word, _, _ := m.multiState(r); r.lock != nil || r.prev == nil {
			m.warn(word)
			return nil
		}
		flow := &moveFlow{src: r.src, into: m.adm.into}
		m.set.move = flow
		return m.previewMove(flow)
	}
	return nil
}

// adoptMultiView is the table with the target above it.
func (m *Model) adoptMultiView(width, height int) string {
	m.keepTicksMovable()
	head := m.wrapped(2, kittui.StyleHint, m.text.Lookup(textMultiInto, m.adm.into), width)
	return strings.Join(append(head, m.listView(m.adm.list, width, max(height-len(head), 1), len(head))), "\n")
}

// multiHints are the keys of the table in the key line.
func (m *Model) multiHints() []kittui.Hint {
	hints := []kittui.Hint{{Action: actToggle, Label: textKeyTick, Priority: 1}, {Action: actAdoptAll, Label: textKeyMultiAll, Priority: 2}}
	if len(m.adm.list.Ticked()) > 0 {
		hints = append(hints, kittui.Hint{Action: actAdoptRun, Label: textKeyMultiRun, Priority: 2})
	}
	return hints
}

// multiButtons are the buttons of the table.
func (m *Model) multiButtons() []kittui.Hint {
	bar := []kittui.Hint{{Action: actAdoptAll, Label: textKeyMultiAll}}
	if len(m.adm.list.Ticked()) > 0 {
		bar = append(bar, kittui.Hint{Action: actAdoptRun, Label: textKeyMultiRun})
	}
	return bar
}

// multiOpenHints is the key that opens the table, while the list shows a foreign project.
func (m *Model) multiOpenHints() []kittui.Hint {
	if len(m.foreignSources()) == 0 {
		return nil
	}
	return []kittui.Hint{{Action: actAdoptMulti, Label: textKeyMultiOpen, Priority: 4}}
}

// ctKey gives a key to the table, or else to the Containers list, which opens its row on enter.
func (m *Model) ctKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if m.adm.open {
		open, handled := m.multiUpdate(msg)
		return m.multiOpen(open), handled
	}
	open, handled := m.ctUpdate(msg)
	return m.openContainer(open), handled
}

// ctInput is the input focus of the Containers area where no form covers it.
func (m *Model) ctInput() kittui.InputFocus {
	switch {
	case m.adm.open:
		return m.adm.list.Input()
	case m.ctv.open:
		return kittui.InputNavigation
	}
	return m.ctList.Input()
}

// ctBack is esc in the Containers area: it clears a search, then leaves the table or the detail, then the list.
func (m *Model) ctBack(msg tea.KeyPressMsg) {
	switch {
	case m.adm.open:
		if _, handled := m.adm.list.Update(msg); !handled {
			m.adm.open = false
		}
	case m.ctv.open:
		m.ctv = containerView{gen: m.ctv.gen}
	default:
		m.back(m.ctList, msg)
	}
}

// ctPosition is the position counter of the table or the list; the detail has none.
func (m *Model) ctPosition() string {
	switch {
	case m.adm.open:
		return m.adm.list.Position()
	case m.ctv.open:
		return ""
	}
	return m.ctList.Position()
}

// ctState is the state the Containers area covers its list with, for the help: the table or the detail.
func (m *Model) ctState() string {
	switch {
	case m.adm.open:
		return "adoptmulti"
	case m.ctv.open:
		return "detail"
	}
	return ""
}
