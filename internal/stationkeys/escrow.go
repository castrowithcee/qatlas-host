package stationkeys

import (
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
)

// escrowMark precedes, behind the role in the comment of a line, the recipient a station keeps the backup keys of
// this host with, or escrowAllowed in an invitation.
const (
	escrowMark    = " escrow="
	escrowAllowed = "yes"
)

// commentOf is the comment of a line the host writes; escrow is empty for a station that keeps no backup keys.
func commentOf(role, escrow string) string {
	if escrow == "" {
		return RoleComment(role)
	}
	return RoleComment(role) + escrowMark + escrow
}

// Paired reports whether k has the comment pairing writes for role, and returns the recipient of the backup keys of
// this host in it, empty for a station that keeps none. Only a line that passes may get backup keys.
func (k Key) Paired(role string) (recipient string, ok bool) {
	if k.Comment == RoleComment(role) {
		return "", true
	}
	recipient, ok = strings.CutPrefix(k.Comment, RoleComment(role)+escrowMark)
	if !ok || !keyescrow.ValidRecipient(recipient) {
		return "", false
	}
	return recipient, true
}
