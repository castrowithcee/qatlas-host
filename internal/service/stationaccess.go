package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-kit/configfile"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	// stationAccessFile tells, in the state directory, whether the instance of a user who is no administrator answers
	// the control stations of the host.
	stationAccessFile = "station-access.json"
	// stationAccessSchema is the format number of station-access.json.
	stationAccessSchema = 1
)

type stationAccessDoc struct {
	Schema int  `json:"schema"`
	On     bool `json:"on"`
}

func openStationAccess(stateDir string) (*configfile.Store[stationAccessDoc], error) {
	path := filepath.Join(stateDir, stationAccessFile)
	return configfile.NewStore(path, configfile.Codec[stationAccessDoc]{
		Validate: func(d stationAccessDoc) error {
			return formatnum.Check(path, "schema", d.Schema, stationAccessSchema)
		},
		Encode: func(d stationAccessDoc) ([]byte, error) { return json.MarshalIndent(d, "", "  ") },
		Decode: func(b []byte) (d stationAccessDoc, err error) {
			if err := formatnum.CheckJSON(path, "schema", b, stationAccessSchema); err != nil {
				return d, err
			}
			dec := json.NewDecoder(bytes.NewReader(b))
			dec.DisallowUnknownFields()
			return d, dec.Decode(&d)
		},
	})
}

// always reports whether the service belongs to the administrators of the host, per the group database as it is now:
// that of the system engine, or the instance of a user in the group of the administrators. Any doubt means no.
func (s *stationService) always() bool {
	if !rootlessEngine(s.engine) {
		return true
	}
	admin, err := s.db.InAdminGroup(strings.TrimPrefix(s.engine, control.RootlessEngine))
	return err == nil && admin
}

// open reports whether the service answers control stations now. A switch that cannot be read is off.
func (s *stationService) open() bool {
	if s.always() {
		return true
	}
	d, _, err := s.access.LoadVersioned()
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		s.log.Warn("the switch for the control stations cannot be read, it counts as off", "error", err.Error())
	}
	return err == nil && d.On
}

func (s *stationService) info() control.StationAccessInfo {
	return control.StationAccessInfo{On: s.open(), Always: s.always()}
}

func (s *stationService) handleAccessShow(_ context.Context, raw json.RawMessage) (any, error) {
	if err := decodeArgs(raw, &struct{}{}); err != nil {
		return nil, err
	}
	return s.info(), nil
}

func (s *stationService) handleAccessSet(_ context.Context, raw json.RawMessage) (any, error) {
	var a control.StationAccessArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if a.On == nil {
		return nil, control.NewError(control.CodeBadRequest, "on is required")
	}
	if s.always() {
		return nil, control.NewError(control.CodeInvalid, "this deploy service belongs to the administrators of the host and always answers its control stations")
	}
	if _, err := s.access.Update(func(stationAccessDoc) (stationAccessDoc, error) {
		return stationAccessDoc{Schema: stationAccessSchema, On: *a.On}, nil
	}); err != nil {
		s.log.Error("the switch for the control stations cannot be stored", "error", err.Error())
		return nil, control.NewError(control.CodeInternal, "the switch for the control stations cannot be stored; see the service log")
	}
	return s.info(), nil
}
