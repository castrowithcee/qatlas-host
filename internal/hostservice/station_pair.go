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
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

// inviteSweepEvery is how often the service looks for expired invitations of control stations.
const inviteSweepEvery = time.Hour

// stationPair answers a pairing of the control station account: the permanent key of the station the request
// names takes the place of its invitation. A pairing is the last request of its connection.
//
// The id comes from the forced command of the key line, which sshd sets; it serves attribution and the log. The
// only right a single-use key gets is to trade exactly its own invitation, while it is valid, for one key. An
// invitation is no station, so it answers no question (stationListed). The service cannot write the key file,
// which belongs to root: the root helper does, and checks the invitation again.
func (s *server) stationPair(fields auditlog.Fields, req stationRequest) (auditlog.Fields, string, control.Response, bool) {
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
	var a control.StationPairArgs
	if control.DecodeStrict(req.Args, &a) != nil || !stationkeys.ValidEd25519(a.Key) {
		return refuse(control.ErrBadKey())
	}
	if e := s.pairable(req.Station, a.Key); e != nil {
		return refuse(e)
	}
	ctx, cancel := helperContext()
	defer cancel()
	if err := s.helper.PairStation(ctx, req.Station, a.Key); err != nil {
		var he *roothelper.Error
		switch {
		case errors.As(err, &he) && he.Code == roothelper.CodeNoInvitation:
			return refuse(control.ErrNoInvitation())
		case errors.As(err, &he) && (he.Code == roothelper.CodeKeyInUse || he.Code == roothelper.CodeInvalidRequest):
			return refuse(control.ErrBadKey())
		}
		return fail(controlError(s.helperError(err)))
	}
	result, err := json.Marshal(control.StationPairResult{ID: req.Station})
	if err != nil {
		return fail(control.NewError(control.CodeInternal, "internal error"))
	}
	return fields, "", control.Response{V: control.Version, OK: true, Result: result}, false
}

// pairable returns why the station id may not register key now, or nil. The key file must hold a valid invitation
// of the id and no station of it, and key may be no key of the file, the single-use key of the invitation
// included. Any doubt about the file means no invitation.
func (s *server) pairable(id, key string) *control.Error {
	keys, invs, err := stationkeys.ReadAll(s.stationHome, s.stationOwner)
	valid := func(i stationkeys.Invitation) bool { return i.ID == id && i.Expires.After(s.now()) }
	if err != nil || !slices.ContainsFunc(invs, valid) || slices.ContainsFunc(keys, func(k stationkeys.Key) bool { return k.ID == id }) {
		return control.ErrNoInvitation()
	}
	if slices.ContainsFunc(keys, func(k stationkeys.Key) bool { return k.Key == key }) ||
		slices.ContainsFunc(invs, func(i stationkeys.Invitation) bool { return i.Key == key }) {
		return control.ErrBadKey()
	}
	return nil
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
// the key file free of it.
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

// sweepInvitations asks the root helper to remove the expired invitations, but only when the key file holds one, so
// a host without them never calls the helper. Each removed invitation is an entry with the id of its station; the
// client of the entries is the service itself.
func (s *server) sweepInvitations(ctx context.Context) {
	_, invs, err := stationkeys.ReadAll(s.stationHome, s.stationOwner)
	if err != nil || !slices.ContainsFunc(invs, func(i stationkeys.Invitation) bool { return !i.Expires.After(s.now()) }) {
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
