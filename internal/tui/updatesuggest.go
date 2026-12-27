package tui

import (
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Proposals and previews of the update rules form. When the form opens, the service is asked once for the filter
// and the changelog repository it would propose for each version variable. The list editors show a proposal
// as a marked row after their entries. A proposal is never part of the entries: it becomes one only when the
// person opens it, confirms the entry form and saves the form itself. While a filter is edited, a preview asks
// the registry after a pause in the typing.

// suggestPause is how long the typing rests before the preview asks the registry.
const suggestPause = 600 * time.Millisecond

// The bounds of what foreign text from the registry or the service may show.
const (
	maxProposals  = 64
	maxTagRunes   = 64
	maxNoteRunes  = 240
	maxPreviewLns = 5
)

// editorSuggest is the state of a list editor that proposes entries and previews its filter.
type editorSuggest struct {
	// mark labels a proposed row; sentence says per variable what a proposed filter lets through.
	mark     string
	sentence map[string]string
	// proposals are the candidates; shown are those whose variable has no entry, in row order after the entries.
	proposals, shown []listEntry
	// note says why there are no proposals.
	note string
	// seq numbers the preview requests so that a late answer is dropped; key is the variable and filter asked for.
	// seq is read by the timer, which runs apart from the interface.
	seq atomic.Int64
	key string
	pv  *entryPreview
}

type previewState int

const (
	previewWait previewState = iota
	previewInvalid
	previewFailed
	previewDone
)

// entryPreview is what the registry says about the filter in the open entry form.
type entryPreview struct {
	state    previewState
	text     string
	tags     []string
	omitted  int
	selected string
}

// suggestMsg carries an answer of the service: all is the one asked when the form opened, else it is the
// preview of one variable and filter for request seq.
type suggestMsg struct {
	form     *settingsForm
	all      bool
	seq      int64
	variable string
	res      control.UpdatesSuggestResult
	err      error
}

func (msg suggestMsg) applyTo(m *Model) { m.applySuggest(msg) }

// clip shortens foreign text to n runes.
func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

// plain reports whether s is free of control characters, so that it may become a value of the form.
func plain(s string) bool { return kittui.Escape(s) == s }

// askSuggest asks the service for the proposals of every variable of the stack of an opened update form.
func (m *Model) askSuggest(f *settingsForm) tea.Cmd {
	if len(m.stackVars(f.stack)) == 0 {
		return nil
	}
	return m.suggestCall(f, control.UpdatesSuggestArgs{Stack: f.stack}, suggestMsg{form: f, all: true})
}

// suggestCall asks the service without blocking the interface; the answer arrives as msg with the result.
func (m *Model) suggestCall(f *settingsForm, args control.UpdatesSuggestArgs, msg suggestMsg) tea.Cmd {
	sb, ok := m.backend.(SuggestBackend)
	if !ok {
		return nil
	}
	ctx := m.engineCtx(m.stackEngineOf(f.stack))
	return func() tea.Msg {
		msg.res, msg.err = sb.UpdatesSuggest(ctx, args)
		return msg
	}
}

// applySuggest takes the answer of the service when its form is still the one open.
func (m *Model) applySuggest(msg suggestMsg) {
	f := msg.form
	if m.set.form != f || f.lists["tags"] == nil || f.lists["changelog"] == nil {
		return
	}
	tags, logs := f.lists["tags"], f.lists["changelog"]
	if !msg.all {
		if e := tags; e.entry != nil && msg.seq == e.sug.seq.Load() {
			e.sug.pv = m.previewOf(msg)
		}
		return
	}
	if msg.err != nil {
		note := m.text.Lookup(textSuggestUnavailable, m.serviceText(msg.err))
		tags.sug.note, logs.sug.note = note, note
		return
	}
	tags.sug.proposals, logs.sug.proposals = nil, nil
	tags.sug.sentence = map[string]string{}
	seen := map[string]bool{}
	for i, v := range msg.res.Variables {
		if i >= maxProposals || seen[v.Variable] || !varNameRe.MatchString(v.Variable) {
			continue
		}
		seen[v.Variable] = true
		if validFilter(v.Suggested) {
			tags.sug.proposals = append(tags.sug.proposals, listEntry{key: v.Variable, value: v.Suggested})
			tags.sug.sentence[v.Variable] = clip(v.Sentence, maxNoteRunes)
		}
		if plain(v.ChangelogSource) && validRepo(v.ChangelogSource) {
			logs.sug.proposals = append(logs.sug.proposals, listEntry{key: v.Variable, value: v.ChangelogSource})
		}
	}
	tags.set(tags.entries)
	logs.set(logs.entries)
}

// validFilter reports whether a proposed filter is one the form could keep: plain, bounded and a regular expression.
func validFilter(s string) bool {
	if s == "" || len(s) > control.MaxSuggestFilterLen || !plain(s) {
		return false
	}
	_, err := regexp.Compile(s)
	return err == nil
}

// previewOf turns the answer for one variable into what the entry form shows.
func (m *Model) previewOf(msg suggestMsg) *entryPreview {
	if msg.err != nil {
		return &entryPreview{state: previewFailed, text: m.serviceText(msg.err)}
	}
	for _, v := range msg.res.Variables {
		if v.Variable != msg.variable {
			continue
		}
		if v.Error != "" {
			return &entryPreview{state: previewFailed, text: clip(v.Error, maxNoteRunes)}
		}
		pv := &entryPreview{state: previewDone, omitted: v.TagsOmitted, selected: clip(v.Selected, maxTagRunes)}
		for i, tag := range v.Tags {
			if i == control.MaxSuggestTags {
				pv.omitted += len(v.Tags) - i
				break
			}
			pv.tags = append(pv.tags, clip(tag, maxTagRunes))
		}
		return pv
	}
	return &entryPreview{state: previewFailed, text: m.text.Lookup(textPreviewNoAnswer)}
}

// previewSoon starts the pause for the filter of the open entry form when the variable or filter changed since
// the last look. A registry query never follows a single key: only the tick that ends the pause asks.
func (m *Model) previewSoon(f *settingsForm) tea.Cmd {
	e := f.editor
	if e == nil || e.entry == nil || !e.spec.preview {
		return nil
	}
	if _, ok := m.backend.(SuggestBackend); !ok {
		return nil
	}
	v := e.entry.Values()
	variable, filter := string(v["key"].Choice), strings.TrimSpace(v["value"].Text)
	if k := variable + "\x00" + filter; k != e.sug.key {
		e.sug.key = k
	} else {
		return nil
	}
	seq := e.sug.seq.Add(1)
	e.sug.pv = nil
	switch {
	case variable == "" || filter == "":
		return nil
	case !validFilterSyntax(filter):
		e.sug.pv = &entryPreview{state: previewInvalid}
		return nil
	}
	e.sug.pv = &entryPreview{state: previewWait}
	ask := m.suggestCall(f, control.UpdatesSuggestArgs{Stack: f.stack, Variable: variable, Filter: filter},
		suggestMsg{form: f, seq: seq, variable: variable})
	return m.after(suggestPause, func(time.Time) tea.Msg {
		// A later key or the closing of the entry made this pause stale.
		if e.sug.seq.Load() != seq {
			return nil
		}
		return ask()
	})
}

// validFilterSyntax is validFilter without the demand for plain text: a typed filter may hold what it likes.
func validFilterSyntax(s string) bool {
	if len(s) > control.MaxSuggestFilterLen {
		return false
	}
	_, err := regexp.Compile(s)
	return err == nil
}

// The templates of a tag filter: each fills the pattern field and leaves it open to editing.
const templateNone = "none"

var filterTemplates = []struct {
	id      string
	label   kittui.TextID
	pattern string
}{
	{"semver", textTemplateSemver, `^[0-9]+\.[0-9]+\.[0-9]+$`},
	{"calver", textTemplateCalver, `^[0-9]{4}\.[0-9]{1,2}(\.[0-9]+)?$`},
	{"prefix", textTemplatePrefix, `^v[0-9]+\.[0-9]+\.[0-9]+$`},
	{"suffix", textTemplateSuffix, `^[0-9]+\.[0-9]+\.[0-9]+-alpine$`},
}

func templateField() kittui.FormField {
	cs := []kittui.Choice{choice(templateNone, textTemplateNone)}
	for _, t := range filterTemplates {
		cs = append(cs, choice(t.id, t.label))
	}
	return kittui.FormField{ID: "template", Kind: kittui.FieldChoice, Label: textTemplateField, Hint: textTemplateHint, Choices: cs,
		Value: kittui.FormValue{Choice: templateNone}}
}

// applyTemplate writes the pattern of a template chosen in the entry form into the pattern field and puts the
// choice back, so that the same template can be chosen again after editing.
func applyTemplate(e *listEditor) {
	if e.entry == nil || !e.spec.templates {
		return
	}
	id := string(e.entry.Values()["template"].Choice)
	for _, t := range filterTemplates {
		if t.id == id {
			// The patterns are plain text, so the form takes them.
			_ = e.entry.SetValue("value", kittui.FormValue{Text: t.pattern})
			_ = e.entry.SetValue("template", kittui.FormValue{Choice: templateNone})
		}
	}
}

// suggestItems are the rows of the proposals whose variable has no entry yet; they follow the entries.
func (e *listEditor) suggestItems() []kittui.ListItem {
	e.sug.shown = nil
	var items []kittui.ListItem
	for _, p := range e.sug.proposals {
		if slicesHasKey(e.entries, p.key) {
			continue
		}
		items = append(items, kittui.ListItem{ID: kittui.ItemID(strconv.Itoa(len(e.entries) + len(e.sug.shown))),
			Cells: []string{p.key, p.value + "  (" + e.sug.mark + ")"}})
		e.sug.shown = append(e.sug.shown, p)
	}
	return items
}

func slicesHasKey(entries []listEntry, key string) bool {
	for _, en := range entries {
		if en.key == key {
			return true
		}
	}
	return false
}

// selectedProposal is the proposal under the cursor, if the cursor is on one.
func (e *listEditor) selectedProposal() (listEntry, bool) {
	sel, ok := e.list.Selected()
	if !ok {
		return listEntry{}, false
	}
	i, err := strconv.Atoi(string(sel))
	if err != nil || i < len(e.entries) || i-len(e.entries) >= len(e.sug.shown) {
		return listEntry{}, false
	}
	return e.sug.shown[i-len(e.entries)], true
}

// openAt opens the entry form of the row at index: an entry changes, a proposal starts a new entry with its values.
func (m *Model) openAt(e *listEditor, index int) {
	if index < len(e.entries) {
		m.openEntry(e, index)
		return
	}
	if j := index - len(e.entries); j < len(e.sug.shown) {
		if form := m.entryForm(e, e.sug.shown[j], -1); form != nil {
			e.entry, e.editing = form, -1
		}
	}
}

// listNote is the text under the list: what the proposal under the cursor allows, else why there is none.
func (m *Model) listNote(e *listEditor, width int) []string {
	var text string
	if p, ok := e.selectedProposal(); ok {
		sentence := e.sug.sentence[p.key]
		if sentence == "" {
			sentence = m.text.Lookup(textSuggestRepoSentence)
		}
		text = sentence + " " + m.text.Lookup(textSuggestTake)
	} else if len(e.entries) == 0 && len(e.sug.shown) == 0 {
		text = e.sug.note
	}
	if text == "" {
		return nil
	}
	return append([]string{""}, m.wrapped(detailMargin, kittui.StyleHint, text, width)...)
}

// filterPreviewLines is the preview under the entry form, at most maxPreviewLns lines.
func (m *Model) filterPreviewLines(e *listEditor, width int) []string {
	pv, t := e.sug.pv, m.text
	if pv == nil {
		return nil
	}
	var text string
	switch pv.state {
	case previewWait:
		text = t.Lookup(textPreviewWait)
	case previewInvalid:
		text = t.Lookup(textPreviewInvalid)
	case previewFailed:
		text = t.Lookup(textPreviewFailed, pv.text)
	default:
		if len(pv.tags) == 0 {
			text = t.Lookup(textPreviewNoTags)
		} else {
			text = t.Lookup(textPreviewTags, strings.Join(pv.tags, ", "))
			if pv.omitted > 0 {
				text += t.Lookup(textPreviewMore, pv.omitted)
			}
		}
		if pv.selected != "" {
			text += "\n" + t.Lookup(textPreviewSelected, pv.selected)
		} else {
			text += "\n" + t.Lookup(textPreviewNoSelection)
		}
	}
	lines := m.wrapped(detailMargin, kittui.StyleHint, text, width)
	if len(lines) > maxPreviewLns {
		lines = lines[:maxPreviewLns]
	}
	return append([]string{""}, lines...)
}

// editorKey handles a key of the open editor and then lets a chosen template and a changed filter act.
func (m *Model) editorKey(f *settingsForm, msg tea.KeyPressMsg) tea.Cmd {
	cmd := m.editorStep(f, msg)
	if e := f.editor; e != nil {
		applyTemplate(e)
		if e.entry == nil {
			e.sug.seq.Add(1)
			e.sug.key, e.sug.pv = "", nil
		}
	}
	return tea.Batch(cmd, m.previewSoon(f))
}
