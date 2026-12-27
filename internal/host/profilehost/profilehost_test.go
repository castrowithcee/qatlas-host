package profilehost

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

func noPackages() pkgmgr.Env {
	return pkgmgr.Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte("ID=plan9\n")}}}
}

func TestTheUpdatesAreSetUpAtTheirPlaceOfTheSchedule(t *testing.T) {
	place := Place{Days: []string{"tue", "wed"}, Start: 5*60 + 30, Zone: "UTC"}
	e := Env(noPackages, func() (Place, error) { return place, nil }, nil, Areas{}, nil, SSH{}, Firewall{})
	a, err := e.Updates(context.Background())
	if err != nil || a.Supported {
		t.Fatalf("%+v, %v", a, err)
	}
	for _, installed := range []bool{true, false} {
		step, err := e.SetUpUpdates(context.Background(), pkgmgr.AutoUpdates{Supported: true, Installed: installed})
		want := hostchange.AutoSetupArgs(hostchange.AutoSetupRequest{Select: pkgmgr.SelectSecurity, Days: place.Days,
			Start: place.Start, Zone: place.Zone, Install: !installed})
		if err != nil || step.Action != hostchange.ActionUpdatesAutoSetup || !slices.Equal(step.Args, want) {
			t.Fatalf("step %+v, %v, want %v", step, err, want)
		}
		if _, err := hostproposal.Default().Check(step.Action, step.Args, nil); err != nil {
			t.Errorf("the step cannot be proposed: %v", err)
		}
	}
}

func TestAnUnreadableSchedulePlansNothing(t *testing.T) {
	for name, place := range map[string]func() (Place, error){
		"none": nil, "unreadable": func() (Place, error) { return Place{}, errors.New("demo failure") },
	} {
		if step, err := Env(noPackages, place, nil, Areas{}, nil, SSH{}, Firewall{}).SetUpUpdates(context.Background(), pkgmgr.AutoUpdates{Supported: true}); err == nil {
			t.Errorf("%s: planned %+v", name, step)
		}
	}
}
