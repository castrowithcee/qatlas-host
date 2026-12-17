package stationkeys

import (
	"cmp"
	"encoding/base64"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// ExpiryLayout is the form of the expiry-time option of sshd: UTC, to the second, with the Z.
const ExpiryLayout = "20060102150405Z"

// Invitation is the line of a single-use key that lets one control station register its permanent key:
//
//	restrict,expiry-time="<UTC>",command="/usr/local/bin/qhost control pair <id>" ssh-ed25519 <key> role=<role> [escrow=yes]
//
// It starts with another option than a station line, so Parse never reads it as a station and the host service
// never lets its key ask a question. sshd enforces the expiry itself. The role must be the one of the account whose
// key file holds the line; it grants nothing. escrow=yes lets the station name a recipient for the backup keys.
type Invitation struct {
	ID      string
	Expires time.Time
	// Key is the base64 blob of an ssh-ed25519 public key.
	Key string
	// Role is the role of the account; empty means control.StationRoleRead.
	Role string
	// KeepKeys lets the station keep the backup keys of this host.
	KeepKeys bool
}

// InvitationPrefix is what every invitation line of the id starts with, up to and including the key type.
func InvitationPrefix(id string, expires time.Time) string {
	return `restrict,expiry-time="` + expires.UTC().Format(ExpiryLayout) + `",command="` +
		control.StationProgram + " control pair " + id + `" ssh-ed25519 `
}

// Line returns the line of i, without a newline.
func (i Invitation) Line() string {
	escrow := ""
	if i.KeepKeys {
		escrow = escrowAllowed
	}
	return InvitationPrefix(i.ID, i.Expires) + i.Key + " " + commentOf(cmp.Or(i.Role, control.StationRoleRead), escrow)
}

// RoleComment is the comment that names role at the end of the lines the host writes.
func RoleComment(role string) string { return "role=" + role }

// ParseInvitation reads one line of exactly the form of Invitation.Line for role; every other line, that of another
// role included, reports false.
func ParseInvitation(line, role string) (Invitation, bool) {
	rest, ok := strings.CutPrefix(line, `restrict,expiry-time="`)
	if !ok {
		return Invitation{}, false
	}
	stamp, rest, ok := strings.Cut(rest, `",command="`+control.StationProgram+" control pair ")
	if !ok {
		return Invitation{}, false
	}
	expires, err := time.Parse(ExpiryLayout, stamp)
	if err != nil || len(stamp) != len(ExpiryLayout) {
		return Invitation{}, false
	}
	id, rest, ok := strings.Cut(rest, `" ssh-ed25519 `)
	if !ok || !control.ValidStationID(id) {
		return Invitation{}, false
	}
	key, tail, _ := strings.Cut(rest, " ")
	inv := Invitation{ID: id, Expires: expires, Key: key, Role: role, KeepKeys: tail == commentOf(role, escrowAllowed)}
	if !keyPattern.MatchString(key) || (tail != RoleComment(role) && !inv.KeepKeys) {
		return Invitation{}, false
	}
	return inv, true
}

// maxBlob bounds the base64 blob of a key a station registers; an ssh-ed25519 key has 68 characters.
const maxBlob = 128

// ValidEd25519 reports whether blob is the base64 blob of an ssh-ed25519 public key in its canonical form, the only
// key a control station registers in exchange for its invitation.
func ValidEd25519(blob string) bool {
	if len(blob) > maxBlob || !keyPattern.MatchString(blob) {
		return false
	}
	raw, err := base64.StdEncoding.DecodeString(blob)
	if err != nil {
		return false
	}
	pub, err := ssh.ParsePublicKey(raw)
	return err == nil && pub.Type() == ssh.KeyAlgoED25519 && base64.StdEncoding.EncodeToString(pub.Marshal()) == blob
}
