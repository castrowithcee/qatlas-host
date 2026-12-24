package cli

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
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
		if network {
			// What the run of a profile makes. The setup of a user, a key, SSH or the firewall is not even known here.
			want = []string{hostchange.ActionAreaOn, hostchange.ActionUpdatesAutoSetup}
		}
		for _, g := range stationperms.Groups() {
			for _, action := range stationperms.Actions(g) {
				if g != stationperms.GroupStacks && (g != stationperms.GroupServices) == network {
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

// Without a person behind sudo the hardening of SSH would only be shown, so an administrator with a key stands in.
func TestTheRunnerComparesForAnAdministratorWhoCouldApprove(t *testing.T) {
	useHostFixture(t, 0)
	if got := approvingAdmin(); got != 1000 {
		t.Errorf("UID %d", got)
	}
	hostEnv.accounts = func(bool) *hostadmin.Host { return &hostadmin.Host{} }
	if got := approvingAdmin(); got != 0 {
		t.Errorf("UID %d of a host without a readable administrator", got)
	}
}
