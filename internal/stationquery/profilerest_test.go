package stationquery

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestAProposalOfTheWaitingChangesStaysMarked(t *testing.T) {
	for _, rest := range []bool{true, false} {
		if got := readStationProfile(&control.StationProfile{Layer: "role", Rest: rest}); got == nil || got.Rest != rest {
			t.Errorf("rest %v: %+v", rest, got)
		}
	}
}
