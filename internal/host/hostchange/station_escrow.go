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
	comment = cutVoucher(comment)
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

// keepingStation is a control station that keeps the backup keys of this host, with what they are encrypted to.
type keepingStation struct{ id, recipient string }

// stationKeysOwner owns the key files and the file of the permissions; a variable so that tests run without root.
var stationKeysOwner = 0

// keepingStations returns the control stations that keep the backup keys of this host, by the lines pairing wrote in
// the key files. These files alone decide what root encrypts a backup key to, so one that somebody but root could have
// written is refused, as the host service does. An account that is not set up has no station.
func keepingStations() ([]keepingStation, error) {
	var out []keepingStation
	for _, role := range stationRoles {
		path := stationKeysFiles[role]
		st, err := captureFileOrMissingFolder(path)
		if err != nil {
			return nil, err
		}
		if st.Existed && (st.Meta.UID != stationKeysOwner || st.Meta.Mode&0o022 != 0) {
			return nil, Refusef("the key file %s of the control stations can be changed by others than root, so no backup key is encrypted for "+
				"a station in it; give it to root and take the write permission from everybody else", path)
		}
		for _, line := range strings.Split(string(st.Content), "\n") {
			if s, ok := parseKeepingStation(line, role); ok {
				out = append(out, s)
			}
		}
	}
	return out, nil
}

// parseKeepingStation reads a line of exactly the form pairing writes for role with a recipient.
func parseKeepingStation(line, role string) (keepingStation, bool) {
	_, rest, _ := strings.Cut(line, " control serve ")
	id, rest, _ := strings.Cut(rest, `" ssh-ed25519 `)
	blob, comment, _ := strings.Cut(rest, " ")
	_, recipient, _ := strings.Cut(cutVoucher(comment), " escrow=")
	if recipient == "" || !stationIDPattern.MatchString(id) || !pairedComment(comment, role) || !validEd25519(blob) ||
		StationLinePrefix(id)+"ssh-ed25519 "+blob+" "+comment != line {
		return keepingStation{}, false
	}
	return keepingStation{id, recipient}, true
}

func stationIDs(stations []keepingStation) string {
	ids := make([]string, len(stations))
	for i, s := range stations {
		ids[i] = s.id
	}
	return strings.Join(ids, ", ")
}
