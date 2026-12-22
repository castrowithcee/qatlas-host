package hostservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

// inviteSweepEvery is how often the service looks for expired invitations of control stations.
const inviteSweepEvery = time.Hour

// stationPair answers a pairing of a control station account: the permanent key of the station the request
// names takes the place of its invitation. A pairing is the last request of its connection.
//
// The id comes from the forced command of the key line, which sshd sets; it serves attribution and the log. The
// only right a single-use key gets is to trade exactly its own invitation, while it is valid, for one key. An
// invitation is no station, so it answers no question (stationkeys.Accounts.Listed). The service cannot write the key file,
// which belongs to root: the root helper does, and checks the invitation again.
func (s *server) stationPair(fields auditlog.Fields, account stationkeys.Account, req control.StationRequest) (auditlog.Fields, string, control.Response, bool) {
	fields.Action = auditlog.OperationControlPair
	fail := func(e *control.Error) (auditlog.Fields, string, control.Response, bool) {
		return fields, e.Code, failure(e), false
	}
	refuse := func(e *control.Error) (auditlog.Fields, string, control.Response, bool) {
		fields.Action = auditlog.OperationControlRefuse
		return fail(e)
	}
	if req.V != control.Version {
		return fail(control.NewError(control.CodeVersion,
			fmt.Sprintf("protocol version %d is not supported; this service speaks version %d", req.V, control.Version)))
	}
	a, ok := pairArgs(req.Args)
	if !ok {
		return refuse(control.ErrBadKey())
	}
	inv, e := s.pairable(account, req.Station, a.Key)
	if e != nil {
		return refuse(e)
	}
	if !inv.KeepKeys {
		a.Escrow = ""
	}
	// No key file holds a station of the id here, so whoever had it before is gone, also when the helper fails now.
	if err := s.proposals.EndStation(req.Station); err != nil {
		s.log.Error("the proposals of an earlier control station cannot be closed to a new one", "error", err)
		return fail(control.NewError(control.CodeInternal, "internal error"))
	}
	ctx, cancel := helperContext()
	defer cancel()
	if err := s.helper.PairStation(ctx, req.Station, a.Key, account.Role, a.Escrow, a.Voucher); err != nil {
		var he *roothelper.Error
		switch {
		case errors.As(err, &he) && he.Code == roothelper.CodeNoInvitation:
			return refuse(control.ErrNoInvitation())
		case errors.As(err, &he) && (he.Code == roothelper.CodeKeyInUse || he.Code == roothelper.CodeInvalidRequest):
			return refuse(control.ErrBadKey())
		}
		return fail(controlError(s.helperError(err)))
	}
	result, err := json.Marshal(control.StationPairResult{ID: req.Station, Escrow: a.Escrow != ""})
	if err != nil {
		return fail(control.NewError(control.CodeInternal, "internal error"))
	}
	return fields, "", control.Response{V: control.Version, OK: true, Result: result}, false
}

// pairArgs reads the arguments of a pairing; false means that a key in them is not usable.
func pairArgs(raw json.RawMessage) (control.StationPairArgs, bool) {
	var a control.StationPairArgs
	ok := control.DecodeStrict(raw, &a) == nil && stationkeys.ValidEd25519(a.Key) &&
		(a.Escrow == "" || keyescrow.ValidRecipient(a.Escrow)) && (a.Voucher == "" || stationkeys.ValidVoucher(a.Voucher))
	return a, ok
}

// pairable returns the invitation the station id may register key with now, or why it may not. The key file of the
// account must hold a valid invitation of the id, no key file of the stations a station of it, and key may be no key of them, the single-use key
// of the invitation included. Any doubt about a file means no invitation.
func (s *server) pairable(account stationkeys.Account, id, key string) (stationkeys.Invitation, *control.Error) {
	var none stationkeys.Invitation
	_, own, err := s.stations.Keys(account)
	// The first valid one counts, as it does for the root helper.
	at := slices.IndexFunc(own, func(i stationkeys.Invitation) bool { return i.ID == id && i.Expires.After(s.now()) })
	if err != nil || at < 0 {
		return none, control.ErrNoInvitation()
	}
	var known bool
	for _, a := range s.stations.List {
		keys, invs, err := s.stations.KeysOrNone(a)
		if err != nil || slices.ContainsFunc(keys, func(k stationkeys.Key) bool { return k.ID == id }) {
			return none, control.ErrNoInvitation()
		}
		known = known || holdsKey(keys, invs, key)
	}
	if known {
		return none, control.ErrBadKey()
	}
	return own[at], nil
}

// holdsKey reports whether key is that of a station or an invitation.
func holdsKey(keys []stationkeys.Key, invs []stationkeys.Invitation, key string) bool {
	return slices.ContainsFunc(keys, func(k stationkeys.Key) bool { return k.Key == key }) ||
		slices.ContainsFunc(invs, func(i stationkeys.Invitation) bool { return i.Key == key })
}

// controlError returns the *control.Error in err, which helperError always gives.
func controlError(err error) *control.Error {
	var ce *control.Error
	if !errors.As(err, &ce) {
		ce = control.NewError(control.CodeHelperFailed, "the root helper failed")
	}
	return ce
}

// startSweep removes the expired invitations of control stations at once and then every inviteSweepEvery until ctx
// ends; the returned function waits for that. sshd refuses an expired single-use key by itself, and the sweep keeps
// the key files free of it.
func (s *server) startSweep(ctx context.Context) (wait func()) {
	newTicker := s.inviteTicker
	if newTicker == nil {
		newTicker = realTicker
	}
	tick, stop := newTicker(inviteSweepEvery)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer stop()
		for {
			s.sweepInvitations(ctx)
			select {
			case <-ctx.Done():
				return
			case <-tick:
			}
		}
	}()
	return func() { <-done }
}

// sweepInvitations asks the root helper to remove the expired invitations, but only when a key file holds one, so
// a host without them never calls the helper. Each removed invitation is an entry with the id of its station; the
// client of the entries is the service itself.
func (s *server) sweepInvitations(ctx context.Context) {
	expired := func(a stationkeys.Account) bool {
		_, invs, err := s.stations.Keys(a)
		return err == nil && slices.ContainsFunc(invs, func(i stationkeys.Invitation) bool { return !i.Expires.After(s.now()) })
	}
	if !slices.ContainsFunc(s.stations.List, expired) {
		return
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, roothelper.Timeout+5*time.Second)
	defer cancel()
	res, err := s.helper.SweepInvitations(ctx)
	fields := auditlog.Fields{ClientUID: uint32(os.Getuid()), Action: auditlog.OperationHelperStationSweep}
	if err != nil {
		s.record(fields, start, controlError(s.helperError(err)).Code)
		return
	}
	for _, id := range res.Removed {
		if control.ValidStationID(id) {
			fields.Station = id
			s.record(fields, start, "")
		}
	}
}
