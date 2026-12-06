package service

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// registerStateCheck registers state.check, which answers the refusals of the state in stateDir as 'qhost doctor'
// finds them by reading the files.
func registerStateCheck(r *control.Registry, stateDir string) error {
	return r.Register(control.StateCheckCommand, reading(func(context.Context, json.RawMessage) (any, error) {
		res := control.StateCheckResult{Refusals: []control.StateRefusal{}}
		for _, err := range StateRefusals(stateDir) {
			res.Refusals = append(res.Refusals, control.RefusalOf(err))
		}
		return res, nil
	}))
}
