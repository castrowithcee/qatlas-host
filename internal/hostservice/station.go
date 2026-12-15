package hostservice

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

// maxStationConns bounds the connections of one channel of the control stations served at once. Each channel has its
// own count, so control stations never take the place of an administrator or of a station of the other role.
const maxStationConns = 2

// stationMaxRequest bounds one request of the control station account; a question carries no arguments, a pairing
// or a swap of the key one key.
const stationMaxRequest = 1 << 10

// stationRequest is everything a request of the control station account may hold; any other field refuses it.
// Only control.StationPairCommand and control.StationRekeyCommand carry arguments.
type stationRequest struct {
	V       int             `json:"v"`
	Command string          `json:"command"`
	Args    json.RawMessage `json:"args,omitempty"`
	Station string          `json:"station"`
}

// stationAccount is an account of the control stations with the home that holds its key file.
type stationAccount struct {
	control.StationAccount
	home string
}

// stationAccounts returns the accounts of control.StationAccounts; homes replaces their homes by role.
func stationAccounts(homes map[string]string) []stationAccount {
	var out []stationAccount
	for _, a := range control.StationAccounts() {
		out = append(out, stationAccount{a, cmp.Or(homes[a.Role], a.Home())})
	}
	return out
}

// stationOf returns the control station account with the user ID uid per the passwd file as it is now, which is all
// that decides about the role of a station. Any doubt means none, one ID for two accounts included, and root never is
// one.
func (s *server) stationOf(uid uint32) (stationAccount, bool) {
	var found []stationAccount
	for _, a := range s.stations {
		id, ok, err := s.db.UID(a.User)
		if err != nil {
			return stationAccount{}, false
		}
		if ok && id == uid {
			found = append(found, a)
		}
	}
	if uid == 0 || len(found) != 1 {
		return stationAccount{}, false
	}
	return found[0], true
}

// stationListed reports whether the control station id has a line in the key file of the account right now. The
// file is read at every request, so removing the line also ends a session that is open; any doubt about the file
// means no.
func (s *server) stationListed(account stationAccount, id string) bool {
	keys, _, err := s.stationKeys(account)
	return err == nil && slices.ContainsFunc(keys, func(k stationkeys.Key) bool { return k.ID == id })
}

// stationKeys returns the stations and invitations in the key file of the account.
func (s *server) stationKeys(account stationAccount) ([]stationkeys.Key, []stationkeys.Invitation, error) {
	return stationkeys.Read(account.home, account.Role, s.stationOwner)
}

// stationKeysOrNone is stationKeys for an account that may not be set up, which has none.
func (s *server) stationKeysOrNone(account stationAccount) ([]stationkeys.Key, []stationkeys.Invitation, error) {
	keys, invs, err := s.stationKeys(account)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	return keys, invs, err
}

// stationList lists the control stations of the key files with the time of their latest access, which the action
// log holds. An account without a key file has none. It names no key and no path.
func (s *server) stationList(c *call) (any, error) {
	if err := decodeArgs(c.args, &struct{}{}); err != nil {
		return nil, err
	}
	res := control.StationListResult{Stations: []control.StationInfo{}}
	var ids []string
	for _, account := range s.stations {
		keys, _, err := s.stationKeysOrNone(account)
		if err != nil {
			s.log.Warn("the key file of the control stations cannot be read", "role", account.Role, "error", err.Error())
			return nil, errors.New("the key file of the control stations cannot be read")
		}
		for _, k := range keys {
			ids = append(ids, k.ID)
			res.Stations = append(res.Stations, control.StationInfo{ID: k.ID, Role: account.Role, Fingerprint: k.Fingerprint()})
		}
	}
	last, err := auditlog.LastByStation(s.logDir, ids)
	if err != nil {
		return nil, fmt.Errorf("read the action log: %w", err)
	}
	for i, id := range ids {
		if t, ok := last[id]; ok {
			res.Stations[i].LastAccess = &t
		}
	}
	return res, nil
}

// serveStations opens the channels of the control stations by role and serves them until ctx ends; the returned
// function waits for that.
func (s *server) serveStations(ctx context.Context, channels map[string]localipc.ServiceEndpoint) (wait func()) {
	var waits []func()
	for _, account := range s.stations {
		if ep, ok := channels[account.Role]; ok {
			waits = append(waits, s.serveStationChannel(ctx, account.Role, ep))
		}
	}
	return func() {
		for _, w := range waits {
			w()
		}
	}
}

// serveStationChannel is serveStations for the channel ep of role. Without its directory, which belongs to the setup
// of control stations, and on any failure to open it, the service goes on without the channel.
func (s *server) serveStationChannel(ctx context.Context, role string, ep localipc.ServiceEndpoint) (wait func()) {
	if _, err := os.Lstat(ep.Dir); errors.Is(err, fs.ErrNotExist) {
		s.log.Info("no channel for control stations, none is set up", "role", role)
		return func() {}
	}
	l, err := ep.ListenWith(localipc.ListenOptions{Refused: s.refused})
	if err != nil {
		s.log.Warn("the channel for control stations cannot be opened, the service goes on without it", "role", role, "error", err.Error())
		return func() {}
	}
	done := make(chan struct{})
	go func() { defer close(done); s.serve(ctx, l, role) }()
	return func() { <-done }
}

// serveStation answers the requests of the control station account with the user ID uid, one per line, until the peer
// ends, a request fails to read or the account is gone. It grants the questions of control.StationQuestion and the
// swap of the own key only.
func (s *server) serveStation(ctx context.Context, conn net.Conn, uid uint32, account stationAccount) {
	br := bufio.NewReaderSize(conn, 4096)
	for first := true; ; first = false {
		wait := control.IdleTimeout
		if first {
			wait = control.ReadTimeout
		}
		_ = conn.SetReadDeadline(time.Now().Add(wait))
		raw, err := control.ReadFrame(br, stationMaxRequest)
		start := time.Now()
		if err != nil {
			s.readFailed(ctx, conn, uid, start, err)
			return
		}
		if now, ok := s.stationOf(uid); !ok || now.Role != account.Role {
			s.refuse(conn, uid, start, control.ErrNoAccess())
			return
		}
		fields, code, resp, keep := s.dispatchStation(uid, account, raw)
		s.record(fields, start, code)
		if !s.respond(conn, resp) {
			return
		}
		if !keep {
			linger(conn)
			return
		}
	}
}

// dispatchStation answers one request of a control station account and returns the fields of its log entry, which
// name the control station once its id has a valid form, and its error code, empty for success. A question
// outside the list is refused alike whether the service knows the command or not; a pairing goes to stationPair, a
// swap of the key to stationRekey.
func (s *server) dispatchStation(uid uint32, account stationAccount, raw []byte) (fields auditlog.Fields, code string, resp control.Response, keep bool) {
	fields = auditlog.Fields{ClientUID: uid, Action: auditlog.OperationControlRequest}
	fail := func(e *control.Error, keep bool) (auditlog.Fields, string, control.Response, bool) {
		return fields, e.Code, failure(e), keep
	}
	var req stationRequest
	if control.DecodeStrict(raw, &req) != nil || !control.ValidStationID(req.Station) ||
		(len(req.Args) > 0 && req.Command != control.StationPairCommand && req.Command != control.StationRekeyCommand) {
		return fail(control.NewError(control.CodeBadRequest, "request is not a valid question"), false)
	}
	fields.Station = req.Station
	if req.Command == control.StationPairCommand {
		return s.stationPair(fields, account, req)
	}
	if !s.stationListed(account, req.Station) {
		fields.Action = auditlog.OperationControlRefuse
		return fail(control.ErrNotAllowed(), false)
	}
	if req.Command == control.StationRekeyCommand {
		return s.stationRekey(fields, account, req)
	}
	if req.V != control.Version {
		return fail(control.NewError(control.CodeVersion,
			fmt.Sprintf("protocol version %d is not supported; this service speaks version %d", req.V, control.Version)), false)
	}
	cmd, ok := s.commands.Lookup(req.Command)
	if !ok || !control.StationQuestion(req.Command) || cmd.AccessFor(nil).Class != control.ClassRead {
		fields.Action = auditlog.OperationControlRefuse
		return fail(control.ErrNotAllowed(), true)
	}
	fields.Action = s.actions[req.Command]
	if resp = s.run(cmd, &call{uid: uid, forStation: true}); resp.Error != nil {
		return fields, resp.Error.Code, resp, true
	}
	return fields, "", resp, true
}
