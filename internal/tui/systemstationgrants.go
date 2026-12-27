package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The single grants of a control station stand in Permissions below the groups, one row each, from every deploy
// service that answers. A rootless instance, which the group stacks does not reach, gets a row to allow all of its
// stacks, as long as no valid grant does.

// The prefixes of the row ids; no group has a name like them. formStationPerm carries the offer prefix and the
// engine in place of a group.
const (
	grantRowPrefix = "grant:"
	offerRowPrefix = "all:"
)

// stationRow is a row of a grant, or the offer to allow all stacks of engine.
type stationRow struct {
	engine string
	offer  bool
	grant  control.GrantInfo
}

func (m *Model) stationGrantRows(v *stationView) []kittui.ListItem {
	t := m.text
	v.rows = map[kittui.ItemID]stationRow{}
	var items []kittui.ListItem
	add := func(id string, r stationRow, cells ...string) {
		v.rows[kittui.ItemID(id)] = r
		items = append(items, kittui.ListItem{ID: kittui.ItemID(id), Cells: cells})
	}
	many := len(v.grants.Engines) > 1
	for _, e := range v.grants.Engines {
		allowed := false
		for _, g := range e.Grants {
			name := m.text.Lookup(textStationAllStacks)
			if !g.AllStacks {
				name = kittui.Escape(g.Stack) + ": " + m.grantActionText(g.Action)
			}
			if many {
				name += " (" + kittui.Escape(e.Engine) + ")"
			}
			until := t.Lookup(textPermNoEnd)
			if g.Expires != "" {
				until = kittui.Escape(g.Expires)
			}
			add(grantRowPrefix+e.Engine+":"+g.ID, stationRow{engine: e.Engine, grant: g}, name, m.stationGrantState(g), until)
			allowed = allowed || g.AllStacks && g.Invalid == ""
		}
		if !allowed && strings.HasPrefix(e.Engine, control.RootlessEngine) && v.role == control.StationRolePropose {
			add(offerRowPrefix+e.Engine, stationRow{engine: e.Engine, offer: true},
				m.text.Lookup(textStationAllStacksOf, kittui.Escape(e.Engine)), t.Lookup(textPermOff), t.Lookup(textNoValue))
		}
	}
	return items
}

var grantPermStates = map[string]kittui.TextID{"": textPermOn, control.GrantExpired: textPermExpired,
	control.GrantKeyChanged: textPermKeyChanged, control.GrantNotCoupled: textPermNotCoupled, control.GrantStackMissing: textGrantStackGone}

func (m *Model) stationGrantState(g control.GrantInfo) string {
	if id, ok := grantPermStates[g.Invalid]; ok {
		return m.text.Lookup(id)
	}
	return kittui.Escape(g.Invalid)
}

func (m *Model) markedStationRow() (stationRow, bool) {
	v := m.sys.stn.open
	if v == nil || v.err != nil {
		return stationRow{}, false
	}
	id, ok := v.list.Selected()
	r, found := v.rows[id]
	return r, ok && found
}

func (m *Model) stationRowSentence(r stationRow) string {
	t := m.text
	engine := kittui.Escape(r.engine)
	switch {
	case r.offer:
		return t.Lookup(textStationOfferWhy, engine)
	case r.grant.AllStacks:
		return t.Lookup(textStationAllWhy, engine)
	}
	return t.Lookup(textStationGrantWhy, m.grantActionText(r.grant.Action), kittui.Escape(r.grant.Stack), engine)
}

// stationMissing says what the view cannot show, so that a missing grant or run is not read as none.
func (m *Model) stationMissing(v *stationView) []tuiparts.Card {
	t := m.text
	var causes []string
	add := func(id kittui.TextID, args ...any) { causes = append(causes, t.Lookup(id, args...)) }
	if v.runsErr != nil {
		add(textRunsUnreadable, v.runsErr.Error())
	}
	if v.grantsErr != nil {
		add(textStationGrantsUnread, v.grantsErr.Error())
	}
	for _, n := range v.grants.NotChecked {
		add(textStationEngineUnread, n.Engine, n.Reason)
	}
	for _, e := range v.grants.Engines {
		if e.Problem != "" {
			add(textGrantsProblem, e.Problem)
		}
		if e.LogProblem != "" {
			add(textStationEngineLogUnread, e.Engine, e.LogProblem)
		}
	}
	if card, ok := m.missingCard("station.missing", textCardStnMissing, causes); ok {
		return []tuiparts.Card{card}
	}
	return nil
}

// openStationAllStacks opens the form that allows all stacks of the marked rootless instance. Its fields start
// empty, as those of a group.
func (m *Model) openStationAllStacks(r stationRow) tea.Cmd {
	f := m.newSettingsForm(formStationPerm, textTitleStationAll, []kittui.FormField{
		textField("key", textFieldPermKey, textHintPermKey, ""),
		textField("expires", textFieldPermExpires, textHintPermExpires, ""),
	})
	if f != nil {
		f.form.SetLead(textLeadStationAll)
		f.station = offerRowPrefix + r.engine
	}
	return m.openForm(f)
}

// askStationAllStacks asks to allow all stacks of engine for the key typed in.
func (m *Model) askStationAllStacks(f *settingsForm, station, engine, key, expires string) {
	if !stationperms.ValidKey(key) {
		return
	}
	g := control.Grant{Station: station, Key: key, AllStacks: true, Expires: expires}
	args := []string{"grant", "add", "--station", station, "--key", key, "--all-stacks"}
	if expires != "" {
		args = append(args, "--expires", expires)
	}
	args = withEngineFlag(append(args, "--confirm", "--output", "json"), engine)
	m.dropForm()
	m.askDetailGrantSudo(sudoAsk{title: textTitleStationAll,
		question:    m.text.Lookup(textAskStationAll, kittui.Escape(station), kittui.Escape(engine)),
		consequence: m.text.Lookup(textWhatStationAll), lead: dialogLines([]string{m.grantLeadText(expires), m.text.Lookup(textGrantLeadKey, key)}), args: args},
		opGrantAdd, station, decodeGrantAdded(g))
}
