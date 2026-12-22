package roothelper

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// StationKeys changes the key files of the control station accounts, the only files a task writes. role is one of
// hostchange and names the file. The command line gives the helper the one of the host changes, so the files are
// written one way for all; tests replace it.
type StationKeys interface {
	// Pair replaces the invitation of the station id by its line with the ssh-ed25519 public key blob, while the
	// invitation is valid at now. recipient, empty for none, is what the backup keys of this host are encrypted to for
	// the station; only an invitation that lets the station keep them takes one. voucher, empty for none, is kept in the
	// line as it came; whoever runs an order checks it. It returns ErrNoInvitation or ErrKeyInUse for a refusal.
	Pair(id, key, role, recipient, voucher string, now time.Time) error
	// Rekey swaps the key in the one line of the station id for the ssh-ed25519 public key blob. It returns
	// ErrNoStation or ErrKeyInUse for a refusal.
	Rekey(id, key, role string) error
	// Sweep removes the invitations that have expired at now from every file and returns the ids of their stations.
	Sweep(now time.Time) ([]string, error)
}

// The refusals of station-pair and station-rekey; nothing is changed after any.
var (
	ErrNoInvitation = errors.New("no valid invitation of the control station")
	ErrKeyInUse     = errors.New("the key file holds the key already")
	// ErrNoStation: the key file holds no single line of the station in the form the host writes.
	ErrNoStation = errors.New("no single line of the control station")
)

// StationSweep is the result of station-sweep.
type StationSweep struct {
	// Removed are the ids of the stations whose expired invitations are gone.
	Removed []string `json:"removed"`
}

// stationArgs are the arguments of station-pair and station-rekey. Role is left out for the role read, which is all a
// host service of an earlier release sends. Escrow, the recipient of the backup keys, and Voucher, that of the invitation
// for the key, belong to station-pair alone and are left out for none.
type stationArgs struct {
	ID      string `json:"id"`
	Key     string `json:"key"`
	Role    string `json:"role,omitempty"`
	Escrow  string `json:"escrow,omitempty"`
	Voucher string `json:"voucher,omitempty"`
}

var (
	// stationIDPattern is the form of the id of a control station.
	stationIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	// ed25519Pattern is the form of the base64 blob of an ssh-ed25519 public key; the writer checks the key itself.
	ed25519Pattern = regexp.MustCompile(`^AAAAC3NzaC1lZDI1NTE5AAAAI[A-Za-z0-9+/]{43}$`)
	// recipientPattern is the form of an age X25519 recipient; the writer checks the recipient itself.
	recipientPattern = regexp.MustCompile(`^age1[02-9ac-hj-np-z]{58}$`)
	// voucherPattern is the form of the base64 of an ed25519 signature.
	voucherPattern = regexp.MustCompile(`^[A-Za-z0-9+/]{86}==$`)
)

// maxSwept bounds the ids of one sweep; the key file has room for fewer.
const maxSwept = 1000

func (h *Helper) stationPair(_ context.Context, raw json.RawMessage) (any, error) {
	a, err := h.stationArgs(raw)
	if err != nil {
		return nil, err
	}
	if (a.Escrow != "" && !recipientPattern.MatchString(a.Escrow)) || (a.Voucher != "" && !voucherPattern.MatchString(a.Voucher)) {
		return nil, errInvalid
	}
	if err := h.Stations.Pair(a.ID, a.Key, a.Role, a.Escrow, a.Voucher, h.Now()); err != nil {
		return nil, err
	}
	return struct{}{}, nil
}

func (h *Helper) stationRekey(_ context.Context, raw json.RawMessage) (any, error) {
	a, err := h.stationArgs(raw)
	if err != nil {
		return nil, err
	}
	if a.Escrow != "" || a.Voucher != "" {
		return nil, errInvalid
	}
	if err := h.Stations.Rekey(a.ID, a.Key, a.Role); err != nil {
		return nil, err
	}
	return struct{}{}, nil
}

// stationArgs decodes the arguments of a task that writes the key of one station; Role is set in them.
func (h *Helper) stationArgs(raw json.RawMessage) (stationArgs, error) {
	var a stationArgs
	if decodeStrict(raw, &a) != nil || !stationIDPattern.MatchString(a.ID) || !ed25519Pattern.MatchString(a.Key) ||
		(a.Role != "" && a.Role != hostchange.StationRolePropose) {
		return a, errInvalid
	}
	a.Role = cmp.Or(a.Role, hostchange.StationRoleRead)
	if h.Stations == nil {
		return a, errors.New("no way to change the key file of the control stations")
	}
	return a, nil
}

func (h *Helper) stationSweep(_ context.Context, raw json.RawMessage) (any, error) {
	if len(raw) > 0 && decodeStrict(raw, &struct{}{}) != nil {
		return nil, errInvalid
	}
	if h.Stations == nil {
		return nil, errors.New("no way to change the key file of the control stations")
	}
	removed, err := h.Stations.Sweep(h.Now())
	if err != nil {
		return nil, err
	}
	res := StationSweep{Removed: []string{}}
	for _, id := range removed {
		if stationIDPattern.MatchString(id) && len(res.Removed) < maxSwept {
			res.Removed = append(res.Removed, id)
		}
	}
	return res, nil
}
