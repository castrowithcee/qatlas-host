package hostservice

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// startProfileService starts a host service for the administrator with an invented host whose automatic updates are
// on or off as active says; reads counts the reads of it. A non-empty profile is in place before the start, and the
// call returns once the first comparison of the service reads the host, so that it cannot see a later change. It
// returns the folder of the profiles.
func startProfileService(t *testing.T, uid uint32, active *atomic.Bool, reads *atomic.Int32, profileText string) (env, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "profile")
	if profileText != "" {
		writeProfile(t, dir, profileText)
	}
	pe := profile.Env{
		Updates: func(context.Context) (pkgmgr.AutoUpdates, error) {
			reads.Add(1)
			return pkgmgr.AutoUpdates{Supported: true, Active: active.Load()}, nil
		},
		SetUpUpdates: func(context.Context, pkgmgr.AutoUpdates) (profile.Step, error) {
			return profile.Step{Action: "demo.setup", Args: []string{"one"}}, nil
		},
	}
	e := startWith(t, func(net.Conn) (uint32, error) { return uid, nil }, func(c *Config) { c.profileDir, c.profileEnv = dir, &pe })
	if profileText != "" {
		// The comparison holds the watch while it reads, so every later request waits for its result.
		testwait.Until(t, 10*time.Second, "the first comparison", func() bool { return reads.Load() > 0 })
	}
	return e, dir
}

func writeProfile(t *testing.T, dir, text string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, profile.LayerBase.File()), []byte(text), 0o640); err != nil {
		t.Fatal(err)
	}
}

func compareProfiles(t *testing.T, e env, refresh bool) control.ProfileCompareResult {
	t.Helper()
	var res control.ProfileCompareResult
	if err := e.do(control.ProfileCompareCommand, control.ProfileCompareArgs{Refresh: refresh}, &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func TestProfileCompareStaysSilentWithoutAProfileAndNamesADifference(t *testing.T) {
	var active atomic.Bool
	var reads atomic.Int32
	e, dir := startProfileService(t, 4100, &active, &reads, "")
	if res := compareProfiles(t, e, true); len(res.Blocks) != 0 || res.Problem != "" || reads.Load() != 0 {
		t.Fatalf("without a profile: %+v, %d reads", res, reads.Load())
	}
	writeProfile(t, dir, "format: 1\nupdates: {automatic: true}\n")
	res := compareProfiles(t, e, true)
	if len(res.Blocks) != 1 {
		t.Fatalf("%+v", res)
	}
	b := res.Blocks[0]
	if b.Block != "updates" || b.Layer != "base" || b.Status != string(profile.StatusDiffers) || len(b.Steps) != 1 || b.Steps[0].Action != "demo.setup" {
		t.Fatalf("block %+v", b)
	}
	for _, en := range e.entries(t) {
		if en.Entry.Action != auditlog.OperationProfileRead || en.Entry.Result != auditlog.ResultSuccess {
			t.Errorf("entry %+v", en.Entry)
		}
	}
}

func TestAChangeOfTheHostMakesTheNextReadCompareAgain(t *testing.T) {
	var active atomic.Bool
	var reads atomic.Int32
	e, _ := startProfileService(t, 0, &active, &reads, "format: 1\nupdates: {automatic: true}\n")
	var res control.ProfileCompareResult
	if err := e.do(control.ProfileCompareCommand, control.ProfileCompareArgs{Refresh: true}, &res); err != nil {
		t.Fatal(err)
	}
	active.Store(true)
	rec := control.HostRecordArgs{Action: "updates.auto-setup", JournalID: testJournalID, Result: control.HostResultApplied}
	if err := e.do(control.HostRecordCommand, rec, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.do(control.ProfileCompareCommand, nil, &res); err != nil || res.Blocks[0].Status != string(profile.StatusFits) {
		t.Fatalf("%+v, %v", res, err)
	}
}

func TestProfileCompareAnswersTheLastResultUntilARefresh(t *testing.T) {
	var active atomic.Bool
	var reads atomic.Int32
	e, dir := startProfileService(t, 4100, &active, &reads, "format: 1\nupdates: {automatic: true}\n")
	res := compareProfiles(t, e, true)
	active.Store(true)
	if res = compareProfiles(t, e, false); res.Blocks[0].Status != string(profile.StatusDiffers) {
		t.Fatalf("a read without refresh compared again: %+v", res)
	}
	if res = compareProfiles(t, e, true); res.Blocks[0].Status != string(profile.StatusFits) {
		t.Fatalf("after the change: %+v", res)
	}
	writeProfile(t, dir, "format: 1\ndemo: 1\n")
	if res = compareProfiles(t, e, true); res.Problem == "" || len(res.Blocks) != 0 {
		t.Fatalf("a profile that does not fit: %+v", res)
	}
}
