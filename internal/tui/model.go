package tui

import (
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/datadir"
	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// defaultEuid and defaultMakeDirs are what a new model uses; tests replace them for the models they cannot reach.
var (
	defaultEuid     = os.Geteuid
	defaultMakeDirs = datadir.Create
)

// The screens of the interface besides the Overview, the stack detail, Proposals and System; see navareas.go for
// the area of the tab line each stands under.
const (
	areaStacks kittui.AreaID = "stacks"
	areaRuns   kittui.AreaID = "runs"
	// areaSettings holds the preferences of the device, the credentials, the maintenance window and the
	// notifications.
	areaSettings kittui.AreaID = "settings"
	// areaContainers lists every container of the host.
	areaContainers kittui.AreaID = "containers"
)

// refreshInterval is how often the interface reads the service again on its own; the reload key reads at once.
const refreshInterval = 30 * time.Second

// The smallest terminal the frame is drawn in.
const (
	minWidth  = 40
	minHeight = 10
)

// productName stands at the left of the header.
const productName = "qhost"

// config is what a Model is built from.
type config struct {
	ctx      context.Context
	backend  Backend
	folders  Folders
	deploy   DeploySetup
	lang     i18n.Lang
	theme    string
	profile  kittui.ColorProfile
	charset  kittui.CharsetMode
	start    kittui.AreaID
	loc      *time.Location
	now      func() time.Time // clock of the log filter; nil takes time.Now
	warnings []string
	mouse    bool // the mouse preference
	// prefs are the whole preferences as loaded; savePrefs writes them, nil when they cannot be saved.
	prefs     uiprefs.Prefs
	savePrefs func(uiprefs.Prefs) error
	// root runs commands as root for System; accounts are the account files it reads, nil for the real ones.
	root     hostRoot
	accounts *hostadmin.Host
	// hostLog reads the action log of the host service for System; nil when the interface cannot reach it.
	hostLog HostLog
	// hostStations reads the control stations of the host service; nil when the interface cannot reach it.
	hostStations HostStations
	// hosts reads the coupled hosts of the control station; controlArea reads the choice of the purpose area control.
	hosts       HostsReader
	controlArea func() bool
	// hostProps reads the proposals of the host service; nil when the interface cannot reach it.
	hostProps HostProposals
	// doctor runs the checks of the findings view; nil when the interface has none.
	doctor DoctorRun
	// selfCheck asks for a newer release of qhost; nil when the interface cannot.
	selfCheck SelfUpdateCheck
	rel       releaseState
	// sudo makes sudo forget its password; zero value leaves sudo alone.
	sudo SudoForget
	// hostUsage reads the load of the host for the Overview; nil when the interface cannot reach it.
	hostUsage HostUsage
	// hostStorage reads the stores of the host service; nil when the interface cannot reach it.
	hostStorage HostStorage
	// orders reads the changes that wait for a confirmation; nil when the interface has no source.
	orders OpenOrders
}

// Model is the state of the interface. An action reaches the service only after the person confirmed it; the
// periodic refresh never triggers one, and a click only presses the key it stands for.
type Model struct {
	ctx     context.Context
	backend Backend
	folders Folders
	deploy  DeploySetup
	// notSetUp is set while the deploy service does not exist; the areas that need it show how to set it up.
	notSetUp bool
	// choice is the choice to show Deployment, read again with every refresh.
	choice AreaInfo
	// keys is the key table with the pages of its actions.
	keys *kittui.Keymap
	text kittui.Translator
	lang i18n.Lang
	// outage is the state of a deploy service that is set up but does not answer.
	outage
	// diagnosing is set while a diagnostic package is being collected.
	diagnosing bool
	// prefs are the preferences as saved last; a save changes the chosen values and keeps the rest.
	prefs     uiprefs.Prefs
	savePrefs func(uiprefs.Prefs) error
	loc       *time.Location
	now       func() time.Time
	// yesPressed says that the last key was that of yes, see newDialog.
	yesPressed bool

	themes         *kittui.ThemeSet
	theme          string
	profile        kittui.ColorProfile
	charset        kittui.CharsetMode
	terminal       kittui.TerminalColors
	haveFG, haveBG bool
	styles         kittui.Styles
	width, height  int
	// area is the screen shown; lastTab is the sub-tab each area of the tab line showed when it was left.
	area    kittui.AreaID
	lastTab map[kittui.AreaID]kittui.TabID
	// zone is the focus zone the person chose; focus falls back to the content zone when the screen has no such zone.
	zone kittui.FocusZone
	list *kittui.List
	// With several engines the Stacks area has a section, with a list, for each; list is the marked section's.
	// listEngine is its engine (empty with one engine), baseList the list of a host with one engine.
	secs            []*stackSection
	secLists        map[string]*kittui.List
	listEngine      string
	baseList        *kittui.List
	tones           map[string]kittui.TextStyle
	rows            map[kittui.ItemID]stackRow
	snap            snapshot
	loaded, loading bool
	// failure is the error of the last refresh; notice a warning that stays until the next key.
	failure, notice string
	// keep is a failure that the refresh a decided proposal starts must not wipe; each refresh puts it back until the next key.
	keep string
	// result is the success of a change without details; it stays until the next key.
	result string
	// chosen is the stack the detail shows, detailFrom the area it was opened from and esc returns to.
	chosen     kittui.ItemID
	detailFrom kittui.AreaID
	detail     detailState
	// pick is the choice of a secret or a backup the detail shows.
	pick *picker
	// scrollNote is the position in the detail, empty while it fits.
	scrollNote string
	runsList   *kittui.List
	runTones   map[string]kittui.TextStyle
	runByID    map[kittui.ItemID]runRow
	runData    []runRow
	// runsOnly limits the Runs area to the chosen stack.
	runsOnly bool
	log      runLog
	// clog is the output of a container or stack, shown in the area it was opened from.
	clog containerLog
	// sf is the file browser over one stack folder, shown in the Stacks area.
	sf  stackFiles
	chg changesPage // Deployment > Changes
	// The Containers area: the list read, its rows and the container whose detail is open.
	ct      containerState
	cw      changeWaits
	ctv     containerView
	adm     adoptMulti
	ctList  *kittui.List
	ctTones map[string]kittui.TextStyle
	ctRows  map[kittui.ItemID]ctRef
	// The Proposals area: the list read, its rows and the proposal that is open.
	prop      proposalState
	pv        proposalView
	propList  *kittui.List
	propTones map[string]kittui.TextStyle
	propByID  map[kittui.ItemID]control.ProposalInfo
	// modal is the question or result that takes every key; run the sequence of calls under way. stale is set
	// when a refresh must follow the one under way.
	set                                       *settingsState
	modal                                     *modal
	run                                       *running
	modalGen, runGen, rollbackGen, promoteGen int
	stale, helpOpen                           bool // helpOpen is also set while the action overview is open
	edge                                      windowEdgeTimer
	// after starts a timer and pulse the timer of the running work in the header; tests replace both.
	after, pulse func(time.Duration, func(time.Time) tea.Msg) tea.Cmd
	hw           hostWork
	// euid and makeDirs are the user the interface runs as and the creation of data directories; tests replace them.
	euid     func() int
	makeDirs func(datadir.Request) (datadir.Result, error)
	// proc is the process file system System reads for the processes of a user; empty is /proc, tests set their own.
	proc     string
	help     *kittui.Help
	actionOv *kittui.ActionOverview
	// pnav is the overview or choice the path navigation opened; nil, or closed, when none shows.
	pnav *kittui.PathNav
	// cmdline is the open command line, nil while it is closed.
	cmdline *kittui.CommandLine
	// mouseOn is the mouse preference, mouseMap the click targets of the frame drawn last, sel the text selection.
	mouseOn  bool
	mouseMap *kittui.MouseMap
	sel      kittui.TextSelection
	// The System area: the users and groups read, and the way to run changes as root. hostReg describes the
	// changes, human is the person behind the interface; tests replace both.
	sys        *systemState
	root       hostRoot
	accounts   *hostadmin.Host
	hostReg    *hostchange.Registry
	updatesSrc func(context.Context) (pkgmgr.Overview, error)    // the updates of the host; nil reads the real package manager
	autoSrc    func(context.Context) (pkgmgr.AutoUpdates, error) // the automatic updates of the host; nil reads the real ones
	rebootSrc  func() (pkgmgr.Reboot, error)                     // whether the host needs a restart, for the Overview; nil in tests
	reboot     rebootState
	sec        securityState // the pages of the Security area
	alerts     alertState    // the failed services and the kills for lack of memory for the Overview
	ts         tailscaleState
	bk         backupState   // the targets of the Backups area
	sw         softwareState // the recipes of the Software area
	nb         netbirdState
	human      func() int
	// hostLog reads the action log of the host service; nil when the interface cannot reach it.
	hostLog HostLog
	// hostStations reads the control stations of the host service; nil when the interface cannot reach it.
	hostStations HostStations
	// The Control area: its hosts are read through hosts.
	hosts HostsReader
	ctl   controlState
	// hostProps reads the proposals of the host service; nil when the interface cannot reach it.
	hostProps HostProposals
	orders    OpenOrders  // reads the changes that wait for a confirmation
	rev       revertState // what orders read
	// selfCheck asks for a newer release of qhost; nil when the interface cannot; rel is its background check.
	selfCheck SelfUpdateCheck
	rel       releaseState
	// sudo is the idle timer that makes sudo forget the password.
	sudo sudoState
	// updatedTo is the version this run installed; this interface still runs the old one.
	updatedTo string
	// hostStorage reads the stores of the host service, nil when the interface cannot reach it.
	hostStorage HostStorage
	// usageSrc reads the load of the host, nil when the interface cannot reach it; send puts a message into the
	// event loop from a goroutine and stays nil in tests.
	usageSrc HostUsage
	send     func(tea.Msg)
	ov       overviewState
	// dv is the findings view of the doctor.
	dv doctorState
	// free is the switch for proposals of free commands as last read from the host service.
	free  freeSwitch
	usage usageState
	// parts are the widgets the last workspace drawing registered, in workspace cells; mouseParts are those of
	// the frame on the screen, in screen cells.
	parts, mouseParts []mousePart
	// quitNotes are the lines Run writes to the terminal after the end: what goes on or broke off.
	quitNotes []string
}

func newModel(c config) (*Model, error) {
	keys, err := newKeymaps(c.charset)
	if err != nil {
		return nil, err
	}
	text, err := translator(c.lang, c.charset, keys)
	if err != nil {
		return nil, err
	}
	themes, err := kittui.NewThemeSet(nil)
	if err != nil {
		return nil, err
	}
	m := &Model{ctx: c.ctx, backend: c.backend, folders: c.folders, deploy: c.deploy, keys: keys, text: text, lang: c.lang,
		prefs: c.prefs, savePrefs: c.savePrefs,
		loc: c.loc, themes: themes, theme: c.theme, profile: c.profile, charset: c.charset, area: areaOverview, sec: securityState{page: secAssess}, bk: backupState{page: bkTargets},
		tones: map[string]kittui.TextStyle{}, rows: map[kittui.ItemID]stackRow{},
		runTones: map[string]kittui.TextStyle{}, runByID: map[kittui.ItemID]runRow{}, after: tea.Tick, pulse: tea.Tick, edge: windowEdgeTimer{after: tea.Tick},
		ctTones: map[string]kittui.TextStyle{}, ctRows: map[kittui.ItemID]ctRef{},
		propTones: map[string]kittui.TextStyle{}, propByID: map[kittui.ItemID]control.ProposalInfo{},
		euid: defaultEuid, makeDirs: defaultMakeDirs, mouseOn: c.mouse, root: c.root, accounts: c.accounts, hostLog: c.hostLog, hostStations: c.hostStations, hosts: c.hosts, ctl: controlState{areaSrc: c.controlArea}, hostProps: c.hostProps, dv: doctorState{check: c.doctor}, usageSrc: c.hostUsage, hostStorage: c.hostStorage, selfCheck: c.selfCheck, rel: c.rel, sudo: sudoState{SudoForget: c.sudo}, orders: c.orders}
	if m.ctx == nil {
		m.ctx = context.Background()
	}
	if m.loc == nil {
		m.loc = time.Local
	}
	if m.now = c.now; m.now == nil {
		m.now = time.Now
	}
	if err = m.newLists(text); err != nil {
		return nil, err
	}
	if m.set, err = newSettings(keys, text); err != nil {
		return nil, err
	}
	if m.sys, err = newSystem(keys, text); err != nil {
		return nil, err
	}
	// The start area comes after newSystem: a start in Monitoring sets the page of the System screen.
	m.startArea(c.start)
	if m.area == areaSettings {
		m.showPage(false)
	}
	m.setZone(kittui.ZoneTabs)
	if !m.restyle() {
		m.notice = text.Lookup(kittui.TextWarning, text.Lookup(kittui.TextThemeUnknown, c.theme, kittui.ThemeTerminal))
	}
	if len(c.warnings) > 0 {
		m.notice = text.Lookup(kittui.TextWarning, c.warnings[0])
	}
	return m, nil
}

// The three lists are built with the translator, so a change of language builds them again.
func (m *Model) newStackList(text kittui.Translator) (*kittui.List, error) {
	l, err := kittui.NewList(kittui.ListSpec{Columns: stackColumns(text, m.tones), Keys: stackListKeys(), Ticks: true,
		Search: kittui.SearchByKey, Empty: textStacksEmpty}, m.keys.Page(onStacks), text)
	if err == nil {
		l.SetFocused(true)
	}
	return l, err
}

func (m *Model) newRunsList(text kittui.Translator) (*kittui.List, error) {
	l, err := kittui.NewList(kittui.ListSpec{Columns: runColumns(text, m.runTones), Keys: listKeys(),
		Search: kittui.SearchByKey, Empty: textRunsEmpty}, m.keys.Page(onRuns), text)
	if err == nil {
		l.SetFocused(true)
	}
	return l, err
}

func (m *Model) newContainerList(text kittui.Translator) (*kittui.List, error) {
	l, err := kittui.NewList(kittui.ListSpec{Columns: containerColumns(text, m.ctTones), Keys: listKeys(),
		Search: kittui.SearchByKey, Empty: textCtEmpty}, m.keys.Page(onContainers), text)
	if err == nil {
		l.SetFocused(true)
		l.SetGrouped(true)
	}
	return l, err
}

func (m *Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.reload(), m.tick(), m.readHostProposals(), m.listEngines(), m.syncOverview(), m.usageCmd(), m.readReboot(), m.releaseCmd(), m.releaseTick(), m.sudoArm(), m.readRevert(), m.readTailscale(), m.readNetShow(), m.showSoftware(), m.readBackupsPage()}
	if m.area == areaContainers {
		cmds = append(cmds, m.startContainers())
	}
	if m.area == areaSystem {
		cmds = append(cmds, m.loadSystem(false), m.showSystemPage())
	}
	if m.area == areaSecurity {
		cmds = append(cmds, m.showSecurity())
	}
	if m.area == areaControl {
		cmds = append(cmds, m.showControl())
	}
	if m.themes.AsksTerminalColors(m.theme, m.profile) {
		cmds = append(cmds, tea.RequestForegroundColor, tea.RequestBackgroundColor)
	}
	return tea.Batch(cmds...)
}

func (m *Model) tick() tea.Cmd {
	return tea.Tick(refreshInterval, func(time.Time) tea.Msg { return tickMsg{} })
}

// reload reads the service again unless a refresh is under way.
func (m *Model) reload() tea.Cmd {
	if m.loading {
		return nil
	}
	m.loading = true
	ctx, backend := m.ctx, m.backend
	return func() tea.Msg { return fetch(ctx, backend) }
}

func (m *Model) dispatch(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tickMsg:
		return m, m.onTick()
	case interface{ step(*Model) tea.Cmd }:
		return m, msg.step(m)
	case diagnoseMsg:
		m.applyDiagnose(msg)
	case containersMsg:
		m.applyContainers(msg)
	case containerDetailMsg:
		m.applyContainer(msg)
	case ctReadMsg:
		m.applyContainerRead(msg)
	case proposalMsg:
		m.applyProposal(msg)
	case ctDoneMsg:
		return m, m.applyContainerDone(msg)
	case refreshMsg:
		return m, m.refreshed(msg)
	case stepMsg:
		return m, m.applyStep(msg)
	case previewMsg:
		return m, m.applyPreview(msg)
	case interface{ applyTo(*Model) }:
		msg.applyTo(m)
	case changelogMsg:
		m.applyChangelog(msg)
	case backupsMsg:
		m.applyBackups(msg)
	case secretsMsg:
		m.applySecrets(msg)
	case hooksMsg:
		m.applyHooks(msg)
	case grantCoverMsg:
		return m, m.applyGrantCover(msg)
	case grantsMsg:
		m.applyGrants(msg)
	case settingsLoadMsg:
		m.settingsLoaded(msg)
	case keyLoadMsg:
		m.applyKeyLoad(msg)
	case settingMsg:
		return m, m.applySetting(msg)
	case systemMsg:
		m.applySystem(msg)
	case editReadMsg, editorUnchangedMsg, editorChangedMsg, editorFailedMsg:
		return m, m.applyEdit(msg)
	case deployLogMsg:
		m.applyDeployLog(msg)
	case hostLogMsg:
		m.applyHostLog(msg)
	case hostVerifyMsg:
		m.applyHostVerify(msg)
	case hostProposalsMsg:
		m.applyHostProposals(msg)
	case hostProposalMsg:
		return m, m.applyHostProposal(msg)
	case freeSwitchMsg:
		m.applyFreeSwitch(msg)
	case selfUpdateMsg:
		m.applySelfUpdateCheck(msg)
	case sudoInputMsg:
		return m, m.applySudoInput(msg)
	case hostRanMsg:
		m.sys.busy = false
		return m, msg.after(msg.out, msg.err)
	case tea.PasteMsg:
		m.paste(msg)
	case logMsg:
		return m, m.applyLog(msg)
	case logTickMsg:
		return m, m.logTick(msg)
	case progressMsg:
		return m, m.applyProgress(msg)
	case containerLogMsg:
		return m, m.applyContainerLog(msg)
	case containerLogTickMsg:
		return m, m.containerLogTick(msg)
	case tea.ForegroundColorMsg, tea.BackgroundColorMsg:
		m.terminalColor(msg)
	case kittui.InputBatch:
		var cmds []tea.Cmd
		for _, sub := range msg {
			_, cmd := m.Update(sub)
			cmds = append(cmds, cmd)
		}
		return m, tea.Batch(cmds...)
	case tea.KeyPressMsg:
		return m, m.press(msg)
	case tea.MouseMsg:
		return m, m.pointer(msg)
	}
	return m, nil
}

// apply takes a refresh. A failed one keeps the rows read before.
func (m *Model) apply(msg refreshMsg) {
	m.loading = false
	m.prop.deployDone = true
	defer m.noteProposals()
	if msg.err != nil {
		if m.updatedTo != "" {
			// The deploy service restarts after the installation: say so instead of reporting an outage.
			m.failure = ""
			m.warn(m.text.Lookup(textSelfUpdateInstalled, m.updatedTo))
			return
		}
		if m.markNotSetUp(msg.err) {
			m.failure, m.loaded = "", true
			return
		}
		m.failure = m.errorText(msg.err)
		return
	}
	m.clearOutage()
	m.snap, m.loaded, m.failure = msg.snap, true, ""
	if msg.problem != nil {
		m.failure = m.errorText(msg.problem)
	}
	if m.keep != "" && m.failure == "" {
		m.failure = m.keep
	}
	m.fillStacks()
	m.fillProposals()
}

// fillStacks sets the rows of the stacks list and of the runs list from the snapshot read last.
func (m *Model) fillStacks() {
	rows := buildRows(m.snap)
	ids := itemIDs(rows)
	clear(m.tones)
	clear(m.rows)
	for i, r := range rows {
		m.rows[ids[i]] = r
	}
	if m.multiEngine() {
		m.fillSections(rows, ids)
		m.rebuildRuns()
		return
	}
	m.leaveSections()
	// The rows go under their stack folder, and a folder has its row even without a stack.
	grouped := len(m.snap.status.Engine.Sources) > 0
	m.list.SetGrouped(grouped)
	items := make([]kittui.ListItem, len(rows))
	for i, r := range rows {
		items[i] = kittui.ListItem{ID: ids[i], Cells: cells(r, m.text, m.loc, m.tones)}
		if grouped {
			items[i].Group = r.folder
		}
	}
	if err := m.list.SetItems(items); err != nil {
		m.failure = m.text.Lookup(kittui.TextError, m.text.Lookup(textErrUnshownStacks, err.Error()))
	}
	// The groups come after the rows, so a first reading marks the first stack, as a flat list does.
	m.folderGroups()
	m.rebuildRuns()
}

// errorText says in the message line why the service could not answer.
func (m *Model) errorText(err error) string {
	return m.text.Lookup(kittui.TextError, m.serviceText(err))
}

// needsRoot reports whether the service refused the request because it changes something and the user is
// not root.
func needsRoot(err error) bool {
	var remote *control.Error
	return errors.As(err, &remote) && remote.Code == control.CodeNotRoot
}

// serviceText says why the service could not do what was asked.
func (m *Model) serviceText(err error) string {
	t := m.text
	var remote *control.Error
	var text string
	var problem sudoProblem
	switch {
	case errors.As(err, &problem):
		text = string(problem)
	case errors.Is(err, client.ErrNotRunning) && m.notSetUp:
		text = t.Lookup(textErrNotSetUp)
	case errors.Is(err, client.ErrNotRunning):
		text = t.Lookup(textErrNotRunning)
	case errors.As(err, &remote) && remote.Code == control.CodeNotRoot:
		text = t.Lookup(textErrNotRoot)
	case errors.As(err, &remote) && remote.Code == control.CodeNoAccess:
		text = t.Lookup(textErrReserved)
	case errors.Is(err, client.ErrNoAccess):
		text = t.Lookup(textErrNoAccess)
	case errors.As(err, &remote):
		text = t.Lookup(textErrService, remote.Message)
	default:
		text = t.Lookup(textErrChannel, err.Error())
	}
	return text
}

// input is the input focus of the screen.
func (m *Model) input() kittui.InputFocus {
	if m.helpOpen {
		return m.helpPart().Input()
	}
	if m.modal != nil {
		return kittui.InputNavigation
	}
	if focus, ok := m.coverInput(); ok {
		return focus
	}
	switch m.area {
	case areaDetail, areaSoftware, areaNetwork:
		switch {
		case m.set.form != nil:
			return m.formInput()
		case m.pick != nil:
			return m.pick.list.Input()
		}
	case areaSettings:
		return m.settingsInput()
	case areaSystem, areaSecurity:
		return m.sectionInput()
	case areaStacks:
		switch {
		case m.set.form != nil:
			return m.formInput()
		case m.set.keyOpen:
			return kittui.InputNavigation
		}
		return m.stacksInput()
	case areaContainers:
		switch {
		case m.set.form != nil:
			return m.set.form.input()
		case m.ctv.open:
			return kittui.InputNavigation
		}
		return m.ctInput()
	case areaRuns:
		if m.log.open {
			return m.log.view.Input()
		}
		return m.runsList.Input()
	case areaProposals:
		if m.set.form != nil {
			return m.set.form.input()
		}
		if m.pv.open {
			return kittui.InputNavigation
		}
		return m.propList.Input()
	}
	return kittui.InputNavigation
}

// typed gives a key to the part that has the text focus; handled is false when it let the key pass.
func (m *Model) typed(msg tea.KeyPressMsg) (cmd tea.Cmd, handled bool) {
	switch {
	case m.area == areaStacks && m.set.keyOpen:
		return nil, false
	case m.area == areaStacks:
		return m.stacksTyped(msg)
	case m.area == areaSettings:
		return m.settingsTyped(msg)
	case m.onSystemLists():
		return m.sectionTyped(msg)
	case m.area == areaDetail && m.pick != nil:
		open, handled := m.pick.list.Update(msg)
		return m.picked(open), handled
	case m.area == areaRuns && m.log.open:
		return nil, m.log.view.Update(msg)
	}
	return m.listTyped(msg)
}

func (m *Model) key(msg tea.KeyPressMsg) tea.Cmd {
	m.notice, m.result, m.keep = "", "", ""
	if cmd, handled := m.helpKey(msg); handled {
		return cmd
	}
	if m.modal != nil {
		return m.modalKey(msg)
	}
	if m.formFocused() {
		if m.formBlocked() {
			if id, ok := m.pageKeys().Match(msg, kittui.InputNavigation); ok && id == actForceQuit {
				return m.quit()
			}
			return nil
		}
		return m.formKey(msg)
	}
	if m.area == areaRuns && m.log.open && m.log.view.FilterOpen() {
		// The period form takes every key; only the forced quit passes.
		if id, ok := m.pageKeys().Match(msg, kittui.InputNavigation); ok && id == actForceQuit {
			return m.quit()
		}
		m.log.view.Update(msg)
		return nil
	}
	if m.clogShown() && !m.helpOpen {
		return m.containerLogKey(msg)
	}
	focus := m.input()
	if focus == kittui.InputText {
		if cmd, handled := m.typed(msg); handled {
			return cmd
		}
	}
	if id, ok := m.pageKeys().Match(msg, focus); ok {
		if cmd, handled := m.navKey(id, msg, focus); handled {
			return cmd
		}
		switch id {
		case actQuit, actForceQuit:
			return m.quit()
		case actHelp:
			m.openHelp()
			return nil
		case actReload:
			return m.reloadAll()
		case actSelfUpdate:
			return m.beginSelfUpdate()
		case actSetupDeploy:
			if m.setupOffered() {
				return m.beginSetup()
			}
		case actInstance:
			if m.area == areaSystem && m.sys.page == pageLog && m.sys.changes == nil {
				return m.nextLogService()
			}
			if m.area == areaSettings {
				if cmd, handled := m.settingsAction(id); handled {
					return cmd
				}
			}
		case actStackOnly:
			if m.area == areaRuns && !m.log.open {
				m.toggleStackOnly()
				return nil
			}
			if m.area == areaSystem {
				return m.pageActionOnly(id)
			}
		case actContainerLogs:
			if cmd, ok := m.openContainerLogs(); ok {
				return cmd
			}
		case actServiceLog:
			if cmd, ok := m.openServiceLog(); ok {
				return cmd
			}
		case actSaveLog:
			if m.saveOpenLog() {
				return nil
			}
		case actFetch, actAdd, actRemove, actEdit, actRename, actCopy, actFiles, actTest, actEnter, actRestore, actRollback, actPromote, actMajor, actStatsPeriod, actDataDirs, actOpenPort, actBackup, actCompose, actCheckForm, actRemoveSettings, actHookAdd, actHookRemove, actGrantAdd, actGrantRemove, actNetJoin, actNetLeave, actNetAdopt, actMoveCheck, actAdoptMulti, actAdoptAll, actAdoptRun, actTickReady, actStackExport, actStackImport, actRemote, actSecure, actRekey, actFollow, actFollowHost, actAbort, actTakeMine, actTakeTheirs, actCommitMerge, actMerge, actApprove, actReject, actToggle, actChanges, actCommit, actHistory, actShowCommit, actCancelRun, actStackRemove, actStorageClean, actProfileSource, actProfileSourceRemove, actProfileTake, actHostReboot, actACL, actPair, actStationRekey, actCtlUpdates, actCtlRecipe, actCtlService, actCtlWithdraw, actCtlGroup, actCtlRoute, actCtlShowKeys, actBackupKeepKeys,
			actServiceStart, actServiceStop, actServiceRestart, actServiceEnable, actServiceDisable, actUpdatesRefresh, actUpdatesInstall, actUpdatesSecurity, actRecipeInstall, actRecipeTakeOver, actBackupCheck, actBackupSnapshots, actBackupShowKey, actLogsNext, actLogsPrev, actKnown, actUnban, actShowBans, actAssessFix, actAssessAccept, actBackupOn, actBackupOff, actBackupNow, actBackupAdopt, actSkip, actFsFile, actFsProfile, actVPNJoin, actVPNAccept, actVPNMemberRemove, actVPNDevice, actVPNTakeOver, actSSHVPN, actVPNMove, actVPNImport, actVPNDNS, actBackupBrowse, actBackupRestore, actBackupRestoreStack, actBackupExport, actBackupImport, actRights:
			if cmd, handled := m.pageAction(id); handled {
				return cmd
			}
		case actUpdate, actDeploy, actPause, actUnpause, actPin, actUnpin, actResume, actCheck, actCheckAll,
			actStackStart, actStackStop, actStackRestart:
			if cmd, ok := m.stackAction(id); ok {
				return cmd
			}
		case actBack:
			switch m.area {
			case areaSettings:
				switch m.focus() {
				case kittui.ZoneTabs:
				case kittui.ZoneSubtabs:
					m.setZone(kittui.ZoneTabs)
				default:
					if l := m.set.activeList(); l != nil {
						m.back(l, msg)
					} else {
						m.setZone(m.above())
					}
				}
				return nil
			case areaSystem, areaSecurity:
				return m.sectionBack(msg)
			case areaStacks:
				if m.set.keyOpen {
					m.closeKeyView()
					return nil
				}
				return m.stacksBack(msg)
			case areaDetail:
				if m.pick != nil {
					if _, handled := m.pick.list.Update(msg); !handled {
						m.pick = nil
					}
					return nil
				}
				return m.enter(m.detailOrigin())
			case areaContainers:
				m.ctBack(msg)
				return nil
			case areaRuns:
				switch {
				case m.log.open:
					if !m.log.view.Update(msg) {
						m.log.open = false
					}
				default:
					m.back(m.runsList, msg)
				}
				return nil
			case areaProposals:
				if m.pv.open {
					m.pv = proposalView{gen: m.pv.gen}
					return nil
				}
				m.back(m.propList, msg)
				return nil
			case areaControl:
				m.controlBack(msg)
				return nil
			}
		}
		if m.area == areaDetail && m.pick == nil {
			if id == actUp && m.detail.top <= 0 {
				m.setZone(m.above())
				return nil
			}
			m.scrollDetail(id)
			return nil
		}
		if m.area == areaContainers && m.ctv.open {
			if id == actUp && m.ctv.top <= 0 {
				m.setZone(m.above())
				return nil
			}
			m.ctv.top = scrolled(m.ctv.top, m.ctv.total, m.ctv.rows, id)
			return nil
		}
		if m.area == areaControl && m.ctl.open {
			m.controlScroll(id)
			return nil
		}
		if m.area == areaProposals && m.pv.open {
			if id == actUp && m.pv.top <= 0 {
				m.setZone(m.above())
				return nil
			}
			m.pv.top = scrolled(m.pv.top, m.pv.total, m.pv.rows, id)
			return nil
		}
	}
	switch {
	case m.area == areaStacks && m.set.keyOpen:
		m.topEdge(false, msg)
	case m.area == areaStacks:
		cmd, handled := m.stacksTyped(msg)
		m.topEdge(handled, msg)
		return cmd
	case m.area == areaContainers && !m.ctv.open:
		cmd, handled := m.ctKey(msg)
		m.topEdge(handled, msg)
		return cmd
	case m.area == areaRuns && m.log.open:
		m.log.view.Update(msg)
	case m.area == areaRuns:
		open, handled := m.runsList.Update(msg)
		m.topEdge(handled, msg)
		return m.openLog(open)
	case m.area == areaProposals && !m.pv.open:
		open, handled := m.propList.Update(msg)
		m.topEdge(handled, msg)
		return m.openProposal(open)
	case m.area == areaControl && !m.ctl.open:
		open, handled := m.ctl.list.Update(msg)
		m.topEdge(handled, msg)
		return m.openHost(open)
	case m.area == areaSettings && m.focus() != kittui.ZoneTabs && m.focus() != kittui.ZoneSubtabs:
		cmd, handled := m.settingsTyped(msg)
		m.topEdge(handled, msg)
		return cmd
	case m.onSystemLists() && m.focus() != kittui.ZoneTabs && m.focus() != kittui.ZoneSubtabs:
		cmd, handled := m.sectionTyped(msg)
		m.topEdge(handled, msg)
		return cmd
	case m.area == areaDetail && m.pick != nil:
		open, _ := m.pick.list.Update(msg)
		return m.picked(open)
	}
	return nil
}

// above is the zone over the content: the sub-tab line where the screen leads to it, else the tab line.
func (m *Model) above() kittui.FocusZone {
	if slices.Contains(m.zones(), m.sectionZone()) {
		return m.sectionZone()
	}
	if slices.Contains(m.zones(), kittui.ZoneSubtabs) {
		return kittui.ZoneSubtabs
	}
	return kittui.ZoneTabs
}

// topEdge leads to the zone above the content when an up key found no row above it: a list reports the key as
// not handled at its first row, and a text without a scroll position never handles it.
func (m *Model) topEdge(handled bool, msg tea.KeyPressMsg) {
	if id, ok := m.pageKeys().Match(msg, kittui.InputNavigation); ok && id == actUp && !handled {
		m.setZone(m.above())
	}
}

// back is Esc in a list of an area: it clears a search first, and leads one line up once none is left, from the
// content to the line above it and from the sub-tab line to the tab line.
func (m *Model) back(l *kittui.List, msg tea.KeyPressMsg) {
	if _, handled := l.Update(msg); !handled {
		switch m.focus() {
		case kittui.ZoneTabs:
		case kittui.ZoneSubtabs:
			m.setZone(kittui.ZoneTabs)
		default:
			m.setZone(m.above())
		}
	}
}

// reloadAll reads the service again; the detail and an open log are read again with it.
func (m *Model) reloadAll() tea.Cmd {
	cmds := []tea.Cmd{m.reload(), m.reloadStackFiles()}
	if m.clogShown() {
		return tea.Batch(append(cmds, m.reloadContainerLog(false))...)
	}
	switch {
	case m.area == areaDetail:
		m.reloadDetailTab()
		cmds = append(cmds, m.loadDetail(true), m.readContainers())
	case m.area == areaContainers:
		cmds = append(cmds, m.readContainers(), m.readContainer(), m.readStats())
	case m.area == areaStacks && m.set.keyOpen:
		cmds = append(cmds, m.loadKey())
	case m.area == areaSettings:
		cmds = append(cmds, m.loadPage(true))
	case m.area == areaSystem:
		cmds = append(cmds, m.loadSystem(true), m.reloadSystemPage())
	case m.area == areaNetwork, m.area == areaSecurity, m.area == areaBackups, m.area == areaSoftware:
		cmds = append(cmds, m.readOwnArea())
	case m.area == areaRuns && m.log.open && !m.log.busy:
		m.log.busy = true
		cmds = append(cmds, m.readLog())
	case m.area == areaProposals && m.pv.open:
		cmds = append(cmds, m.readProposal())
	}
	return tea.Batch(append(cmds, m.reloadPlain())...)
}

// enter shows an area and starts what that area reads on its own.
func (m *Model) enter(area kittui.AreaID) tea.Cmd {
	if m.set.form != nil && (area != m.area || m.set.form.kind == formKey) {
		// A form belongs to its area and must not stay open behind another one.
		return m.leaveForm(func() tea.Cmd { m.dropForm(); return m.enter(area) })
	}
	m.keepTab()
	m.setZone(kittui.ZoneRows)
	if m.clog.open && area != m.clog.area {
		m.closeContainerLog()
	}
	m.dv.open = false
	if area != areaDetail {
		m.pick = nil
	}
	m.area, m.ov.from = area, ""
	m.set.keyOpen, m.set.keyFor = false, ""
	return m.readArea(area)
}

// readArea starts what an area reads on its own when it is shown.
func (m *Model) readArea(area kittui.AreaID) tea.Cmd {
	switch area {
	case areaDetail:
		return tea.Batch(m.loadDetail(false), m.readContainers())
	case areaContainers:
		return tea.Batch(m.startContainers(), m.followContainerLog())
	case areaRuns:
		return m.followLog()
	case areaChanges:
		return m.readChangesPage()
	case areaSettings:
		return m.showPage(false)
	case areaSystem:
		return tea.Batch(m.loadSystem(true), m.showSystemPage())
	case areaSecurity:
		return m.showSecurity()
	case areaNetwork, areaBackups, areaSoftware:
		return m.readOwnArea()
	case areaControl:
		m.closeHost()
		return m.showControl()
	}
	return nil
}

// screenZones are the focus zones of the screen in their fixed order: the tab line and the content.
func (m *Model) screenZones() []kittui.FocusZone {
	switch {
	case m.formShown() && m.set.form.isPage():
		// A page is its form, and the focus can leave it for the lines above.
		return m.set.form.pageZones()
	case m.formShown():
		return []kittui.FocusZone{kittui.ZoneForm}
	case m.area == areaControl && m.ctl.open:
		return []kittui.FocusZone{kittui.ZoneTabs, kittui.ZoneDetail}
	case m.area == areaOverview, m.area == areaControl:
		return []kittui.FocusZone{kittui.ZoneTabs, kittui.ZoneRows}
	case m.clogShown(), m.doctorShown():
	case m.area == areaDetail && m.pick == nil:
		return []kittui.FocusZone{kittui.ZoneTabs, kittui.ZoneSubtabs, kittui.ZoneSections, kittui.ZoneDetail}
	case m.area == areaSettings && m.set.activeList() == nil,
		m.area == areaStacks && m.set.keyOpen,
		m.area == areaContainers && m.ctv.open,
		m.area == areaProposals && m.pv.open:
		return []kittui.FocusZone{kittui.ZoneTabs, kittui.ZoneSubtabs, kittui.ZoneDetail}
	}
	return []kittui.FocusZone{kittui.ZoneTabs, kittui.ZoneSubtabs, kittui.ZoneRows}
}

// focus is the zone that has the focus: the chosen one, or the content when the screen has no such zone.
func (m *Model) focus() kittui.FocusZone {
	zones := m.zones()
	if slices.Contains(zones, m.zone) {
		return m.zone
	}
	return zones[len(zones)-1]
}

// setZone moves the focus; a list shows its marked row as focused only outside the tab and sub-tab lines.
func (m *Model) setZone(z kittui.FocusZone) {
	m.zone = z
	lists := append(m.stackLists(), m.runsList, m.ctList, m.propList, m.ctl.list, m.sec.an.list, m.sec.bn.list)
	if m.set != nil {
		lists = append(lists, m.set.credList, m.set.notifyList)
	}
	if m.sys != nil {
		lists = append(lists, m.sys.userList, m.sys.groupList, m.sys.changes, m.sys.jrnl.list, m.sys.hlog.list, m.sys.hlog.dlist, m.sys.upd.list)
	}
	if m.pick != nil {
		lists = append(lists, m.pick.list)
	}
	for _, l := range lists {
		if l != nil {
			l.SetFocused(z != kittui.ZoneTabs && z != kittui.ZoneSubtabs && z != kittui.ZoneSections)
		}
	}
	// Of the engine sections only the marked one shows its cursor, so the screen never shows two.
	for _, s := range m.secs {
		if s.list != nil && s.list != m.list {
			s.list.SetFocused(false)
		}
	}
	for _, s := range m.ct.secs {
		if s.list != nil && s.list != m.ctList {
			s.list.SetFocused(false)
		}
	}
}

// navKey handles the keys that switch the area or the focus zone, for every screen alike, once the list of Software
// had its moves. The zone keys leave text input and forms to their own handling.
func (m *Model) navKey(id kittui.ActionID, msg tea.KeyPressMsg, focus kittui.InputFocus) (tea.Cmd, bool) {
	if focus != kittui.InputNavigation {
		return nil, false
	}
	if id == actStackDetail {
		return m.stackDetailKey()
	}
	if cmd, handled := m.listKey(id, msg); handled {
		return cmd, true
	}
	return m.zoneKey(id)
}

// footer is the key line of the screen without the weight of the main actions, see footerHints.
func (m *Model) footer() []kittui.Hint {
	if m.modal != nil {
		if m.modal.sheet() {
			return m.modalFooter()
		}
		// The keys of the screen behind a question do nothing; the question shows its own.
		return nil
	}
	nav := []kittui.Hint{
		{Action: actUp, Label: kittui.TextKeyChoose, Kind: kittui.HintNavigation},
		{Action: actDown, Label: kittui.TextKeyChoose, Kind: kittui.HintNavigation},
	}
	common := []kittui.Hint{
		{Action: actReload, Label: kittui.TextKeyReload, Priority: 2},
		{Action: actQuit, Label: kittui.TextKeyQuit, Priority: 1},
	}
	common = m.navCommon(common)
	switch {
	case m.doctorShown():
		return m.doctorFooter(common)
	case m.setupShown() && !m.clogShown():
		return append(m.setupHints(), common...)
	case m.clogShown():
		if m.clog.view.Searching() || m.clog.view.FilterOpen() {
			return m.clog.view.Hints()
		}
		if m.clog.service {
			common = append([]kittui.Hint{{Action: actLogLevel, Label: textKeyLogLevel, Priority: 2},
				{Action: actDiagnose, Label: textKeyDiagnose, Priority: 2}}, common...)
		}
		return append(m.clog.view.Hints(), append([]kittui.Hint{saveLogHint()}, common...)...)
	case m.area == areaSettings:
		return m.settingsFooter(common, nav)
	case m.formFocused():
		if e := m.set.form.editor; e != nil {
			return m.editorHints(e)
		}
		return append(append(m.set.form.form.Hints(), m.set.form.checkExtraHints()...), kittui.Hint{Action: actBack, Label: textKeyCancelForm})
	case m.area == areaStacks && m.set.keyOpen:
		return append([]kittui.Hint{{Action: actEdit, Label: textKeySetKey, Priority: 3},
			{Action: actBack, Label: kittui.TextKeyBack, Priority: 1}}, common...)
	case m.area == areaDetail && m.pick != nil:
		return append(append([]kittui.Hint{{Action: actEnter, Label: textKeyPick}, {Action: actBack, Label: kittui.TextKeyBack, Priority: 1}},
			common...), nav...)
	case m.area == areaDetail:
		return m.detailFooter(common)
	case m.area == areaContainers, m.area == areaProposals, m.area == areaSoftware, m.area == areaChanges:
		return m.listAreaFooter(common, nav)
	case m.area == areaRuns && m.log.open:
		if m.log.view.Searching() || m.log.view.FilterOpen() {
			return m.log.view.Hints()
		}
		return append(m.log.view.Hints(), append([]kittui.Hint{saveLogHint()}, common...)...)
	case m.area == areaRuns:
		own := append([]kittui.Hint{m.stackOnlyHint(), {Action: actServiceLog, Label: textKeySvcLog, Priority: 2}}, m.rollbackRunHints()...)
		own = append(own, m.cancelHints()...)
		return m.listFooter(m.runsList, len(m.runByID), textKeyLog, append(append(own, m.stackDetailHints()...), common...), nav)
	case m.area == areaStacks:
		return m.stacksFooter(common, nav)
	case m.area == areaSystem:
		return m.systemFooter(common, nav)
	case m.area == areaSecurity, m.area == areaBackups, m.area == areaControl, m.area == areaNetwork:
		return m.ownAreaFooter(common, nav)
	}
	return m.overviewFooter(common, nav)
}

func saveLogHint() kittui.Hint {
	return kittui.Hint{Action: actSaveLog, Label: textKeySaveLog, Priority: 2}
}

func containerLogsHint() kittui.Hint {
	return kittui.Hint{Action: actContainerLogs, Label: textKeyLog, Priority: 2}
}

func scrollHints() []kittui.Hint {
	return []kittui.Hint{
		{Action: actUp, Label: kittui.TextHelpScroll, Kind: kittui.HintNavigation},
		{Action: actDown, Label: kittui.TextHelpScroll, Kind: kittui.HintNavigation},
	}
}

func (m *Model) stackOnlyHint() kittui.Hint {
	label := textKeyStackOnly
	if m.runsOnly {
		label = textKeyAllStacks
	}
	return kittui.Hint{Action: actStackOnly, Label: label, Priority: 1}
}

// listFooter is the key line of a screen that is a list: enter opens the marked row.
func (m *Model) listFooter(list *kittui.List, rows int, enter kittui.TextID, common, nav []kittui.Hint) []kittui.Hint {
	if rows == 0 {
		return common
	}
	if list.Searching() {
		return []kittui.Hint{
			{Action: actEnter, Label: textFilterKeep},
			{Action: actBack, Label: textFilterClear},
		}
	}
	hints := []kittui.Hint{
		{Action: actEnter, Label: enter},
		{Action: actSearch, Label: kittui.TextKeySearch, Priority: 1},
	}
	if list.Query() != "" {
		hints = append(hints, kittui.Hint{Action: actBack, Label: textFilterClear})
	}
	return append(append(hints, common...), nav...)
}

func (m *Model) message() *kittui.Message {
	switch {
	case m.area == areaContainers && m.ct.err != nil && m.ct.loaded:
		return &kittui.Message{Kind: kittui.MessageError, Text: m.containerErrorText(m.ct.err)}
	case m.failure != "":
		return &kittui.Message{Kind: kittui.MessageError, Text: m.failure}
	case m.notice != "":
		return &kittui.Message{Kind: kittui.MessageWarning, Text: m.notice}
	case m.result != "":
		return &kittui.Message{Kind: kittui.MessageResult, Text: m.result}
	}
	return nil
}

func (m *Model) frameSpec() kittui.FrameSpec {
	icons := iconsFor(m.prefs.Icons)
	spec := kittui.FrameSpec{
		Width: m.width, Height: m.height, Product: productName, Icon: icons.logo, Status: m.marks(),
		Areas: m.frameAreas(icons), Nav: navForm(m.prefs.Navigation), ActiveArea: m.tabArea(), ActiveTab: m.activeTab(), ActiveSection: m.activeSection(), Focus: m.frameFocus(), PathFocusArea: m.pathFocusArea(), Input: m.input(),
		Message: m.message(), Footer: append(m.footerHints(), m.helpHint()),
		Usage: m.usage.values, FooterRows: m.prefs.FooterRows, Position: m.changesPagePosition(),
	}
	switch {
	case m.clogShown(), m.doctorShown():
		spec.Back = &kittui.Hint{Action: actBack, Label: kittui.TextKeyBack}
	case m.pageFormArea() && m.set.form != nil,
		m.area == areaStacks && m.set.keyOpen:
		spec.Back = &kittui.Hint{Action: actBack, Label: kittui.TextKeyBack}
	case m.onSystemLists():
		spec.Position = m.sectionPosition()
		spec.Back = &kittui.Hint{Action: actBack, Label: kittui.TextKeyBack}
	case m.area == areaStacks:
		spec.Position, spec.Back = m.stacksPosition()
	case m.area == areaRuns && !m.log.open:
		spec.Position = m.runsList.Position()
		spec.Back = &kittui.Hint{Action: actBack, Label: kittui.TextKeyBack}
	case m.area == areaSettings:
		spec.Position = m.settingsPosition()
		spec.Back = &kittui.Hint{Action: actBack, Label: kittui.TextKeyBack}
	case m.area == areaContainers:
		spec.Position = m.ctPosition()
		spec.Back = &kittui.Hint{Action: actBack, Label: kittui.TextKeyBack}
	case m.area == areaProposals:
		if !m.pv.open {
			spec.Position = m.propList.Position()
		}
		spec.Back = &kittui.Hint{Action: actBack, Label: kittui.TextKeyBack}
	default:
		spec.Back = &kittui.Hint{Action: actBack, Label: kittui.TextKeyBack}
	}
	return spec
}

func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	if m.mouseOn {
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}

// render draws the whole screen in the size of the terminal.
func (m *Model) render() string {
	m.mouseMap, m.mouseParts = nil, nil
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	if m.width < minWidth || m.height < minHeight {
		return m.styles.Paint(m.resizeView(), m.width, m.height)
	}
	spec := m.frameSpec()
	room := m.frame().Workspace(spec)
	scrolls := m.scrolls()
	if scrolls && room.Height > 1 {
		// Probe one row short, so the counter and the scroll position are known before the footer is sized.
		m.workspace(room.Width, room.Height-1)
		if _, total, ok := strings.Cut(m.scrollNote, "/"); ok {
			if n, _ := strconv.Atoi(total); n > room.Height {
				// The widest counter keeps the footer height the same while scrolling.
				sized := spec
				sized.Position = total + "/" + total
				room = m.frame().Workspace(sized)
			}
		}
	}
	spec.Workspace = m.workspace(room.Width, room.Height)
	if scrolls {
		spec.Position = m.scrollNote
	}
	view, targets := m.frame().Render(m.styles, spec)
	frameTargets := targets
	if m.modal != nil {
		// Nothing of the screen beneath takes a click while a question or a sheet is open; a sheet keeps the
		// answers and the help key of its footer.
		targets = nil
		if m.modal.sheet() {
			targets = answerTargets(append(m.modal.dialog.Hints(), m.helpHint()), frameTargets)
		}
	}
	if m.modal != nil && !m.modal.sheet() {
		over, ot, ok := "", []kittui.Target(nil), false
		if !m.modal.full {
			over, ot, ok = m.modal.dialog.Overlay(m.styles, view, m.width, m.height, room)
		}
		if ok {
			view, targets = over, ot
		} else {
			spec.Footer, spec.Input, spec.Position, spec.Back = m.modal.dialog.Hints(), kittui.InputNavigation, "", nil
			room = m.frame().Workspace(spec)
			var wt []kittui.Target
			spec.Workspace, wt = m.modal.dialog.View(m.styles, room.Width, room.Height)
			var ft []kittui.Target
			view, ft = m.frame().Render(m.styles, spec)
			targets = append(kittui.OffsetTargets(wt, room.X, room.Y), answerTargets(m.modal.dialog.Hints(), ft)...)
		}
	}
	if lv := m.filteringLogView(); lv != nil {
		view, targets = m.logFilterOverlay(lv, spec, view, room)
	}
	if m.helpOpen {
		if over, ot, ok := m.helpPart().Overlay(m.styles, view, m.width, m.height, room); ok {
			view, targets = over, ot
		} else {
			spec.Footer, spec.Input, spec.Position, spec.Back = m.helpPart().Hints(), m.helpPart().Input(), "", nil
			room = m.frame().Workspace(spec)
			var wt []kittui.Target
			spec.Workspace, wt = m.helpPart().View(m.styles, room.Width, room.Height)
			var ft []kittui.Target
			view, ft = m.frame().Render(m.styles, spec)
			targets = append(kittui.OffsetTargets(wt, room.X, room.Y), answerTargets(m.helpPart().Hints(), ft)...)
		}
	}
	if m.modal == nil && m.filteringLogView() == nil && !m.helpOpen {
		// The parts lie on top of the frame; the map puts elements above zones whatever their order.
		pt, parts := m.partTargets(room)
		targets, m.mouseParts = append(targets, pt...), parts
	}
	if m.navOpen() {
		view, targets = m.navOverlay(spec, view, room)
	}
	return m.paint(view, targets)
}

// filteringLogView is the log view whose period form is open, nil when none is.
func (m *Model) filteringLogView() *kittui.LogView {
	switch {
	case m.clogShown() && m.clog.view.FilterOpen():
		return m.clog.view.LogView
	case m.area == areaRuns && m.log.open && m.log.view.FilterOpen():
		return m.log.view.LogView
	}
	return nil
}

func (m *Model) resizeView() string {
	t := m.text
	lines := []string{
		m.styles.Render(kittui.StyleTitle, t.Lookup(kittui.TextResizeTitle)),
		t.Lookup(kittui.TextResizeNeed, minWidth, minHeight),
		t.Lookup(kittui.TextResizeHave, m.width, m.height),
	}
	for i, l := range lines {
		lines[i] = kittui.Clip(l, m.width)
	}
	return strings.Join(lines[:min(len(lines), m.height)], "\n")
}

// workspace draws the content of the active area in width by height cells.
func (m *Model) workspace(width, height int) string {
	m.parts = nil
	if m.modal != nil && m.modal.sheet() {
		return m.modalView(width, height)
	}
	if pane, ok := m.coverPane(width, height); ok {
		return pane
	}
	if m.area == areaSettings {
		return m.settingsView(width, height)
	}
	if m.formShown() && m.area != areaSettings {
		return m.formView(width, height)
	}
	if view, ok := m.independentView(width, height); ok {
		return view
	}
	if m.setupShown() {
		m.scrollNote = ""
		return m.setupView(width, height)
	}
	if m.area == areaContainers {
		return m.containersView(width, height)
	}
	if !m.loaded {
		return m.note(m.text.Lookup(textStacksLoading), width)
	}
	switch m.area {
	case areaDetail:
		if m.pick != nil {
			m.scrollNote = ""
			return m.pickView(width, height)
		}
		return m.detailView(width, height)
	case areaRuns:
		return m.runsView(width, height)
	case areaProposals:
		return m.proposalsView(width, height)
	}
	return m.stacksView(width, height)
}
