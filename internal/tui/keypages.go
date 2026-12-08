package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The pages of the key table, as page names them. An action with pages acts there only, and its key is free on
// every other page; an action without pages acts on every screen.
const (
	onStacks        = string(areaStacks)
	onDetail        = string(areaDetail)
	onRuns          = string(areaRuns)
	onContainers    = string(areaContainers)
	onProposals     = string(areaProposals)
	onCreds         = string(areaSettings) + "/" + string(pageCreds)
	onWindow        = string(areaSettings) + "/" + string(pageWindow)
	onNotify        = string(areaSettings) + "/" + string(pageNotify)
	onHostNotify    = string(areaSettings) + "/" + string(pageHostNotify)
	onStorage       = string(areaSettings) + "/" + string(pageStorage)
	onUsers         = string(areaSystem) + "/" + string(pageUsers)
	onGroups        = string(areaSystem) + "/" + string(pageGroups)
	onJournal       = string(areaSystem) + "/" + string(pageChanges)
	onHostProposals = string(areaSystem) + "/" + string(pageProposals)
	onHostLog       = string(areaSystem) + "/" + string(pageLog)
	onStations      = string(areaSystem) + "/" + string(pageStations)
	onUpdates       = string(areaSystem) + "/" + string(pageUpdates)
	onServices      = string(areaSystem) + "/" + string(pageServices)
	onFolders       = string(areaSystem) + "/" + string(pageFolders)
)

// actionPages are the pages of the actions of qhost that do not act on every screen. The moves, the answers of a
// question and the standard actions of the kit stay without pages.
var actionPages = map[kittui.ActionID][]string{
	actUpdate:   {onStacks, onDetail},
	actCheck:    {onStacks, onDetail},
	actDeploy:   {onStacks},
	actPause:    {onStacks},
	actUnpause:  {onStacks},
	actPin:      {onStacks},
	actUnpin:    {onStacks},
	actResume:   {onStacks},
	actCheckAll: {onStacks},
	// Stacks starts, stops and restarts the containers of a stack, Containers those of the marked container.
	actStackStart:   {onStacks, onContainers},
	actStackStop:    {onStacks, onContainers},
	actStackRestart: {onStacks, onContainers},
	actSetupDeploy:  {onStacks, onDetail, onRuns, onContainers, onProposals},
	actCancelRun:    {onStacks, onDetail, onRuns},
	actFiles:        {onStacks, onDetail},
	actFetch:        {onStacks},
	actRemote:       {onStacks},
	actFollow:       {onStacks},
	actFollowHost:   {onNotify},
	actMerge:        {onStacks},
	actRekey:        {onStacks},
	actSecure:       {onStacks},
	actChanges:      {onStacks},
	actCommit:       {onStacks},
	actHistory:      {onStacks},
	actShowCommit:   {onStacks},
	actAbort:        {onStacks},
	actTakeMine:     {onStacks},
	actTakeTheirs:   {onStacks},
	actCommitMerge:  {onStacks},
	// The container log opens from Containers and the stack detail, the service log from Runs.
	actContainerLogs:  {onContainers, onDetail},
	actSaveLog:        {onRuns, onContainers, onDetail, onHostLog},
	actServiceLog:     {onRuns},
	actLogLevel:       {onRuns},
	actDiagnose:       {onRuns},
	actRollback:       {onDetail, onRuns},
	actStackDetail:    {onContainers, onRuns},
	actRestore:        {onDetail},
	actVault:          {onHostNotify},
	actHookAdd:        {onDetail},
	actHookRemove:     {onDetail},
	actGrantAdd:       {onDetail},
	actGrantRemove:    {onDetail},
	actNetJoin:        {onDetail},
	actNetLeave:       {onDetail},
	actNetAdopt:       {onDetail},
	actPromote:        {onDetail},
	actMajor:          {onDetail},
	actDataDirs:       {onDetail},
	actRemoveSettings: {onDetail},
	actBackup:         {onDetail},
	actCompose:        {onDetail},
	actCheckForm:      {onDetail},
	actCheckProbe:     {onDetail},
	actMoveUp:         {onDetail},
	actMoveDown:       {onDetail},
	actACL:            {onFolders},
	actApprove:        {onProposals, onHostProposals},
	actHostReboot:     {onUpdates},
	actReject:         {onProposals, onHostProposals},
	// Pairing acts on System > Control stations only.
	actPair: {onStations},
	// The pages that choose an instance ask for it before a test as well.
	actInstance: {onCreds, onWindow, onNotify, onHostLog},
	actTest:     {onCreds, onWindow, onNotify, onHostNotify},
	// Cleaning up acts on the Storage page only.
	actStorageClean: {onStorage},
	// The service actions act on System > Services only.
	actServiceStart: {onServices}, actServiceStop: {onServices}, actServiceRestart: {onServices},
	actServiceEnable: {onServices}, actServiceDisable: {onServices},
	// The update actions act on System > Updates only.
	actUpdatesRefresh: {onUpdates}, actUpdatesInstall: {onUpdates}, actUpdatesSecurity: {onUpdates},
}

// withPages ties the actions of table to their pages.
func withPages(table []kittui.Action) []kittui.Action {
	for i, a := range table {
		table[i].Pages = actionPages[a.ID]
	}
	return table
}

// newKeymaps builds the one key table, with the digit keys for the given number of shown areas. Keys act through
// the view of a page (pageKeys); texts, help and the command line only name actions, which the kit lets them do
// for every page.
func newKeymaps(charset kittui.CharsetMode, areas int) (*kittui.Keymap, error) {
	return kittui.NewKeymap(keyTable(areas), charset)
}

// page is the page of the key table the screen belongs to: its area, and in Settings and System the page of the
// tab.
func (m *Model) page() string {
	if m.area == areaSettings || m.area == areaSystem {
		return string(m.area) + "/" + string(m.activeTab())
	}
	return string(m.area)
}

// pageKeys is the view of the key table the screen reads its keys from.
func (m *Model) pageKeys() *kittui.Keymap { return m.keys.Page(m.page()) }

// frame draws the screen with the keys of its page.
func (m *Model) frame() *kittui.Frame { return kittui.NewFrame(m.pageKeys(), m.text) }
