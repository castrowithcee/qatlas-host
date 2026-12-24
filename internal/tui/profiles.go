package tui

import (
	"encoding/json"
	"io"
	"os"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// The Profiles page of Settings shows the profile assigned to each layer and, per building block, the wanted state
// that follows from merging them with the layer it comes from. Assigning and removing are changes of the host: they
// go through the register of host changes with the sentence, the exact commands and y, like every change as root.

const (
	formProfileAssign formKind = 960
	formProfileRemove formKind = 961
	// The forms of the profile source: the source itself, the typed fingerprint of a host key that changed, and the
	// layer and file to take.
	formProfileSource  formKind = 962
	formProfileHostKey formKind = 963
	formProfileTake    formKind = 964
)

// profilesDir is where the assigned profiles are read; tests replace it.
var profilesDir = func() string { return profile.Dir }

// profilePage is what the page read: the layers that have a profile, the wanted state that follows, and why the
// profiles could not be merged, empty when they could.
type profilePage struct {
	assigned []profile.Layer
	// stations are the control stations that proposed the profile of a layer.
	stations map[profile.Layer]string
	eff      profile.Effective
	problem  string
	// host reads the profile source, nil where the interface cannot reach the host service; src is what it answered
	// and srcErr why it did not.
	host   HostProfileSource
	src    control.ProfileSourceResult
	srcErr error
	// drift is the comparison of each building block with the host by its name; driftErr says why there is none.
	drift    map[string]control.ProfileDrift
	driftErr string
	// byRoot says that the comparison was read through sudo.
	byRoot bool
	// pending is the step whose password the open form asks for, of the building block from.
	pending control.ProfileStep
	from    profile.Source
}

// profileReader reads the assigned profiles, where one is assigned their comparison with the host, and the profile
// source. A profile that cannot be read is a problem the page shows, so that the layer can still be replaced or removed;
// a host service that does not answer leaves the rest of the page as it is.
func (m *Model) profileReader() func() (any, error) {
	ctx, host, compare := m.ctx, m.set.profilePage.host, m.alerts.compare
	if m.alerts.compareRoot != nil {
		compare = m.alerts.compareRoot
	}
	return func() (any, error) {
		dir := profilesDir()
		p := profilePage{assigned: profile.Assigned(dir), stations: map[profile.Layer]string{}, host: host}
		for _, l := range p.assigned {
			// The profile source says on its own that a record cannot be read.
			if from, _, err := profile.ReadOrigin(dir, l); err == nil {
				p.stations[l] = from.Station
			}
		}
		var err error
		if p.eff, err = profile.Load(dir); err != nil {
			p.problem = err.Error()
		}
		if compare != nil && len(p.eff.Blocks) > 0 {
			p.drift, p.driftErr = readDrift(ctx, compare)
		}
		if host != nil {
			p.src, p.srcErr = host.ProfileSource(ctx)
		}
		return p, nil
	}
}

func (m *Model) profilesReady() bool { return m.set.profiles.loaded && m.set.profiles.err == nil }

func (m *Model) layerLabel(l profile.Layer) string { return m.text.Lookup(layerTexts[l].name) }

var layerTexts = map[profile.Layer]struct{ name, meaning kittui.TextID }{
	profile.LayerBase:      {textLayerBase, textLayerBaseMeaning},
	profile.LayerRole:      {textLayerRole, textLayerRoleMeaning},
	profile.LayerDeviation: {textLayerDeviation, textLayerDeviationMeaning},
}

// profileValue is the wanted value of a block as one compact line.
func profileValue(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

func (m *Model) profileLines(width int) []string {
	s, t := m.set, m.text
	if !m.profilesReady() {
		return m.partLines(s.profiles, width)
	}
	p := s.profilePage
	out := append(m.profileSourceLines(width), m.heading(textProfileLayers, width))
	for _, l := range profile.Layers {
		state, style := t.Lookup(textProfileNone), kittui.StyleHint
		if slices.Contains(p.assigned, l) {
			state, style = t.Lookup(textProfileAssigned), kittui.StyleText
		}
		out = append(out, m.line(detailIndent, style, m.layerLabel(l)+": "+state+". "+t.Lookup(layerTexts[l].meaning), width))
		out = append(out, m.layerOriginLines(l, width)...)
	}
	out = append(out, "", m.heading(textProfileWanted, width))
	switch {
	case p.problem != "":
		out = append(out, m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(textProfileProblem, p.problem), width)...)
	case len(p.eff.Blocks) == 0:
		out = append(out, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textProfileEmpty), width)...)
	}
	for _, b := range p.eff.Blocks {
		out = append(out, m.line(detailIndent, kittui.StyleText, t.Lookup(textProfileBlock, b.Block, m.layerLabel(b.Layer), profileValue(b.Value)), width))
		out = append(out, m.driftLines(b.Block, width)...)
	}
	if p.driftErr != "" {
		out = append(out, m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textDriftNoAnswer, p.driftErr), width)...)
	}
	out = append(out, "")
	return append(out, m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textProfileNote), width)...)
}

func (m *Model) profileHints() []kittui.Hint {
	if !m.profilesReady() {
		return nil
	}
	hints := []kittui.Hint{{Action: actAdd, Label: textKeyProfileAssign, Priority: 3}}
	if len(m.set.profilePage.assigned) > 0 {
		hints = append(hints, kittui.Hint{Action: actRemove, Label: textKeyProfileRemove, Priority: 3, Button: kittui.ButtonDanger})
	}
	if _, _, ok := m.driftStep(); ok {
		hints = append(hints, kittui.Hint{Action: actEdit, Label: textKeyProfileApply, Priority: 3})
	}
	if m.rootCompareOffered() {
		hints = append(hints, kittui.Hint{Action: actProfileCompare, Label: textKeyProfileCompare, Priority: 3})
	}
	hints = append(hints, kittui.Hint{Action: actProfileExport, Label: textKeyProfileExport, Priority: 3})
	return append(hints, m.sourceHints()...)
}

// profileAction opens the form to assign a profile or to remove the one of a layer, or asks for the next change that
// brings the host to its profiles.
func (m *Model) profileAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	h := m.profileHints()
	if !slices.ContainsFunc(h, func(x kittui.Hint) bool { return x.Action == id }) {
		return nil, false
	}
	switch id {
	case actProfileSource, actProfileSourceRemove, actFetch, actProfileTake:
		return m.sourceAction(id), true
	case actProfileCompare:
		return m.compareAsRoot(), true
	case actProfileExport:
		return m.exportAsRoot(""), true
	case actEdit:
		return m.askDrift(), true
	case actRemove:
		return m.openForm(m.profileForm(formProfileRemove, textTitleProfileRemove, m.set.profilePage.assigned)), true
	}
	f := m.profileForm(formProfileAssign, textTitleProfileAssign, profile.Layers)
	if f != nil {
		f.form.SetLead(textLeadProfileAssign)
	}
	return m.openForm(f), true
}

func (m *Model) profileForm(kind formKind, title kittui.TextID, layers []profile.Layer) *settingsForm {
	var choices []kittui.Choice
	for _, l := range layers {
		choices = append(choices, choice(string(l), layerTexts[l].name))
	}
	fields := []kittui.FormField{choiceField("layer", textFieldProfileLayer, textHintProfileLayer, choices, string(layers[0]))}
	if kind == formProfileAssign {
		fields = append(fields, pathField("path", textFieldProfilePath, textHintProfilePath, kittui.PathFiles, nil))
	}
	return m.newSettingsForm(kind, title, fields)
}

// readProfileFile reads the file to assign, at most one byte more than a profile may hold, so that a larger one
// is refused by the check; cause is the text of the problem.
func readProfileFile(path string) ([]byte, kittui.TextID) {
	file, err := os.Open(path)
	if err != nil {
		return nil, textProblemProfileFile
	}
	defer file.Close()
	if st, err := file.Stat(); err != nil || !st.Mode().IsRegular() {
		return nil, textProblemProfileFile
	}
	data, err := io.ReadAll(io.LimitReader(file, profile.MaxBytes+1))
	if err != nil {
		return nil, textProblemProfileFile
	}
	return data, ""
}

// submitProfileForm asks for the assignment or the removal chosen in the form.
func (m *Model) submitProfileForm(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	if f.kind == formProfilePassword {
		return m.submitDriftPassword(f, v)
	}
	switch f.kind {
	case formProfileExportAdmin:
		return m.submitExportAdmin(v)
	case formProfileExportSave:
		return m.submitExportSave(f, v)
	}
	if f.kind >= formProfileSource {
		return m.submitSourceForm(f, v)
	}
	t := m.text
	layer, err := profile.ParseLayer(string(v["layer"].Choice))
	if err != nil {
		f.problems(m.bad("layer", textProblemProfileLayer))
		return nil
	}
	a := hostAsk{id: hostchange.ActionProfileUnassign, args: []string{string(layer)},
		question: t.Lookup(textAskProfileRemove, m.layerLabel(layer)),
		lead:     []kittui.DialogLine{{Text: t.Lookup(textWhatProfileRemove), Style: kittui.StyleHint}},
		then:     func(bool) tea.Cmd { return m.loadPage(true) }}
	if f.kind == formProfileAssign {
		path := strings.TrimSpace(v["path"].Text)
		data, cause := readProfileFile(path)
		if cause != "" {
			f.problems(m.bad("path", cause))
			return nil
		}
		if err := profile.Validate(layer, data); err != nil {
			f.problem(t.Lookup(textProblemProfileInvalid, kittui.Escape(err.Error())), t.Lookup(textFormFix))
			return nil
		}
		a.id, a.secret = hostchange.ActionProfileAssign, data
		a.question = t.Lookup(textAskProfileAssign, kittui.Escape(path), m.layerLabel(layer))
		a.lead = []kittui.DialogLine{{Text: t.Lookup(textWhatProfileAssign), Style: kittui.StyleHint}}
		if slices.Contains(m.set.profilePage.assigned, layer) {
			a.lead = append(a.lead, kittui.DialogLine{Text: t.Lookup(textWhatProfileReplace, m.layerLabel(layer)), Style: kittui.StyleWarn})
		}
	}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}
