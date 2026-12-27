package control

import (
	"os"
	"strconv"
)

// Caller is what a client says about the process behind a request, for the action log only. Every field is an
// unverified claim: a service records it and never lets it decide anything. A service that predates the fields
// ignores them, and a request without them leaves them out of the entry.
type Caller struct {
	// SudoUID is the account behind sudo (SUDO_UID); 0 when there is none or it is not a plain number.
	SudoUID uint32 `json:"sudo_uid,omitempty"`
	// Terminal says whether standard input is a terminal or the process has a terminal of its own; nil when
	// the client does not tell.
	Terminal *bool `json:"terminal,omitempty"`
	// Agent says whether the client ran with --agent.
	Agent bool `json:"agent,omitempty"`
}

// SudoUIDFromEnv reads SUDO_UID strictly: plain decimal digits without sign, space or leading zero. Anything
// else, and a missing variable, gives 0.
func SudoUIDFromEnv() uint32 {
	text := os.Getenv("SUDO_UID")
	if text == "" || (len(text) > 1 && text[0] == '0') {
		return 0
	}
	uid, err := strconv.ParseUint(text, 10, 31)
	if err != nil {
		return 0
	}
	return uint32(uid)
}

// The local functions of the class root that change the host without a service command, as HostLocalCommand
// names them. A function that goes through the journal of host changes is recorded by HostRecordCommand.
const (
	LocalHookAdd            = "hook.add"
	LocalHookRemove         = "hook.remove"
	LocalHookServiceSetup   = "hook-service.setup"
	LocalDeployServiceSetup = "deploy-service.setup"
	LocalBackupHost         = "backup.host"
	// LocalDisplayName sets or clears the display name of the host.
	LocalDisplayName = "display-name"
	// LocalAreaSwitch shows or hides a purpose area of the host.
	LocalAreaSwitch    = "area.switch"
	LocalUpdateInstall = "update.install"
	// LocalFolderGrant creates a stack folder and lets the deploy service write to it.
	LocalFolderGrant = "folder.grant"
	// LocalFolderPermissions changes group and mode of the paths of a stack folder, as source add, source secure,
	// source move and the terminal interface do.
	LocalFolderPermissions = "folder.permissions"
	// LocalSourceMove renames a stack folder.
	LocalSourceMove = "source.move"
	// LocalScheduleUpdates moves the timer of the automatic updates to the new time of their place in the schedule.
	LocalScheduleUpdates = "schedule.updates"
	// LocalScheduleBackup moves the timer of the regular backup to the new time of its place in the schedule.
	LocalScheduleBackup = "schedule.backup"
	// LocalScheduleProgramCheck moves the timer of the comparison of the installed programs with their packages.
	LocalScheduleProgramCheck = "schedule.program-check"
	// LocalScheduleFileCheck moves the timer of the look for changed system files.
	LocalScheduleFileCheck = "schedule.file-check"
	// LocalSecurityAcceptFiles takes open changes of system files into the stored state.
	LocalSecurityAcceptFiles = "security.accept-files"
)

// ValidLocalAction reports whether action is one of the Local constants.
func ValidLocalAction(action string) bool {
	switch action {
	case LocalHookAdd, LocalHookRemove, LocalHookServiceSetup, LocalDeployServiceSetup, LocalBackupHost, LocalDisplayName, LocalAreaSwitch,
		LocalUpdateInstall, LocalFolderGrant, LocalFolderPermissions, LocalSourceMove, LocalScheduleUpdates, LocalScheduleBackup, LocalScheduleProgramCheck,
		LocalScheduleFileCheck, LocalSecurityAcceptFiles:
		return true
	}
	return false
}

// HostLocalArgs are the arguments of HostLocalCommand: the function that ran and the result, which is
// HostResultApplied or HostResultFailed. They carry no argument value and no secret.
type HostLocalArgs struct {
	Action string `json:"action"`
	Result string `json:"result"`
}
