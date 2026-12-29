package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/controlview"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The actions of the key table.
const (
	actHelp      = kittui.ActionHelp
	actHelpF9    = kittui.ActionHelpF9
	actCommand   = kittui.ActionCommand
	actBack      = kittui.ActionBack
	actForceQuit = kittui.ActionForceQuit
	actQuit      = kittui.ActionQuit
	actReload    = kittui.ActionReload
	actUp        = tuiparts.ActUp
	actDown      = tuiparts.ActDown
	actLeft      = tuiparts.ActLeft
	actRight     = tuiparts.ActRight
	actFirst     = tuiparts.ActFirst
	actLast      = tuiparts.ActLast
	actPageUp    = tuiparts.ActPageUp
	actPageDown  = tuiparts.ActPageDown
	actEnter     = tuiparts.ActEnter
	actSearch    = kittui.ActionSearch
	// actOutline opens the overview of the help pages.
	actOutline = tuiparts.ActOutline
	// actStackOnly limits the Runs area to the stack chosen in Stacks, and lifts the limit again.
	actStackOnly = kittui.ActionFilter
	// actToggle ticks a stack in the Stacks list.
	actToggle = tuiparts.ActToggle
	// actSelfUpdate is the standard update action of the kit: it updates qhost itself, in every area.
	actSelfUpdate = kittui.ActionUpdate
	// The actions on stacks; each opens a confirmation first.
	actUpdate                  = tuiparts.ActStackUpdate
	actDeploy                  = tuiparts.ActDeploy
	actPause   kittui.ActionID = "pause"
	actUnpause kittui.ActionID = "unpause"
	actPin     kittui.ActionID = "pin"
	actUnpin   kittui.ActionID = "unpin"
	actResume  kittui.ActionID = "resume"
	// actRollback opens the return to before an update run, from Runs and the stack detail; its two answers choose
	// whether the data goes back too.
	actRollback     kittui.ActionID = "rollback"
	actRollbackData kittui.ActionID = "rollbackdata"
	actRollbackKeep kittui.ActionID = "rollbackkeep"
	actCheck        kittui.ActionID = "check"
	// actCheckAll asks the registries about every stack of every engine.
	actCheckAll kittui.ActionID = "checkall"
	// The actions on the containers of a whole stack.
	actStackStart   kittui.ActionID = "stackstart"
	actStackStop    kittui.ActionID = "stackstop"
	actStackRestart                 = tuiparts.ActStackRestart
	// The answers of a question, and of a result that started runs.
	actYes = tuiparts.ActYes
	// The keys of the pages with settings and of their forms.
	actNext                   = tuiparts.ActNext
	actPrev                   = tuiparts.ActPrev
	actSave                   = kittui.ActionSave
	actFetch  kittui.ActionID = "fetch"
	actAdd                    = kittui.ActionNew
	actRemove                 = kittui.ActionDelete
	actEdit                   = kittui.ActionEdit
	// actRename renames the group marked on Host > Groups and the group in focus on Control.
	actRename = kittui.ActionRename
	// actCopy copies the entry marked in the file browser of Host > Folders.
	actCopy = kittui.ActionCopy
	// actFiles opens the file browser over a stack folder, from its row in Stacks and from the stack detail.
	actFiles kittui.ActionID = "files"
	// actRemote gives a local stack folder a remote; actWithRemote is the answer that adds a folder of files
	// together with the repository at an address.
	actRemote     kittui.ActionID = "remote"
	actWithRemote kittui.ActionID = "withremote"
	actTest       kittui.ActionID = "test"
	actNo                         = tuiparts.ActNo
	// actRestore opens the choice of a backup in the stack detail.
	actRestore kittui.ActionID = "restore"
	actShowLog kittui.ActionID = "showlog"
	// actDataDirs opens the creation of the missing data directories in the stack detail.
	actDataDirs kittui.ActionID = "datadirs"
	// actOpenPort opens the form that opens a port of the stack that the firewall blocks.
	actOpenPort kittui.ActionID = "openport"
	// actContainerLogs opens the output of a container, or of a whole stack in the stack detail.
	actContainerLogs kittui.ActionID = "containerlogs"
	// actServiceLog opens the log of the service from the Runs list, actLogLevel chooses its minimum level.
	actServiceLog kittui.ActionID = "servicelog"
	actLogLevel   kittui.ActionID = "loglevel"
	// actACL changes the access list of the folder shown on Host > Folders.
	actACL kittui.ActionID = "acl"
	// actRights shows the permissions of the entry marked in the file browser of Host > Folders.
	actRights = kittui.ActionInfo
	// actDiagnose writes the diagnostic package from the service log.
	actDiagnose kittui.ActionID = "diagnose"
	// actHostReboot restarts the host from Host > Updates.
	actHostReboot kittui.ActionID = "hostreboot"
	// actRebootList lists the packages that ask for the restart on Host > Updates.
	actRebootList kittui.ActionID = "rebootlist"
	// actSaveLog saves the lines a log view holds as a file.
	actSaveLog kittui.ActionID = "savelog"
	// actBackup and actCompose open the backup and the compose file forms in the stack detail.
	actBackup  kittui.ActionID = "backupform"
	actCompose kittui.ActionID = "composeform"
	// actCheckForm opens the check form and actRemoveSettings the removal of all settings in the stack detail.
	actCheckForm      kittui.ActionID = "checkform"
	actRemoveSettings kittui.ActionID = "removesettings"
	// actCheckProbe asks the container once for the suggested HTTP check in the check form; a function key, so
	// that it works in the text fields.
	actCheckProbe kittui.ActionID = "checkprobe"
	// actMoveUp and actMoveDown move an entry of an ordered list in its editor.
	actMoveUp   kittui.ActionID = "moveup"
	actMoveDown kittui.ActionID = "movedown"
	// actSetupDeploy asks to set up the deploy service where it does not exist yet.
	actSetupDeploy kittui.ActionID = "setupdeploy"
	// actRootless is the answer that sets up the service of a rootless engine.
	actRootless kittui.ActionID = "rootless"
	// actInstallAnyway is the answer that installs although a newer release is out.
	actInstallAnyway kittui.ActionID = "installanyway"
	// actMajor starts the one-time update to the newest major version from the stack detail.
	actMajor kittui.ActionID = "updatemajor"
	// actStackDetail opens the detail of the stack of the container or run marked in Containers or Runs.
	actStackDetail kittui.ActionID = "stackdetail"
	// actApprove and actReject decide the proposal shown in the Proposals area.
	actApprove kittui.ActionID = "approve"
	actReject  kittui.ActionID = "reject"
	// actInstance chooses the deploy service whose credentials or notification channels Settings shows.
	actInstance kittui.ActionID = "instance"

	// actVault sets up, opens or changes the vault of the host service in the section Host channels.
	actVault      kittui.ActionID = "vault"
	actHookAdd    kittui.ActionID = "hookadd"
	actHookRemove kittui.ActionID = "hookremove"

	// actGrantAdd and actGrantRemove grant an action of the stack detail to a user and withdraw a grant.
	actGrantAdd    kittui.ActionID = "grantadd"
	actGrantRemove kittui.ActionID = "grantremove"
	// actWork opens the list of the running work and the ends shown in the header.
	actWork kittui.ActionID = "work"
	// actCancelRun ends the run of a stack that is going.
	actCancelRun kittui.ActionID = "cancelrun"
	// actStorageClean applies the retention of every store on Settings > Storage.
	actStorageClean kittui.ActionID = "storageclean"
	// The actions on the service marked in Host > Services.
	actServiceStart   kittui.ActionID = "servicestart"
	actServiceStop    kittui.ActionID = "servicestop"
	actServiceRestart kittui.ActionID = "servicerestart"
	actServiceEnable  kittui.ActionID = "serviceenable"
	actServiceDisable kittui.ActionID = "servicedisable"
	// The actions of Host > Updates: refresh the package list, install all updates, install the security updates.
	actUpdatesRefresh  kittui.ActionID = "updatesrefresh"
	actUpdatesInstall  kittui.ActionID = "updatesinstall"
	actUpdatesSecurity kittui.ActionID = "updatessecurity"
	// actKnown marks the origin of the entry marked on Security > Unusual activity as known.
	actKnown kittui.ActionID = "known"
	// actClear clears a suspicion of a break-in there, actProgramCheck compares the program files now and
	// actFileCheck looks for changed system files now.
	actClear        kittui.ActionID = "anoclear"
	actProgramCheck kittui.ActionID = "programcheck"
	actFileCheck    kittui.ActionID = "filecheck"
	// actSkip leaves an optional step of the first setup, or a step of the restore of a host, for later.
	actSkip kittui.ActionID = "skip"
	// actFsFile asks for a setup file on the page of the first setup.
	actFsFile kittui.ActionID = "fsfile"
	// actFsProfile asks for a shipped profile on the page of the first setup.
	actFsProfile kittui.ActionID = "fsprofile"
)

func act(id kittui.ActionID, level kittui.KeyLevel, help kittui.TextID, keys ...string) kittui.Action {
	return tuiparts.Act(id, level, help, keys...)
}

// std is the standard action id of the kit with its level and key, under a help text of qhost.
func std(id kittui.ActionID, help kittui.TextID) kittui.Action {
	return tuiparts.Std(id, help)
}

// keyTable is the key table.
func keyTable() []kittui.Action {
	table := []kittui.Action{
		std(actHelp, kittui.TextKeyHelp), std(actHelpF9, kittui.TextKeyHelp), std(kittui.ActionActions, kittui.TextKeyActions), std(kittui.ActionActionsF4, kittui.TextKeyActions), std(kittui.ActionActionsCtrlSpace, kittui.TextKeyActions), std(actCommand, kittui.TextKeyCommands),
		std(actBack, kittui.TextKeyBack),
		std(actForceQuit, kittui.TextKeyQuit),
		std(actQuit, kittui.TextKeyQuit),
		std(actReload, kittui.TextKeyReload),
		act(actUp, kittui.LevelMove, kittui.TextKeyUp, "up"),
		act(actDown, kittui.LevelMove, kittui.TextKeyDown, "down"),
		act(actLeft, kittui.LevelMove, kittui.TextKeyLeft, "left"),
		act(actRight, kittui.LevelMove, kittui.TextKeyRight, "right"),
		act(actFirst, kittui.LevelMove, kittui.TextKeyFirst, "home"),
		act(actLast, kittui.LevelMove, kittui.TextKeyLast, "end"),
		act(actPageUp, kittui.LevelMove, kittui.TextKeyPageUp, "pgup"),
		act(actPageDown, kittui.LevelMove, kittui.TextKeyPageDown, "pgdown"),
		act(actEnter, kittui.LevelMove, kittui.TextKeyEnter, "enter"),
		std(actSearch, kittui.TextKeySearch), act(actOutline, kittui.LevelHelp, kittui.TextHelpOutline, "o"),
		std(actStackOnly, textKeyStackOnly),
		act(actToggle, kittui.LevelMove, textKeyTick, "space"),
		std(actSelfUpdate, textKeySelfUpdate), act(actUpdate, kittui.LevelLetter, textKeyUpdate, "u"),
		act(actDeploy, kittui.LevelLetter, textKeyDeploy, "a"),
		act(actPause, kittui.LevelLetter, textKeyPause, "p"),
		act(actUnpause, kittui.LevelLetter, textKeyUnpause, "P"),
		act(actPin, kittui.LevelLetter, textKeyPin, "y"),
		act(actUnpin, kittui.LevelLetter, textKeyUnpin, "Y"),
		act(actResume, kittui.LevelLetter, textKeyResume, "g"),
		act(actCheck, kittui.LevelLetter, textKeyCheck, "G"),
		act(actStackStart, kittui.LevelLetter, textKeyStart, "s"),
		act(actStackStop, kittui.LevelLetter, textKeyStop, "S"),
		act(actStackRestart, kittui.LevelCtrl, textKeyRestart, "ctrl+r"),
		act(actNext, kittui.LevelMove, textKeyNext, "tab"),
		act(actPrev, kittui.LevelMove, textKeyPrev, "shift+tab"),
		std(actSave, textKeySave),
		act(actFetch, kittui.LevelLetter, textKeyFetch, "F"),
		std(actAdd, textKeyAdd),
		std(actRemove, textKeyRemove),
		std(actEdit, textKeyEdit),
		std(actRename, textKeyRename),
		act(actTest, kittui.LevelLetter, textKeyTest, "t"),
		act(actRemote, kittui.LevelLetter, textKeyRemote, "A"),
		act(actWithRemote, kittui.LevelConfirm, textAnswerWithRemote, "w"),
		act(actChoose, kittui.LevelConfirm, textAnswerChoose, "c"),
		act(actRollback, kittui.LevelLetter, textKeyRollback, "B"),
		act(actRollbackData, kittui.LevelConfirm, textAnswerRollbackData, "d"),
		act(actRollbackKeep, kittui.LevelConfirm, textAnswerRollbackKeep, "v"),
		act(actRestore, kittui.LevelLetter, textKeyRestore, "o"),
		act(actDataDirs, kittui.LevelLetter, textKeyDataDirs, "D"),
		act(actContainerLogs, kittui.LevelLetter, textKeyLog, "l"),
		act(actServiceLog, kittui.LevelLetter, textKeySvcLog, "l"),
		act(actLogLevel, kittui.LevelLetter, textKeyLogLevel, "o"),
		act(actSaveLog, kittui.LevelLetter, textKeySaveLog, "A"),
		act(actDiagnose, kittui.LevelLetter, textKeyDiagnose, "D"),
		act(actBackup, kittui.LevelLetter, textKeyBackupForm, "b"),
		act(actCompose, kittui.LevelLetter, textKeyComposeForm, "p"),
		act(actCheckForm, kittui.LevelLetter, textKeyCheckForm, "H"),
		act(actRemoveSettings, kittui.LevelLetter, textKeyRemoveSettings, "s"),
		act(actMoveUp, kittui.LevelLetter, textKeyMoveUp, "K"),
		act(actMoveDown, kittui.LevelLetter, textKeyMoveDown, "J"),
		act(actSetupDeploy, kittui.LevelLetter, textKeySetupDeploy, "O"),
		act(actApprove, kittui.LevelLetter, textKeyApprove, "y"),
		act(actReject, kittui.LevelLetter, textKeyReject, "x"),
		act(actInstance, kittui.LevelLetter, textKeyInstance, "I"),
		act(actHookAdd, kittui.LevelLetter, textKeyHookAdd, "h"),
		act(actHookRemove, kittui.LevelLetter, textKeyHookRemove, "j"),
		act(actGrantAdd, kittui.LevelLetter, textKeyGrantAdd, "z"),
		act(actGrantRemove, kittui.LevelLetter, textKeyGrantRemove, "g"),
		act(actRootless, kittui.LevelConfirm, textAnswerSetupRootless, "r"),
		act(actYes, kittui.LevelConfirm, textAnswerYes, "y"),
		act(actNo, kittui.LevelConfirm, textAnswerCancel, "n", "esc"),
		act(actShowLog, kittui.LevelConfirm, textAnswerLog, "l"),
	}
	return withPages(addKeyNotes(append(append(append(append(table, noteKeys()...), append(promoteKeys(), append(append(secureKeys(), rekeyKeys()...), append(checkAllKeys(), append(checkProbeKeys(), append(detailOpenKeys(), majorKeys()...)...)...)...)...)...), append(browserKeys(), append(changesKeys(), append(uncommittedKeys(), append(followKeys(), append(followHostKeys(), append(historyKeys(), heldKeys()...)...)...)...)...)...)...), append(kittui.LogViewActions(), append(navActions(), append(doctorKeys(), append(workKeys(), append(append(cancelKeys(), stackRemoveKeys()...), append(vaultKeys(), append(append(storageKeys(), append(append(profileSourceKeys(), profileCompareKeys()...), profileExportKeys()...)...), append(append(networkKeys(), append(append(moveCheckKeys(), adoptMultiKeys()...), append(append(stackExportKeys(), stackImportKeys()...), statsKeys()...)...)...), append(vpnKeys(), append(vpnTakeOverKeys(), append(serviceKeys(), append(updatesKeys(), append(stationKeys(), append(recipeKeys(), append(assessKeys(), append(backupKeys(), append(controlview.OwnKeys(), append(keptKeysKeys(), append(logsKeys(), append(append(knownKeys(), banKeys()...), append(backupRegularKeys(), nil...)...)...)...)...)...)...)...)...)...)...)...)...)...)...)...)...)...)...)...)...)...)))
}

// browserKeys are the actions of the file browser and its text view beyond those of a list and a log.
func browserKeys() []kittui.Action {
	return append([]kittui.Action{std(actRights, textKeyRights), std(actCopy, kittui.TextKeyCopy),
		act(actFiles, kittui.LevelLetter, textKeyFiles, "I"), act(actACL, kittui.LevelLetter, textKeyACL, "a")}, kittui.TextViewActions()...)
}

func textKeys() kittui.TextViewKeys {
	return kittui.TextViewKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst,
		Last: actLast, Search: actSearch, Enter: actEnter, Back: actBack, NextMatch: kittui.ActionLogNextMatch,
		PrevMatch: kittui.ActionLogPrevMatch, Wrap: kittui.ActionLogWrap, Numbers: kittui.ActionTextNumbers,
		Reveal: kittui.ActionTextReveal}
}

func fileBrowserKeys() kittui.FileBrowserKeys {
	return kittui.FileBrowserKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst,
		Last: actLast, Left: actLeft, Right: actRight, Enter: actEnter, Search: actSearch, Back: actBack, Reload: actReload}
}

func logKeys() kittui.LogViewKeys {
	return kittui.LogViewKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst,
		Last: actLast, Search: actSearch, Enter: actEnter, Back: actBack, Follow: kittui.ActionLogFollow,
		NextMatch: kittui.ActionLogNextMatch, PrevMatch: kittui.ActionLogPrevMatch, Wrap: kittui.ActionLogWrap,
		Timestamps: kittui.ActionLogTimestamps,
		Filter:     kittui.ActionLogFilter, FilterForm: formKeys()}
}

func listKeys() kittui.ListKeys {
	return tuiparts.ListKeys()
}

// stackListKeys are the keys of the Stacks list, which ticks stacks.
func stackListKeys() kittui.ListKeys {
	k := listKeys()
	k.Toggle = actToggle
	return k
}

func helpKeys() kittui.HelpKeys {
	return tuiparts.HelpKeys()
}

// formKeys are the actions of the key table a form reads.
func formKeys() kittui.FormKeys {
	return tuiparts.FormKeys()
}

// serviceKeys are the actions of the services page. They follow the keys of the stack actions of the same name; e and
// d belong to the standard actions edit and delete, so enable and disable take the capital letters.
func serviceKeys() []kittui.Action {
	return []kittui.Action{act(actServiceStart, kittui.LevelLetter, textKeyStart, "s"),
		act(actServiceStop, kittui.LevelLetter, textKeyStop, "S"),
		act(actServiceRestart, kittui.LevelCtrl, textKeyRestart, "ctrl+r"),
		act(actServiceEnable, kittui.LevelLetter, textKeyBootOn, "E"),
		act(actServiceDisable, kittui.LevelLetter, textKeyBootOff, "D")}
}

// knownKeys is the action of the unusual activity page: m is the menu and k the action overview, so mark known takes M.
func knownKeys() []kittui.Action {
	return append([]kittui.Action{act(actKnown, kittui.LevelLetter, textKeyKnown, "M"), act(actClear, kittui.LevelLetter, textKeyClear, "x"),
		act(actProgramCheck, kittui.LevelLetter, textKeyProgramCheck, "G"),
		act(actFileCheck, kittui.LevelLetter, textKeyFileCheck, "F"), act(actSkip, kittui.LevelLetter, textKeySkip, "s"),
		act(actFsFile, kittui.LevelLetter, textKeyFsFile, "p"),
		act(actFsProfile, kittui.LevelLetter, textKeyFsProfile, "P")}, sshVPNKeys()...)
}

// updatesKeys are the actions of the updates page. The letters follow the names: r, R and i belong to the standard
// actions rename, reload and info, so refresh list takes l, install all I and install security s, and the restart
// of the host takes B for boot.
func updatesKeys() []kittui.Action {
	return []kittui.Action{act(actUpdatesRefresh, kittui.LevelLetter, textKeyUpdRefresh, "l"),
		act(actUpdatesInstall, kittui.LevelLetter, textKeyUpdInstall, "I"),
		act(actUpdatesSecurity, kittui.LevelLetter, textKeyUpdSecurity, "s"),
		act(actHostReboot, kittui.LevelLetter, textKeyHostReboot, "B"),
		act(actRebootList, kittui.LevelLetter, textKeyRebootList, "p")}
}
