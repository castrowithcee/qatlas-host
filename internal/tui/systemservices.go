package tui

import (
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// Host > Services lists the systemd services of the host, failed ones first, and shows one with its description,
// since when it is in its state and the last lines of its log. The list and the state are read without root. The
// journal needs root or the group adm or systemd-journal: where the person lacks it, the log is read with
// `sudo qhost host service`, after a question with the exact command. A change runs through `sudo qhost host
// apply` after the question of every host change; the services of qhost itself are listed and never changed here.

// servicePage is what the services page holds. gen separates the answer of a read that was overtaken.
type servicePage struct {
	list    *kittui.List
	byID    map[kittui.ItemID]hostservices.Service
	items   []hostservices.Service
	reader  hostservices.Reader
	gen     int
	read    bool
	reading bool
	stale   bool
	err     error
	// open is the view of one service, nil while the list shows.
	open *serviceView
}

// serviceView is the view of one service. The log is read apart from the state: it may need sudo.
type serviceView struct {
	unit string
	svc  hostservices.Service
	gen  int
	// gone says the system does not know the unit any more.
	gone     bool
	log      []string
	logState serviceLogState
	logErr   string
}

type serviceLogState int

const (
	logReading serviceLogState = iota
	logRead
	logDenied
	logFailed
)

func (p *servicePage) activeList() *kittui.List {
	if p.open != nil || !p.read {
		return nil
	}
	return p.list
}

// servicesMsg carries a read of the list, serviceViewMsg the read of one service.
type servicesMsg struct {
	gen  int
	list []hostservices.Service
	err  error
}

func (msg servicesMsg) applyTo(m *Model) { m.applyServices(msg) }

type serviceViewMsg struct {
	gen     int
	svc     hostservices.Service
	showErr error
	log     []string
	logErr  error
}

func (msg serviceViewMsg) applyTo(m *Model) { m.applyServiceView(msg) }

func newServiceList(keys *kittui.Keymap, text kittui.Translator) (*kittui.List, error) {
	failed, running := text.Lookup(textSvcFailedSt), text.Lookup(textSvcRunning)
	tone := func(cell string) kittui.TextStyle {
		switch cell {
		case failed:
			return kittui.StyleFail
		case running:
			return kittui.StyleOK
		}
		return kittui.StyleText
	}
	l, err := kittui.NewList(kittui.ListSpec{Menu: true, Columns: []kittui.Column{
		{Title: textColService}, {Title: textColState, Tone: tone}, {Title: textColBoot},
		{Title: textColDesc, Flex: true, Optional: true}},
		Keys: listKeys(), Search: kittui.SearchByKey, Empty: textSvcEmpty}, keys, text)
	if err != nil {
		return nil, err
	}
	l.SetFocused(true)
	return l, nil
}

// readServices reads the list off the event loop.
func (m *Model) readServices() tea.Cmd {
	p := &m.sys.svc
	p.gen++
	p.reading, p.stale = true, false
	gen, r, ctx := p.gen, p.reader, m.ctx
	return func() tea.Msg {
		list, err := r.List(ctx)
		return servicesMsg{gen: gen, list: list, err: err}
	}
}

// reloadServices reads again what the page shows: the list, and the open service.
func (m *Model) reloadServices() tea.Cmd {
	cmds := []tea.Cmd{m.readServices()}
	if v := m.sys.svc.open; v != nil {
		cmds = append(cmds, m.fetchService(v))
	}
	return tea.Batch(cmds...)
}

func (m *Model) applyServices(msg servicesMsg) {
	p := &m.sys.svc
	if msg.gen != p.gen {
		return
	}
	p.reading, p.err = false, msg.err
	if msg.err != nil {
		return
	}
	p.read, p.items = true, msg.list
	m.fillServices()
}

// fillServices sets the rows of the list from what was read last.
func (m *Model) fillServices() {
	p, t := &m.sys.svc, m.text
	clear(p.byID)
	items := make([]kittui.ListItem, 0, len(p.items))
	for _, s := range p.items {
		id := kittui.ItemID(s.Unit)
		p.byID[id] = s
		desc := s.Description
		if s.Own {
			desc = strings.TrimSuffix(t.Lookup(textSvcOwnTag)+", "+desc, ", ")
		}
		items = append(items, kittui.ListItem{ID: id, Cells: []string{s.Unit, m.serviceState(s), m.serviceBoot(s), desc}})
	}
	if err := p.list.SetItems(items); err != nil {
		m.fail(err.Error())
	}
}

func (m *Model) serviceState(s hostservices.Service) string {
	switch s.State {
	case hostservices.StateFailed:
		return m.text.Lookup(textSvcFailedSt)
	case hostservices.StateRunning:
		return m.text.Lookup(textSvcRunning)
	}
	return m.text.Lookup(textSvcStopped)
}

func (m *Model) serviceBoot(s hostservices.Service) string {
	switch {
	case s.AtBoot:
		return m.text.Lookup(textYes)
	case s.Boot == hostservices.BootDisabled:
		return m.text.Lookup(textNo)
	case s.Boot == "masked":
		return m.text.Lookup(textSvcBootMask)
	}
	return m.text.Lookup(textSvcBootNeed)
}

// selectedService is the service under the cursor of the list, or the one that is open.
func (m *Model) selectedService() (hostservices.Service, bool) {
	p := &m.sys.svc
	if p.open != nil {
		return p.open.svc, !p.open.gone
	}
	if !p.read {
		return hostservices.Service{}, false
	}
	id, ok := p.list.Selected()
	s, found := p.byID[id]
	return s, ok && found
}

// openService opens the view of the marked service and reads it.
func (m *Model) openService() tea.Cmd {
	s, ok := m.selectedService()
	if !ok {
		return nil
	}
	v := &serviceView{unit: s.Unit, svc: s}
	m.sys.svc.open = v
	return m.fetchService(v)
}

// fetchService reads the state and the log of the service of v, off the event loop.
func (m *Model) fetchService(v *serviceView) tea.Cmd {
	p := &m.sys.svc
	p.gen++
	v.gen, v.logState = p.gen, logReading
	gen, unit, r, ctx := v.gen, v.unit, p.reader, m.ctx
	return func() tea.Msg {
		s, err := r.Show(ctx, unit)
		msg := serviceViewMsg{gen: gen, svc: s, showErr: err}
		if err == nil {
			msg.log, msg.logErr = r.Log(ctx, unit, hostservices.DefaultLogLines)
		}
		return msg
	}
}

func (m *Model) applyServiceView(msg serviceViewMsg) {
	v := m.sys.svc.open
	if v == nil || v.gen != msg.gen {
		return
	}
	switch {
	case errors.Is(msg.showErr, hostservices.ErrNotFound):
		v.gone = true
		return
	case msg.showErr != nil:
		v.logState, v.logErr = logFailed, msg.showErr.Error()
		return
	}
	v.svc, v.gone = msg.svc, false
	switch {
	case msg.logErr == nil:
		v.log, v.logState = msg.log, logRead
	case errors.Is(msg.logErr, hostservices.ErrNoJournalAccess) && m.euid() != 0:
		m.askServiceLog(v)
	default:
		v.logState, v.logErr = logFailed, msg.logErr.Error()
	}
}

// askServiceLog asks to read the log as root; y hands the terminal to sudo qhost host service.
func (m *Model) askServiceLog(v *serviceView) {
	t, gen := m.text, v.gen
	current := func() bool { return m.sys.svc.open == v && v.gen == gen }
	m.askSudo(sudoAsk{title: textTitleReadRoot, question: t.Lookup(textAskSvcLog, v.unit), consequence: t.Lookup(textWhatSvcLog),
		args: hostservices.LogArgs(v.unit, hostservices.DefaultLogLines),
		done: func(r sudoRun) tea.Cmd {
			var read struct {
				Available bool     `json:"log_available"`
				Log       []string `json:"log"`
			}
			if !current() {
				return nil
			}
			switch {
			case !r.decode(&read):
				v.logState, v.logErr = logFailed, r.problem
			case !read.Available:
				v.logState = logDenied
			default:
				v.log, v.logState = read.Log, logRead
			}
			return nil
		},
		drop: func() {
			if current() {
				v.logState = logDenied
			}
		}})
}

// isServiceAction reports whether id is one of the actions on a service.
func isServiceAction(id kittui.ActionID) bool {
	switch id {
	case actServiceStart, actServiceStop, actServiceRestart, actServiceEnable, actServiceDisable:
		return true
	}
	return false
}

// serviceAction is the action of a key on the services page; nil for a key that is none there.
func (m *Model) serviceAction(id kittui.ActionID) func() tea.Cmd {
	if !isServiceAction(id) {
		return nil
	}
	return func() tea.Cmd { return m.askServiceAction(id) }
}

// serviceApplies reports whether the action changes anything for the service as it is now; the root command
// refuses the rest in the same way.
func serviceApplies(s hostservices.Service, id kittui.ActionID) bool {
	if s.Own {
		return false
	}
	switch id {
	case actServiceStart:
		return s.State != hostservices.StateRunning && s.Boot != "masked"
	case actServiceStop:
		return s.Active != "inactive" && s.Active != "failed"
	case actServiceRestart:
		return s.Boot != "masked"
	case actServiceEnable:
		return s.Boot == hostservices.BootDisabled
	case actServiceDisable:
		return s.Boot == hostservices.BootEnabled
	}
	return false
}

// serviceVerbs maps an action to the host action and the verb of its consequence note.
var serviceVerbs = map[kittui.ActionID]struct {
	action, verb string
	ask          kittui.TextID
}{
	actServiceStart:   {hostchange.ActionServiceStart, hostservices.VerbStart, textAskSvcStart},
	actServiceStop:    {hostchange.ActionServiceStop, hostservices.VerbStop, textAskSvcStop},
	actServiceRestart: {hostchange.ActionServiceRestart, hostservices.VerbRestart, textAskSvcRestart},
	actServiceEnable:  {hostchange.ActionServiceEnable, hostservices.VerbEnable, textAskSvcEnable},
	actServiceDisable: {hostchange.ActionServiceDisable, hostservices.VerbDisable, textAskSvcDisable},
}

// askServiceAction asks to change the marked service. For SSH and Docker the question names what follows, in the
// language of the interface, and is red.
func (m *Model) askServiceAction(id kittui.ActionID) tea.Cmd {
	s, ok := m.selectedService()
	if !ok {
		return nil
	}
	t := m.text
	if s.Own {
		m.info(t.Lookup(textSvcOwnNote, s.Unit))
		return nil
	}
	if !serviceApplies(s, id) {
		m.info(t.Lookup(textSvcNotNow, s.Unit))
		return nil
	}
	v := serviceVerbs[id]
	a := hostAsk{id: v.action, args: []string{s.Unit}, question: t.Lookup(v.ask, s.Unit),
		then: func(bool) tea.Cmd { return m.reloadServices() }}
	if note, found := hostservices.Consequence(s.Unit, v.verb); found {
		a.risk = note.EN
		if m.lang == i18n.German {
			a.risk = note.DE
		}
	}
	m.askHost(a, nil)
	return nil
}

// serviceHints are the keys of the actions that apply to the marked service.
func (m *Model) serviceHints() []kittui.Hint {
	s, ok := m.selectedService()
	if !ok {
		return nil
	}
	var hints []kittui.Hint
	for _, h := range []kittui.Hint{{Action: actServiceStart, Label: textKeyStart}, {Action: actServiceStop, Label: textKeyStop},
		{Action: actServiceRestart, Label: textKeyRestart}, {Action: actServiceEnable, Label: textKeyBootOn},
		{Action: actServiceDisable, Label: textKeyBootOff}} {
		if serviceApplies(s, h.Action) {
			h.Priority = 3
			hints = append(hints, h)
		}
	}
	return hints
}

// servicesFooter is the key line of the services page.
func (m *Model) servicesFooter(own, common []kittui.Hint) []kittui.Hint {
	p := &m.sys.svc
	switch {
	case !p.read:
		return append(own, common...)
	case p.open != nil:
		own = append(append(own, m.serviceHints()...), kittui.Hint{Action: actBack, Label: kittui.TextKeyBack, Priority: 1})
		return append(own, common...)
	}
	if p.list.Searching() {
		return m.listFooter(p.list, len(p.items), textKeySvcView, nil)
	}
	return m.listFooter(p.list, len(p.items), textKeySvcView, append(append(own, m.serviceHints()...), common...))
}

// servicesView draws the services page in width by height cells.
func (m *Model) servicesView(width, height int) string {
	p, t := &m.sys.svc, m.text
	if !p.read {
		var lines []string
		if p.err != nil {
			lines = m.cardsAbove(nil, []tuiparts.Card{m.failedCard("services.failed", t.Lookup(textCardSvcFailed), p.err.Error(), false)}, nil, width, height)
		} else {
			lines = []string{m.line(detailIndent, kittui.StyleHint, t.Lookup(textSvcReading), width)}
		}
		return strings.Join(lines[:min(len(lines), height)], "\n")
	}
	if p.open != nil {
		return m.serviceView(p.open, width, height)
	}
	var note []string
	if s, ok := m.selectedService(); ok && s.Own && height-minListRows >= 2 {
		note = m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textSvcOwnNote, s.Unit), width)
		note = note[:min(len(note), height-minListRows)]
	}
	view := m.listView(p.list, width, height-len(note), 0)
	return strings.Join(append([]string{view}, note...), "\n")
}

// serviceView draws the view of one service: a card where it is gone or its log could not be read, and its facts.
func (m *Model) serviceView(v *serviceView, width, height int) string {
	t := m.text
	var cards []tuiparts.Card
	switch {
	case v.gone:
		cards = append(cards, tuiparts.Card{ID: "service.gone", Kind: kittui.NoticeWarning, Title: t.Lookup(textSvcGone, v.unit), Text: t.Lookup(textCardSvcGoneDo)})
	case v.logState == logDenied:
		cards = append(cards, tuiparts.Card{ID: "service.log", Kind: kittui.NoticeWarning, Title: t.Lookup(textCardSvcLog), Text: t.Lookup(textCardSvcLogDo), Button: reloadButton()})
	case v.logState == logFailed:
		cards = append(cards, m.failedCard("service.log.failed", t.Lookup(textCardSvcLogFailed), v.logErr, false))
	}
	head := m.cardsAbove(nil, cards, nil, width, height)
	if rows := height - len(head); !v.gone && rows > 2 {
		head = append(head, m.framed(v.unit, "", width, rows, func(w int) []string { return m.serviceLines(v, w, rows-2) })...)
	}
	return strings.Join(head, "\n")
}

// serviceLines are the lines of the view of one service in a panel of rows lines: its facts, then the last lines
// of its log that fit.
func (m *Model) serviceLines(v *serviceView, width, rows int) []string {
	t := m.text
	s := v.svc
	since := t.Lookup(textSvcUnknown)
	if !s.Since.IsZero() {
		since = s.Since.In(m.loc).Format("2006-01-02 15:04")
	}
	var lines []string
	if s.Own {
		lines = append(m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textSvcOwnNote, s.Unit), width), "")
	}
	field := func(head kittui.TextID, value string) {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(head)+": "+value, width)...)
	}
	field(textSvcHeadDesc, s.Description)
	field(textSvcHeadState, t.Lookup(textSvcStateLine, m.serviceState(s), s.Active, s.Sub))
	field(textSvcHeadSince, since)
	field(textSvcHeadBoot, m.serviceBoot(s))
	lines = append(lines, "", m.line(detailIndent, kittui.StyleActive, t.Lookup(textSvcHeadLog), width))
	var body []string
	style := kittui.StyleHint
	switch v.logState {
	case logReading:
		body = []string{t.Lookup(textSvcLogRead)}
	case logDenied, logFailed: // a card says why
	default:
		if len(v.log) == 0 {
			body = []string{t.Lookup(textSvcLogEmpty)}
		} else {
			body, style = v.log, kittui.StyleText
		}
	}
	var shown []string
	for _, l := range body {
		if style == kittui.StyleText {
			shown = append(shown, m.line(detailIndent, style, l, width))
		} else {
			shown = append(shown, m.wrapped(detailIndent, style, l, width)...)
		}
	}
	room := max(rows-len(lines), 1)
	return append(lines, shown[max(len(shown)-room, 0):]...)
}
