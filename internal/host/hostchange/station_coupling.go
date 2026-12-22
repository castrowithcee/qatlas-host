package hostchange

import (
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

// couplingsFile holds the marks of the couplings, which the deploy services hold their grants of control stations against; a
// variable so that tests can point it at a temporary file.
var couplingsFile = stationperms.CouplingsPath

// renewCoupling ends every grant that a deploy service gave the control station id, before its line changes. It is no part of
// the undo, so that a station which comes back this way has none.
func renewCoupling(id string) error {
	return stationperms.RenewCoupling(couplingsFile, uint32(stationKeysOwner), id)
}

func couplingsUnusable(err error) bool {
	return errors.Is(err, stationperms.ErrCouplings) || formatnum.Is(err)
}

// checkCouplings refuses an invitation that could not end the grants of an earlier station of the id.
func checkCouplings(id string) error {
	if _, err := stationperms.Coupling(couplingsFile, uint32(stationKeysOwner), id); err != nil {
		return Refusef("%v; as root, look at %s and move it aside or repair it, then repeat the change", err, couplingsFile)
	}
	return nil
}

// renewCouplings is renewCoupling for the stations of checked lines a restore adds or, with removing, takes away: as after
// an invitation, none has the grants an earlier station of its id had.
func renewCouplings(lines []string, role string, removing bool) error {
	for _, line := range lines {
		id, _, _, _ := parseStationLine(line, role)
		if err := renewCoupling(id); err != nil && (!removing || !couplingsUnusable(err)) {
			return err
		}
	}
	return nil
}
