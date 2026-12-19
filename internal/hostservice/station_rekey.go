package hostservice

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

// stationRekey answers a swap of the key of a listed control station: the new key of the request takes the place of
// the key in the one line of the station the request names. It is the last request of its connection.
//
// The id comes from the forced command of the line sshd accepted the login with, so the right is holding the old
// key and the id only finds that line. The service cannot write the key file, which belongs to root: the root helper
// does, and checks the line and the key again.
func (s *server) stationRekey(fields auditlog.Fields, account stationkeys.Account, req control.StationRequest) (auditlog.Fields, string, control.Response, bool) {
	fields.Action = auditlog.OperationControlRekey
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
	var a control.StationRekeyArgs
	if control.DecodeStrict(req.Args, &a) != nil || !stationkeys.ValidEd25519(a.Key) {
		return refuse(control.ErrBadKey())
	}
	if e := s.rekeyable(account, req.Station, a.Key); e != nil {
		return refuse(e)
	}
	ctx, cancel := helperContext()
	defer cancel()
	if err := s.helper.RekeyStation(ctx, req.Station, a.Key, account.Role); err != nil {
		var he *roothelper.Error
		switch {
		case errors.As(err, &he) && he.Code == roothelper.CodeNoStation:
			return refuse(control.ErrNotRekeyable())
		case errors.As(err, &he) && (he.Code == roothelper.CodeKeyInUse || he.Code == roothelper.CodeInvalidRequest):
			return refuse(control.ErrBadKey())
		}
		return fail(controlError(s.helperError(err)))
	}
	result, err := json.Marshal(control.StationRekeyResult{ID: req.Station, Fingerprint: stationkeys.Key{Key: a.Key}.Fingerprint()})
	if err != nil {
		return fail(control.NewError(control.CodeInternal, "internal error"))
	}
	return fields, "", control.Response{V: control.Version, OK: true, Result: result}, false
}

// rekeyable returns why the station id may not swap its key for key now, or nil. The key file of the account must hold
// exactly one line of the id, with an ssh-ed25519 key and its role as pairing writes it, and key may be no key of any
// key file of the stations, an invitation and the own key included. Any doubt about a file means no station.
func (s *server) rekeyable(account stationkeys.Account, id, key string) *control.Error {
	keys, _, err := s.stations.Keys(account)
	own := slices.DeleteFunc(slices.Clone(keys), func(k stationkeys.Key) bool { return k.ID != id })
	if err != nil || len(own) == 0 {
		return control.ErrNotAllowed()
	}
	if _, paired := own[0].Paired(account.Role); len(own) > 1 || own[0].Type != "ssh-ed25519" || !paired {
		return control.ErrNotRekeyable()
	}
	for _, a := range s.stations.List {
		keys, invs, err := s.stations.KeysOrNone(a)
		switch {
		case err != nil:
			return control.ErrNotAllowed()
		case holdsKey(keys, invs, key):
			return control.ErrBadKey()
		}
	}
	return nil
}
