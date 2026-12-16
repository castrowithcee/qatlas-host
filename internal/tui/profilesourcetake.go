package tui

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// Taking a file of the profile source for a layer shows the difference to the profile of the layer first, with the
// commit. The change that follows is profile.take with exactly that file and that commit, so a state that came in
// between is never taken unseen: the service answers the file of its last state, which is the one that is shown.

// takeForm asks for the layer and the file. A layer with a new state offers its own file first.
func (m *Model) takeForm() *settingsForm {
	files := m.sourceFiles()
	layer, file := string(profile.Layers[0]), files[0]
	for _, o := range m.set.profilePage.src.Layers {
		if o.State == control.ProfileLayerNewer && slices.Contains(files, o.Path) {
			layer, file = o.Layer, o.Path
			break
		}
	}
	var layers, paths []kittui.Choice
	for _, l := range profile.Layers {
		layers = append(layers, choice(string(l), layerTexts[l].name))
	}
	for _, p := range files {
		paths = append(paths, kittui.Choice{ID: kittui.ChoiceID(p), Label: dataLabel(p)})
	}
	f := m.newSettingsForm(formProfileTake, textTitleProfileTake, []kittui.FormField{
		choiceField("layer", textFieldProfileLayer, textHintProfileLayer, layers, layer),
		choiceField("file", textFieldProfileFile, textHintProfileFile, paths, file)})
	if f != nil {
		f.form.SetLead(textLeadProfileTake)
	}
	return f
}

// submitTake reads the file at the commit of the last state; the answer shows the difference.
func (m *Model) submitTake(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	layer, err := profile.ParseLayer(string(v["layer"].Choice))
	path := string(v["file"].Choice)
	if err != nil || !slices.Contains(m.sourceFiles(), path) {
		f.problems(m.bad("layer", textProblemProfileLayer))
		return nil
	}
	m.dropForm()
	ctx, host := m.ctx, m.set.profilePage.host
	return func() tea.Msg {
		res, err := host.ProfileSourceFile(ctx, control.ProfileSourceFileArgs{Path: path})
		// hostRanMsg carries the answer back to the event loop like the end of a run through sudo.
		return hostRanMsg{after: func([]byte, error) tea.Cmd { return m.applyProfileFile(layer, res, err) }}
	}
}

// applyProfileFile shows the difference and asks for the change.
func (m *Model) applyProfileFile(layer profile.Layer, res control.ProfileSourceFileResult, err error) tea.Cmd {
	t := m.text
	if err != nil {
		m.failure = t.Lookup(kittui.TextError, m.serviceText(err))
		return nil
	}
	if !res.Fits {
		m.tell(textTitleProfileTake, t.Lookup(textTakeNoFit, kittui.Escape(res.Path)), []string{kittui.Escape(res.Problem)})
		return nil
	}
	now, err := os.ReadFile(filepath.Join(profilesDir(), layer.File()))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		m.failure = t.Lookup(kittui.TextError, t.Lookup(textProblemProfileFile))
		return nil
	}
	label := m.layerLabel(layer)
	a := hostAsk{id: hostchange.ActionProfileTake, args: []string{string(layer), res.Path, res.Commit}, secret: []byte(res.Content),
		question: t.Lookup(textAskProfileTake, label, kittui.Escape(res.Path), short(res.Commit)),
		then:     func(bool) tea.Cmd { return m.loadPage(true) }}
	p, refusal := m.planHost(a)
	if refusal != "" {
		a.wipe()
		m.failure = t.Lookup(kittui.TextError, refusal)
		return nil
	}
	consequence := t.Lookup(textWhatProfileTake, label)
	if slices.Contains(m.set.profilePage.assigned, layer) {
		consequence += " " + t.Lookup(textWhatProfileReplace, label)
	}
	diff := profile.Diff(now, []byte(res.Content))
	body := func(width int) []string { return m.takeBody(res, label, diff, p.commands, width) }
	answers := []kittui.Answer{{Action: actYes, Label: textAnswerRunChange}, {Action: actNo, Label: textAnswerCancel}}
	m.askSheet(textTitleProfileTake, a.question, consequence, body, answers, func() tea.Cmd { return m.runHostChange(a) })
	if m.modal != nil && m.modal.kind == modalSheet && m.modal.question == a.question {
		m.modal.drop = a.wipe
	} else {
		a.wipe()
	}
	return nil
}

// takeBody is the difference of the layer to the file, line by line, and the commands below it.
func (m *Model) takeBody(res control.ProfileSourceFileResult, label string, diff, commands []string, width int) []string {
	t := m.text
	out := []string{m.line(detailIndent, kittui.StyleActive, t.Lookup(textTakeDiff, label, res.Path, short(res.Commit)), width)}
	if len(diff) == 0 {
		out = append(out, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textTakeSame, label), width)...)
	}
	for _, l := range diff {
		style := kittui.StyleHint
		switch {
		case strings.HasPrefix(l, "+"):
			style = kittui.StyleOK
		case strings.HasPrefix(l, "-"):
			style = kittui.StyleFail
		}
		out = append(out, m.wrapped(detailIndent, style, l, width)...)
	}
	out = append(out, "")
	for _, c := range commands {
		out = append(out, m.wrapped(detailIndent, kittui.StyleHint, "$ "+c, width)...)
	}
	return out
}
