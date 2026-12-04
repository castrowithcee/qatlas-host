package service

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// RefusalOf describes a refusal of StateRefusals for the wire: file, format numbers and kind, no content.
func RefusalOf(err error) control.StateRefusal {
	var fe *formatnum.Error
	var de *formatnum.DamagedError
	var pe *fs.PathError
	switch {
	case errors.As(err, &fe):
		return control.StateRefusal{File: fe.File, Kind: control.StateRefusalFormat, Field: fe.Field, Found: fe.Found,
			Present: fe.Present, Expected: fe.Expected}
	case errors.As(err, &de):
		return control.StateRefusal{File: de.File, Kind: control.StateRefusalDamaged}
	case errors.As(err, &pe):
		return control.StateRefusal{File: pe.Path, Kind: control.StateRefusalUnreadable, Reason: pe.Err.Error()}
	}
	return control.StateRefusal{Kind: control.StateRefusalOther, Reason: err.Error()}
}

// registerStateCheck registers state.check, which answers the refusals of the state in stateDir as 'qhost doctor'
// finds them by reading the files.
func registerStateCheck(r *control.Registry, stateDir string) error {
	return r.Register(control.StateCheckCommand, reading(func(context.Context, json.RawMessage) (any, error) {
		res := control.StateCheckResult{Refusals: []control.StateRefusal{}}
		for _, err := range StateRefusals(stateDir) {
			res.Refusals = append(res.Refusals, RefusalOf(err))
		}
		return res, nil
	}))
}
