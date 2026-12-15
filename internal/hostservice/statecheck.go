package hostservice

import (
	"path/filepath"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

// StateRefusals returns every format number refusal, damaged file or read error of the files that hold the state
// of the host service in stateDir, in the order of the files. It changes nothing, so it also runs while the
// service does not. A new file with a format number belongs here, or 'qhost doctor' cannot name it.
func StateRefusals(stateDir string) []error {
	var errs []error
	if err := notifier.CheckHostFormat(stateDir); err != nil {
		errs = append(errs, err)
	}
	if err := notifier.CheckFollowAllowFormat(stateDir); err != nil {
		errs = append(errs, err)
	}
	if err := formatnum.CheckFile(filepath.Join(stateDir, profileSourceFile), "schema", profileSourceSchema); err != nil {
		errs = append(errs, err)
	}
	return append(errs, pairings.CheckFormat(stateDir)...)
}

// stateCheck answers state.check with the refusals of StateRefusals for the state directory.
func (s *server) stateCheck(*call) (any, error) {
	res := control.StateCheckResult{Refusals: []control.StateRefusal{}}
	for _, err := range StateRefusals(s.stateDir) {
		res.Refusals = append(res.Refusals, control.RefusalOf(err))
	}
	return res, nil
}
