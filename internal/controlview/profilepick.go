package controlview

import (
	"cmp"
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// The choice of the profile: those that come with the program, the files of the Git repository of this host and a file.

type profileFrom int

const (
	profileShipped profileFrom = iota
	profileInRepo
	profileInFile
)

// profileRow is a profile to choose. problem says why a file of the repository cannot be sent.
type profileRow struct {
	from          profileFrom
	name          string
	layer         string
	note, problem string
}

// layerOpen is the choice of a layer nobody made yet.
const layerOpen = "open"

func (m *View) showProfilePick(u *moveUI) {
	m.showMove(u, pageProfilePick)
	m.buildMoveList()
}

// readProfileRepo reads the files of the Git repository off the event loop, where there is one to ask.
func (m *View) readProfileRepo() tea.Cmd {
	u := m.mv
	repo, ok := m.Source().(ProfileRepo)
	if !ok || u.loading {
		return nil
	}
	u.loading = true
	gen, ctx := u.gen, m.Ctx()
	return func() tea.Msg {
		res, err := repo.ProfileSource(ctx)
		return m.Deliver(func() {
			if m.current(gen) {
				u.loading, u.prof.repo, u.prof.repoErr = false, res, err
				m.buildMoveList()
			}
		})
	}
}

func (m *View) profileRows(p *profileSend) []profileRow {
	t := m.Text()
	var rows []profileRow
	for _, s := range profile.ShippedProfiles() {
		rows = append(rows, profileRow{from: profileShipped, name: s.Name, layer: string(s.Layer), note: s.Description[m.Lang()]})
	}
	for _, f := range p.repo.Files {
		row := profileRow{from: profileInRepo, name: f.Path}
		if !f.Fits {
			row.problem = cmp.Or(f.Problem, t.Lookup(textProfNoFit))
		}
		rows = append(rows, row)
	}
	return append(rows, profileRow{from: profileInFile, name: t.Lookup(textProfFile), note: t.Lookup(textProfFileNote)})
}

func (m *View) fillProfiles(u *moveUI) error {
	t := m.Text()
	l, err := m.moveList([]kittui.Column{{Title: textColProfile}, {Title: textColProfFrom, Optional: true}, {Title: textColProfLayer, Optional: true},
		{Title: textColProfNote, Optional: true, Dimmed: true, Flex: true}}, false, textNoValue)
	if err != nil {
		return err
	}
	u.list, u.prof.rows = l, map[kittui.ItemID]profileRow{}
	var items []kittui.ListItem
	for _, r := range m.profileRows(u.prof) {
		id := kittui.ItemID([]string{"shipped:", "repo:", "file:"}[r.from] + kittui.Escape(r.name))
		from := t.Lookup([]kittui.TextID{textProfFromShipped, textProfFromRepo, textProfFromFile}[r.from])
		layer, note := t.Lookup(textNoValue), r.note
		if r.layer != "" {
			layer = m.layerWord(r.layer)
		}
		if r.problem != "" {
			note = t.Lookup(textProfUnusable, r.problem)
		}
		u.prof.rows[id] = r
		items = append(items, kittui.ListItem{ID: id, Cells: []string{kittui.Escape(r.name), from, layer, kittui.Escape(note)}})
	}
	return l.SetItems(items)
}

var profileLayers = []struct {
	id   string
	text kittui.TextID
}{{string(profile.LayerBase), textProfLayerBase}, {string(profile.LayerRole), textProfLayerRole}, {string(profile.LayerDeviation), textProfLayerDeviation}}

// layerWord is a layer in words; one of a later release shows as it came.
func (m *View) layerWord(layer string) string {
	for _, l := range profileLayers {
		if l.id == layer {
			return m.Text().Lookup(l.text)
		}
	}
	return kittui.Escape(layer)
}

// openPicked asks for the layer and the reason of the profile of the row id.
func (m *View) openPicked(id kittui.ItemID) tea.Cmd {
	r, ok := m.mv.prof.rows[id]
	switch {
	case !ok:
		return nil
	case r.problem != "":
		m.Warn(m.Text().Lookup(textProfUnusable, kittui.Escape(r.problem)))
		return nil
	}
	m.mv.prof.row = r
	fields := []kittui.FormField{{ID: "profile", Kind: kittui.FieldReadOnly, Label: textColProfile, Value: kittui.FormValue{Text: r.name}}}
	if r.from == profileInFile {
		fields = []kittui.FormField{textField("path", textFieldProfPath, textHintProfPath, m.mv.prof.path)}
	}
	var layers []kittui.Choice
	chosen := r.layer
	if chosen == "" {
		layers, chosen = append(layers, choice(layerOpen, textProfLayerOpen)), layerOpen
	}
	for _, l := range profileLayers {
		layers = append(layers, choice(l.id, l.text))
	}
	return m.ask(formCtlProfile, textTitleCtlProfile, textLeadCtlProfile, append(fields,
		choiceField("layer", textFieldProfLayer, textHintProfLayer, layers, chosen),
		textField("reason", textFieldCtlReason, textHintCtlReason, m.mv.prof.reason)))
}

// submitProfile takes the form and goes on to the look at the profile.
func (m *View) submitProfile(v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	u := m.mv
	if u == nil || u.page != pageProfilePick {
		m.DropForm()
		return nil
	}
	p := u.prof
	path, layer, reason := strings.TrimSpace(v["path"].Text), string(v["layer"].Choice), strings.TrimSpace(v["reason"].Text)
	var ps []kittui.FormProblem
	if p.row.from == profileInFile && path == "" {
		ps = append(ps, m.bad("path", textProblemProfPath))
	}
	if layer == layerOpen {
		ps = append(ps, m.bad("layer", textProblemProfLayer))
	}
	if !validCtlReason(reason) {
		ps = append(ps, m.bad("reason", textProblemCtlReason))
	}
	if len(ps) > 0 {
		m.Problems(ps...)
		return nil
	}
	m.DropForm()
	if p.row.from == profileInFile {
		p.path, p.row.name = path, path
	}
	p.layer, p.reason, p.text, p.answers = layer, reason, "", nil
	m.showMove(u, pageProfilePreview)
	return m.readProfile()
}

// profileProblem is why a profile stays on this computer. Its text is for a person and holds no value of the profile.
type profileProblem struct{ error }

// readProfile reads the chosen profile and checks it as the commands do, then asks the hosts whether they take it.
func (m *View) readProfile() tea.Cmd {
	u := m.mv
	if u.loading {
		return nil
	}
	u.loading, u.err = true, nil
	read, args, gen := m.profileReader(u.prof), u.prof.args(u.prof.hosts), u.gen
	return func() tea.Msg {
		text, err := read()
		if err == nil {
			args.Profile = text
			if _, err = profile.CheckOutgoing(args.Layer, text); err == nil {
				err = args.Check()
			}
			if err != nil {
				err = profileProblem{err}
			}
		}
		return m.Then(func() tea.Cmd {
			if !m.current(gen) {
				return nil
			}
			u.loading, u.err = false, err
			if err != nil {
				return nil
			}
			u.prof.text = text
			return m.askProfileHosts()
		})
	}
}

// profileReader reads the text of the chosen profile from its one place, without the event loop.
func (m *View) profileReader(p *profileSend) func() (string, error) {
	row, path, lang, ctx := p.row, p.path, m.Lang(), m.Ctx()
	repo, _ := m.Source().(ProfileRepo)
	return func() (string, error) {
		switch {
		case row.from == profileInRepo && repo != nil:
			res, err := repo.ProfileSourceFile(ctx, control.ProfileSourceFileArgs{Path: row.name})
			if err == nil && !res.Fits {
				err = profileProblem{errors.New(res.Problem)}
			}
			return res.Content, err
		case row.from == profileInFile:
			return textOf(profile.ReadTextFile(path))
		}
		return textOf(profile.ShippedOffer(row.name, lang))
	}
}

func textOf(data []byte, err error) (string, error) {
	if err != nil {
		return "", profileProblem{err}
	}
	return string(data), nil
}

// askProfileHosts asks the ticked hosts whether they take the profile, which sends it to none.
func (m *View) askProfileHosts() tea.Cmd {
	u, p := m.mv, m.profileProposer()
	if p == nil || u.loading {
		return nil
	}
	u.loading, u.err = true, nil
	gen, ctx, args := u.gen, m.Ctx(), u.prof.args(u.prof.hosts)
	return func() tea.Msg {
		res, err := p.ControlProposeProfile(ctx, args)
		return m.Deliver(func() {
			if m.current(gen) {
				u.loading, u.err, u.prof.answers = false, err, res.Hosts
			}
		})
	}
}
