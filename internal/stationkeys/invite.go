package stationkeys

import (
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// ExpiryLayout is the form of the expiry-time option of sshd: UTC, to the second, with the Z.
const ExpiryLayout = "20060102150405Z"

// Invitation is the line of a single-use key that lets one control station register its permanent key:
//
//	restrict,expiry-time="<UTC>",command="/usr/local/bin/qhost control pair <id>" ssh-ed25519 <key> role=read
//
// It starts with another option than a station line, so Parse never reads it as a station and the host service
// never lets its key ask a question. sshd enforces the expiry itself.
type Invitation struct {
	ID      string
	Expires time.Time
	// Key is the base64 blob of an ssh-ed25519 public key.
	Key string
}

// InvitationPrefix is what every invitation line of the id starts with, up to and including the key type.
func InvitationPrefix(id string, expires time.Time) string {
	return `restrict,expiry-time="` + expires.UTC().Format(ExpiryLayout) + `",command="` +
		control.StationProgram + " control pair " + id + `" ssh-ed25519 `
}

// Line returns the line of i, without a newline.
func (i Invitation) Line() string { return InvitationPrefix(i.ID, i.Expires) + i.Key + " role=read" }

// ParseInvitation reads one line of exactly the form of Invitation.Line; every other line reports false.
func ParseInvitation(line string) (Invitation, bool) {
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
	if !keyPattern.MatchString(key) || tail != "role=read" {
		return Invitation{}, false
	}
	return Invitation{ID: id, Expires: expires, Key: key}, true
}
