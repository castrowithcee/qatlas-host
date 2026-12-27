package tui

import (
	"maps"
	"slices"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// recipeLines is the view of one recipe: what it is, what the host has of it, what it touches and its settings.
func (m *Model) recipeLines(r recipeRow, width int) []string {
	t, lang := m.text, string(m.lang)
	out := append(m.wrapped(detailIndent, kittui.StyleText, r.rec.Summary.In(lang), width), "")
	state, style := m.recipeState(r)
	out = append(out, m.wrapped(detailIndent, style, state, width)...)
	for _, pkg := range slices.Sorted(maps.Keys(r.det.TooOld)) {
		out = append(out, m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textRcpTooOld, pkg, r.det.TooOld[pkg]), width)...)
	}
	out = append(append(out, m.correctionView(r.pending, width)...), "")
	field := func(label kittui.TextID, values []string) {
		if len(values) > 0 {
			out = append(out, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(label)+": "+strings.Join(values, ", "), width)...)
		}
	}
	versions := make([]string, 0, len(r.det.Versions))
	for _, pkg := range slices.Sorted(maps.Keys(r.det.Versions)) {
		versions = append(versions, pkg+" "+r.det.Versions[pkg])
	}
	rel, release := r.rec.Release()
	if release {
		m.releaseSource(r, rel, field)
	}
	field(textRcpPackages, r.rec.Packages())
	field(textRcpVersions, versions)
	field(textRcpFiles, recipeFiles(r.rec, m.sw.found.backend))
	field(textRcpServices, r.rec.Units())
	// The user is the only setting of a release, named above.
	if release || len(r.rec.Settings) == 0 {
		return out
	}
	out = append(out, "", m.line(detailIndent, kittui.StyleActive, t.Lookup(textRcpSettings), width))
	for _, s := range r.rec.Settings {
		out = append(out, m.wrapped(detailIndent, kittui.StyleText, s.Label.In(lang)+" ("+s.Key+"): "+m.settingValue(r, s), width)...)
	}
	return out
}

// recipeState is the sentence of what the host has of the recipe, and its style.
func (m *Model) recipeState(r recipeRow) (string, kittui.TextStyle) {
	t, d := m.text, r.det
	_, container := r.rec.Stack()
	switch {
	case d.Stale:
		return t.Lookup(recipeText(r.rec, textRcpSayStale)), kittui.StyleWarn
	case d.Status == recipe.Missing && !m.installable(r):
		return t.Lookup(textRcpSayNoSource), kittui.StyleWarn
	case d.Status == recipe.Missing && container:
		return t.Lookup(textRcpSayStack, recipe.StackDir(r.rec.Name)), kittui.StyleText
	case d.Status == recipe.Missing:
		return t.Lookup(recipeText(r.rec, textRcpSayMissing)), kittui.StyleText
	case d.Status == recipe.Partial:
		return t.Lookup(textRcpSayPartial), kittui.StyleWarn
	case d.Status == recipe.Foreign:
		return t.Lookup(recipeText(r.rec, textRcpSayForeign)), kittui.StyleText
	case d.Status == recipe.TakenOver:
		return t.Lookup(textRcpSayTakenOver), kittui.StyleText
	case container:
		return t.Lookup(textRcpSayStackLed, recipe.StackDir(r.rec.Name)), kittui.StyleText
	}
	return t.Lookup(recipeText(r.rec, textRcpSayInstalled)), kittui.StyleText
}

// settingValue is the value a setting has: a secret never shows one, any other the stored value or its default.
func (m *Model) settingValue(r recipeRow, s recipe.Setting) string {
	t := m.text
	stored := ""
	if r.det.Entry != nil {
		stored = r.rec.Stored(r.det.Entry.Settings)[s.Key]
	}
	switch {
	case s.Secret():
		return t.Lookup(textRcpSecret)
	case stored != "":
		return stored
	case s.Default != "":
		return t.Lookup(textRcpDefault, s.Default)
	}
	return t.Lookup(textRcpUnset)
}

// installable says the package sources of the host have the packages of the recipe; an unknown package manager
// leaves the answer to the root command.
func (m *Model) installable(r recipeRow) bool {
	be := m.sw.found.backend
	return be == "" || r.rec.InstallableOn(be)
}

// recipeFiles are the files the recipe writes on a host with the package manager backend.
func recipeFiles(rec recipe.Recipe, backend string) []string {
	if st, ok := rec.Stack(); ok {
		return st.Paths(rec.Name)
	}
	files, _ := rec.Files(backend, map[string]string{})
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.Path)
	}
	return out
}
