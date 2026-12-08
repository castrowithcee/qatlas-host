package hostchange

import (
	"encoding/base64"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// The refusals of PairStation; nothing is changed after either.
var (
	// ErrNoInvitation: the key file holds no invitation of the station that is valid at the time given.
	ErrNoInvitation = errors.New("the key file holds no valid invitation of the control station")
	// ErrKeyInUse: the key file holds the key already, the single-use key of the invitation included.
	ErrKeyInUse = errors.New("the key file holds the key already")
)

var inviteBlobPattern = regexp.MustCompile(`^[A-Za-z0-9+/]+=*$`)

// errUnchanged ends a rewrite of the key file that has nothing to change.
var errUnchanged = errors.New("nothing to change")

// PairStation replaces the invitation lines of the station id by the line of the station with the ed25519 public
// key blob and role read, at the place of the first one, while one of them is valid at now. It writes the key file
// the way control.remove does. These are not actions of the register: the root helper runs them for the host
// service, without a person and without the journal, and the host service records them.
func PairStation(id, blob string, now time.Time) error {
	if !stationIDPattern.MatchString(id) || !validEd25519(blob) {
		return Argf("pairing needs the id of a control station and the blob of an ssh-ed25519 public key")
	}
	return rewriteStationKeys(systemFileOps, func(old []byte) ([]byte, error) { return pairLines(old, id, blob, now) })
}

func pairLines(content []byte, id, blob string, now time.Time) ([]byte, error) {
	var out []byte
	paired := false
	for _, line := range strings.SplitAfter(string(content), "\n") {
		if slices.Contains(strings.Fields(line), blob) {
			return nil, ErrKeyInUse
		}
		if strings.HasPrefix(line, StationLinePrefix(id)) {
			return nil, ErrNoInvitation
		}
		inv, ok := parseInviteLine(strings.TrimSuffix(line, "\n"))
		if !ok || inv.id != id {
			out = append(out, line...)
			continue
		}
		if !paired && inv.expires.After(now) {
			out = append(out, StationLinePrefix(id)+"ssh-ed25519 "+blob+" role=read\n"...)
			paired = true
		}
	}
	if !paired {
		return nil, ErrNoInvitation
	}
	return out, nil
}

// SweepInvitations removes the invitation lines that have expired at now, and only those, and returns the ids of
// their stations. A file without one stays untouched.
func SweepInvitations(now time.Time) (removed []string, err error) {
	err = rewriteStationKeys(systemFileOps, func(old []byte) ([]byte, error) {
		var out []byte
		removed = nil
		for _, line := range strings.SplitAfter(string(old), "\n") {
			if inv, ok := parseInviteLine(strings.TrimSuffix(line, "\n")); ok && !inv.expires.After(now) {
				removed = append(removed, inv.id)
				continue
			}
			out = append(out, line...)
		}
		if len(removed) == 0 {
			return nil, errUnchanged
		}
		return out, nil
	})
	if errors.Is(err, errUnchanged) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return removed, nil
}

type inviteLine struct {
	id      string
	expires time.Time
}

// parseInviteLine reads a line of exactly the form of InviteLine; stationkeys.ParseInvitation reads the same form.
func parseInviteLine(line string) (inviteLine, bool) {
	rest, ok := strings.CutPrefix(line, `restrict,expiry-time="`)
	if !ok {
		return inviteLine{}, false
	}
	expiry, rest, _ := strings.Cut(rest, `",command="/usr/local/bin/qhost control pair `)
	id, rest, _ := strings.Cut(rest, `" ssh-ed25519 `)
	blob, _, _ := strings.Cut(rest, " ")
	if !inviteExpiryPattern.MatchString(expiry) || !stationIDPattern.MatchString(id) || !inviteBlobPattern.MatchString(blob) ||
		InviteLine(id, expiry, blob) != line {
		return inviteLine{}, false
	}
	expires, err := time.Parse(inviteExpiryLayout, expiry)
	if err != nil {
		return inviteLine{}, false
	}
	return inviteLine{id: id, expires: expires}, true
}

// validEd25519 reports whether blob is the canonical base64 blob of an ssh-ed25519 public key.
func validEd25519(blob string) bool {
	raw, err := base64.StdEncoding.DecodeString(blob)
	if err != nil {
		return false
	}
	pub, err := ssh.ParsePublicKey(raw)
	return err == nil && pub.Type() == ssh.KeyAlgoED25519 && base64.StdEncoding.EncodeToString(pub.Marshal()) == blob
}
