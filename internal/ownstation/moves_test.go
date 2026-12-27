package ownstation

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/station"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// TestAMoveOfTheOwnStationLiesInTheVaultAndGoesOnWithTheNextProcess moves nothing by itself: only a call goes on.
func TestAMoveOfTheOwnStationLiesInTheVaultAndGoesOnWithTheNextProcess(t *testing.T) {
	s, dir, _ := created(t)
	files := core(t, s).Hosts.Files
	key, err := pairings.LoadOrCreateKey(files)
	ok(t, err)
	a, b := pairclienttest.StartHandoverHost(t, key.PublicKey(), control.EngineSystem), pairclienttest.StartHandoverHost(t, key.PublicKey(), control.EngineSystem)
	for _, h := range []*pairclienttest.HandoverHost{a, b} {
		ok(t, pairings.Open(files).Add(h.Pairing("office")))
	}
	none := func(string) {}
	m, err := core(t, s).StartMove(control.ControlMovePreviewArgs{Source: stationquery.Name(a.Pairing("")), Target: stationquery.Name(b.Pairing("")),
		Stacks: []control.ControlMoveStack{{Stack: pairclienttest.HandoverStack}}}, none)
	ok(t, err)
	if m.Background {
		t.Error("the move claims to go on by itself")
	}
	until := func(c *station.Station, step string) control.ControlMoveProgress {
		t.Helper()
		var now control.ControlMove
		testwait.Until(t, time.Minute, "the step "+step, func() bool {
			var err error
			now, err = c.ContinueMove(control.ControlMoveArgs{ID: m.ID}, none)
			ok(t, err)
			return now.Stacks[0].Step == step
		})
		return now.Stacks[0]
	}
	at := until(core(t, s), control.MoveStepApproveExport)
	s.Close()
	a.Export(at.Handover, []byte("an invented archive"))
	next := openAt(t, dir)
	ok(t, next.Unlock(passphrase))
	if got := until(core(t, next), control.MoveStepApproveImport); got.Handover != at.Handover || len(a.Handovers(pairclienttest.HandoverStack)) != 1 {
		t.Fatalf("%+v, before %s", got, at.Handover)
	}
	b.Import(at.Handover, control.HandoverOutcomeDone, a)
	until(core(t, next), control.MoveStepApproveRemoval)
	a.Begin(at.Handover)
	a.Done(at.Handover, control.HandoverDoneArgs{Outcome: control.HandoverOutcomeDone})
	if got := until(core(t, next), control.MoveStepOver); got.Result != control.MoveResultMoved || len(got.Todo) == 0 {
		t.Fatalf("%+v", got)
	}
	ok(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.Contains(path, "moves") {
			t.Errorf("the move lies outside of the vault: %s", path)
		}
		return err
	}))
}
