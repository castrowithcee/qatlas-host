package tui

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

// The Grants section of the stack detail lists the standing grants of the stack, grants one and withdraws one. Both
// writes need root, so they run as `sudo qhost grant …`. The list is read by the deploy service and needs no root.

const formGrant formKind = formGrantExpiry + 1

// grantSetup is what the stack has set up, as the confirmation of a new grant says it.
type grantSetup struct{ backup, check bool }

// grantAdded and grantRemoved are the answers of the two commands.
type (
	grantAdded struct {
		// Of the grant only what the message names: the user or the station, the action, the stack or all stacks.
		grant    control.Grant
		replaced bool
	}
	grantRemoved struct{ grant control.Grant }
	// grantSetupRead are the settings a grant form opens with and the control stations it offers.
	grantSetupRead struct {
		res         control.StackSettingsResult
		stations    []string
		stationsErr error
	}
)

// finish opens the grant form, unless the person moved on meanwhile.
func (r grantSetupRead) finish(m *Model, _ func(string, ...string)) tea.Cmd {
	if !m.detailTabTakes(opStackSettingsGrant) {
		return nil
	}
	return m.grantFormFor(r)
}

// grantStationPrefix marks a control station in the choice of who gets a grant; no user name has a colon.
const grantStationPrefix = "station:"

// grantHolderText names who has a grant; a control station is never shown as a user.
func (m *Model) grantHolderText(g control.Grant) string {
	if g.Station != "" {
		return m.text.Lookup(textGrantStation, kittui.Escape(g.Station))
	}
	return kittui.Escape(g.User)
}

// grantWhatText is the action of a grant and, for one of all stacks, what that covers.
func (m *Model) grantWhatText(g control.Grant) string {
	if g.AllStacks {
		return m.text.Lookup(textGrantAll)
	}
	return m.grantActionText(g.Action)
}

type grantsMsg struct {
	stack string
	gen   int
	res   control.GrantListResult
	err   error
}

// readGrants reads the grants of the stack shown; a read under way is not asked twice.
func (m *Model) readGrants() tea.Cmd {
	d := &m.detail
	if d.stack == "" || d.gr.loading {
		return nil
	}
	d.gr.loading = true
	ctx, b, stack, gen := m.engineCtx(d.engine), m.backend, d.stack, d.gen
	return func() tea.Msg {
		res, err := b.GrantList(ctx, stack)
		return grantsMsg{stack: stack, gen: gen, res: res, err: err}
	}
}

func (m *Model) applyGrants(msg grantsMsg) {
	d := &m.detail
	if msg.gen != d.gen || msg.stack != d.stack {
		return
	}
	d.gr.loading = false
	if d.gr.err = msg.err; msg.err != nil {
		d.gr.loaded, d.grants = false, control.GrantListResult{}
		return
	}
	d.gr.loaded, d.grants = true, msg.res
}

// grantActionText is an action of a grant in plain words; an unknown action stands as it is.
func (m *Model) grantActionText(action string) string {
	id, ok := map[string]kittui.TextID{control.GrantActionStackRestart: textGrantActRestart,
		control.GrantActionContainerRestart: textGrantActContainer, control.GrantActionUpdateCheck: textGrantActCheck,
		control.GrantActionUpdateRun: textGrantActUpdate}[action]
	if !ok {
		return action
	}
	return m.text.Lookup(id)
}

func (m *Model) grantExpiryText(expires string) string {
	if expires == "" {
		return m.text.Lookup(textGrantNoExpiry)
	}
	return m.text.Lookup(textGrantUntil, expires)
}

// grantLeadText is the line of the confirmation about how long the grant holds.
func (m *Model) grantLeadText(expires string) string {
	if expires == "" {
		return m.text.Lookup(textGrantLeadNever)
	}
	return m.text.Lookup(textGrantLeadUntil, expires)
}

// grantStateText is "valid" or the reason the grant does not apply.
func (m *Model) grantStateText(g control.GrantInfo) string {
	id, ok := map[string]kittui.TextID{"": textGrantValid, control.GrantExpired: textGrantExpired,
		control.GrantStackMissing: textGrantStackMissing, control.GrantUserChanged: textGrantUserChanged,
		control.GrantKeyChanged: textGrantKeyChanged, control.GrantNotCoupled: textGrantNotCoupled}[g.Invalid]
	if !ok {
		return g.Invalid
	}
	return m.text.Lookup(id)
}

func (m *Model) grantSectionLines(width int) []string {
	t, d := m.text, &m.detail
	if note, ready := m.partNote(d.gr, width); !ready {
		return note
	}
	out := m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textGrantsNote), width)
	if slices.ContainsFunc(d.grants.Grants, func(g control.GrantInfo) bool { return g.Station != "" }) {
		out = append(out, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textGrantsNoteStation), width)...)
	}
	if d.grants.Problem != "" {
		out = append(out, m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textGrantsProblem, d.grants.Problem), width)...)
	}
	if len(d.grants.Grants) == 0 {
		return append(out, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textGrantsNone), width)...)
	}
	userWidth, actionWidth, expiryWidth := 0, 0, 0
	for _, g := range d.grants.Grants {
		userWidth = max(userWidth, lipgloss.Width(m.grantHolderText(g.Grant)))
		actionWidth = max(actionWidth, lipgloss.Width(m.grantWhatText(g.Grant)))
		expiryWidth = max(expiryWidth, lipgloss.Width(m.grantExpiryText(g.Expires)))
	}
	for _, g := range d.grants.Grants {
		style := kittui.StyleText
		if g.Invalid != "" {
			style = kittui.StyleWarn
		}
		row := strings.Join([]string{kittui.Pad(m.grantHolderText(g.Grant), userWidth), kittui.Pad(m.grantWhatText(g.Grant), actionWidth),
			kittui.Pad(m.grantExpiryText(g.Expires), expiryWidth)}, "  ")
		// The state says whether the grant counts, so it goes below the row rather than being cut off.
		if state := m.grantStateText(g); detailIndent+lipgloss.Width(row+"  "+state) <= width {
			out = append(out, m.line(detailIndent, style, row+"  "+state, width))
		} else {
			out = append(out, m.line(detailIndent, style, row, width), m.line(detailIndent+2, style, state, width))
		}
	}
	return out
}

// grantUsers are the users that can hold a grant: administrators with access to qhost. The System area has read
// them already, else they are read from the account files now.
func (m *Model) grantUsers() []string {
	users := m.sys.users
	if !m.sys.loaded {
		var err error
		if users, err = m.accountsReader().Users(); err != nil {
			return nil
		}
	}
	var names []string
	for _, u := range users {
		if u.Admin && u.Enabled && accountName.MatchString(u.Name) {
			names = append(names, u.Name)
		}
	}
	slices.Sort(names)
	return names
}

// openGrantForm reads the settings of the stack, which say whether it has a backup and a check, and the control
// stations; the form opens when they arrive.
func (m *Model) openGrantForm() tea.Cmd {
	stack, ok := m.detailStack()
	if !ok || m.detailBusy() {
		return nil
	}
	if !m.detail.gr.loaded {
		m.warn(m.text.Lookup(textDetailLoading))
		return nil
	}
	stations, hostCtx := m.hostStations, m.ctx
	if stations == nil && len(m.grantUsers()) == 0 {
		m.warn(m.text.Lookup(textGrantsNoUsers))
		return nil
	}
	ctx := m.engineCtx(m.stackEngineOf(stack))
	return m.writeCall(opStackSettingsGrant, stack, func(b Backend) (any, error) {
		res, err := b.StackSettings(ctx, stack)
		out := grantSetupRead{res: res}
		if err != nil || stations == nil {
			return out, err
		}
		list, stationsErr := stations.StationList(hostCtx)
		out.stationsErr = stationsErr
		for _, s := range list.Stations {
			if s.Role == control.StationRolePropose && control.ValidStationID(s.ID) {
				out.stations = append(out.stations, s.ID)
			}
		}
		return out, nil
	})
}

func (m *Model) grantFormFor(read grantSetupRead) tea.Cmd {
	res := read.res
	stack, ok := m.detailStack()
	if !ok || stack != res.Stack || m.set.form != nil || m.modal != nil {
		return nil
	}
	var who, actions []kittui.Choice
	for _, n := range m.grantUsers() {
		who = append(who, kittui.Choice{ID: kittui.ChoiceID(n), Label: dataLabel(n)})
	}
	for _, id := range read.stations {
		who = append(who, kittui.Choice{ID: kittui.ChoiceID(grantStationPrefix + id), Label: dataLabel(m.text.Lookup(textGrantStation, id))})
	}
	if read.stationsErr != nil {
		m.warn(m.text.Lookup(textGrantsStationsUnread, read.stationsErr.Error()))
	}
	if len(who) == 0 {
		m.warn(m.text.Lookup(textGrantsNoUsers))
		return nil
	}
	for _, a := range control.GrantActions {
		actions = append(actions, kittui.Choice{ID: kittui.ChoiceID(a), Label: dataLabel(m.grantActionText(a))})
	}
	pick := func(id string, label, hint kittui.TextID, cs []kittui.Choice) kittui.FormField {
		return kittui.FormField{ID: kittui.FieldID(id), Kind: kittui.FieldChoice, Label: label, Hint: hint, Choices: cs,
			Value: kittui.FormValue{Choice: cs[0].ID}}
	}
	fields := []kittui.FormField{
		pick("user", textFieldGrantUser, textHintGrantUser, who),
		pick("action", textFieldGrantAction, textHintGrantAction, actions),
		textField("expires", textFieldDetailGrantExpires, textHintDetailGrantExpires, ""),
	}
	// The fingerprint is typed from what the station shows, never taken from this host.
	if len(read.stations) > 0 {
		fields = append(fields, textField("key", textFieldPermKey, textHintGrantKey, ""))
	}
	f := m.newSettingsForm(formGrant, textTitleGrant, fields)
	if f == nil {
		return nil
	}
	f.stack = stack
	f.setup = &grantSetup{backup: backupSetUp(res), check: res.Settings != nil && res.Settings.Check != nil}
	return m.openForm(f)
}

func (m *Model) submitGrant(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	who, action := string(v["user"].Choice), string(v["action"].Choice)
	expires, key := strings.TrimSpace(v["expires"].Text), strings.TrimSpace(v["key"].Text)
	var ps []kittui.FormProblem
	if expires != "" {
		if _, err := time.Parse(control.GrantExpiresLayout, expires); err != nil {
			ps = append(ps, m.bad("expires", textProblemDetailGrantExpires))
		}
	}
	grant := control.Grant{User: who, Action: action, Stack: f.stack, Expires: expires}
	if id, ok := strings.CutPrefix(who, grantStationPrefix); ok {
		grant.User, grant.Station, grant.Key = "", id, key
		if !stationperms.ValidKey(key) {
			ps = append(ps, m.bad("key", textProblemPermKey))
		}
	} else if key != "" {
		ps = append(ps, m.bad("key", textProblemGrantKeyUser))
	}
	if len(ps) > 0 {
		f.problems(ps...)
		return nil
	}
	m.askGrantAdd(grant, *f.setup)
	return nil
}

// grantSetupText says in plain words whether the stack has a backup and a check, and for an update what it does.
func (m *Model) grantSetupText(action string, s grantSetup) string {
	id := textGrantSetupNone
	switch {
	case s.backup && s.check:
		id = textGrantSetupBoth
	case s.backup:
		id = textGrantSetupBackup
	case s.check:
		id = textGrantSetupCheck
	}
	text := m.text.Lookup(id)
	if action == control.GrantActionUpdateRun {
		text += " " + m.text.Lookup(textGrantUpdatePush)
	}
	return text
}

func (m *Model) askGrantAdd(g control.Grant, setup grantSetup) {
	engine := m.stackEngineOf(g.Stack)
	args := []string{"grant", "add"}
	if g.Expires != "" {
		args = append(args, "--expires", g.Expires)
	}
	question := m.text.Lookup(textAskGrantAdd, kittui.Escape(g.User), m.grantActionText(g.Action), g.Stack)
	lead := []string{m.grantLeadText(g.Expires)}
	words := []string{g.User, g.Action, g.Stack}
	if g.Station != "" {
		args = append(args, "--station", g.Station, "--key", g.Key)
		question = m.text.Lookup(textAskGrantAddStation, kittui.Escape(g.Station), m.grantActionText(g.Action), g.Stack)
		lead = append(lead, m.text.Lookup(textGrantLeadKey, g.Key))
		words = words[1:]
	}
	args = m.engineArgs(engine, append(args, "--confirm", "--output", "json", "--"))
	m.askDetailGrantSudo(sudoAsk{title: textTitleGrant, question: question, consequence: m.grantSetupText(g.Action, setup),
		lead: dialogLines(lead), args: append(args, words...)}, opGrantAdd, g.Stack, decodeGrantAdded(g))
}

func decodeGrantAdded(g control.Grant) func(sudoRun) (any, bool) {
	return func(r sudoRun) (any, bool) {
		var v struct {
			ID       string `json:"id"`
			Replaced bool   `json:"replaced"`
		}
		if !r.decode(&v) || v.ID == "" {
			return nil, false
		}
		return grantAdded{grant: g, replaced: v.Replaced}, true
	}
}

// askDetailGrantSudo asks with the command and gives the answer of the run to applySetting, as askSetting does without
// root; as root the command runs without sudo.
func (m *Model) askDetailGrantSudo(a sudoAsk, op settingOp, name string, decode func(sudoRun) (any, bool)) {
	if m.settingsBusy() {
		m.warn(m.text.Lookup(textActionBusy))
		return
	}
	var gen int
	a.begin = func() { gen = m.beginSetting() }
	a.done = func(r sudoRun) tea.Cmd {
		msg := settingMsg{gen: gen, op: op, name: name}
		if res, ok := decode(r); ok {
			msg.res = res
		} else {
			msg.err = sudoProblem(r.problem)
		}
		return m.applySetting(msg)
	}
	m.askSudo(a)
}

func (m *Model) openGrantPick() tea.Cmd {
	stack, ok := m.detailStack()
	if !ok || m.detailBusy() {
		return nil
	}
	d := &m.detail
	if !d.gr.loaded {
		m.warn(m.text.Lookup(textDetailLoading))
		return nil
	}
	if len(d.grants.Grants) == 0 {
		m.warn(m.text.Lookup(textGrantsNoneToRemove))
		return nil
	}
	items := make([]kittui.ListItem, len(d.grants.Grants))
	for i, g := range d.grants.Grants {
		items[i] = kittui.ListItem{ID: kittui.ItemID(g.ID), Cells: []string{m.grantHolderText(g.Grant), m.grantWhatText(g.Grant), m.grantExpiryText(g.Expires)}}
	}
	m.pick = m.newPicker(pickGrant, stack, textTitleGrantRemove, []kittui.Column{{Title: textColGrantHolder}, {Title: textColAction},
		{Title: textColExpires, Flex: true}}, textGrantsNoneToRemove, items)
	return nil
}

// askGrantRemove asks to withdraw the grant the person chose.
func (m *Model) askGrantRemove(stack, id string) {
	i := slices.IndexFunc(m.detail.grants.Grants, func(g control.GrantInfo) bool { return g.ID == id })
	if i < 0 {
		return
	}
	m.askGrantWithdraw(m.detail.grants.Grants[i].Grant, m.stackEngineOf(stack), m.engineArgs)
}

// askGrantWithdraw asks to withdraw the grant of the deploy service of engine; flag adds --engine to the command.
func (m *Model) askGrantWithdraw(g control.Grant, engine string, flag func(string, []string) []string) {
	question := m.text.Lookup(textAskGrantRemove, kittui.Escape(g.User), m.grantActionText(g.Action), g.Stack)
	what := textWhatGrantRemove
	switch {
	case g.AllStacks:
		question, what = m.text.Lookup(textAskGrantRemoveAll, kittui.Escape(g.Station), engine), textWhatGrantRemoveStation
	case g.Station != "":
		question, what = m.text.Lookup(textAskGrantRemoveStation, kittui.Escape(g.Station), m.grantActionText(g.Action), g.Stack), textWhatGrantRemoveStation
	}
	args := flag(engine, []string{"grant", "remove", "--confirm", "--output", "json", "--", g.ID})
	m.askDetailGrantSudo(sudoAsk{title: textTitleGrantRemove, question: question, consequence: m.text.Lookup(what), danger: true, args: args},
		opGrantRemove, g.ID, func(r sudoRun) (any, bool) {
			var v struct {
				Removed bool `json:"removed"`
			}
			if !r.decode(&v) || !v.Removed {
				return nil, false
			}
			return grantRemoved{grant: g}, true
		})
}

// grantAction opens the form to grant an action or the list to withdraw a grant from.
func (m *Model) grantAction(id kittui.ActionID) tea.Cmd {
	if id == actGrantAdd {
		return m.openGrantForm()
	}
	return m.openGrantPick()
}

// grantAddedDone tells that a grant is stored, or that it replaced one, and reads the lists again.
func (m *Model) grantAddedDone(res grantAdded, done func(string, ...string)) tea.Cmd {
	g := res.grant
	switch {
	case g.AllStacks:
		done(m.text.Lookup(textDoneGrantAll, kittui.Escape(g.Station)))
	case g.Station != "":
		text := textDoneGrantAddedStation
		if res.replaced {
			text = textDoneGrantReplacedStation
		}
		done(m.text.Lookup(text, kittui.Escape(g.Station), m.grantActionText(g.Action), g.Stack))
	default:
		text := textDoneGrantAdded
		if res.replaced {
			text = textDoneGrantReplaced
		}
		done(m.text.Lookup(text, kittui.Escape(g.User), m.grantActionText(g.Action), g.Stack))
	}
	return tea.Batch(m.readGrants(), m.readStationView())
}

func (g grantAdded) finish(m *Model, done func(string, ...string)) tea.Cmd {
	return m.grantAddedDone(g, done)
}

func (g grantRemoved) finish(m *Model, done func(string, ...string)) tea.Cmd {
	return m.grantRemovedDone(g, done)
}

// grantRemovedDone tells that a grant is withdrawn and reads the lists again.
func (m *Model) grantRemovedDone(res grantRemoved, done func(string, ...string)) tea.Cmd {
	g := res.grant
	switch {
	case g.AllStacks:
		done(m.text.Lookup(textDoneGrantRemovedAll, kittui.Escape(g.Station)))
	case g.Station != "":
		done(m.text.Lookup(textDoneGrantRemovedStation, kittui.Escape(g.Station), m.grantActionText(g.Action), g.Stack))
	default:
		done(m.text.Lookup(textDoneGrantRemoved, kittui.Escape(g.User), m.grantActionText(g.Action), g.Stack))
	}
	return tea.Batch(m.readGrants(), m.readStationView())
}
