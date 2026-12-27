package tui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/toolrelease"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// areaSoftware lists the recipes of this build with what the host has of each, and installs, takes over, sets up and
// removes a tool through `sudo qhost host apply` after the question of every host change. The list and the view of
// one recipe are read without root: the package database and the state file, which the group qhost may read. It
// stands between Security and Network.
const areaSoftware kittui.AreaID = "software"

// onSoftware is the page of the key table of the area.
const onSoftware = string(areaSoftware) + "/" + string(areaSoftware)

// softwareReadTimeout bounds one read, so a package manager that hangs never holds the page.
const softwareReadTimeout = 30 * time.Second

// recipeRow is one recipe with what the last read found of it on the host.
type recipeRow struct {
	rec recipe.Recipe
	det recipe.Detection
	// pending is what this release corrects on the host.
	pending recipe.Pending
}

// softwareRead is what one read finds: the recipes in the order of their names and the package manager of the host.
type softwareRead struct {
	rows    []recipeRow
	backend string
	// reg and cols are the recipes and the collections the rows and the list come from; cols is nil where a build
	// has none.
	reg  *recipe.Registry
	cols *recipe.Collections
}

// softwareState is what the area holds. open names the recipe whose view is shown, empty while the list shows.
type softwareState struct {
	// src reads the recipes and the host; nil reads nothing, as in tests.
	src     func(context.Context) (softwareRead, error)
	gen     int
	reading bool
	read    bool
	err     error
	found   softwareRead
	list    *kittui.List
	lang    i18n.Lang
	open    string
	// view is the scroll position of the open recipe or collection.
	view textScroll
	// page is the sub-tab shown; the zero value is the recipes.
	page softwarePage
	// rt is the Routes page.
	rt routeState
}

type softwareMsg struct {
	gen   int
	found softwareRead
	err   error
}

func (msg softwareMsg) applyTo(m *Model) {
	p := &m.sw
	if msg.gen != p.gen {
		return
	}
	p.reading, p.err = false, msg.err
	if msg.err != nil {
		return
	}
	p.read, p.found = true, msg.found
	m.fillSoftware()
}

// readSoftwareSystem reads the recipes of this build and what the host has of each.
func readSoftwareSystem(ctx context.Context) (softwareRead, error) {
	ctx, cancel := context.WithTimeout(ctx, softwareReadTimeout)
	defer cancel()
	st, err := readRecipeState()
	if err != nil {
		return softwareRead{}, err
	}
	env := pkgmgr.SystemEnv()
	found, err := detectRecipes(ctx, recipes.Default(), pkgReader{env}, st, pkgmgr.BackendName(env))
	found.cols = recipes.Collections()
	for i, r := range found.rows {
		found.rows[i].pending = r.rec.Pending(r.det, st, env)
	}
	return found, err
}

// readRecipeState reads the state file without creating it: a host without a recipe has none.
func readRecipeState() (recipe.State, error) { return recipe.ReadState() }

type pkgReader struct{ env pkgmgr.Env }

func (r pkgReader) Installed(ctx context.Context, names []string) (map[string]string, error) {
	return pkgmgr.Installed(ctx, r.env, names)
}

func (r pkgReader) Release(ctx context.Context, rel recipe.Release, user string) (recipe.ReleaseFound, error) {
	return toolrelease.Find(ctx, r.env.FS, rel, user), nil
}

// detectRecipes finds every recipe of reg on the host.
func detectRecipes(ctx context.Context, reg *recipe.Registry, rd recipe.Reader, st recipe.State, backend string) (softwareRead, error) {
	reg = reg.For(backend)
	out := softwareRead{backend: backend, reg: reg}
	for _, name := range reg.Names() {
		rec, _ := reg.Get(name)
		d, err := recipe.Detect(ctx, rd, rec, st)
		if err != nil {
			return softwareRead{}, err
		}
		out.rows = append(out.rows, recipeRow{rec: rec, det: d})
	}
	return out, nil
}

// readSoftware reads off the event loop; it stays idle where no source is set.
func (m *Model) readSoftware() tea.Cmd {
	p := &m.sw
	if p.src == nil {
		return nil
	}
	p.gen++
	p.reading = true
	gen, src, ctx := p.gen, p.src, m.ctx
	return func() tea.Msg {
		found, err := src(ctx)
		return softwareMsg{gen: gen, found: found, err: err}
	}
}

// showSoftware reads when the area is shown.
func (m *Model) showSoftware() tea.Cmd {
	if m.area != areaSoftware {
		return nil
	}
	return m.readOwnArea()
}

// fillSoftware sets the rows of the list from what was read last, in the language of the interface. A list of
// another language is built again on the marked recipe.
func (m *Model) fillSoftware() {
	p, t := &m.sw, m.text
	marked := kittui.ItemID("")
	if p.list != nil {
		marked, _ = p.list.Selected()
	}
	if p.list == nil || p.lang != m.lang {
		l, err := m.newSoftwareList()
		if err != nil {
			m.failure = t.Lookup(kittui.TextError, err.Error())
			return
		}
		p.list, p.lang = l, m.lang
	}
	items := m.collectionItems()
	for _, r := range p.found.rows {
		items = append(items, kittui.ListItem{ID: kittui.ItemID(r.rec.Name),
			Cells: []string{r.rec.Title.In(string(m.lang)), m.recipeWord(r), recipeVersion(r), r.rec.Summary.In(string(m.lang))}})
	}
	if err := p.list.SetItems(items); err != nil {
		m.failure = t.Lookup(kittui.TextError, err.Error())
		return
	}
	if marked != "" {
		p.list.Select(marked)
	}
}

func (m *Model) newSoftwareList() (*kittui.List, error) {
	t := m.text
	tone := func(cell string) kittui.TextStyle {
		switch cell {
		case t.Lookup(textRcpInstalled), t.Lookup(textRcpTakenOver):
			return kittui.StyleOK
		case t.Lookup(textRcpPartial), t.Lookup(textRcpStale), t.Lookup(textRcpCorrection):
			return kittui.StyleWarn
		}
		return kittui.StyleText
	}
	return kittui.NewList(kittui.ListSpec{Columns: []kittui.Column{
		{Title: textColRecipe}, {Title: textColRcpState, Tone: tone}, {Title: textColRcpVersion},
		{Title: textColRcpSummary, Flex: true, Optional: true}},
		Keys: listKeys(), Search: kittui.SearchNone, Empty: textRcpEmpty}, m.keys.Page(onSoftware), t)
}

// recipeStatus is the state of a recipe in a word: missing, there without qhost, partly there, installed or taken
// over by qhost, and still listed by qhost although its packages are gone.
func (m *Model) recipeStatus(d recipe.Detection) string {
	id := textRcpMissing
	switch {
	case d.Stale:
		id = textRcpStale
	case d.Status == recipe.Foreign:
		id = textRcpForeign
	case d.Status == recipe.Partial:
		id = textRcpPartial
	case d.Status == recipe.Installed:
		id = textRcpInstalled
	case d.Status == recipe.TakenOver:
		id = textRcpTakenOver
	}
	return m.text.Lookup(id)
}

// recipeVersion is the installed version of the first package or of the release, else the one qhost recorded.
func recipeVersion(r recipeRow) string {
	if rel, ok := r.rec.Release(); ok && r.det.Versions[rel.Program] != "" {
		return r.det.Versions[rel.Program]
	}
	if p := r.rec.Packages(); len(p) > 0 && r.det.Versions[p[0]] != "" {
		return r.det.Versions[p[0]]
	}
	if r.det.Entry != nil {
		return r.det.Entry.Version
	}
	return ""
}

// selectedRecipe is the recipe whose view is open, else the one marked in the list.
func (m *Model) selectedRecipe() (recipeRow, bool) {
	p := &m.sw
	if !p.read || p.list == nil {
		return recipeRow{}, false
	}
	name := p.open
	if name == "" {
		id, ok := p.list.Selected()
		if !ok {
			return recipeRow{}, false
		}
		name = string(id)
	}
	for _, r := range p.found.rows {
		if r.rec.Name == name {
			return r, true
		}
	}
	return recipeRow{}, false
}

// softwareKey is a key of the content of the area: the list moves and opens, esc closes the view and leads up from
// the list. handled is false for every other key, which takes the way of the screen.
func (m *Model) softwareKey(id kittui.ActionID, msg tea.KeyPressMsg) (tea.Cmd, bool) {
	p := &m.sw
	if m.area != areaSoftware || m.focus() != kittui.ZoneRows || m.formShown() {
		return nil, false
	}
	if p.page == swRoutes {
		return m.routesKey(id, msg)
	}
	switch {
	case p.open != "":
		return nil, m.recipeViewKey(id)
	case id == actBack:
		m.setZone(m.above())
		return nil, true
	case !p.read || p.list == nil:
		return nil, false
	}
	open, handled := p.list.Update(msg)
	if open != "" {
		p.open, p.view = string(open), textScroll{}
		return nil, true
	}
	if !handled && id == actUp {
		m.setZone(m.above())
		return nil, true
	}
	return nil, handled
}

// recipeViewShown reports whether the view of a recipe or a collection covers the page.
func (m *Model) recipeViewShown() bool {
	return m.area == areaSoftware && m.sw.page != swRoutes && m.sw.open != "" && !m.formShown()
}

// recipeViewKey is a key of the open view of a recipe or a collection: it scrolls, leads up from the first line, and esc
// closes it.
func (m *Model) recipeViewKey(id kittui.ActionID) (handled bool) {
	p := &m.sw
	switch {
	case id == actBack:
		p.open = ""
	case id == actUp && p.view.top == 0:
		m.setZone(m.above())
	case scrollKey(id):
		p.view.top = scrolled(p.view.top, p.view.total, p.view.rows, id)
	default:
		return false
	}
	return true
}

// softwareFooter is the key line of the area.
func (m *Model) softwareFooter(common []kittui.Hint) []kittui.Hint {
	if m.sw.page == swRoutes {
		return append(m.routeHints(), common...)
	}
	own := m.recipeHints()
	switch {
	case m.sw.open != "":
		own = append(own, kittui.Hint{Action: actBack, Label: kittui.TextKeyBack, Priority: 1})
	case len(m.sw.found.rows) > 0:
		own = append([]kittui.Hint{{Action: actEnter, Label: textKeyDetails}}, own...)
	}
	return append(own, common...)
}

func (m *Model) softwareButtons() []kittui.Hint {
	if m.sw.page == swRoutes {
		return m.routeHints()
	}
	return m.recipeHints()
}

// softwareView draws the list, or the view of one recipe.
func (m *Model) softwareView(width, height int) string {
	m.scrollNote = ""
	if m.sw.page == swRoutes {
		return m.routesView(width, height)
	}
	p, t := &m.sw, m.text
	if p.read && p.lang != m.lang {
		m.fillSoftware()
	}
	if !p.read {
		line := m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textRcpReading), width)
		if p.err != nil {
			line = m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(kittui.TextError, t.Lookup(textRcpFailed, p.err.Error())), width)
		}
		return strings.Join(line[:min(len(line), height)], "\n")
	}
	var warn []string
	if p.err != nil {
		warn = m.wrapped(detailMargin, kittui.StyleWarn, t.Lookup(textRcpStaleRead), width)
	}
	if c, ok := m.selectedCollection(); ok && p.open != "" {
		lines := append(warn, m.framed(c.Title.In(string(m.lang)), m.collectionState(c), width, 0, func(w int) []string {
			return m.collectionLines(c, w)
		})...)
		return m.scrollText(&p.view, lines, width, height)
	}
	if r, ok := m.selectedRecipe(); ok && p.open != "" {
		lines := append(warn, m.framed(r.rec.Title.In(string(m.lang)), "", width, 0, func(w int) []string {
			return m.recipeLines(r, w)
		})...)
		return m.scrollText(&p.view, lines, width, height)
	}
	p.open = ""
	p.list.SetFocused(m.focus() == kittui.ZoneRows)
	view := m.listView(p.list, width, height-len(warn), len(warn))
	return strings.Join(append(warn, view), "\n")
}
