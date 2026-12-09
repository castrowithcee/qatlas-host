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
func (s *server) stationRekey(fields auditlog.Fields, req stationRequest) (auditlog.Fields, string, control.Response, bool) {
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
	if e := s.rekeyable(req.Station, a.Key); e != nil {
		return refuse(e)
	}
	ctx, cancel := helperContext()
	defer cancel()
	if err := s.helper.RekeyStation(ctx, req.Station, a.Key); err != nil {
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

// rekeyable returns why the station id may not swap its key for key now, or nil. The key file must hold exactly one
// line of the id, with an ssh-ed25519 key and the role read as pairing writes it, and key may be no key of the file,
// an invitation and the own key included. Any doubt about the file means no station.
func (s *server) rekeyable(id, key string) *control.Error {
	keys, invs, err := stationkeys.ReadAll(s.stationHome, s.stationOwner)
	own := slices.DeleteFunc(slices.Clone(keys), func(k stationkeys.Key) bool { return k.ID != id })
	switch {
	case err != nil || len(own) == 0:
		return control.ErrNotAllowed()
	case len(own) > 1 || own[0].Type != "ssh-ed25519" || own[0].Comment != "role=read":
		return control.ErrNotRekeyable()
	case slices.ContainsFunc(keys, func(k stationkeys.Key) bool { return k.Key == key }) ||
		slices.ContainsFunc(invs, func(i stationkeys.Invitation) bool { return i.Key == key }):
		return control.ErrBadKey()
	}
	return nil
}
