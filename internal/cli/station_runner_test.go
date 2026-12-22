package cli

import (
	"os"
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

// The runner knows the actions of the groups and no other one, whatever a permission says.
func TestStationRunnerKnowsTheActionsOfTheGroupsOnly(t *testing.T) {
	r, err := newStationRunner(nil)
	if err != nil {
		t.Fatal(err)
	}
	registry := r.Changes(nil, "desk").Registry
	for _, g := range stationperms.Groups() {
		for _, action := range stationperms.Actions(g) {
			if _, ok := registry.Lookup(action); !ok {
				t.Errorf("no action %s", action)
			}
		}
	}
	for _, action := range []string{"user.add", "control.permission-add", "state.set-aside", "file.write"} {
		if _, ok := registry.Lookup(action); ok {
			t.Errorf("the runner knows %s", action)
		}
	}
}
