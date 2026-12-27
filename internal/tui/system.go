package tui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// areaSystem holds the users, groups, files and folder permissions of the host. It reads them from the account files
// and the file system of the host, not over a service, so it works while the deploy service is not set up.
const areaSystem kittui.AreaID = "system"

// systemPage is one page of the System area, shown under its sub-tab.
type systemPage string

const (
	pageUsers     systemPage = "users"
	pageGroups    systemPage = "groups"
	pageFolders   systemPage = "folders"
	pageProposals systemPage = "proposals"
	pageChanges   systemPage = "changes"
	pageLog       systemPage = "log"
	pageUpdates   systemPage = "updates"
	pageStations  systemPage = "stations"
	pageServices  systemPage = "services"
	pageLogs      systemPage = "logs"
)

type systemEntry struct {
	page  systemPage
	title kittui.TextID
}

// systemPages are the pages in the order of the sub-tabs, with the text of their title.
var systemPages = []systemEntry{
	{pageUsers, textPageUsers},
	{pageGroups, textPageGroups},
	{pageFolders, textPageFolders},
	{pageProposals, textPageProposals},
	{pageChanges, textPageChanges},
	{pageLog, textPageLog},
	{pageUpdates, textPageUpdates},
	{pageStations, textPageStations},
	{pageServices, textPageServices},
	{pageUsage, textPageUsage},
	{pageLogs, textPageLogs},
	{pageResources, textPageResources},
}

// systemTabs are the sub-tabs of the System screen: those of the area Host, or with monitor those of Monitoring.
func systemTabs(monitor bool) []kittui.Tab {
	var tabs []kittui.Tab
	for _, p := range systemPages {
		if slices.Contains(monitorPages, p.page) == monitor {
			tabs = append(tabs, kittui.Tab{ID: kittui.TabID(p.page), Title: p.title})
		}
	}
	return tabs
}

// groupRegular is the group key of the regular accounts and groups. System accounts and groups carry no key: the
// list puts that group last, under the title of ListSpec.NoGroup.
const groupRegular = "regular"

// systemState is what the System area holds. page is the sub-tab shown; it stays while the area is left. gen
// separates the answer of a read that was overtaken from the current one.
type systemState struct {
	page            systemPage
	gen             int
	loading, loaded bool
	err             error
	// proc is the process file system read for the processes of a user; empty is /proc, tests set their own.
	proc      string
	users     []hostadmin.User
	groups    []hostadmin.Group
	userList  *kittui.List
	groupList *kittui.List
	userByID  map[kittui.ItemID]hostadmin.User
	// busy is set while a change runs in the background after sudo took the password on the terminal.
	busy bool
	// changes is the choice of a change for the user changeFor, nil while none is open.
	changes   *kittui.List
	changeFor hostadmin.User
	// fold is the folders page, jrnl the changes page and hlog the log page.
	fold folderPage
	jrnl journalPage
	hlog hostLogPage
	// prop is the proposals page, svc the services page.
	prop hostProposalPage
	svc  servicePage
	// upd is the updates page.
	upd updatesPage
	// stn is the control stations page.
	stn stationPage
	// use is the page Usage of Monitoring, logs the page Logs.
	use  usagePage
	logs logsPage
	// res is the page Alerts of Monitoring.
	res resourcePage
}

// systemMsg carries a read of the account files.
type systemMsg struct {
	gen    int
	users  []hostadmin.User
	groups []hostadmin.Group
	err    error
}

func newSystem(keys *kittui.Keymap, text kittui.Translator) (*systemState, error) {
	s := &systemState{page: pageUsers, userByID: map[kittui.ItemID]hostadmin.User{}}
	var err error
	s.userList, err = kittui.NewList(kittui.ListSpec{Menu: true, Columns: []kittui.Column{
		{Title: textColName}, {Title: textColUID}, {Title: textColAdmin}, {Title: textColDocker},
		{Title: textColLogin}, {Title: textColGroups, Flex: true, Optional: true}},
		Keys: listKeys(), Search: kittui.SearchByKey, Empty: textUsersEmpty, NoGroup: textGroupSystemUsers}, keys.Page(onUsers), text)
	if err != nil {
		return nil, err
	}
	s.groupList, err = kittui.NewList(kittui.ListSpec{Menu: true, Columns: []kittui.Column{
		{Title: textColName}, {Title: textColGID}, {Title: textColMembers, Flex: true}},
		Keys: listKeys(), Search: kittui.SearchByKey, Empty: textGroupsEmpty, NoGroup: textGroupSystemGroups}, keys.Page(onGroups), text)
	if err != nil {
		return nil, err
	}
	for _, l := range []*kittui.List{s.userList, s.groupList} {
		l.SetFocused(true)
		l.SetGrouped(true)
	}
	s.jrnl.byID = map[kittui.ItemID]journalEntry{}
	if s.jrnl.list, err = newJournalList(keys.Page(onJournal), text); err != nil {
		return nil, err
	}
	if s.hlog.list, err = newHostLogList(keys.Page(onHostLog), text); err != nil {
		return nil, err
	}
	if s.hlog.dlist, err = newDeployLogList(keys.Page(onHostLog), text); err != nil {
		return nil, err
	}
	if s.stn.list, err = newStationList(keys.Page(onStations), text); err != nil {
		return nil, err
	}
	if s.svc.list, err = newServiceList(keys.Page(onServices), text); err != nil {
		return nil, err
	}
	s.svc.byID = map[kittui.ItemID]hostservices.Service{}
	s.prop.tones, s.prop.byID = map[string]kittui.TextStyle{}, map[kittui.ItemID]control.ProposalInfo{}
	if s.prop.list, err = newHostProposalList(keys, text, s.prop.tones); err != nil {
		return nil, err
	}
	s.upd.tones = map[string]kittui.TextStyle{}
	if s.upd.list, err = newUpdatesList(keys.Page(onUpdates), text, s.upd.tones); err != nil {
		return nil, err
	}
	return s, nil
}

// activeList is the list the System area shows: the choice of a change while it is open, else the list of the
// page; nil on the folders page, which has none, and on the pages that read their list before it exists.
func (s *systemState) activeList() *kittui.List {
	switch {
	case s.page == pageUsage:
		return nil
	case s.changes != nil:
		return s.changes
	case s.page == pageGroups:
		return s.groupList
	case s.page == pageFolders:
		return nil
	}
	if l, ok := s.readList(); ok {
		return l
	}
	return s.userList
}

// accountsReader is what the area reads: the real account files, privileged for root, unless a test set others.
func (m *Model) accountsReader() *hostadmin.Host {
	if m.accounts != nil {
		return m.accounts
	}
	return hostadmin.NewHost(m.euid() == 0)
}

// defaultHostRegistry is the registry a model describes the changes with; tests replace it.
var defaultHostRegistry = hostchange.Default

// hostRegistry describes the changes; only the preview of the firewall actions reads which firewall leads the host.
func (m *Model) hostRegistry() *hostchange.Registry {
	if m.hostReg == nil {
		m.hostReg = defaultHostRegistry()
	}
	return m.hostReg
}

// loadSystem reads the users and the groups unless a read is under way; force reads also what was read before,
// and the folder shown on the folders page.
func (m *Model) loadSystem(force bool) tea.Cmd {
	s := m.sys
	var folder tea.Cmd
	if force {
		folder = m.rereadFolder()
	}
	if s.loading || s.loaded && !force {
		return folder
	}
	s.loading = true
	s.gen++
	gen, h := s.gen, m.accountsReader()
	return tea.Batch(func() tea.Msg {
		users, err := h.Users()
		if err != nil {
			return systemMsg{gen: gen, err: err}
		}
		groups, err := h.Groups()
		return systemMsg{gen: gen, users: users, groups: groups, err: err}
	}, folder)
}

// applySystem takes a read. A failed read keeps what was read before.
func (m *Model) applySystem(msg systemMsg) {
	s := m.sys
	if msg.gen != s.gen {
		return
	}
	s.loading, s.err = false, msg.err
	if msg.err != nil {
		return
	}
	s.loaded, s.users, s.groups = true, msg.users, msg.groups
	m.fillSystem()
}

// fillSystem sets the rows of both lists from what was read last.
func (m *Model) fillSystem() {
	s, t := m.sys, m.text
	clear(s.userByID)
	users := make([]kittui.ListItem, 0, len(s.users))
	for _, u := range s.users {
		id := kittui.ItemID(u.Name)
		s.userByID[id] = u
		users = append(users, kittui.ListItem{ID: id, Group: accountGroup(u.System), Cells: []string{
			u.Name, strconv.Itoa(u.UID), m.adminText(u), yesNo(t, u.Docker), m.loginText(u),
			strings.Join(furtherGroupsOf(u), ","),
		}})
	}
	groups := make([]kittui.ListItem, 0, len(s.groups))
	for _, g := range s.groups {
		groups = append(groups, kittui.ListItem{ID: kittui.ItemID(g.Name), Group: accountGroup(g.System), Cells: []string{
			g.Name, strconv.Itoa(g.GID), strings.Join(g.Members, ","),
		}})
	}
	for _, step := range []func() error{
		func() error { return s.userList.SetItems(users) },
		func() error {
			return s.userList.SetGroups([]kittui.ListGroup{{Key: groupRegular, Title: t.Lookup(textGroupRegularUsers)}})
		},
		func() error { return s.groupList.SetItems(groups) },
		func() error {
			return s.groupList.SetGroups([]kittui.ListGroup{{Key: groupRegular, Title: t.Lookup(textGroupRegularGroups)}})
		},
	} {
		if err := step(); err != nil {
			m.fail(err.Error())
			return
		}
	}
}

// selectedUser is the user under the cursor of the users page.
func (m *Model) selectedUser() (hostadmin.User, bool) {
	id, ok := m.sys.userList.Selected()
	u, found := m.sys.userByID[id]
	return u, ok && found
}

// findUser is the user of the last read with the name.
func (m *Model) findUser(name string) (hostadmin.User, bool) {
	for _, u := range m.sys.users {
		if u.Name == name {
			return u, true
		}
	}
	return hostadmin.User{}, false
}

// selectSystemTab shows the page of a sub-tab and gives the focus to the sub-tab line.
func (m *Model) selectSystemTab(id kittui.TabID) tea.Cmd {
	page := systemPage(id)
	if !slices.ContainsFunc(systemPages, func(e systemEntry) bool { return e.page == page }) {
		return nil
	}
	return m.leaveForm(func() tea.Cmd {
		m.dropForm()
		m.setZone(kittui.ZoneSubtabs)
		m.sys.page, m.sys.changes = page, nil
		return m.showSystemPage()
	})
}

// systemInput is the input focus of the System area.
func (m *Model) systemInput() kittui.InputFocus {
	if f := m.set.form; f != nil {
		return f.input()
	}
	if f := m.focus(); f == kittui.ZoneTabs || f == kittui.ZoneSubtabs {
		return kittui.InputNavigation
	}
	if l := m.sys.activeList(); l != nil {
		return l.Input()
	}
	if m.sys.page == pageUsage {
		return kittui.InputNavigation
	}
	return m.foldersInput()
}

// systemView draws the System area in width by height cells.
func (m *Model) systemView(width, height int) string {
	s := m.sys
	if s.page == pageUsage {
		return m.usageView(width, height) // it reads no account files
	}
	if !s.loaded {
		var lines []string
		if s.err != nil {
			lines = m.cardsAbove(nil, []tuiparts.Card{m.failedCard("users.failed", m.text.Lookup(textCardUsersFailed), s.err.Error(), false)}, nil, width, height)
		} else {
			lines = []string{m.line(detailIndent, kittui.StyleHint, m.text.Lookup(textSystemLoading), width)}
		}
		return strings.Join(lines[:min(len(lines), height)], "\n")
	}
	if s.changes != nil {
		head := m.line(detailMargin, kittui.StyleActive, m.text.Lookup(textTitleChangeUser, s.changeFor.Name), width) + "\n\n"
		return head + m.listView(s.changes, width, max(height-2, 1), 2)
	}
	if view, ok := m.pageView(width, height); ok {
		return view
	}
	var detail []string
	if u, ok := m.selectedUser(); ok {
		if room := height - minListRows; room >= 3 {
			detail = m.framed(u.Name, "", width, room, func(w int) []string { return m.userDetailLines(u, w) })
		}
	}
	view := m.listView(s.userList, width, height-len(detail), 0)
	return strings.Join(append([]string{view}, detail...), "\n")
}

// pageView draws the page shown when it is not the users page; ok is false for the users page.
func (m *Model) pageView(width, height int) (string, bool) {
	switch m.sys.page {
	case pageGroups:
		return m.listView(m.sys.groupList, width, height, 0), true
	case pageFolders:
		return m.foldersView(width, height), true
	case pageChanges:
		return m.changesView(width, height), true
	case pageLog:
		return m.hostLogView(width, height), true
	case pageProposals:
		return m.hostProposalsView(width, height), true
	case pageUpdates:
		return m.updatesView(width, height), true
	case pageStations:
		return m.stationsView(width, height), true
	case pageServices:
		return m.servicesView(width, height), true
	case pageLogs:
		return m.logsView(width, height), true
	case pageResources:
		return m.resourcesView(width, height), true
	}
	return "", false
}
