package tui

import (
	"maps"
	"sync"

	"github.com/castrowithcee/qatlas-host/internal/controlview"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The texts of the interface. Command names and the terms stack, deploy, update, pin and rollback stay
// English in every language.
const (
	textAreaStacks   kittui.TextID = "area.stacks"
	textAreaRuns     kittui.TextID = "area.runs"
	textAreaHost     kittui.TextID = "area.host"
	textAreaPlatform               = tuiparts.TextAreaPlatform

	textKeyZone                   = tuiparts.TextKeyZone
	textKeyPrevArea kittui.TextID = "key.prevarea"
	textKeyNextArea kittui.TextID = "key.nextarea"
	textKeyDetails                = tuiparts.TextKeyDetails
	textFilterKeep                = tuiparts.TextFilterKeep
	textFilterClear               = tuiparts.TextFilterClear

	textColStack     kittui.TextID = "col.stack"
	textColCurrent   kittui.TextID = "col.current"
	textColAvailable kittui.TextID = "col.available"
	textColMode      kittui.TextID = "col.mode"
	textColState     kittui.TextID = "col.state"
	textColLastRun   kittui.TextID = "col.lastrun"
	textColFindings  kittui.TextID = "col.findings"

	textModeAutomatic kittui.TextID = "mode.automatic"
	textModeManual    kittui.TextID = "mode.manual"
	textModeNone      kittui.TextID = "mode.none"

	textStateRunning                     = tuiparts.TextStateRunning
	textStateRollbackPause kittui.TextID = "state.rollbackpause"
	textStateUnreadable    kittui.TextID = "state.unreadable"
	textStateRemoved                     = tuiparts.TextStateRemoved
	textStateStopped                     = tuiparts.TextStateStopped
	textStatePaused                      = tuiparts.TextStatePaused
	textStatePinned        kittui.TextID = "state.pinned"
	textStateCtrFailed     kittui.TextID = "state.containerfailed"
	textStateFailed        kittui.TextID = "state.failed"
	textStatePending                     = tuiparts.TextStatePending
	textStateDeployed      kittui.TextID = "state.deployed"
	textStateNotDeployed                 = tuiparts.TextStateNotDeployed
	textStateNeedsDirs     kittui.TextID = "state.needsdirs"

	textResultSucceeded      kittui.TextID = "result.succeeded"
	textResultFailed         kittui.TextID = "result.failed"
	textResultRolledBack     kittui.TextID = "result.rolledback"
	textResultRollbackFailed kittui.TextID = "result.rollbackfailed"

	textAvailNotChecked    kittui.TextID = "avail.notchecked"
	textAvailUpToDate      kittui.TextID = "avail.uptodate"
	textAvailMajor         kittui.TextID = "avail.major"
	textAvailError         kittui.TextID = "avail.error"
	textAvailNotComparable kittui.TextID = "avail.notcomparable"

	textFindingsNone         kittui.TextID = "findings.none"
	textFindingsErrorsOne    kittui.TextID = "findings.errors.one"
	textFindingsErrorsMany   kittui.TextID = "findings.errors.many"
	textFindingsWarningsOne  kittui.TextID = "findings.warnings.one"
	textFindingsWarningsMany kittui.TextID = "findings.warnings.many"
	textFindingsNotUpdated   kittui.TextID = "findings.notupdated"
	textFindingsPatches      kittui.TextID = "findings.patches"

	textStateRollbackPauseS kittui.TextID = "state.rollbackpause.short"
	textStatePendingS       kittui.TextID = "state.pending.short"
	textStateCtrFailedS     kittui.TextID = "state.containerfailed.short"
	textStateRepairHalted   kittui.TextID = "state.repairhalted"
	textStateRepairHaltedS  kittui.TextID = "state.repairhalted.short"
	textStateNotDeployedS   kittui.TextID = "state.notdeployed.short"
	textAvailErrorS         kittui.TextID = "avail.error.short"
	textStateUnreadableS    kittui.TextID = "state.unreadable.short"
	textStateNeedsDirsS     kittui.TextID = "state.needsdirs.short"
	textStateFailedS        kittui.TextID = "state.failed.short"
	textAvailNotComparableS kittui.TextID = "avail.notcomparable.short"

	textHeaderWindowOpen   kittui.TextID = "header.windowopen"
	textHeaderWindowShut   kittui.TextID = "header.windowshut"
	textHeaderWindowOpenS  kittui.TextID = "header.windowopen.short"
	textHeaderWindowShutS  kittui.TextID = "header.windowshut.short"
	textHeaderMaintenance  kittui.TextID = "header.maintenance"
	textHeaderMaintenanceS kittui.TextID = "header.maintenance.short"
	textHeaderPollFailed   kittui.TextID = "header.pollfailed"
	textHeaderPollFailedS  kittui.TextID = "header.pollfailed.short"
	textStacksLoading      kittui.TextID = "stacks.loading"
	textStacksEmpty        kittui.TextID = "stacks.empty"
	textDetailNone         kittui.TextID = "detail.none"
	textErrNotRunning      kittui.TextID = "error.notrunning"
	textErrNoAccess        kittui.TextID = "error.noaccess"
	textErrNotRoot         kittui.TextID = "error.notroot"
	textErrReserved        kittui.TextID = "error.reserved"
	textErrService         kittui.TextID = "error.service"
	textErrChannel         kittui.TextID = "error.channel"
	textErrUnshownStacks   kittui.TextID = "error.unshownstacks"
	textNoValue                          = tuiparts.TextNoValue

	textKeyStackOnly     kittui.TextID = "key.stackonly"
	textKeyAllStacks     kittui.TextID = "key.allstacks"
	textKeyLog           kittui.TextID = "key.log"
	textColRun           kittui.TextID = "col.run"
	textColStarted       kittui.TextID = "col.started"
	textColResult        kittui.TextID = "col.result"
	textColTrigger       kittui.TextID = "col.trigger"
	textColDuration      kittui.TextID = "col.duration"
	textColTag           kittui.TextID = "col.tag"
	textRunsEmpty        kittui.TextID = "runs.empty"
	textRunsOnly         kittui.TextID = "runs.only"
	textRunsNoStack      kittui.TextID = "runs.nostack"
	textLogLoading       kittui.TextID = "log.loading"
	textDetailVersions   kittui.TextID = "detail.versions"
	textDetailChangelog  kittui.TextID = "detail.changelog"
	textDetailBackups    kittui.TextID = "detail.backups"
	textDetailRuns       kittui.TextID = "detail.runs"
	textDetailLoading    kittui.TextID = "detail.loading"
	textDetailNoImages   kittui.TextID = "detail.noimages"
	textItemUpdate       kittui.TextID = "item.update"
	textItemMajor        kittui.TextID = "item.major"
	textItemNext         kittui.TextID = "item.next"
	textChangelogNever   kittui.TextID = "changelog.never"
	textChangelogNone    kittui.TextID = "changelog.none"
	textChangelogNoNotes kittui.TextID = "changelog.nonotes"
	textChangelogSource  kittui.TextID = "changelog.source"
	textChangelogLink    kittui.TextID = "changelog.link"
	textChangelogOmitted kittui.TextID = "changelog.omitted"
	textBackupsNone      kittui.TextID = "backups.none"
	textBackupIncomplete kittui.TextID = "backups.incomplete"
	textKeyTick                        = tuiparts.TextKeyTick
	textKeyUpdate        kittui.TextID = "key.update"
	textKeyDeploy        kittui.TextID = "key.deploy"
	textKeyPause         kittui.TextID = "key.pause"
	textKeyUnpause       kittui.TextID = "key.unpause"
	textKeyPin           kittui.TextID = "key.pin"
	textKeyUnpin         kittui.TextID = "key.unpin"
	textKeyResume        kittui.TextID = "key.resume"
	textKeyCheck         kittui.TextID = "key.check"
	textKeyCheckAll      kittui.TextID = "key.checkall"
	textKeyStart         kittui.TextID = "key.stackstart"
	textKeyStop          kittui.TextID = "key.stackstop"
	textKeyRestart       kittui.TextID = "key.stackrestart"

	textAnswerYes                  = tuiparts.TextAnswerYes
	textAnswerCancel               = tuiparts.TextAnswerCancel
	textAnswerClose                = tuiparts.TextAnswerClose
	textAnswerLog    kittui.TextID = "answer.log"

	textAskDeploy   kittui.TextID = "ask.deploy"
	textAskUpdate   kittui.TextID = "ask.update"
	textAskPause    kittui.TextID = "ask.pause"
	textAskUnpause  kittui.TextID = "ask.unpause"
	textAskPin      kittui.TextID = "ask.pin"
	textAskUnpin    kittui.TextID = "ask.unpin"
	textAskResume   kittui.TextID = "ask.resume"
	textAskCheck    kittui.TextID = "ask.check"
	textAskStart    kittui.TextID = "ask.stackstart"
	textAskStop     kittui.TextID = "ask.stackstop"
	textAskRestart  kittui.TextID = "ask.stackrestart"
	textWhatDeploy  kittui.TextID = "what.deploy"
	textWhatUpdate  kittui.TextID = "what.update"
	textWhatPause   kittui.TextID = "what.pause"
	textWhatUnpause kittui.TextID = "what.unpause"
	textWhatPin     kittui.TextID = "what.pin"
	textWhatUnpin   kittui.TextID = "what.unpin"
	textWhatResume  kittui.TextID = "what.resume"
	textWhatCheck   kittui.TextID = "what.check"
	textWhatStart   kittui.TextID = "what.stackstart"
	textWhatStop    kittui.TextID = "what.stackstop"
	textWhatRestart kittui.TextID = "what.stackrestart"

	textActionBusy                        = tuiparts.TextActionBusy
	textActionNoStack       kittui.TextID = "action.nostack"
	textActionNotResumable  kittui.TextID = "action.notresumable"
	textActionStopped       kittui.TextID = "action.stopped"
	textErrStackStopped     kittui.TextID = "err.stackstopped"
	textErrStartNeedsDeploy kittui.TextID = "err.startneedsdeploy"
	textErrStartRecreates   kittui.TextID = "err.startrecreates"
	textWhatStartRecreate   kittui.TextID = "what.startrecreate"
	textAnswerRecreate      kittui.TextID = "answer.recreate"
	textErrRunActive        kittui.TextID = "err.runactive"
	textErrStackAction      kittui.TextID = "err.stackaction"
	textAllStacks           kittui.TextID = "action.allstacks"
	textStackCount          kittui.TextID = "action.stackcount"
	textTargetsMore         kittui.TextID = "action.more"
	textBusyRun             kittui.TextID = "action.busyrun"
	textPreviewNoUpdate     kittui.TextID = "preview.noupdate"
	textPreviewMajor        kittui.TextID = "preview.major"

	textSummaryTitle  kittui.TextID = "summary.title"
	textSummaryNote   kittui.TextID = "summary.note"
	textOutcomeOK     kittui.TextID = "outcome.ok"
	textOutcomeFailed kittui.TextID = "outcome.failed"
	textOutcomeNotRun kittui.TextID = "outcome.notrun"
	textDoneDeploy    kittui.TextID = "done.deploy"
	textDoneStep      kittui.TextID = "done.step"
	textDoneRefused   kittui.TextID = "done.refused"
	textDoneCurrent   kittui.TextID = "done.current"
	textDoneNoAnswer  kittui.TextID = "done.noanswer"
	textDonePause     kittui.TextID = "done.pause"
	textDoneUnpause   kittui.TextID = "done.unpause"
	textDonePin       kittui.TextID = "done.pin"
	textDoneUnpin     kittui.TextID = "done.unpin"
	textDoneResume    kittui.TextID = "done.resume"
	textDoneUnchanged kittui.TextID = "done.unchanged"
	textDoneCheckOne  kittui.TextID = "done.check.one"
	textDoneCheckMany kittui.TextID = "done.check.many"
	textDoneStart     kittui.TextID = "done.stackstart"
	textDoneStop      kittui.TextID = "done.stackstop"
	textDoneRestart   kittui.TextID = "done.stackrestart"
	textDoneNotRun    kittui.TextID = "done.notrun"
	textStepSkipped   kittui.TextID = "done.skipped"
)

// catalog is the texts of the interface, built once: nothing changes them afterwards.
var catalog = sync.OnceValue(buildCatalog)

var (
	translatorMu sync.Mutex
	translators  = map[translatorKey]kittui.Translator{}
)

type translatorKey struct {
	lang    i18n.Lang
	charset kittui.CharsetMode
}

// translator is the translator of a language, built once for each character set: building one checks every text, and
// the labels of the keys depend on the character set alone.
func translator(lang i18n.Lang, charset kittui.CharsetMode, keys kittui.KeyLabels) (kittui.Translator, error) {
	translatorMu.Lock()
	defer translatorMu.Unlock()
	id := translatorKey{lang, charset}
	if t, ok := translators[id]; ok {
		return t, nil
	}
	t, err := kittui.NewTranslator(lang, catalog(), keys)
	if err == nil {
		translators[id] = t
	}
	return t, err
}

func buildCatalog() i18n.Catalogs[kittui.TextID] {
	c := baseCatalog()
	maps.Copy(c[i18n.English], joinTexts(settingsEnglish(), usageLineEnglish(), notifyLogsEnglish(), windowEnglish(), notifyEditEnglish(), notifyLookEnglish(), notifyReportEnglish(), releaseEnglish(), sudoForgetEnglish(), notifyFollowEnglish(), vaultEnglish(), hostAlertsEnglish(), tailscaleEnglish(), softwareEnglish(), recipeActEnglish(), rcpReleaseEnglish(), collectionEnglish(), controlview.Texts(i18n.English), tuiparts.Texts(i18n.English), routesEnglish(), failureResourcesEnglish(), stoppedOutsideEnglish(), usagePageEnglish(), tipEnglish()))
	maps.Copy(c[i18n.German], joinTexts(settingsGerman(), usageLineGerman(), notifyLogsGerman(), windowGerman(), notifyEditGerman(), notifyLookGerman(), notifyReportGerman(), releaseGerman(), sudoForgetGerman(), notifyFollowGerman(), vaultGerman(), hostAlertsGerman(), tailscaleGerman(), softwareGerman(), recipeActGerman(), rcpReleaseGerman(), collectionGerman(), controlview.Texts(i18n.German), tuiparts.Texts(i18n.German), routesGerman(), failureResourcesGerman(), stoppedOutsideGerman(), usagePageGerman(), tipGerman()))
	maps.Copy(c[i18n.English], detailEnglish())
	maps.Copy(c[i18n.German], detailGerman())
	maps.Copy(c[i18n.English], updateEnglish())
	maps.Copy(c[i18n.German], updateGerman())
	maps.Copy(c[i18n.English], backupEnglish())
	maps.Copy(c[i18n.German], backupGerman())
	maps.Copy(c[i18n.English], checkEnglish())
	maps.Copy(c[i18n.German], checkGerman())
	maps.Copy(c[i18n.English], keyEnglish())
	maps.Copy(c[i18n.German], keyGerman())
	maps.Copy(c[i18n.English], includeEnglish())
	maps.Copy(c[i18n.German], includeGerman())
	maps.Copy(c[i18n.English], remoteEnglish())
	maps.Copy(c[i18n.German], remoteGerman())
	maps.Copy(c[i18n.English], capabilitiesEnglish())
	maps.Copy(c[i18n.German], capabilitiesGerman())
	maps.Copy(c[i18n.English], containerEnglish())
	maps.Copy(c[i18n.German], containerGerman())
	maps.Copy(c[i18n.English], engineEnglish())
	maps.Copy(c[i18n.German], engineGerman())
	maps.Copy(c[i18n.English], deployLogEnglish())
	maps.Copy(c[i18n.German], deployLogGerman())
	maps.Copy(c[i18n.English], deployEnglish())
	maps.Copy(c[i18n.German], deployGerman())
	maps.Copy(c[i18n.English], sudoEnglish())
	maps.Copy(c[i18n.German], sudoGerman())
	maps.Copy(c[i18n.English], joinTexts(proposalEnglish(), inboxEnglish()))
	maps.Copy(c[i18n.English], proposalDecideEnglish())
	maps.Copy(c[i18n.German], joinTexts(proposalGerman(), inboxGerman()))
	maps.Copy(c[i18n.German], proposalDecideGerman())
	maps.Copy(c[i18n.English], joinTexts(proposalKindEnglish(), proposalMoveEnglish()))
	maps.Copy(c[i18n.German], joinTexts(proposalKindGerman(), proposalMoveGerman()))
	maps.Copy(c[i18n.English], joinTexts(proposalGrantEnglish(), proposalHoldEnglish(), proposalActionEnglish(), proposalStackKindEnglish(), proposalUpdateEnglish(), proposalServiceCmdEnglish(), proposalCleanEnglish(), proposalRemoveEnglish(), pickTexts(proposalHandoverTexts, 0)))
	maps.Copy(c[i18n.German], joinTexts(proposalGrantGerman(), proposalHoldGerman(), proposalActionGerman(), proposalStackKindGerman(), proposalUpdateGerman(), proposalServiceCmdGerman(), proposalCleanGerman(), proposalRemoveGerman(), pickTexts(proposalHandoverTexts, 1)))
	maps.Copy(c[i18n.English], joinTexts(systemEnglish(), userProcsEnglish()))
	maps.Copy(c[i18n.German], joinTexts(systemGerman(), userProcsGerman()))
	maps.Copy(c[i18n.English], joinTexts(folderEnglish(), emptyEnglish(), aclEnglish()))
	maps.Copy(c[i18n.German], joinTexts(folderGerman(), emptyGerman(), aclGerman()))
	maps.Copy(c[i18n.English], joinTexts(fileEnglish(), fileChangeEnglish(), fileReplaceEnglish()))
	maps.Copy(c[i18n.German], joinTexts(fileGerman(), fileChangeGerman(), fileReplaceGerman()))
	maps.Copy(c[i18n.English], joinTexts(changesEnglish(), proposalSourceChangesEnglish()))
	maps.Copy(c[i18n.German], joinTexts(changesGerman(), proposalSourceChangesGerman()))
	maps.Copy(c[i18n.English], joinTexts(proposalHostEnglish(), updatesEnglish(), autoUpdatesEnglish(), autoDaysEnglish(), stationEnglish(), stationPairEnglish(), stationAccessEnglish(), stationPermsEnglish(), servicesEnglish(), updatesActionEnglish()))
	maps.Copy(c[i18n.German], joinTexts(proposalHostGerman(), updatesGerman(), autoUpdatesGerman(), autoDaysGerman(), stationGerman(), stationPairGerman(), stationAccessGerman(), stationPermsGerman(), servicesGerman(), updatesActionGerman()))
	maps.Copy(c[i18n.English], joinTexts(moveEnglish(), multiEnglish()))
	maps.Copy(c[i18n.German], joinTexts(moveGerman(), multiGerman()))
	maps.Copy(c[i18n.English], folderEngineEnglish())
	maps.Copy(c[i18n.German], folderEngineGerman())
	maps.Copy(c[i18n.English], joinTexts(rollbackEnglish(), proposalRollbackEnglish(), observeEnglish(), tuiparts.Pick(cardTexts, i18n.English), tuiparts.Pick(pageCardTexts, i18n.English), cancelRunEnglish(), stackRemoveEnglish()))
	maps.Copy(c[i18n.German], joinTexts(rollbackGerman(), proposalRollbackGerman(), observeGerman(), tuiparts.Pick(cardTexts, i18n.German), tuiparts.Pick(pageCardTexts, i18n.German), cancelRunGerman(), stackRemoveGerman()))
	maps.Copy(c[i18n.English], promoteEnglish())
	maps.Copy(c[i18n.German], promoteGerman())
	addLateCatalogs(c)
	return c
}

// addLateCatalogs adds the texts of the later areas to the catalog.
func addLateCatalogs(c i18n.Catalogs[kittui.TextID]) {
	maps.Copy(c[i18n.English], observeViewEnglish())
	maps.Copy(c[i18n.German], observeViewGerman())
	maps.Copy(c[i18n.English], freeEnglish())
	maps.Copy(c[i18n.German], freeGerman())
	maps.Copy(c[i18n.English], permanentEnglish())
	maps.Copy(c[i18n.German], permanentGerman())
	maps.Copy(c[i18n.English], joinTexts(historyEnglish(), metricsEnglish(), displayNameEnglish(), hostSettingsEnglish()))
	maps.Copy(c[i18n.German], joinTexts(historyGerman(), metricsGerman(), displayNameGerman(), hostSettingsGerman()))
	maps.Copy(c[i18n.English], folderGitEnglish())
	maps.Copy(c[i18n.German], folderGitGerman())
	maps.Copy(c[i18n.English], followEnglish())
	maps.Copy(c[i18n.English], mergeEnglish())
	maps.Copy(c[i18n.German], followGerman())
	maps.Copy(c[i18n.German], mergeGerman())
	maps.Copy(c[i18n.English], hookEnglish())
	maps.Copy(c[i18n.German], hookGerman())
	maps.Copy(c[i18n.English], joinTexts(hostBackupsEnglish(), scheduleEnglish(), storageEnglish(), areasEnglish(), profilesEnglish(), profileDriftEnglish(), profileAdminEnglish(), profileRootEnglish(), profileExportEnglish(), profileSSHEnglish(), profileFirewallEnglish(), profileSourceEnglish(), profileTakeEnglish(), revertEnglish(), securityEnglish(), securitySSHPortEnglish(), securitySSHVPNEnglish(), firstSetupEnglish(), firstSetupOptEnglish(), firstSetupMoreEnglish(), firstSetupFileEnglish(), firstSetupProfileEnglish(), assessEnglish(), assessFindingsEnglish(), firewallEnglish(), firewallPortsEnglish(), firewallContainersEnglish(), firewallTakeoverEnglish(), firewallReasonEnglish(), backupTargetsEnglish(), vpnEnglish(), vpnMemberEnglish(), vpnDeviceEnglish(), vpnTakeOverEnglish(), vpnMoveEnglish(), netShowEnglish(), logsEnglish(), anomaliesEnglish(), anomalyMeasuresEnglish(), reactionEnglish(), securityFindingsEnglish(), anomalyFilesEnglish(), firewallBansEnglish(), backupRegularEnglish(), resourcesEnglish(), blockedPortEnglish(), batchEnglish(), proposalDeviceEnglish(), profileOfferEnglish()))
	maps.Copy(c[i18n.German], joinTexts(hostBackupsGerman(), scheduleGerman(), storageGerman(), areasGerman(), profilesGerman(), profileDriftGerman(), profileAdminGerman(), profileRootGerman(), profileExportGerman(), profileSSHGerman(), profileFirewallGerman(), profileSourceGerman(), profileTakeGerman(), revertGerman(), securityGerman(), securitySSHPortGerman(), securitySSHVPNGerman(), firstSetupGerman(), firstSetupOptGerman(), firstSetupMoreGerman(), firstSetupFileGerman(), firstSetupProfileGerman(), assessGerman(), assessFindingsGerman(), firewallGerman(), firewallPortsGerman(), firewallContainersGerman(), firewallTakeoverGerman(), firewallReasonGerman(), backupTargetsGerman(), vpnGerman(), vpnMemberGerman(), vpnDeviceGerman(), vpnTakeOverGerman(), vpnMoveGerman(), netShowGerman(), logsGerman(), anomaliesGerman(), anomalyMeasuresGerman(), reactionGerman(), securityFindingsGerman(), anomalyFilesGerman(), firewallBansGerman(), backupRegularGerman(), resourcesGerman(), blockedPortGerman(), batchGerman(), proposalDeviceGerman(), profileOfferGerman()))
	maps.Copy(c[i18n.English], detailHookEnglish())
	maps.Copy(c[i18n.German], detailHookGerman())
	maps.Copy(c[i18n.English], detailGrantEnglish())
	maps.Copy(c[i18n.German], detailGrantGerman())
	maps.Copy(c[i18n.English], joinTexts(detailSizeEnglish(), detailStatsEnglish(), recurringEnglish(), detailNetworkEnglish(), detailNetworkActEnglish(), moveCheckEnglish(), stackExportEnglish(), stackImportEnglish()))
	maps.Copy(c[i18n.German], joinTexts(detailSizeGerman(), detailStatsGerman(), recurringGerman(), detailNetworkGerman(), detailNetworkActGerman(), moveCheckGerman(), stackExportGerman(), stackImportGerman()))
	maps.Copy(c[i18n.English], checkSuggestEnglish())
	maps.Copy(c[i18n.German], checkSuggestGerman())
	maps.Copy(c[i18n.English], commandEnglish())
	maps.Copy(c[i18n.German], commandGerman())
	maps.Copy(c[i18n.English], doctorEnglish())
	maps.Copy(c[i18n.German], doctorGerman())
	maps.Copy(c[i18n.English], stackFilesEnglish())
	maps.Copy(c[i18n.German], stackFilesGerman())
	maps.Copy(c[i18n.English], stackChangesEnglish())
	maps.Copy(c[i18n.English], stackChangesForceEnglish())
	maps.Copy(c[i18n.German], stackChangesGerman())
	maps.Copy(c[i18n.German], stackChangesForceGerman())
	maps.Copy(c[i18n.English], stackChangesConflictEnglish())
	maps.Copy(c[i18n.German], stackChangesConflictGerman())
	maps.Copy(c[i18n.English], joinTexts(uncommittedEnglish(), changesPageEnglish(), changedEnglish(), correctEnglish()))
	maps.Copy(c[i18n.German], joinTexts(uncommittedGerman(), changesPageGerman(), changedGerman(), correctGerman()))
	maps.Copy(c[i18n.English], joinTexts(stackHistoryEnglish(), heldEnglish(), stackLimitsEnglish(), stackRunsEnglish()))
	maps.Copy(c[i18n.German], joinTexts(stackHistoryGerman(), heldGerman(), stackLimitsGerman(), stackRunsGerman()))
	maps.Copy(c[i18n.English], notReadyEnglish())
	maps.Copy(c[i18n.German], notReadyGerman())
	maps.Copy(c[i18n.English], progressEnglish())
	maps.Copy(c[i18n.German], progressGerman())
	maps.Copy(c[i18n.English], workEnglish())
	maps.Copy(c[i18n.German], workGerman())
	maps.Copy(c[i18n.English], overviewEnglish())
	maps.Copy(c[i18n.German], overviewGerman())
	maps.Copy(c[i18n.English], hostWorkEnglish())
	maps.Copy(c[i18n.German], hostWorkGerman())
	maps.Copy(c[i18n.English], quitEnglish())
	maps.Copy(c[i18n.English], keyNoteTexts(i18n.English))
	maps.Copy(c[i18n.German], keyNoteTexts(i18n.German))
	maps.Copy(c[i18n.German], quitGerman())
	maps.Copy(c[i18n.English], selfUpdateEnglish())
	maps.Copy(c[i18n.German], selfUpdateGerman())
}

func baseCatalog() i18n.Catalogs[kittui.TextID] {
	return i18n.Catalogs[kittui.TextID]{
		i18n.English: {
			textAreaStacks: "Stacks",
			textAreaRuns:   "Runs",
			textAreaHost:   "Host",

			textKeyPrevArea: "previous area",
			textKeyNextArea: "next area",

			textColStack:     "stack",
			textColCurrent:   "current",
			textColAvailable: "available",
			textColMode:      "mode",
			textColState:     "state",
			textColLastRun:   "last run",
			textColFindings:  "findings",

			textModeAutomatic: "automatic",
			textModeManual:    "manual",
			textModeNone:      "none",

			textStateRollbackPause: "paused after rollback",
			textStateUnreadable:    "unreadable",
			textStateNeedsDirs:     "needs data dirs",

			textStatePinned:         "pinned",
			textStateCtrFailed:      "container failed",
			textStateRepairHalted:   "repair halted",
			textStateFailed:         "failed",
			textStateDeployed:       "deployed",
			textStateRollbackPauseS: "rollback",
			textStatePendingS:       "pending",
			textStateCtrFailedS:     "down",
			textStateRepairHaltedS:  "halted",
			textStateNotDeployedS:   "new",

			textResultSucceeded:      "succeeded",
			textResultFailed:         "failed",
			textResultRolledBack:     "rolled back",
			textResultRollbackFailed: "rollback failed",

			textAvailNotChecked:     "unchecked",
			textAvailUpToDate:       "up to date",
			textAvailMajor:          "%s (newer)",
			textAvailError:          "check failed",
			textAvailNotComparable:  "not comparable",
			textAvailErrorS:         "error",
			textStateUnreadableS:    "broken",
			textStateNeedsDirsS:     "no dirs",
			textStateFailedS:        "failed",
			textAvailNotComparableS: "n/a",

			textFindingsNone:         "none",
			textFindingsErrorsOne:    "%d error",
			textFindingsErrorsMany:   "%d errors",
			textFindingsWarningsOne:  "%d warning",
			textFindingsWarningsMany: "%d warnings",
			textFindingsNotUpdated:   "%d not updated",
			textFindingsPatches:      "%d patch available",

			textHeaderWindowOpen:   "maintenance window open",
			textHeaderWindowShut:   "maintenance window closed",
			textHeaderWindowOpenS:  "window open",
			textHeaderWindowShutS:  "window closed",
			textHeaderMaintenance:  "Maintenance active",
			textHeaderMaintenanceS: "Maintenance",
			textHeaderPollFailed:   "repository poll failed",
			textHeaderPollFailedS:  "poll failed",
			textStacksLoading:      "Loading the stacks…",
			textStacksEmpty:        "No stack folders yet. {new} adds one.",
			textDetailNone:         "No stack chosen. Choose one in Stacks and press {enter}.",
			textErrNotRunning:      "the Qatlas Host service is not running: start it, then press {reload}",
			textErrNoAccess:        "this user may not use the Qatlas Host service: join the group qhost or run Qatlas Host with sudo",
			textErrNotRoot:         "this needs root: quit and run sudo qhost",
			textErrReserved:        "Qatlas Host is reserved for administrators (sudo)",
			textErrService:         "the service refused the request: %s",
			textErrChannel:         "cannot talk to the service: %s",
			textErrUnshownStacks:   "the stack list could not be shown: %s",

			textKeyStackOnly:     "this stack",
			textKeyAllStacks:     "all stacks",
			textKeyLog:           "log",
			textColRun:           "run",
			textColStarted:       "started",
			textColResult:        "result",
			textColTrigger:       "trigger",
			textColDuration:      "duration",
			textColTag:           "tag",
			textRunsEmpty:        "No runs yet. A run starts when a commit changes a stack, or with a deploy, an update or a rollback.",
			textRunsOnly:         "Runs of %s only. {filter} shows all stacks.",
			textRunsNoStack:      "Choose a stack in Stacks first.",
			textLogLoading:       "Loading the log…",
			textDetailVersions:   "Image versions",
			textDetailChangelog:  "Changelog",
			textDetailBackups:    "Backups",
			textDetailRuns:       "Last runs",
			textDetailLoading:    "Loading…",
			textDetailNoImages:   "No image version variables.",
			textItemUpdate:       "update available",
			textItemMajor:        "newer version %s",
			textItemNext:         "next step %s",
			textChangelogNever:   "Never checked for updates, so there are no release notes.",
			textChangelogNone:    "No update is available, so there are no release notes.",
			textChangelogNoNotes: "No release notes.",
			textChangelogSource:  "source %s",
			textChangelogLink:    "more at %s",
			textChangelogOmitted: "%d more releases left out",
			textBackupsNone:      "No backups.",
			textBackupIncomplete: "incomplete",

			textKeyUpdate:   "update",
			textKeyDeploy:   "deploy",
			textKeyPause:    "pause",
			textKeyUnpause:  "unpause",
			textKeyPin:      "pin",
			textKeyUnpin:    "unpin",
			textKeyResume:   "resume",
			textKeyCheck:    "check registries",
			textKeyCheckAll: "check all",
			textKeyStart:    "start",
			textKeyStop:     "stop",
			textKeyRestart:  "restart",

			textAnswerLog: "show log",

			textAskDeploy:   "Deploy %s?",
			textAskUpdate:   "Update %s?",
			textAskPause:    "Pause %s?",
			textAskUnpause:  "Unpause %s?",
			textAskPin:      "Pin %s?",
			textAskUnpin:    "Unpin %s?",
			textAskResume:   "Resume %s?",
			textAskCheck:    "Ask the registries now about %s?",
			textAskStart:    "Start %s?",
			textAskStop:     "Stop %s and keep it stopped until it is started?",
			textAskRestart:  "Restart %s?",
			textWhatDeploy:  "Starts a run at once: it pulls the images first while the stack keeps running, then a stack with backup rules is stopped and backed up, and the run starts and checks the stack and rolls back if a later step fails. Without backup rules the stack keeps running and only changed containers are recreated.",
			textWhatUpdate:  "Each stack is backed up, committed and deployed step by step, one stack after another. A failed step is rolled back. The versions shown are from the last check, the service asks the registries again.",
			textWhatPause:   "The maintenance window starts no run of the stack until you unpause it. Manual runs are not affected.",
			textWhatUnpause: "The maintenance window may run the stack again.",
			textWhatPin:     "The maintenance window and update leave the image versions of the stack as they are until you unpin it.",
			textWhatUnpin:   "The maintenance window and update may change the image versions of the stack again.",
			textWhatResume:  "Clears the pause a failed rollback left on the stack or the halt of its automatic repair and starts nothing. A paused stack runs again on a new commit or a deploy, a released repair acts on the next failure.",
			textWhatCheck:   "Asks the registries for newer image versions now. This can take minutes and changes nothing in the stacks.",
			textWhatStart:   "Starts the containers of the stack, removes the stopped mark and checks the stack. Missing containers are created from the last rollout, without an update or a backup. A stack that was never deployed needs a deploy.",
			textWhatStop:    "Stops the containers of the stack without removing them. The stack stays stopped until it is started: commits, the maintenance window and updates leave it out.",
			textWhatRestart: "Restarts the containers of the stack and checks the stack. A stack stopped through Qatlas Host is refused. Start it instead.",

			textActionNoStack:       "Choose a stack first.",
			textActionNotResumable:  "%s is neither paused after a rollback nor halted in its repair, and resume applies only to such a stack.",
			textActionStopped:       "%s is stopped, so restart does not apply. Start it first.",
			textErrStackStopped:     "the stack is stopped: start it instead of restarting it",
			textErrStartRecreates:   "A network of the stack is gone, so its containers cannot start again. Nothing was changed. They can be created anew from the last rollout. Volumes and data stay.",
			textWhatStartRecreate:   "Creates the network and the containers of the stack anew from the last rollout, removes the stopped mark and checks the stack. Volumes and data stay.",
			textAnswerRecreate:      "create containers anew",
			textErrStartNeedsDeploy: "containers or a network of the stack are missing and the repository has changed it since its last rollout, so nothing was started. Roll it out with deploy.",
			textErrRunActive:        "a run of the stack is active: try again when it has finished",
			textErrStackAction:      "the stack action failed: %s",
			textAllStacks:           "all stacks",
			textStackCount:          "%d stacks",
			textTargetsMore:         "… and %d more",
			textBusyRun:             "%s %d/%d: %s",
			textPreviewNoUpdate:     "The stored detection shows no update. The service asks the registries again once you confirm.",
			textPreviewMajor:        "A newer version beyond the rules is not installed automatically.",

			textSummaryTitle:  "%s finished: %d ok, %d failed",
			textSummaryNote:   "The result per stack.",
			textOutcomeOK:     "ok",
			textOutcomeFailed: "failed",
			textOutcomeNotRun: "not run",
			textDoneDeploy:    "run %s started at commit %s",
			textDoneStep:      "%s: %s -> %s, %s",
			textDoneRefused:   "refused: %s",
			textDoneCurrent:   "nothing to update, the stack is current",
			textDoneNoAnswer:  "the service gave no answer for this stack",
			textDonePause:     "paused",
			textDoneUnpause:   "no longer paused",
			textDonePin:       "pinned",
			textDoneUnpin:     "no longer pinned",
			textDoneResume:    "pause or repair halt cleared, nothing started",
			textDoneUnchanged: "%s (it already was, nothing changed)",
			textDoneCheckOne:  "%d stack: %d with an update available, %d could not be checked",
			textDoneCheckMany: "%d stacks: %d with an update available, %d could not be checked",
			textDoneStart:     "started, the stopped mark is removed",
			textDoneStop:      "stopped, it stays stopped until it is started",
			textDoneRestart:   "restarted",
			textDoneNotRun:    "an earlier stack failed",
			textStepSkipped:   "not attempted",
		},
		i18n.German: {
			textAreaStacks: "Stacks",
			textAreaRuns:   "Läufe",
			textAreaHost:   "Host",

			textKeyPrevArea: "voriger Bereich",
			textKeyNextArea: "nächster Bereich",

			textColStack:     "Stack",
			textColCurrent:   "Version",
			textColAvailable: "verfügbar",
			textColMode:      "Modus",
			textColState:     "Zustand",
			textColLastRun:   "letzter Lauf",
			textColFindings:  "Befunde",

			textModeAutomatic: "automatisch",
			textModeManual:    "manuell",
			textModeNone:      "keiner",

			textStateRollbackPause: "pausiert nach Rollback",
			textStateUnreadable:    "unlesbar",
			textStateNeedsDirs:     "Datenordner fehlen",

			textStatePinned:         "gepinnt",
			textStateCtrFailed:      "Container ausgefallen",
			textStateRepairHalted:   "Reparatur angehalten",
			textStateFailed:         "fehlgeschlagen",
			textStateDeployed:       "deployt",
			textStateRollbackPauseS: "Rollback",
			textStatePendingS:       "offen",
			textStateCtrFailedS:     "Ausfall",
			textStateRepairHaltedS:  "angehalten",
			textStateNotDeployedS:   "neu",

			textResultSucceeded:      "erfolgreich",
			textResultFailed:         "fehlgeschlagen",
			textResultRolledBack:     "zurückgerollt",
			textResultRollbackFailed: "Rollback fehlgeschlagen",

			textAvailNotChecked:     "ungeprüft",
			textAvailUpToDate:       "aktuell",
			textAvailMajor:          "%s (neuer)",
			textAvailError:          "Prüfung fehlgeschlagen",
			textAvailNotComparable:  "nicht vergleichbar",
			textAvailErrorS:         "Fehler",
			textStateUnreadableS:    "unlesbar",
			textStateNeedsDirsS:     "Ordner",
			textStateFailedS:        "Fehler",
			textAvailNotComparableS: "n. v.",

			textFindingsNone:         "keine",
			textFindingsErrorsOne:    "%d Fehler",
			textFindingsErrorsMany:   "%d Fehler",
			textFindingsWarningsOne:  "%d Warnung",
			textFindingsWarningsMany: "%d Warnungen",
			textFindingsNotUpdated:   "%d nicht aktualisiert",
			textFindingsPatches:      "%d Patch verfügbar",

			textHeaderWindowOpen:   "Wartungsfenster offen",
			textHeaderWindowShut:   "Wartungsfenster zu",
			textHeaderWindowOpenS:  "Fenster offen",
			textHeaderWindowShutS:  "Fenster zu",
			textHeaderMaintenance:  "Wartung aktiv",
			textHeaderMaintenanceS: "Wartung",
			textHeaderPollFailed:   "Abruf des Repositorys fehlgeschlagen",
			textHeaderPollFailedS:  "Abruf fehlgeschlagen",
			textStacksLoading:      "Stacks werden geladen…",
			textStacksEmpty:        "Noch keine Stack-Ordner. {new} fügt einen hinzu.",
			textDetailNone:         "Kein Stack gewählt. Wähle einen unter Stacks und drücke {enter}.",
			textErrNotRunning:      "der Qatlas-Host-Dienst läuft nicht: starte ihn und drücke dann {reload}",
			textErrNoAccess:        "dieser Benutzer darf den Qatlas-Host-Dienst nicht nutzen: tritt der Gruppe qhost bei oder starte Qatlas Host mit sudo",
			textErrNotRoot:         "das braucht root: beende und starte sudo qhost",
			textErrReserved:        "Qatlas Host ist Administratoren (sudo) vorbehalten",
			textErrService:         "der Dienst hat die Anfrage abgelehnt: %s",
			textErrChannel:         "keine Verbindung zum Dienst: %s",
			textErrUnshownStacks:   "die Stack-Liste ließ sich nicht anzeigen: %s",

			textKeyStackOnly:     "dieser Stack",
			textKeyAllStacks:     "alle Stacks",
			textKeyLog:           "Log",
			textColRun:           "Lauf",
			textColStarted:       "Start",
			textColResult:        "Ergebnis",
			textColTrigger:       "Auslöser",
			textColDuration:      "Dauer",
			textColTag:           "Tag",
			textRunsEmpty:        "Noch keine Läufe. Ein Lauf startet, wenn ein Commit einen Stack ändert, oder mit einem Deploy, Update oder Rollback.",
			textRunsOnly:         "Nur Läufe von %s. {filter} zeigt alle Stacks.",
			textRunsNoStack:      "Wähle zuerst einen Stack unter Stacks.",
			textLogLoading:       "Log wird geladen…",
			textDetailVersions:   "Image-Versionen",
			textDetailChangelog:  "Changelog",
			textDetailBackups:    "Backups",
			textDetailRuns:       "Letzte Läufe",
			textDetailLoading:    "Wird geladen…",
			textDetailNoImages:   "Keine Image-Versionsvariablen.",
			textItemUpdate:       "Update verfügbar",
			textItemMajor:        "neuere Version %s",
			textItemNext:         "nächster Schritt %s",
			textChangelogNever:   "Nie auf Updates geprüft, daher gibt es keine Release-Notes.",
			textChangelogNone:    "Kein Update verfügbar, daher gibt es keine Release-Notes.",
			textChangelogNoNotes: "Keine Release-Notes.",
			textChangelogSource:  "Quelle %s",
			textChangelogLink:    "mehr unter %s",
			textChangelogOmitted: "%d weitere Releases ausgelassen",
			textBackupsNone:      "Keine Backups.",
			textBackupIncomplete: "unvollständig",

			textKeyUpdate:   "update",
			textKeyDeploy:   "deploy",
			textKeyPause:    "pause",
			textKeyUnpause:  "unpause",
			textKeyPin:      "pin",
			textKeyUnpin:    "unpin",
			textKeyResume:   "resume",
			textKeyCheck:    "Registries prüfen",
			textKeyCheckAll: "Alle prüfen",
			textKeyStart:    "start",
			textKeyStop:     "stop",
			textKeyRestart:  "restart",

			textAnswerLog: "Log zeigen",

			textAskDeploy:   "Deploy von %s starten?",
			textAskUpdate:   "Update von %s ausführen?",
			textAskPause:    "Pause für %s setzen?",
			textAskUnpause:  "Pause von %s aufheben (unpause)?",
			textAskPin:      "%s pinnen?",
			textAskUnpin:    "Pin von %s aufheben (unpin)?",
			textAskResume:   "Pause nach Rollback von %s aufheben oder angehaltene Reparatur freigeben (resume)?",
			textAskCheck:    "Die Registries jetzt für %s abfragen?",
			textAskStart:    "%s starten (start)?",
			textAskStop:     "%s stoppen (stop) und gestoppt lassen, bis er gestartet wird?",
			textAskRestart:  "%s neu starten (restart)?",
			textWhatDeploy:  "Startet sofort einen Lauf: er lädt zuerst die Images, während der Stack weiterläuft, dann wird ein Stack mit Backup-Regeln gestoppt und gesichert, und der Lauf startet und prüft den Stack und macht bei einem später fehlgeschlagenen Schritt einen Rollback. Ohne Backup-Regeln läuft der Stack weiter und nur geänderte Container werden neu erzeugt.",
			textWhatUpdate:  "Jeder Stack wird gesichert, per Commit geändert und Schritt für Schritt ausgerollt, ein Stack nach dem anderen. Ein fehlgeschlagener Schritt wird zurückgerollt. Die gezeigten Versionen stammen aus der letzten Prüfung, der Dienst fragt die Registries erneut ab.",
			textWhatPause:   "Das Wartungsfenster startet keinen Lauf des Stacks, bis du die Pause aufhebst. Manuelle Läufe bleiben möglich.",
			textWhatUnpause: "Das Wartungsfenster darf den Stack wieder ausführen.",
			textWhatPin:     "Wartungsfenster und update lassen die Image-Versionen des Stacks unverändert, bis du den Pin aufhebst.",
			textWhatUnpin:   "Wartungsfenster und update dürfen die Image-Versionen des Stacks wieder ändern.",
			textWhatResume:  "Hebt die Pause auf, die ein fehlgeschlagener Rollback hinterlassen hat, oder gibt die angehaltene automatische Reparatur frei und startet nichts. Ein pausierter Stack läuft bei einem neuen Commit oder per deploy wieder, eine freigegebene Reparatur greift beim nächsten Ausfall.",
			textWhatCheck:   "Fragt die Registries jetzt nach neueren Image-Versionen. Das kann Minuten dauern und ändert nichts an den Stacks.",
			textWhatStart:   "Startet die Container des Stacks, hebt die Markierung „gestoppt“ auf und prüft den Stack. Fehlende Container werden aus dem letzten Rollout angelegt, ohne Update und ohne Backup. Ein nie ausgerollter Stack braucht ein deploy.",
			textWhatStop:    "Stoppt die Container des Stacks, ohne sie zu entfernen. Der Stack bleibt gestoppt, bis er gestartet wird: Commits, das Wartungsfenster und Updates lassen ihn aus.",
			textWhatRestart: "Startet die Container des Stacks neu und prüft den Stack. Ein über Qatlas Host gestoppter Stack wird abgelehnt. Starte ihn stattdessen.",

			textActionNoStack:       "Wähle zuerst einen Stack.",
			textActionNotResumable:  "%s ist weder nach einem Rollback pausiert noch in der Reparatur angehalten, und resume gilt nur für einen solchen Stack.",
			textActionStopped:       "%s ist gestoppt, daher gilt restart dafür nicht. Starte ihn zuerst.",
			textErrStackStopped:     "der Stack ist gestoppt: starte ihn, statt ihn neu zu starten",
			textErrStartRecreates:   "Ein Netzwerk des Stacks fehlt, deshalb können seine Container nicht wieder starten. Es wurde nichts geändert. Sie lassen sich aus dem letzten Rollout neu erzeugen. Volumes und Daten bleiben.",
			textWhatStartRecreate:   "Erzeugt das Netzwerk und die Container des Stacks aus dem letzten Rollout neu, hebt die Markierung „gestoppt“ auf und prüft den Stack. Volumes und Daten bleiben.",
			textAnswerRecreate:      "Container neu erzeugen",
			textErrStartNeedsDeploy: "Container oder ein Netzwerk des Stacks fehlen, und das Repository hat ihn seit dem letzten Rollout geändert, deshalb wurde nichts gestartet. Rolle ihn mit deploy aus.",
			textErrRunActive:        "ein Lauf des Stacks ist aktiv: versuche es nach seinem Ende erneut",
			textErrStackAction:      "die Stack-Aktion ist fehlgeschlagen: %s",
			textAllStacks:           "alle Stacks",
			textStackCount:          "%d Stacks",
			textTargetsMore:         "… und %d weitere",
			textBusyRun:             "%s %d/%d: %s",
			textPreviewNoUpdate:     "Die gespeicherte Prüfung zeigt kein Update. Der Dienst fragt die Registries nach deiner Bestätigung erneut ab.",
			textPreviewMajor:        "Eine neuere Version außerhalb der Regeln wird nicht automatisch installiert.",

			textSummaryTitle:  "%s beendet: %d ok, %d fehlgeschlagen",
			textSummaryNote:   "Das Ergebnis je Stack.",
			textOutcomeOK:     "ok",
			textOutcomeFailed: "fehlgeschlagen",
			textOutcomeNotRun: "nicht ausgeführt",
			textDoneDeploy:    "Lauf %s bei Commit %s gestartet",
			textDoneStep:      "%s: %s -> %s, %s",
			textDoneRefused:   "abgelehnt: %s",
			textDoneCurrent:   "nichts zu aktualisieren, der Stack ist aktuell",
			textDoneNoAnswer:  "der Dienst hat für diesen Stack nichts geantwortet",
			textDonePause:     "pausiert",
			textDoneUnpause:   "nicht mehr pausiert",
			textDonePin:       "gepinnt",
			textDoneUnpin:     "nicht mehr gepinnt",
			textDoneResume:    "Pause aufgehoben oder Reparatur freigegeben, nichts gestartet",
			textDoneUnchanged: "%s (war bereits so, nichts geändert)",
			textDoneCheckOne:  "%d Stack: %d mit verfügbarem Update, %d nicht prüfbar",
			textDoneCheckMany: "%d Stacks: %d mit verfügbarem Update, %d nicht prüfbar",
			textDoneStart:     "gestartet, die Markierung „gestoppt“ ist aufgehoben",
			textDoneStop:      "gestoppt, bleibt gestoppt, bis er gestartet wird",
			textDoneRestart:   "neu gestartet",
			textDoneNotRun:    "ein früherer Stack ist fehlgeschlagen",
			textStepSkipped:   "nicht versucht",
		},
	}
}
