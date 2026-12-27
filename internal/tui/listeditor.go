package tui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The editor of a FieldList: the kit's list field only shows a summary and leaves the editing to the
// application. The editor adds, changes and removes the entries of one list, plain values or pairs of a key
// and a value. It lives inside the form that owns the field and writes its summary back when it closes.

// listEntry is one entry; a plain value is kept in key.
type listEntry struct{ key, value string }

// listEditorSpec says what a list holds and how its entries read.
type listEditorSpec struct {
	// field is the FieldList of the form the editor belongs to.
	field kittui.FieldID
	title kittui.TextID
	// pair makes entries of a key and a value; else an entry is one value.
	pair bool
	// keyLabel and valueLabel title the columns and the fields of an entry; valueLabel is used for a plain value.
	keyLabel, keyHint     kittui.TextID
	valueLabel, valueHint kittui.TextID
	intro, empty          kittui.TextID
	// ordered lists give the order a meaning and can be moved; repeat lets one value stand more than once.
	ordered, repeat bool
	// choices are the keys a pair can take, shown as a choice; none asks for the key as text.
	choices []string
	// check returns the problems of one entry, by field "key" or "value".
	check func(m *Model, e listEntry) []kittui.FormProblem
	// preview shows the tags a filter lets through while it is edited; templates add a choice that fills it.
	preview, templates bool
}

type listEditor struct {
	spec    listEditorSpec
	entries []listEntry
	list    *kittui.List
	// entry is the open form of one entry; editing is the index it changes, -1 for a new one.
	entry   *kittui.Form
	editing int
	// sug holds the proposals and the preview of the editor.
	sug editorSuggest
}

func (m *Model) newListEditor(spec listEditorSpec, entries []listEntry) *listEditor {
	cols := []kittui.Column{{Title: spec.valueLabel}}
	if spec.pair {
		cols = []kittui.Column{{Title: spec.keyLabel}, {Title: spec.valueLabel, Flex: true}}
	}
	list, err := kittui.NewList(kittui.ListSpec{Menu: true, Columns: cols, Keys: listKeys(), Search: kittui.SearchByKey, Empty: spec.empty}, m.pageKeys(), m.text)
	if err != nil {
		m.fail(err.Error())
		return nil
	}
	list.SetFocused(true)
	e := &listEditor{spec: spec, list: list, editing: -1}
	e.sug.mark = m.text.Lookup(textSuggestMark)
	e.set(entries)
	return e
}

// set replaces the entries; a list of pairs stays in the order of its keys.
func (e *listEditor) set(entries []listEntry) {
	e.entries = slices.Clone(entries)
	if e.spec.pair {
		slices.SortFunc(e.entries, func(a, b listEntry) int { return strings.Compare(a.key, b.key) })
	}
	items := make([]kittui.ListItem, len(e.entries))
	for i, en := range e.entries {
		cells := []string{en.key}
		if e.spec.pair {
			cells = []string{en.key, en.value}
		}
		items[i] = kittui.ListItem{ID: kittui.ItemID(strconv.Itoa(i)), Cells: cells}
	}
	items = append(items, e.suggestItems()...)
	// The items are built here and fit the columns, so the kit has nothing to refuse.
	_ = e.list.SetItems(items)
}

// summary is what the field of the form shows.
func (e *listEditor) summary() string {
	parts := make([]string, len(e.entries))
	for i, en := range e.entries {
		parts[i] = en.key
		if e.spec.pair {
			parts[i] = en.key + " → " + en.value
		}
	}
	return strings.Join(parts, ", ")
}

// input is the input focus of the editor.
func (e *listEditor) input() kittui.InputFocus {
	if e.entry != nil {
		return e.entry.Input()
	}
	return e.list.Input()
}

// entryForm builds the form of one entry with the values of en, which is a new entry unless index says which one it
// changes.
func (m *Model) entryForm(e *listEditor, en listEntry, index int) *kittui.Form {
	s := e.spec
	var fields []kittui.FormField
	switch {
	case !s.pair:
		fields = []kittui.FormField{textField("key", s.valueLabel, s.valueHint, en.key)}
	default:
		key := textField("key", s.keyLabel, s.keyHint, en.key)
		if len(s.choices) > 0 {
			// A name stands for its own text: the translator returns an ID it has no text for as it is.
			var cs []kittui.Choice
			for _, c := range s.choices {
				cs = append(cs, kittui.Choice{ID: kittui.ChoiceID(c), Label: kittui.TextID(c)})
			}
			first := s.choices[0]
			if en.key != "" {
				first = en.key
			}
			key = kittui.FormField{ID: "key", Kind: kittui.FieldChoice, Label: s.keyLabel, Hint: s.keyHint, Choices: cs,
				Value: kittui.FormValue{Choice: kittui.ChoiceID(first)}}
		}
		fields = []kittui.FormField{key, textField("value", s.valueLabel, s.valueHint, en.value)}
		if s.templates {
			fields = append(fields, templateField())
		}
	}
	form, err := kittui.NewForm(kittui.FormSpec{Fields: fields, Keys: formKeys(), Creates: index < 0, ButtonsBelow: true, Buttons: []kittui.FormButton{
		{Action: actSave, Label: textKeyApply, Primary: true}, {Action: actBack, Label: kittui.TextKeyDiscard}}}, m.pageKeys(), m.text)
	if err != nil {
		m.fail(err.Error())
		return nil
	}
	return form
}

// openEntry opens the form of the entry at index, or of a new one for -1.
func (m *Model) openEntry(e *listEditor, index int) {
	var en listEntry
	if index >= 0 {
		en = e.entries[index]
	}
	if form := m.entryForm(e, en, index); form != nil {
		e.entry, e.editing = form, index
	}
}

// editorStep handles a key of the open editor of a form.
func (m *Model) editorStep(f *settingsForm, msg tea.KeyPressMsg) tea.Cmd {
	if e := f.editor; e.entry != nil {
		return m.entryStep(e, msg)
	}
	return m.listStep(f, msg)
}

// entryStep handles a key of the open form of one entry.
func (m *Model) entryStep(e *listEditor, msg tea.KeyPressMsg) tea.Cmd {
	act, handled := e.entry.Update(msg)
	switch {
	case act == actSave && handled:
		m.submitEntry(e)
	case act == actBack:
		e.entry = nil
	default:
		if id, ok := m.pageKeys().Match(msg, e.entry.Input()); ok && id == actForceQuit {
			return m.quit()
		}
	}
	return nil
}

// selectedIndex is the row the cursor is on.
func (e *listEditor) selectedIndex() (int, bool) {
	sel, ok := e.list.Selected()
	if !ok {
		return 0, false
	}
	i, err := strconv.Atoi(string(sel))
	return i, err == nil
}

// listStep handles a key of the list of the editor.
func (m *Model) listStep(f *settingsForm, msg tea.KeyPressMsg) tea.Cmd {
	e := f.editor
	open, handled := e.list.Update(msg)
	if open != "" {
		if i, err := strconv.Atoi(string(open)); err == nil {
			m.openAt(e, i)
		}
		return nil
	}
	if handled {
		return nil
	}
	id, ok := m.pageKeys().Match(msg, e.list.Input())
	if !ok {
		return nil
	}
	if id == actForceQuit {
		return m.quit()
	}
	m.listAction(f, id)
	return nil
}

// listAction does what a key of the list asks for.
func (m *Model) listAction(f *settingsForm, id kittui.ActionID) {
	e := f.editor
	i, onRow := e.selectedIndex()
	switch id {
	case actBack:
		m.closeEditor(f)
	case actAdd:
		m.openEntry(e, -1)
	case actEdit:
		if onRow {
			m.openAt(e, i)
		}
	case actRemove:
		if onRow && i < len(e.entries) {
			e.set(slices.Delete(slices.Clone(e.entries), i, i+1))
		}
	case actMoveUp, actMoveDown:
		if onRow && e.spec.ordered && i < len(e.entries) {
			e.move(i, map[kittui.ActionID]int{actMoveUp: -1, actMoveDown: 1}[id])
		}
	}
}

// entryClick is a click in the form of an entry; save and discard take the way of their keys.
func (m *Model) entryClick(e *listEditor, res kittui.MouseResult) tea.Cmd {
	act, handled := e.entry.Click(res)
	switch {
	case act == actSave && handled:
		m.submitEntry(e)
	case act == actBack:
		e.entry = nil
	}
	return nil
}

// editorRowClick marks the clicked entry; a double click opens it, as the key that opens a row does.
func (m *Model) editorRowClick(e *listEditor, res kittui.MouseResult) tea.Cmd {
	if open, _ := e.list.Click(res); open != "" {
		if key, ok := m.keyOf(res.Action); ok {
			return m.press(key)
		}
	}
	return nil
}

// move swaps the entry at i with its neighbour in the direction by and keeps the cursor on it.
func (e *listEditor) move(i, by int) {
	j := i + by
	if j < 0 || j >= len(e.entries) {
		return
	}
	entries := slices.Clone(e.entries)
	entries[i], entries[j] = entries[j], entries[i]
	e.set(entries)
	e.list.Select(kittui.ItemID(strconv.Itoa(j)))
}

// submitEntry checks the entry of the open form and, when it holds up, takes it into the list.
func (m *Model) submitEntry(e *listEditor) {
	v := e.entry.Values()
	var en listEntry
	var ps []kittui.FormProblem
	if e.spec.pair {
		en.key = string(v["key"].Choice)
		if en.key == "" {
			en.key = strings.TrimSpace(v["key"].Text)
		}
		en.value = strings.TrimSpace(v["value"].Text)
	} else {
		en.key = strings.TrimSpace(v["key"].Text)
	}
	if en.key == "" {
		ps = append(ps, m.bad("key", textProblemRequired))
	}
	if e.spec.pair && en.value == "" {
		ps = append(ps, m.bad("value", textProblemRequired))
	}
	for i, other := range e.entries {
		if !e.spec.repeat && i != e.editing && other.key == en.key && en.key != "" {
			ps = append(ps, m.bad("key", textProblemListTwice, en.key))
		}
	}
	if len(ps) == 0 && e.spec.check != nil {
		ps = e.spec.check(m, en)
	}
	if len(ps) > 0 {
		e.entry.SetProblems(ps)
		return
	}
	entries := slices.Clone(e.entries)
	if e.editing >= 0 {
		entries[e.editing] = en
	} else {
		entries = append(entries, en)
	}
	e.set(entries)
	e.entry = nil
}

// openEditor shows the editor of the list field the form has the focus in; ok is false for any other field.
func (m *Model) openEditor(f *settingsForm) bool {
	e := f.lists[f.form.Focused()]
	if e == nil {
		return false
	}
	f.editor = e
	return true
}

// closeEditor ends the editor and gives the summary to the field.
func (m *Model) closeEditor(f *settingsForm) {
	e := f.editor
	f.editor = nil
	if e != nil {
		// The summary is plain text without control characters, so the form takes it.
		_ = f.form.SetValue(e.spec.field, kittui.FormValue{Text: e.summary()})
	}
}

// editorView draws the editor under its heading.
func (m *Model) editorView(e *listEditor, width, height int) string {
	head := []string{m.heading(e.spec.title, width)}
	if e.entry != nil {
		head = append(head, "")
		pre := m.filterPreviewLines(e, width)
		room := max(height-len(head)-len(pre), 1)
		view, targets := e.entry.View(m.styles, width, room)
		m.parts = append(m.parts, mousePart{rect: kittui.Rect{Y: len(head), Width: width, Height: room}, targets: targets,
			click: func(res kittui.MouseResult) tea.Cmd { return m.entryClick(e, res) }})
		return strings.Join(append(append(head, view), pre...), "\n")
	}
	head = append(head, m.wrapped(detailMargin, kittui.StyleHint, m.text.Lookup(e.spec.intro), width)...)
	head = append(head, "")
	note := m.listNote(e, width)
	room := max(height-len(head)-len(note), 1)
	view, targets := e.list.View(m.styles, width, room)
	m.parts = append(m.parts, mousePart{rect: kittui.Rect{Y: len(head), Width: width, Height: room}, list: e.list, targets: targets,
		click: func(res kittui.MouseResult) tea.Cmd { return m.editorRowClick(e, res) }})
	return strings.Join(append(append(head, view), note...), "\n")
}

// editorHints are the keys of the open editor.
func (m *Model) editorHints(e *listEditor) []kittui.Hint {
	if e.entry != nil {
		return append(e.entry.Hints(), kittui.Hint{Action: actBack, Label: textKeyCancelForm})
	}
	hints := []kittui.Hint{{Action: actAdd, Label: textKeyAdd, Priority: 3}, {Action: actEdit, Label: textKeyEdit, Priority: 3},
		{Action: actRemove, Label: textKeyRemove, Priority: 3}}
	if e.spec.ordered {
		hints = append(hints, kittui.Hint{Action: actMoveUp, Label: textKeyMoveUp, Priority: 3},
			kittui.Hint{Action: actMoveDown, Label: textKeyMoveDown, Priority: 3})
	}
	return append(hints, kittui.Hint{Action: actBack, Label: textKeyDone, Priority: 1})
}
