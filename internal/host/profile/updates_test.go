package profile

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

func TestUpdatesAreComparedWithTheHostAndPlanned(t *testing.T) {
	on := pkgmgr.AutoUpdates{Supported: true, Installed: true, Active: true}
	off := pkgmgr.AutoUpdates{Supported: true}
	step := Step{Action: "demo.setup", Args: []string{"install"}}
	for name, c := range map[string]struct {
		want    string
		have    pkgmgr.AutoUpdates
		status  Status
		message string
		planned bool
	}{
		"wanted and on":            {"true", on, StatusFits, "fits", false},
		"wanted and off":           {"true", off, StatusDiffers, UpdatesOff, true},
		"not wanted and off":       {"false", off, StatusFits, "fits", false},
		"not wanted but on":        {"false", on, StatusDiffers, UpdatesOn, false},
		"wanted, not supported":    {"true", pkgmgr.AutoUpdates{}, StatusDiffers, UpdatesUnsupported, false},
		"not wanted or supported ": {"false", pkgmgr.AutoUpdates{}, StatusFits, "fits", false},
	} {
		t.Run(name, func(t *testing.T) {
			e := Env{Updates: func(context.Context) (pkgmgr.AutoUpdates, error) { return c.have, nil },
				SetUpUpdates: func(_ context.Context, have pkgmgr.AutoUpdates) (Step, error) {
					if have.Active != c.have.Active || have.Installed != c.have.Installed {
						t.Errorf("planned for %+v", have)
					}
					return step, nil
				}}
			data := []byte("format: 1\nupdates: {automatic: " + c.want + "}\n")
			r, err := CheckHost(context.Background(), data, Options{}, e)
			if err != nil || len(r.Entries) != 1 || r.Entries[0].Status != c.status || r.Entries[0].Message != c.message || !r.Fits() {
				t.Fatalf("%+v, %v", r, err)
			}
			root, err := parseRoot(data)
			if err != nil {
				t.Fatal(err)
			}
			p, _ := plannerOf("updates", blocks)
			steps, err := p.Plan(context.Background(), e, valueOf(root, "updates"), c.have)
			if err != nil || (len(steps) == 1) != c.planned || c.planned && (steps[0].Action != step.Action || !slices.Equal(steps[0].Args, step.Args)) {
				t.Fatalf("steps %+v, %v", steps, err)
			}
		})
	}
}

func TestAHostThatCannotBeReadIsNamedAndAnInvalidEntryIsNotCompared(t *testing.T) {
	var reads int
	e := Env{Updates: func(context.Context) (pkgmgr.AutoUpdates, error) {
		reads++
		return pkgmgr.AutoUpdates{}, errors.New("demo failure")
	}}
	r, err := CheckHost(context.Background(), []byte("format: 1\nupdates: {automatic: true}\n"), Options{}, e)
	if err != nil || r.Entries[0].Status != StatusUnread || reads != 1 {
		t.Fatalf("%+v, %v, %d reads", r, err, reads)
	}
	r, err = CheckHost(context.Background(), []byte("format: 1\nupdates: {automatic: 3}\n"), Options{}, e)
	if err != nil || r.Entries[0].Status != StatusInvalid || reads != 1 {
		t.Fatalf("%+v, %v, %d reads", r, err, reads)
	}
}
