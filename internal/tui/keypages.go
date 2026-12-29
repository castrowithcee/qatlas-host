package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/controlview"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The pages of the key table, as page names them. An action with pages acts there only, and its key is free on
// every other page; an action without pages acts on every screen.
const (
	onDeploy        = string(areaDeployment) + "/"
	onHost          = string(areaHost) + "/"
	onPlatform      = string(areaPlatform) + "/"
	onStacks        = onDeploy + string(areaStacks)
	onDetail        = string(areaDetail)
	onChanges       = onDeploy + string(areaChanges)
	onRuns          = onDeploy + string(areaRuns)
	onContainers    = onDeploy + string(areaContainers)
	onProposals     = onDeploy + string(areaProposals)
	onCreds         = onDeploy + string(pageCreds)
	onWindow        = onDeploy + string(pageWindow)
	onNotify        = onDeploy + string(pageNotify)
	onLimits        = onDeploy + string(pageLimits)
	onHostNotify    = onPlatform + string(pageHostNotify)
	onStorage       = onPlatform + string(pageStorage)
	onProfiles      = onHost + string(pageProfiles)
	onUsers         = onHost + string(pageUsers)
	onGroups        = onHost + string(pageGroups)
	onJournal       = onHost + string(pageChanges)
	onHostProposals = onHost + string(pageProposals)
	onHostLog       = onHost + string(pageLog)
	onInbox         = string(areaOverview) + "/" + string(areaProposals)
	onStations      = onHost + string(pageStations)
	onUpdates       = onHost + string(pageUpdates)
	onServices      = onHost + string(pageServices)
	onFolders       = onHost + string(pageFolders)
	onAnomalies     = string(areaSecurity) + "/" + string(secAnomalies)
	onSetup         = string(areaSecurity) + "/" + string(secSetup)
	onUsage         = string(areaMonitoring) + "/" + string(pageUsage)
	onLogs          = string(areaMonitoring) + "/" + string(pageLogs)
	onResources     = string(areaMonitoring) + "/" + string(pageResources)
	onBackups       = string(areaBackups) + "/" + string(bkTargets)
	onBackupRegular = string(areaBackups) + "/" + string(bkRegular)
	onWhole         = string(areaBackups) + "/" + string(bkWhole)
	onControl       = string(areaControl) + "/" + string(areaControl)
	onAssess        = string(areaSecurity) + "/" + string(secAssess)
	onFirewall      = string(areaSecurity) + "/" + string(secFirewall)
	onSettings      = "window/settings"
)

// actionPages are the pages of the actions of qhost that do not act on every screen. The moves, the answers of a
// question and the standard actions of the kit stay without pages.
var actionPages = map[kittui.ActionID][]string{
	tuiparts.ActRemoveAll: {tuiparts.MessagesPage},
	actUpdate:             {onStacks, onDetail, onControl},
	actCheck:              {onStacks, onDetail},
	actDeploy:             {onStacks, onControl},
	actPause:              {onStacks},
	actUnpause:            {onStacks},
	actPin:                {onStacks},
	actUnpin:              {onStacks},
	actResume:             {onStacks},
	actCheckAll:           {onStacks},
	// Stacks starts, stops and restarts the containers of a stack, Containers those of the marked container.
	actStackStart:   {onStacks, onContainers},
	actStackStop:    {onStacks, onContainers},
	actStackRestart: {onStacks, onContainers, onControl},
	actSetupDeploy:  {onStacks, onChanges, onDetail, onRuns, onContainers, onProposals},
	actCancelRun:    {onStacks, onDetail, onRuns},
	actStackRemove:  {onStacks, onDetail},
	actFiles:        {onStacks, onDetail},
	actFetch:        {onStacks, onProfiles},
	actRemote:       {onStacks},
	actFollow:       {onStacks},
	actFollowHost:   {onNotify},
	actMerge:        {onStacks},
	actRekey:        {onStacks},
	actSecure:       {onStacks},
	actChanges:      {onStacks, onChanges},
	actCommit:       {onStacks, onChanges},
	actTickReady:    {onChanges},
	actHistory:      {onStacks},
	actHeld:         {onStacks},
	actAdmit:        {onStacks},
	actAdmitAll:     {onStacks},
	actShowCommit:   {onStacks},
	actAbort:        {onStacks},
	actTakeMine:     {onStacks},
	actTakeTheirs:   {onStacks},
	actCommitMerge:  {onStacks},
	// The container log opens from Containers and the stack detail, the service log from Runs.
	actContainerLogs:  {onContainers, onDetail},
	actStatsPeriod:    {onContainers, onDetail, onUsage},
	actSaveLog:        {onRuns, onContainers, onDetail, onHostLog},
	actServiceLog:     {onRuns},
	actLogLevel:       {onRuns},
	actDiagnose:       {onRuns},
	actRollback:       {onDetail, onRuns},
	actStackDetail:    {onContainers, onRuns},
	actRestore:        {onDetail},
	actVault:          {onHostNotify},
	actNotesCollapse:  {onDetail},
	actNotesExpand:    {onDetail},
	actHookAdd:        {onDetail},
	actHookRemove:     {onDetail},
	actGrantAdd:       {onDetail},
	actGrantRemove:    {onDetail},
	actNetJoin:        {onDetail},
	actNetLeave:       {onDetail},
	actNetAdopt:       {onDetail},
	actMoveCheck:      {onDetail},
	actAdoptMulti:     {onContainers},
	actAdoptAll:       {onContainers},
	actAdoptRun:       {onContainers},
	actStackExport:    {onDetail},
	actStackImport:    {onStacks},
	actPromote:        {onDetail},
	actMajor:          {onDetail},
	actDataDirs:       {onDetail},
	actOpenPort:       {onDetail},
	actRemoveSettings: {onDetail},
	actBackup:         {onDetail},
	actCompose:        {onDetail},
	actCheckForm:      {onDetail},
	actCheckProbe:     {onDetail},
	actMoveUp:         {onDetail},
	actMoveDown:       {onDetail},
	actACL:            {onFolders},
	actApprove:        {onProposals, onHostProposals, onInbox, onAnomalies},
	actHostReboot:     {onUpdates},
	actRebootList:     {onUpdates},
	actReject:         {onProposals, onHostProposals, onInbox},
	// Pairing acts on Host > Control stations only.
	actPair: {onStations}, actStationRekey: {onStations}, actStationAccess: {onStations},
	// The pages that choose an instance ask for it before a test as well.
	actInstance: {onCreds, onWindow, onNotify, onLimits, onHostLog},
	actTest:     {onCreds, onWindow, onNotify, onHostNotify},
	// Cleaning up acts on the Storage page only.
	actStorageClean: {onStorage},
	// The actions of the profile source act on the Profiles page only.
	actProfileSource: {onProfiles}, actProfileSourceRemove: {onProfiles}, actProfileTake: {onProfiles},
	actProfileCompare: {onProfiles}, actProfileExport: {onProfiles},
	// The service actions act on Host > Services only.
	actServiceStart: {onServices}, actServiceStop: {onServices}, actServiceRestart: {onServices},
	actServiceEnable: {onServices}, actServiceDisable: {onServices},
	// The update actions act on Host > Updates only.
	actUpdatesRefresh: {onUpdates}, actUpdatesInstall: {onUpdates}, actUpdatesSecurity: {onUpdates},
	// Marking an origin as known acts on Security > Unusual activity only.
	actKnown: {onAnomalies}, actClear: {onAnomalies}, actProgramCheck: {onAnomalies}, actFileCheck: {onAnomalies},
	// Lifting a ban acts on Security > Firewall only, and the way from the number of bans on Security > Assessment.
	actUnban: {onFirewall}, actShowBans: {onAssess},
	// Closing SSH to the VPN and opening it again act on Security > SSH only.
	actSSHVPN: {onSSH},
	// Leaving a step acts on the first setup and on the restore of a whole host.
	actSkip: {onSetup, onWhole}, actFsFile: {onSetup}, actFsProfile: {onSetup},
	// The pages of entries act in the full view of Monitoring > Logs only.
	actLogsNext: {onLogs}, actLogsPrev: {onLogs},
	// Checking a backup target, reading its snapshots and showing its key act on the Backups area only.
	actBackupCheck: {onBackups}, actBackupSnapshots: {onBackups}, actBackupShowKey: {onBackups}, actBackupKeepKeys: {onBackups},
	// Switching the regular backup on and off and running it act on its page only.
	actBackupOn: {onBackupRegular}, actBackupOff: {onBackupRegular}, actBackupNow: {onBackupRegular}, actBackupAdopt: {onBackupRegular},
	actBackupBrowse: {onBackupRegular}, actBackupRestore: {onBackupRegular}, actBackupRestoreStack: {onBackupRegular}, actBackupCompare: {onBackupRegular}, actBackupExport: {onBackupRegular}, actBackupImport: {onBackupRegular},
	// Going on and doing a step again act on the restore of a whole host only.
	actGuideNext: {onWhole}, actGuideAgain: {onWhole},
	// The recipe actions act on Software only.
	actRecipeInstall: {onSoftware, onAnomalies}, actRecipeTakeOver: {onSoftware}, actRecipeCorrect: {onSoftware},
	// The fix and accept actions act on Security > Assessment only.
	actAssessFix: {onAssess}, actAssessAccept: {onAssess},
	// Joining a hub, taking an answer, adding a device, taking a WireGuard over and removing a member act on Network > VPN only.
	actVPNJoin: {onVPN}, actVPNAccept: {onVPN}, actVPNMemberRemove: {onVPN}, actVPNDevice: {onVPN}, actVPNTakeOver: {onVPN},
	// Moving the hub away, importing a package and checking the DNS name of the hub act on Network > VPN only.
	actVPNMove: {onVPN}, actVPNImport: {onVPN}, actVPNDNS: {onVPN},
	// The keys of the log view and of the text view act on the pages that can show one, so that t is free for a test.
	kittui.ActionLogFollow: logPages, kittui.ActionLogTimestamps: logPages, kittui.ActionLogFilter: logPages,
	kittui.ActionTextNumbers: textPages, kittui.ActionTextReveal: textPages,
	kittui.ActionLogNextMatch: viewPages, kittui.ActionLogPrevMatch: viewPages, kittui.ActionLogWrap: viewPages,
}

// logPages show a log view: the log of a container, a stack, a run or the service, and the progress of an update
// or of the commit of several stacks.
// textPages show a text view: a file of the file browser or the changes of a file.
var (
	logPages  = []string{onStacks, onChanges, onDetail, onRuns, onContainers}
	textPages = []string{onStacks, onChanges, onDetail, onFolders, onBackupRegular}
	viewPages = []string{onStacks, onChanges, onDetail, onRuns, onContainers, onFolders, onBackupRegular}
)

// withPages ties the actions of table to their pages.
func withPages(table []kittui.Action) []kittui.Action {
	for i, a := range table {
		table[i].Pages = actionPages[a.ID]
		if _, own := controlview.Notes[a.ID]; own {
			table[i].Pages = []string{onControl}
		}
	}
	return table
}

// newKeymaps builds the one key table, . Keys act through
// the view of a page (pageKeys); texts, help and the command line only name actions, which the kit lets them do
// for every page.
func newKeymaps(charset kittui.CharsetMode) (*kittui.Keymap, error) {
	return tuiparts.NewKeymap(keyTable(), charset)
}

// page is the page of the key table the screen belongs to: the area of the sidebar and its page, or the
// stack detail alone.
func (m *Model) page() string {
	if m.area == areaDetail {
		return string(m.area)
	}
	return string(m.tabArea()) + "/" + string(m.activeTab())
}

// pageKeys is the view of the key table the screen reads its keys from.
func (m *Model) pageKeys() *kittui.Keymap {
	if m.msgs.window != nil {
		return m.keys.Page(tuiparts.MessagesPage)
	}
	if m.set.pane.open {
		return m.keys.Page(onSettings)
	}
	return m.keys.Page(m.page())
}

// frame draws the screen with the keys of its page.
func (m *Model) frame() *kittui.Frame { return kittui.NewFrame(m.pageKeys(), m.text) }
