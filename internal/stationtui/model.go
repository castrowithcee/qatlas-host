package stationtui

import (
	"context"
	"errors"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/controlcli"
	"github.com/castrowithcee/qatlas-host/internal/controlview"
	"github.com/castrowithcee/qatlas-host/internal/ownstation"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// minWidth and minHeight are the smallest terminal the frame is drawn in.
const (
	minWidth  = 40
	minHeight = 12
)

const (
	areaControl  kittui.AreaID = "control"
	areaPlatform kittui.AreaID = "platform"
)

// refreshEvery is how often the view reads the results of the rounds in this process. It asks no host.
const refreshEvery = 5 * time.Second

type refreshMsg struct{}

// config is Options with what the program takes from its surroundings and a test sets.
type config struct {
	Options
	ctx     context.Context
	profile kittui.ColorProfile
	charset kittui.CharsetMode
	loc     *time.Location
	now     func() time.Time
	// tick waits for the next refreshMsg; nil sends none.
	tick func() tea.Cmd
	// after sends a message once a time has passed; nil takes tea.Tick.
	after func(time.Duration, func(time.Time) tea.Msg) tea.Cmd
	// pulse draws a standing toast again; nil takes tea.Tick.
	pulse func(time.Duration, func(time.Time) tea.Msg) tea.Cmd
	// exec hands the terminal to a command; nil takes tea.Exec.
	exec func(tea.ExecCommand, tea.ExecCallback) tea.Cmd
	// newStation makes the station in a folder and what answers for it once it is open; nil takes the real one.
	newStation func(ctx context.Context, dir string) (keeper, source, error)
}

// keeper opens and locks a station. It is an ownstation.Station outside of tests.
type keeper interface {
	Create(passphrase string) (recoveryKey string, err error)
	Unlock(passphrase string) error
	EnsureRecoveryKey() (recoveryKey string, err error)
	ChangePassphrase(current, next string) error
	ResetPassphrase(recoveryKey, next string) error
	Poll()
	Close()
}

// source answers for an open station and runs its commands. It is a controlcli.Session outside of tests.
type source interface {
	controlview.Reader
	controlview.Proposer
	controlview.Permitter
	controlview.Mover
	controlview.ProfileProposer
	Command(args []string, secret []byte) (out []byte, err error)
}

func ownStation(ctx context.Context, dir string) (keeper, source, error) {
	s, err := ownstation.New(ctx, ownstation.Options{Dir: dir})
	if err != nil {
		return nil, nil, err
	}
	return s, controlcli.NewSession(ctx, s), nil
}

// model is the state of the interface. Every change ends in refresh, which draws the screen once and keeps its click
// targets, so a click meets the screen the person sees.
type model struct {
	config
	prefs  uiprefs.Prefs
	themes *kittui.ThemeSet
	styles kittui.Styles
	keys   *kittui.Keymap
	text   kittui.Translator
	fg, bg kittui.Color // what the terminal reported
	term   *kittui.TerminalColors

	width, height int
	area          kittui.AreaID
	zone          kittui.FocusZone
	msgs          tuiparts.Messages
	windows       *kittui.WindowStack
	form          *kittui.Window // the open form of the view or of the vault
	formOpen      *kittui.Form   // the form of the view whose values were given to it last
	cmdline       *kittui.CommandLine
	pathnav       *kittui.PathNav
	general       *kittui.Form
	applied       []tea.Cmd    // the commands of changes of general, which take effect at once
	start         *kittui.List // the startRows choices while the station is absent or locked
	startRows     int

	vaultState
	ctl   *controlview.View
	cards pageCards

	toHost bool
	latest string // the newer release, empty while none is known

	// What the last drawing left: the screen, its targets, and the part of the page the wheel turns.
	screen string
	mouse  *kittui.MouseMap
	clicks kittui.Clicks
	ptr    tuiparts.Pointer
	body   []kittui.Target
	wheel  func(steps int)
}

func newModel(c config) (*model, error) {
	if c.after == nil {
		c.after = tea.Tick
	}
	if c.exec == nil {
		c.exec = tea.Exec
	}
	if c.newStation == nil {
		c.newStation = ownStation
	}
	themes, err := kittui.NewThemeSet(nil)
	if err != nil {
		return nil, err
	}
	m := &model{config: c, prefs: c.Prefs, themes: themes, area: areaControl, msgs: tuiparts.Messages{After: c.pulse}}
	if m.keys, err = kittui.NewKeymap(keyTable(c.OffersHost), c.charset); err != nil {
		return nil, err
	}
	exists, err := ownstation.Exists(c.Dir)
	if err != nil {
		return nil, err
	}
	if exists {
		m.phase = phaseLocked
	}
	m.ctl = controlview.New(shell{m: m})
	if err := m.rebuildText(); err != nil {
		return nil, err
	}
	m.restyle()
	m.zone = m.workZone()
	for _, w := range c.PrefsWarnings {
		m.msgs.Join(m.now(), kittui.MessageWarning, w)
	}
	if exists {
		m.openUnlock()
	}
	return m, nil
}

// rebuildText builds every part that holds the translator, for the language in force.
func (m *model) rebuildText() error {
	text, err := kittui.NewTranslator(uiprefs.Language(m.prefs.Language), catalog(), m.keys)
	if err != nil {
		return err
	}
	m.text = text
	if m.general != nil {
		// The form stays with its focus; only its texts change.
		m.general.SetTranslator(text)
		return m.buildStation()
	}
	return errors.Join(m.buildStation(), m.buildGeneral())
}

// buildStation builds what may hold something of the station: the windows and the page Control.
func (m *model) buildStation() error {
	return errors.Join(m.buildWindows(), m.buildLines(), m.buildStart(), m.ctl.Build(m.keys.Page(onControl), m.text))
}

func (m *model) restyle() {
	var known bool
	if m.styles, known = m.themes.Resolve(m.prefs.Theme, m.profile, m.charset, m.term); !known {
		m.say(kittui.MessageWarning, m.text.Lookup(kittui.TextThemeUnknown, m.prefs.Theme, kittui.ThemeTerminal))
		m.prefs.Theme = kittui.ThemeTerminal
	}
}

func (m *model) askColors() tea.Cmd {
	if m.themes.AsksTerminalColors(m.prefs.Theme, m.profile) {
		return tea.Batch(tea.RequestForegroundColor, tea.RequestBackgroundColor)
	}
	return nil
}

func (m *model) takeColors() {
	if m.fg != "" && m.bg != "" {
		m.term = &kittui.TerminalColors{Foreground: m.fg, Background: m.bg}
		m.restyle()
	}
}

func (m *model) nextTick() tea.Cmd {
	if m.tick == nil {
		return nil
	}
	return m.tick()
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(m.askColors(), m.nextTick(), m.checkRelease(), m.msgs.Cmd(nil, m.now()))
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.ptr.Tip.Off = m.Tooltips.Off
	quiet, tip := m.ptr.Update(msg)
	if quiet {
		return m, tip
	}
	cmd := tea.Batch(tip, m.handle(msg), m.msgs.Cmd(msg, m.now()), m.appliedCmd())
	if !slices.Contains(m.zones(), m.zone) {
		m.zone = m.workZone()
	}
	m.refresh()
	return m, cmd
}

func (m *model) handle(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case kittui.InputBatch:
		var cmds []tea.Cmd
		for _, one := range msg {
			cmds = append(cmds, m.handle(one))
		}
		return tea.Batch(cmds...)
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.ForegroundColorMsg:
		m.fg = kittui.ColorOf(msg.Color)
		m.takeColors()
	case tea.BackgroundColorMsg:
		m.bg = kittui.ColorOf(msg.Color)
		m.takeColors()
	case refreshMsg:
		return tea.Batch(m.nextTick(), m.readHosts())
	case vaultMsg:
		return m.takeVault(msg)
	case stationMsg:
		return m.takeStation(msg)
	case releaseMsg:
		m.latest = string(msg)
	case updatedMsg:
		m.takeUpdated(msg.err)
	case tea.PasteMsg:
		return m.paste(msg)
	case tea.KeyPressMsg:
		cmd := m.key(msg)
		if text, copied := m.keys.TakeCopy(); copied {
			m.say(kittui.MessageResult, m.text.Lookup(kittui.TextCopyHandedOver))
			return tea.Batch(cmd, tea.SetClipboard(text))
		}
		return cmd
	case tea.MouseMsg:
		return m.click(msg)
	}
	return nil
}

// paste gives a paste of the terminal to the field that takes text.
func (m *model) paste(msg tea.PasteMsg) tea.Cmd {
	cmd, taken := m.windows.Update(msg, m.mouse)
	switch {
	case taken:
	case m.zone == kittui.ZoneForm:
		m.general.Paste(msg.Content)
	case m.zone == kittui.ZoneRows && m.area == areaControl && m.phase == phaseOpen:
		m.ctl.Paste(msg.Content)
	}
	return cmd
}

// readHosts reads the results of the rounds while the station is open.
func (m *model) readHosts() tea.Cmd {
	if m.phase != phaseOpen {
		return nil
	}
	return m.ctl.Read(false)
}

// input is the input focus of the page.
func (m *model) input() kittui.InputFocus {
	switch {
	case m.zone == kittui.ZoneForm:
		return m.general.Input()
	case m.zone == kittui.ZoneRows && m.area == areaControl && m.phase == phaseOpen:
		return m.ctl.Input()
	}
	return kittui.InputNavigation
}

func (m *model) key(msg tea.KeyPressMsg) tea.Cmd {
	if m.canLock() && m.keys.Is(msg, kittui.ActionLock, kittui.InputText) {
		return m.lock()
	}
	if cmd, taken := m.vaultEnter(msg); taken {
		return cmd
	}
	if cmd, taken := m.windows.Update(msg, m.mouse); taken {
		return cmd
	}
	if cmd, taken := m.pageKey(msg); taken {
		return cmd
	}
	if action, ok := m.pageKeys().Match(msg, m.input()); ok {
		return m.run(action)
	}
	return nil
}

// pageKey gives a key to the content of the page while it has the focus.
func (m *model) pageKey(msg tea.KeyPressMsg) (cmd tea.Cmd, taken bool) {
	switch {
	case m.area == areaControl && m.phase == phaseOpen && m.cardKey(msg):
		return nil, true
	case m.zone == kittui.ZoneForm:
		act, handled := m.general.Update(msg)
		return m.generalAnswer(act), handled || act != ""
	case m.zone != kittui.ZoneRows:
		return nil, false
	case m.phase == phaseOpen:
		if m.pageKeys().Is(msg, kittui.ActionBack, m.input()) {
			m.ctl.Escape(msg)
			return nil, true
		}
		return m.ctl.Update(msg)
	}
	open, handled := m.start.Update(msg)
	return m.choose(open), handled
}

// click runs what the mouse hit as its key would.
func (m *model) click(msg tea.MouseMsg) tea.Cmd {
	at := msg.Mouse()
	if _, ok := msg.(tea.MouseClickMsg); ok && at.Button == tea.MouseLeft && m.msgs.Click(m.mouse.Hit(at.X, at.Y)) {
		return nil
	}
	if cmd, taken := m.windows.Update(msg, m.mouse); taken {
		return cmd
	}
	res := m.mouse.Handle(msg)
	switch {
	case res.Menu:
		return m.openContextMenu(res)
	case m.unfoldedClick(res):
		act, _ := m.general.Click(res)
		return m.generalAnswer(act)
	case !res.Handled:
	case res.WheelSteps != 0:
		if m.wheel != nil {
			m.wheel(res.WheelSteps)
		}
	case res.Item == kittui.ItemTabsMore || res.Area != "":
		m.clickNav(res)
	case res.Zone == kittui.ZoneForm || res.Zone == kittui.ZoneRows:
		m.zone = res.Zone
		return m.contentClick(res)
	case res.Action != "":
		return m.runHint(res.Action)
	}
	return nil
}

// unfoldedClick reports a click while the form of the page shows a list: one beside it closes it, wherever it lies.
func (m *model) unfoldedClick(res kittui.MouseResult) bool {
	return m.area == areaPlatform && m.general.Unfolded() && res.WheelSteps == 0 && (res.Handled || res.Missed)
}

// contentClick gives a click to the content of the page.
func (m *model) contentClick(res kittui.MouseResult) tea.Cmd {
	switch {
	case res.Zone == kittui.ZoneForm:
		act, _ := m.general.Click(res)
		return m.generalAnswer(act)
	case m.phase == phaseOpen:
		if cmd, taken := m.cardClick(res); taken {
			return cmd
		}
		return m.ctl.Click(res)
	}
	open, _ := m.start.Click(res)
	return m.choose(open)
}

// clickNav takes a click on the navigation in any of its forms.
func (m *model) clickNav(res kittui.MouseResult) {
	switch {
	case res.Item == kittui.ItemTabsMore:
		m.openPath(m.pathnav.OpenClick(m.frameSpec(), res))
	case m.pathForm() && res.Zone == kittui.ZonePath:
		m.zone = kittui.ZonePath
		m.openPath(m.pathnav.OpenClick(m.frameSpec(), res))
	case m.choiceForm() && res.Zone == kittui.ZoneTabs:
		m.zone = kittui.ZoneTabs
		m.openPath(m.pathnav.OpenAreas(m.frameSpec()))
	default:
		m.openArea(res.Area)
		m.zone = res.Zone
	}
}

// run does one action of the page, from its key, its hint, the command line or the overview.
func (m *model) run(action kittui.ActionID) tea.Cmd {
	if cmd, done := m.runStation(action); done {
		return cmd
	}
	switch action {
	case kittui.ActionQuit, kittui.ActionForceQuit:
		return tea.Quit
	case kittui.ActionHelp, kittui.ActionHelpF9:
		m.openHelp()
	case kittui.ActionActions, kittui.ActionActionsF4, kittui.ActionActionsCtrlSpace:
		m.openOverview()
	case kittui.ActionCommand:
		m.openCommandLine()
	case kittui.ActionInbox:
		m.openMessages()
	case kittui.ActionMenu:
		m.openPath(m.pathnav.OpenOverview(m.frameSpec()))
	case tuiparts.ActNext:
		m.zone = kittui.CycleZone(m.zones(), m.zone, 1)
	case tuiparts.ActPrev:
		m.zone = kittui.CycleZone(m.zones(), m.zone, -1)
	case tuiparts.ActLeft:
		m.step(-1)
	case tuiparts.ActRight:
		m.step(1)
	default:
		m.move(action)
	}
	return nil
}

// runStation runs the actions that need or change the station.
func (m *model) runStation(action kittui.ActionID) (cmd tea.Cmd, done bool) {
	switch {
	case action == kittui.ActionUpdate:
		m.askUpdate()
		return nil, true
	case action == actHost && m.OffersHost:
		m.toHost = true
		return tea.Quit, true
	case action == kittui.ActionLock:
		if m.canLock() {
			return m.lock(), true
		}
		if m.phase == phaseLocked {
			m.openUnlock()
		}
		return nil, true
	case m.area != areaControl || m.phase != phaseOpen:
		return nil, false
	}
	return m.runControl(action)
}

// runControl runs the actions of the page Control of an open station.
func (m *model) runControl(action kittui.ActionID) (cmd tea.Cmd, done bool) {
	switch action {
	case kittui.ActionNew:
		return m.ctl.OpenPair(), true
	case actRekey:
		return m.ctl.AskRekey(), true
	case actPassphrase:
		m.openChange()
		return nil, true
	case kittui.ActionReload:
		return m.ctl.Reload(), true
	case kittui.ActionBack:
		if m.ctl.StepBack() {
			return nil, true
		}
	}
	if m.ctl.Open() && m.zone == kittui.ZoneDetail && slices.Contains(moves, action) {
		m.ctl.Scroll(action)
		return nil, true
	}
	return m.ctl.Action(action)
}
