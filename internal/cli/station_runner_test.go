package cli

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

func TestStationRunnerNeedsRootAndTheConnectionOfItsSocket(t *testing.T) {
	code, _, errOut := run(t, stationRunnerCommand)
	if want := map[bool]string{true: "connection of its socket", false: "needs root"}[os.Geteuid() == 0]; code == 0 || !strings.Contains(errOut, want) {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
}

// Each runner knows the actions of its own groups and no other one, whatever a permission says.
func TestStationRunnerKnowsTheActionsOfItsGroupsOnly(t *testing.T) {
	for _, network := range []bool{false, true} {
		r, err := newStationRunner(network, nil)
		if err != nil {
			t.Fatal(err)
		}
		if r.Network != network {
			t.Errorf("network %v", r.Network)
		}
		var want []string
		for _, g := range stationperms.Groups() {
			for _, action := range stationperms.Actions(g) {
				if g != stationperms.GroupStacks && (g == stationperms.GroupUpdates || g == stationperms.GroupRecipes) == network {
					want = append(want, action)
				}
			}
		}
		slices.Sort(want)
		if got := r.Changes(nil, "desk").Registry.IDs(); !slices.Equal(got, want) {
			t.Errorf("network %v: actions %v, want %v", network, got, want)
		}
	}
}
