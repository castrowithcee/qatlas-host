package tui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The suggested HTTP check of the check form. For a stack without an HTTP check the service is asked once when
// the form opens. The suggestions stand above the form, marked as suggestions, and a choice field at its end
// fills the check fields from one of them. Nothing is stored before the form is saved. One key asks the
// container of the stack once for the chosen suggestion; the form shows the status and whether the texts were
// found, never what the container answered.

const (
	// maxCheckSuggestions bounds what the form takes from the service.
	maxCheckSuggestions = 8
	suggestField        = "suggest"
	suggestNone         = "none"
	maxStatusDigits     = 999
)

// checkSuggest is what the check form knows about the suggestions.
type checkSuggest struct {
	items []control.CheckSuggestion
	// applied is the choice the check fields were last filled for.
	applied kittui.ChoiceID
	// busy says a live request is under way; note is why the last one gave no answer.
	busy bool
	note string
}

// checkSuggestMsg carries the suggestions that were asked for before the form opens, with the settings it opens on.
type checkSuggestMsg struct {
	settings control.StackSettingsResult
	res      control.CheckSuggestResult
	err      error
}

func (msg checkSuggestMsg) applyTo(m *Model) {
	var items []control.CheckSuggestion
	if msg.err == nil {
		items = cleanSuggestions(msg.res)
	}
	m.openCheckFormWith(msg.settings, items)
}

// checkProbeMsg carries the answer of one live request for the suggestion at index item.
type checkProbeMsg struct {
	form *settingsForm
	item int
	res  control.CheckSuggestResult
	err  error
}

func (msg checkProbeMsg) applyTo(m *Model) { m.applyProbe(msg) }

// cleanSuggestions keeps the suggestions the form could save: the answer is foreign data.
func cleanSuggestions(res control.CheckSuggestResult) []control.CheckSuggestion {
	var out []control.CheckSuggestion
	for _, s := range res.Suggestions {
		if len(out) == maxCheckSuggestions {
			break
		}
		if serviceNameRe.MatchString(s.Service) && s.Port >= 1 && s.Port <= 65535 && plain(s.Path) &&
			strings.HasPrefix(s.Path, "/") && !strings.ContainsAny(s.Path, "# ") &&
			s.Status >= minStatus && s.Status <= maxStatus &&
			len(s.Contains) <= maxProbeText && len(s.Excludes) <= maxProbeText && plain(s.Contains) && plain(s.Excludes) {
			s.Image, s.Probe = "", nil
			out = append(out, s)
		}
	}
	return out
}

// askCheckSuggest asks for the suggestions of a stack without an HTTP check, then opens the form; nil where the
// backend cannot suggest or the stack has a check.
func (m *Model) askCheckSuggest(stack string, res control.StackSettingsResult) tea.Cmd {
	cb, ok := m.backend.(CheckSuggestBackend)
	if !ok {
		return nil
	}
	ctx := m.engineCtx(m.stackEngineOf(stack))
	return func() tea.Msg {
		r, err := cb.CheckSuggest(ctx, control.CheckSuggestArgs{Stack: stack})
		return checkSuggestMsg{settings: res, res: r, err: err}
	}
}

// suggestFormField is the choice that fills the check fields from a suggestion.
func (m *Model) suggestFormField(items []control.CheckSuggestion) kittui.FormField {
	cs := []kittui.Choice{choice(suggestNone, textSuggestNone)}
	for i, it := range items {
		text := m.text.Lookup(textSuggestChoice, it.Service, it.Port, it.Path)
		if it.Weak {
			text += " " + m.text.Lookup(textSuggestWeakMark)
		}
		cs = append(cs, kittui.Choice{ID: kittui.ChoiceID(strconv.Itoa(i)), Text: text})
	}
	return kittui.FormField{ID: suggestField, Kind: kittui.FieldChoice, Label: textFieldSuggest, Hint: textHintSuggest,
		Choices: cs, Value: kittui.FormValue{Choice: suggestNone}}
}

// chosen is the index of the suggestion chosen in the form, else the first one.
func (s *checkSuggest) chosen(f *settingsForm) int {
	if i, err := strconv.Atoi(string(f.form.Values()[suggestField].Choice)); err == nil && i >= 0 && i < len(s.items) {
		return i
	}
	return 0
}

// takeSuggestion fills the check fields when the person chose another suggestion. The fields are the form's own
// afterwards: they can be edited, and nothing is saved before the form is.
func (m *Model) takeSuggestion(f *settingsForm) {
	s := f.csug
	if s == nil {
		return
	}
	id := f.form.Values()[suggestField].Choice
	if id == s.applied {
		return
	}
	s.applied = id
	i, err := strconv.Atoi(string(id))
	if err != nil || i < 0 || i >= len(s.items) {
		return
	}
	it := s.items[i]
	set := func(field string, v kittui.FormValue) { _ = f.form.SetValue(kittui.FieldID(field), v) }
	text := func(s string) kittui.FormValue { return kittui.FormValue{Text: s} }
	set("http", kittui.FormValue{Choice: choiceOn})
	set("scheme", kittui.FormValue{Choice: schemeHTTP})
	set("url", text(""))
	set("service", text(it.Service))
	set("port", text(strconv.Itoa(it.Port)))
	set("path", text(it.Path))
	set("status", text(strconv.Itoa(it.Status)))
	set("contains", text(it.Contains))
	set("excludes", text(it.Excludes))
}

// probeSuggestion asks the container once for the chosen suggestion; a key while a request is under way does nothing.
func (m *Model) probeSuggestion(f *settingsForm) tea.Cmd {
	s := f.csug
	cb, ok := m.backend.(CheckSuggestBackend)
	if s == nil || s.busy || !ok {
		return nil
	}
	i := s.chosen(f)
	s.busy, s.note = true, ""
	args := control.CheckSuggestArgs{Stack: f.stack, Service: s.items[i].Service, Port: s.items[i].Port, Probe: true}
	ctx := m.engineCtx(m.stackEngineOf(f.stack))
	return func() tea.Msg {
		r, err := cb.CheckSuggest(ctx, args)
		return checkProbeMsg{form: f, item: i, res: r, err: err}
	}
}

// applyProbe shows the answer when its form is still the one open. Only the numbers and flags of the probe are
// kept, and the reason of a failure as a bounded, plain text.
func (m *Model) applyProbe(msg checkProbeMsg) {
	f := msg.form
	if m.set.form != f || f.csug == nil {
		return
	}
	s := f.csug
	s.busy = false
	if msg.err != nil {
		s.note = m.text.Lookup(textSuggestProbeFailed, m.serviceText(msg.err))
		return
	}
	it := s.items[msg.item]
	for _, r := range msg.res.Suggestions {
		if r.Probe != nil && r.Service == it.Service && r.Port == it.Port && r.Path == it.Path {
			p := *r.Probe
			p.Failure = clip(kittui.Escape(p.Failure), maxNoteRunes)
			s.items[msg.item].Probe = &p
			return
		}
	}
	s.note = m.text.Lookup(textSuggestNoProbe)
}

// suggestLines are the lines above the form: the suggestions, what a live request found, and the key.
func (m *Model) suggestLines(f *settingsForm, width int) []string {
	s, t := f.csug, m.text
	lines := []string{m.line(detailMargin, kittui.StyleActive, t.Lookup(textSuggestHead), width)}
	for _, it := range s.items {
		text := t.Lookup(textSuggestItem, it.Service, it.Port, it.Path, it.Status)
		if it.Contains != "" || it.Excludes != "" {
			text += " " + t.Lookup(textSuggestTexts)
		}
		if it.Weak {
			text += " " + t.Lookup(textSuggestWeak)
		}
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, text, width)...)
		if it.Probe != nil {
			lines = append(lines, m.wrapped(detailIndent+2, kittui.StyleHint, m.probeText(*it.Probe), width)...)
		}
	}
	switch {
	case s.busy:
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textSuggestBusy), width)...)
	case s.note != "":
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleWarn, s.note, width)...)
	}
	lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textSuggestHelp, m.pageKeys().Label(actCheckProbe)), width)...)
	return append(lines, "")
}

// probeText says what one request found: the status, and for each text whether it was there.
func (m *Model) probeText(p control.CheckProbe) string {
	t := m.text
	if p.Status < 1 || p.Status > maxStatusDigits {
		if p.Failure == "" {
			return t.Lookup(textProbeNoAnswer)
		}
		return t.Lookup(textProbeFailed, p.Failure)
	}
	parts := []string{t.Lookup(textProbeStatus, p.Status)}
	if p.ContainsFound != nil {
		parts = append(parts, t.Lookup(map[bool]kittui.TextID{true: textProbeFound, false: textProbeMissing}[*p.ContainsFound]))
	}
	if p.ExcludesFound != nil {
		parts = append(parts, t.Lookup(map[bool]kittui.TextID{true: textProbeExcluded, false: textProbeNotExcluded}[*p.ExcludesFound]))
	}
	parts = append(parts, t.Lookup(map[bool]kittui.TextID{true: textProbeMatches, false: textProbeDiffers}[p.Matches]))
	return strings.Join(parts, ", ")
}

// checkExtraHints are the footer keys the check form adds to those of its fields.
func (f *settingsForm) checkExtraHints() []kittui.Hint {
	if f.csug == nil {
		return nil
	}
	return []kittui.Hint{{Action: actCheckProbe, Label: textKeyCheckProbe, Priority: 2}}
}

func checkProbeKeys() []kittui.Action {
	return []kittui.Action{act(actCheckProbe, kittui.LevelCtrl, textKeyCheckProbe, "ctrl+x")}
}

// formKey hands a key to the open form. The probe key asks the suggestion once.
func (m *Model) formKey(msg tea.KeyPressMsg) tea.Cmd {
	f := m.set.form
	if f.csug != nil && m.pageKeys().Is(msg, actCheckProbe, f.form.Input()) {
		return m.probeSuggestion(f)
	}
	cmd := m.formKeyStep(msg)
	if m.set.form == f {
		m.takeSuggestion(f)
	}
	return cmd
}
