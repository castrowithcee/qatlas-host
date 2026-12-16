package hostchange

import (
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
)

// InviteKeepKeys is the last argument of control.invite when the station shall keep the backup keys of this host.
const InviteKeepKeys = "keep-backup-keys"

// escrowAllowed stands in an invitation in place of the recipient, which the station names when it pairs.
const escrowAllowed = "yes"

// StationComment is the comment of a station line, as stationkeys reads it: the role and, for a station that keeps
// the backup keys of this host, the recipient they are encrypted to.
func StationComment(role, recipient string) string {
	if recipient == "" {
		return "role=" + role
	}
	return "role=" + role + " escrow=" + recipient
}

// pairedComment reports whether comment is one pairing writes for role.
func pairedComment(comment, role string) bool {
	if comment == StationComment(role, "") {
		return true
	}
	recipient, ok := strings.CutPrefix(comment, "role="+role+" escrow=")
	return ok && keyescrow.ValidRecipient(recipient)
}

// escrowOf is the escrow part of the comment of an invitation.
func escrowOf(keepKeys bool) string {
	if keepKeys {
		return escrowAllowed
	}
	return ""
}

// keepKeysSentence is what an invitation that lets the station keep the backup keys says about it.
func keepKeysSentence(keepKeys bool) string {
	if !keepKeys {
		return ""
	}
	return "The station also keeps the keys of the backup targets of this host, so that the backups can still be read when " +
		"this host is lost: this host encrypts each key so that only the station can read it. The station gets neither " +
		"the address of a target nor the access to it. "
}

// inviteArgv is the command of the step that writes an invitation; without the backup keys it is that of a release
// that did not know them.
func inviteArgv(role string, keepKeys bool, args ...string) []string {
	argv := stationArgv(role, append([]string{stepStationInvite}, args...)...)
	if keepKeys {
		argv = append(argv, InviteKeepKeys)
	}
	return argv
}

// cutKeepKeys takes the argument of inviteArgv for the backup keys off the arguments of a step.
func cutKeepKeys(step string, args []string) (rest []string, keepKeys bool) {
	if n := len(args); step == stepStationInvite && n > 3 && args[n-1] == InviteKeepKeys {
		return args[:n-1], true
	}
	return args, false
}
