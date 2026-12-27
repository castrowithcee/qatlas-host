package controlview

import (
	"cmp"
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/movepreview"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// Sending a profile lays its pages over the view as a move does: the hosts to tick, the profile, its text with what each
// host says about it, and what became of it on each host. Only the answer yes to the question sends it, once.

// ProfileProposer sends a profile to coupled hosts. A Source may implement it; the view offers it only then.
type ProfileProposer interface {
	ControlProposeProfile(ctx context.Context, args control.ProfileProposeArgs) (control.ProfileProposeResult, error)
}

// ProfileRepo reads the Git repository for profiles of this host. The Source of an own control station has none.
type ProfileRepo interface {
	ProfileSource(ctx context.Context) (control.ProfileSourceResult, error)
	ProfileSourceFile(ctx context.Context, args control.ProfileSourceFileArgs) (control.ProfileSourceFileResult, error)
}

// ActCtlProfile sends a profile to the hosts that are ticked then.
const ActCtlProfile kittui.ActionID = "ctlprofile"

// profileSend is what the pages of one profile share.
type profileSend struct {
	hosts   []string // the ticked ones
	rows    map[kittui.ItemID]profileRow
	repo    control.ProfileSourceResult
	repoErr error
	// row, path, layer and reason are what was chosen, text is the profile once it was read and checked.
	row                       profileRow
	path, layer, reason, text string
	// answers are the hosts with what they said last.
	answers []control.ProfileHost
}

func (m *View) profileProposer() ProfileProposer {
	p, _ := m.Source().(ProfileProposer)
	return p
}

// profileHints is the key that sends a profile: in the list, and in the view of a host that may be proposed to.
func (m *View) profileHints() []kittui.Hint {
	h, open := m.openHostEntry()
	if m.profileProposer() == nil || len(m.byID) == 0 || open && !canPropose(h) {
		return nil
	}
	return []kittui.Hint{{Action: ActCtlProfile, Label: textKeyProfile, Priority: 3}}
}

// openProfile opens the choice of the hosts with the one in focus ticked.
func (m *View) openProfile() tea.Cmd {
	if len(m.profileHints()) == 0 {
		return nil
	}
	p := &profileSend{}
	if h, ok := m.groupSubject(); ok {
		if cell, _ := m.profileRefusal(h); cell == "" {
			p.hosts = []string{h.Name}
		}
	}
	m.showProfileHosts(&moveUI{prof: p})
	return nil
}

func (m *View) showProfileHosts(u *moveUI) {
	m.showMove(u, pageProfileHosts)
	m.buildMoveList()
	if u.list == nil {
		return
	}
	var ids []kittui.ItemID
	for id, h := range u.hosts {
		if slices.Contains(u.prof.hosts, h.Name) {
			ids = append(ids, id)
		}
	}
	_ = u.list.SetTicked(ids)
	if len(ids) == 1 {
		u.list.Select(ids[0])
	}
}

// profileRefusal says why h takes no profile, short for a cell and in full; both are empty for a host that does.
func (m *View) profileRefusal(h control.HostEntry) (cell, why string) {
	t, version := m.Text(), ""
	if h.Version.Available {
		version = h.Version.Value
	}
	switch since := control.StationProfileSince; {
	case waiting(h):
		return t.Lookup(textCtlWaiting), t.Lookup(textCtlWhyWaiting)
	case h.Role != control.StationRolePropose:
		return t.Lookup(textMoveCellReadRole), t.Lookup(textProfReadRole)
	case movepreview.Older(version, since):
		return t.Lookup(textMoveCellTooOld, since), t.Lookup(textMoveTooOld, kittui.Escape(version), since)
	}
	return "", ""
}

// fillProfileHosts lists every coupled host. A row above them ticks all that take a profile, one more each group.
func (m *View) fillProfileHosts(u *moveUI) error {
	t := m.Text()
	ready := t.Lookup(textMoveReady)
	l, err := m.moveList([]kittui.Column{{Title: textColCtlHost}, {Title: textColProfile, Flex: true, Tone: func(cell string) kittui.TextStyle {
		if cell == ready {
			return kittui.StyleOK
		}
		return kittui.StyleWarn
	}}, {Title: textCtlFGroup, Optional: true}, {Title: textColCtlState, Optional: true}, {Title: textColCtlVersion, Optional: true, Dimmed: true}}, true, textCtlEmpty)
	if err != nil {
		return err
	}
	u.list, u.hosts = l, map[kittui.ItemID]control.HostEntry{}
	names := make([]string, len(m.entries))
	for i, h := range m.entries {
		names[i] = h.Name
	}
	items := make([]kittui.ListItem, len(names))
	for i, id := range tuiparts.UniqueIDs(names) {
		h := m.entries[i]
		u.hosts[id] = h
		cell, _ := m.profileRefusal(h)
		none := t.Lookup(textNoValue)
		version := none
		if h.Version.Available {
			version = kittui.Escape(h.Version.Value)
		}
		items[i] = kittui.ListItem{ID: id, SearchText: h.Group, Cells: []string{controlHostLabel(h), cmp.Or(cell, ready),
			cmp.Or(kittui.Escape(h.Group), none), m.controlWord(h), version}}
	}
	if err := l.SetItems(items); err != nil {
		return err
	}
	return l.SetTickRows(m.profileTickRows(u))
}

func (m *View) profileTickRows(u *moveUI) []kittui.ListTickRow {
	t := m.Text()
	takes := func(group string, all bool) func(kittui.ListItem) bool {
		return func(it kittui.ListItem) bool {
			h := u.hosts[it.ID]
			cell, _ := m.profileRefusal(h)
			return cell == "" && (all || h.Group == group)
		}
	}
	rows := []kittui.ListTickRow{{Key: "all", Title: t.Lookup(textProfAllHosts), Match: takes("", true)}}
	for _, g := range m.groupNames() {
		rows = append(rows, kittui.ListTickRow{Key: groupChoiceOld + g, Title: t.Lookup(textProfGroup, kittui.Escape(g)), Match: takes(g, false)})
	}
	return rows
}

// keepProfileTicks takes the tick from a host that takes no profile and says why.
func (m *View) keepProfileTicks() {
	u := m.mv
	if u == nil || u.page != pageProfileHosts || u.list == nil {
		return
	}
	ticked := u.list.Ticked()
	keep := slices.DeleteFunc(slices.Clone(ticked), func(id kittui.ItemID) bool {
		cell, _ := m.profileRefusal(u.hosts[id])
		return cell != ""
	})
	if len(keep) == len(ticked) {
		return
	}
	_ = u.list.SetTicked(keep)
	if id, ok := u.list.Selected(); ok {
		if _, why := m.profileRefusal(u.hosts[id]); why != "" {
			m.Note(why)
		}
	}
}

// chooseProfile goes on from the ticked hosts to the profile.
func (m *View) chooseProfile() tea.Cmd {
	u := m.mv
	if u.list == nil {
		return nil
	}
	var hosts []string
	for _, id := range u.list.Ticked() {
		hosts = append(hosts, u.hosts[id].Name)
	}
	if len(hosts) == 0 {
		m.Note(m.Text().Lookup(textProfTickOne))
		return nil
	}
	u.prof.hosts = hosts
	m.showProfilePick(u)
	return m.readProfileRepo()
}

// askProfileSend asks before the profile goes to the hosts that take it.
func (m *View) askProfileSend() tea.Cmd {
	if !m.canSendProfile() {
		return nil
	}
	t, u := m.Text(), m.mv
	hosts := u.prof.ready()
	if direct := u.prof.direct(); len(direct) > 0 {
		m.askProfileDirect(direct)
		return nil
	}
	lead := make([]string, 0, maxAskedHosts+1)
	for i, name := range hosts {
		if i == maxAskedHosts {
			lead = append(lead, t.Lookup(textProfMoreHosts, len(hosts)-i))
			break
		}
		lead = append(lead, kittui.Escape(name))
	}
	m.Confirm(Question{Title: textTitleCtlProfileSend, Text: t.Lookup(textAskProfSend, u.prof.row.name, m.layerWord(u.prof.layer), len(hosts)),
		Consequence: t.Lookup(textWhatProfSend), Lead: dialogLines(lead), Answer: textAnswerCtlSend}, m.sendProfile)
	return nil
}

// maxAskedHosts is how many hosts the question names one by one.
const maxAskedHosts = 8

// ready are the hosts that said they take the profile.
func (p *profileSend) ready() []string {
	var names []string
	for _, h := range p.answers {
		if h.State == control.ProfileHostReady {
			names = append(names, h.Name)
		}
	}
	return names
}

func (m *View) canSendProfile() bool {
	u := m.mv
	return u != nil && u.page == pageProfilePreview && !u.loading && u.prof.text != "" && len(u.prof.ready()) > 0
}

// sendProfile sends the profile once to the hosts that take it, off the event loop.
func (m *View) sendProfile() tea.Cmd {
	p := m.profileProposer()
	if p == nil || !m.canSendProfile() {
		return nil
	}
	u := m.mv
	args := u.prof.args(u.prof.ready())
	args.Confirm = true
	m.showMove(u, pageProfileResult)
	u.loading = true
	gen, ctx := u.gen, m.Ctx()
	return func() tea.Msg {
		res, err := p.ControlProposeProfile(ctx, args)
		return m.Then(func() tea.Cmd { return m.profileDone(u, gen, res, err) })
	}
}

func (p *profileSend) args(hosts []string) control.ProfileProposeArgs {
	return control.ProfileProposeArgs{Hosts: hosts, Layer: p.layer, Profile: p.text, Reason: p.reason}
}

// profileDone takes what became of the profile. Where its page is gone, a message has the sum.
func (m *View) profileDone(u *moveUI, gen int, res control.ProfileProposeResult, err error) tea.Cmd {
	for i, h := range u.prof.answers {
		if j := slices.IndexFunc(res.Hosts, func(r control.ProfileHost) bool { return r.Name == h.Name }); j >= 0 {
			u.prof.answers[i] = res.Hosts[j]
		}
	}
	if err == nil {
		m.Settle("ctl.profile")
	}
	if m.current(gen) {
		u.loading, u.err = false, err
	} else {
		t := m.Text()
		switch {
		case err != nil:
			why, _ := m.ctlFailure(err)
			m.WarnAbout("ctl.profile", t.Lookup(textProfFailed)+" "+why+" "+t.Lookup(textProfMayHave))
		case u.prof.got()+u.prof.count(control.ProfileHostRunning) < len(u.prof.answers):
			m.WarnAbout("ctl.profile", u.prof.sum(t))
		default:
			m.Note(u.prof.sum(t))
		}
	}
	// The open view of a host has a new proposal or a new direct action in its list.
	return tea.Batch(m.readProposals(), m.readDirect())
}

// count is how many hosts are in state.
func (p *profileSend) count(state string) int {
	n := 0
	for _, h := range p.answers {
		if h.State == state {
			n++
		}
	}
	return n
}

// got is how many hosts assigned the profile or have the proposal.
func (p *profileSend) got() int {
	return p.count(control.ProfileHostSubmitted) + p.count(control.ProfileHostDone)
}
