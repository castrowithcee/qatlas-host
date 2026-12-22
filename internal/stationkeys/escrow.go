package stationkeys

import (
	"regexp"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
)

// The marks behind the role in the comment of a line, in this order.
const (
	// escrowMark precedes the recipient a station keeps the backup keys of this host with, or escrowAllowed in an
	// invitation.
	escrowMark    = " escrow="
	escrowAllowed = "yes"
	// voucherMark precedes the voucher of the invitation for the key of the station.
	voucherMark = " voucher="
)

// voucherPattern is the form of the base64 of an ed25519 signature.
var voucherPattern = regexp.MustCompile(`^[A-Za-z0-9+/]{86}==$`)

// ValidVoucher reports whether s has the form of a voucher; whether it holds for a key is stationorder.Vouched.
func ValidVoucher(s string) bool { return voucherPattern.MatchString(s) }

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
	recipient, _, ok = k.pairing(role)
	return recipient, ok
}

// Voucher returns the voucher in the comment pairing writes for role, empty for none.
func (k Key) Voucher(role string) string {
	_, voucher, _ := k.pairing(role)
	return voucher
}

func (k Key) pairing(role string) (recipient, voucher string, ok bool) {
	rest, voucher, vouched := strings.Cut(k.Comment, voucherMark)
	if vouched && !ValidVoucher(voucher) {
		return "", "", false
	}
	if rest == RoleComment(role) {
		return "", voucher, true
	}
	recipient, ok = strings.CutPrefix(rest, RoleComment(role)+escrowMark)
	if !ok || !keyescrow.ValidRecipient(recipient) {
		return "", "", false
	}
	return recipient, voucher, true
}
