package hostchange

import (
	"encoding/base64"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
)

// The refusals of PairStation; nothing is changed after either.
var (
	// ErrNoInvitation: the key file holds no invitation of the station that is valid at the time given.
	ErrNoInvitation = errors.New("the key file holds no valid invitation of the control station")
	// ErrKeyInUse: a key file of the control stations holds the key already, the single-use key of the invitation
	// included.
	ErrKeyInUse = errors.New("a key file of the control stations holds the key already")
)

var inviteBlobPattern = regexp.MustCompile(`^[A-Za-z0-9+/]+=*$`)

// errUnchanged ends a rewrite of the key file that has nothing to change.
var errUnchanged = errors.New("nothing to change")

// PairStation replaces the invitation lines of the station id in the key file of role by the line of the station with
// the ed25519 public key blob, at the place of the first one, while one of them is valid at now. No other key file of
// the stations may hold the id or the key. recipient is what the backup keys of this host are encrypted to for the
// station, empty for none; only an invitation that lets the station keep them takes one. voucher, empty for none, is kept
// in the line for the permissions of an invitation of the role propose. It writes the key file
// the way control.remove does. These are not actions of the register: the root helper runs them for the host
// service, without a person and without the journal, and the host service records them.
func PairStation(id, blob, role, recipient, voucher string, now time.Time) error {
	if !stationIDPattern.MatchString(id) || !validEd25519(blob) {
		return Argf("pairing needs the id of a control station and the blob of an ssh-ed25519 public key")
	}
	if recipient != "" && !keyescrow.ValidRecipient(recipient) {
		return Argf("the recipient of the backup keys is no age X25519 recipient")
	}
	if voucher != "" && (role != StationRolePropose || !stationVoucher.MatchString(voucher)) {
		return Argf("the voucher has another form than that of an invitation of the role %s", StationRolePropose)
	}
	other, err := otherStationKeys(role)
	if err != nil {
		return err
	}
	return rewriteStationKeys(systemFileOps, role, func(old []byte) ([]byte, error) {
		switch {
		case holdsKey(other, blob):
			return nil, ErrKeyInUse
		case hasStationID(other, id):
			return nil, ErrNoInvitation
		}
		return pairLines(old, id, blob, role, recipient, voucher, now)
	})
}

func pairLines(content []byte, id, blob, role, recipient, voucher string, now time.Time) ([]byte, error) {
	var out []byte
	paired := false
	for _, line := range strings.SplitAfter(string(content), "\n") {
		if slices.Contains(strings.Fields(line), blob) {
			return nil, ErrKeyInUse
		}
		if strings.HasPrefix(line, StationLinePrefix(id)) {
			return nil, ErrNoInvitation
		}
		inv, ok := parseInviteLine(strings.TrimSuffix(line, "\n"), role)
		if !ok || inv.id != id {
			out = append(out, line...)
			continue
		}
		if !paired && inv.expires.After(now) {
			if recipient != "" && !inv.keepKeys {
				return nil, ErrNoInvitation
			}
			out = append(out, StationLinePrefix(id)+"ssh-ed25519 "+blob+" "+StationComment(role, recipient)+VoucherComment(voucher)+"\n"...)
			paired = true
		}
	}
	if !paired {
		return nil, ErrNoInvitation
	}
	return out, nil
}

// SweepInvitations removes the invitation lines that have expired at now from every key file, and only those, and
// returns the ids of their stations. A file without one stays untouched. What was removed is always returned, so that
// it can be recorded; the failure of another file is an error only then when nothing was removed, and the next sweep
// meets it again.
func SweepInvitations(now time.Time) ([]string, error) {
	var removed []string
	var errs []error
	for _, role := range stationRoles {
		ids, err := sweepRole(role, now)
		removed, errs = append(removed, ids...), append(errs, err)
	}
	if len(removed) > 0 {
		return removed, nil
	}
	return nil, errors.Join(errs...)
}

// sweepRole is SweepInvitations for the key file of role; an account that is not set up has no invitation.
func sweepRole(role string, now time.Time) (removed []string, err error) {
	err = rewriteStationKeys(systemFileOps, role, func(old []byte) ([]byte, error) {
		var out []byte
		removed = nil
		for _, line := range strings.SplitAfter(string(old), "\n") {
			if inv, ok := parseInviteLine(strings.TrimSuffix(line, "\n"), role); ok && !inv.expires.After(now) {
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
	if errors.Is(err, errUnchanged) || errors.Is(err, errNoEntry) || errors.As(err, new(missingFolderError)) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return removed, nil
}

type inviteLine struct {
	id       string
	expires  time.Time
	keepKeys bool
}

// parseInviteLine reads a line of exactly the form of InviteLine for role; stationkeys.ParseInvitation reads the same form.
func parseInviteLine(line, role string) (inviteLine, bool) {
	rest, ok := strings.CutPrefix(line, `restrict,expiry-time="`)
	if !ok {
		return inviteLine{}, false
	}
	expiry, rest, _ := strings.Cut(rest, `",command="/usr/local/bin/qhost control pair `)
	id, rest, _ := strings.Cut(rest, `" ssh-ed25519 `)
	blob, comment, _ := strings.Cut(rest, " ")
	keepKeys := comment == StationComment(role, escrowAllowed)
	if !inviteExpiryPattern.MatchString(expiry) || !stationIDPattern.MatchString(id) || !inviteBlobPattern.MatchString(blob) ||
		InviteLine(id, expiry, blob, role, keepKeys) != line {
		return inviteLine{}, false
	}
	expires, err := time.Parse(inviteExpiryLayout, expiry)
	if err != nil {
		return inviteLine{}, false
	}
	return inviteLine{id: id, expires: expires, keepKeys: keepKeys}, true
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
