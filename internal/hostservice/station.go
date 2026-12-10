package hostservice

import (
	"bufio"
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

// maxStationConns bounds the connections of the channel of the control stations served at once. They have their
// own count, so control stations never take the place of an administrator.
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

// isStation reports whether uid is the control station account, control.StationUser, per the passwd file as it is
// now. Any doubt means no, and root never is.
func (s *server) isStation(uid uint32) bool {
	id, ok, err := s.db.UID(control.StationUser)
	return err == nil && ok && uid != 0 && id == uid
}

// stationListed reports whether the control station id has a line in the key file of the account right now. The
// file is read at every request, so removing the line also ends a session that is open; any doubt about the file
// means no.
func (s *server) stationListed(id string) bool {
	keys, err := stationkeys.Read(s.stationHome, s.stationOwner)
	return err == nil && slices.ContainsFunc(keys, func(k stationkeys.Key) bool { return k.ID == id })
}

// stationList lists the control stations of the key file with the time of their latest access, which the action
// log holds. A host without the key file has none. It names no key and no path.
func (s *server) stationList(c *call) (any, error) {
	if err := decodeArgs(c.args, &struct{}{}); err != nil {
		return nil, err
	}
	keys, err := stationkeys.Read(s.stationHome, s.stationOwner)
	if errors.Is(err, fs.ErrNotExist) {
		keys, err = nil, nil
	}
	if err != nil {
		s.log.Warn("the key file of the control stations cannot be read", "error", err.Error())
		return nil, errors.New("the key file of the control stations cannot be read")
	}
	ids := make([]string, len(keys))
	for i, k := range keys {
		ids[i] = k.ID
	}
	last, err := auditlog.LastByStation(s.logDir, ids)
	if err != nil {
		return nil, fmt.Errorf("read the action log: %w", err)
	}
	res := control.StationListResult{Stations: make([]control.StationInfo, 0, len(keys))}
	for _, k := range keys {
		info := control.StationInfo{ID: k.ID, Role: control.StationRoleRead, Fingerprint: k.Fingerprint()}
		if t, ok := last[k.ID]; ok {
			info.LastAccess = &t
		}
		res.Stations = append(res.Stations, info)
	}
	return res, nil
}

// serveStations opens the channel of the control stations and serves it until ctx ends; the returned function
// waits for that. Without its directory, which belongs to the setup of control stations, and on any failure to
// open it, the service goes on without the channel.
func (s *server) serveStations(ctx context.Context, ep *localipc.ServiceEndpoint) (wait func()) {
	if ep == nil {
		return func() {}
	}
	if _, err := os.Lstat(ep.Dir); errors.Is(err, fs.ErrNotExist) {
		s.log.Info("no channel for control stations, none is set up")
		return func() {}
	}
	l, err := ep.ListenWith(localipc.ListenOptions{Refused: s.refused})
	if err != nil {
		s.log.Warn("the channel for control stations cannot be opened, the service goes on without it", "error", err.Error())
		return func() {}
	}
	done := make(chan struct{})
	go func() { defer close(done); s.serve(ctx, l, true) }()
	return func() { <-done }
}

// serveStation answers the requests of the control station account uid, one per line, until the peer ends, a
// request fails to read or the account is gone. It grants the questions of control.StationQuestion and the swap of
// the own key only.
func (s *server) serveStation(ctx context.Context, conn net.Conn, uid uint32) {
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
		if !s.isStation(uid) {
			s.refuse(conn, uid, start, control.ErrNoAccess())
			return
		}
		fields, code, resp, keep := s.dispatchStation(uid, raw)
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

// dispatchStation answers one request of the control station account and returns the fields of its log entry,
// which name the control station once its id has a valid form, and its error code, empty for success. A question
// outside the list is refused alike whether the service knows the command or not; a pairing goes to stationPair, a
// swap of the key to stationRekey.
func (s *server) dispatchStation(uid uint32, raw []byte) (fields auditlog.Fields, code string, resp control.Response, keep bool) {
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
		return s.stationPair(fields, req)
	}
	if !s.stationListed(req.Station) {
		fields.Action = auditlog.OperationControlRefuse
		return fail(control.ErrNotAllowed(), false)
	}
	if req.Command == control.StationRekeyCommand {
		return s.stationRekey(fields, req)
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
