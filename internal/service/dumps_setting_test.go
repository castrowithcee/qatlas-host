package service_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/service/servicetest"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// copyBackups adds what the dumps need for backup.database to the fake backups.
type copyBackups struct {
	fakeBackups
	copyErr error
}

func (f *copyBackups) RunCommand(_ context.Context, st stacks.Stack, _ backup.Logger, w io.Writer) error {
	f.rec("command " + st.Name)
	if f.copyErr != nil {
		return f.copyErr
	}
	_, err := io.WriteString(w, "output of the command")
	return err
}

func (f *copyBackups) CopyStopped(_ context.Context, st stacks.Stack, _ backup.Logger, save backup.Saver) (time.Duration, error) {
	f.rec("copy " + st.Name)
	err := save("path-0.tar", func(w io.Writer) error { _, err := io.WriteString(w, "tar"); return err })
	if err == nil {
		err = f.copyErr
	}
	return 1500 * time.Millisecond, err
}

func settingHarness(t *testing.T, f *copyBackups, plainRules string, fd *fakeDocker) *harness {
	t.Helper()
	return boundWith(t, &fakeDeployer{}, map[string]string{servicetest.Settings("plain-stack"): plainRules},
		withDocker(fd), func(c *service.Config) { c.Backups = f; c.DumpExec = (&fakeDumps{}).exec })
}

func dumpOf(res control.BackupDumpsResult, stack, kind string) (control.DumpInfo, bool) {
	for _, d := range res.Dumps {
		if d.Stack == stack && d.Kind == kind {
			return d, true
		}
	}
	return control.DumpInfo{}, false
}

func TestDumpsStopCopyOfAStackWithTheSettingStopReportsTheDowntime(t *testing.T) {
	f := &copyBackups{}
	h := settingHarness(t, f, "version: 1\nbackup:\n  paths: [data/db]\n  database: stop\n", &fakeDocker{})
	var res control.BackupDumpsResult
	if err := h.call(control.BackupDumpsCommand, nil, &res); err != nil {
		t.Fatal(err)
	}
	d, ok := dumpOf(res, "plain-stack", control.DumpKindCopy)
	if !ok || d.State != control.DumpSaved || d.DowntimeMillis != 1500 || d.Size != 3 || len(res.Dumps) != 1 {
		t.Fatalf("result %+v", res)
	}
	if b, _ := os.ReadFile(filepath.Join(h.state, "dumps", "plain-stack", "path-0.tar")); string(b) != "tar" {
		t.Fatalf("the copy holds %q", b)
	}
}

func TestDumpsLeaveAStackWithoutTheSettingAloneAndDropItsOldCopy(t *testing.T) {
	f := &copyBackups{}
	h := settingHarness(t, f, "version: 1\nbackup:\n  paths: [data/db]\n", &fakeDocker{})
	old := filepath.Join(h.state, "dumps", "plain-stack")
	if err := os.MkdirAll(old, 0o700); err != nil || os.WriteFile(filepath.Join(old, "path-0.tar"), []byte("old"), 0o600) != nil {
		t.Fatal(err)
	}
	var res control.BackupDumpsResult
	if err := h.call(control.BackupDumpsCommand, nil, &res); err != nil || len(res.Dumps) != 0 || len(f.got()) != 0 {
		t.Fatalf("%+v, %v, %v", res, err, f.got())
	}
	if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the old copy stays: %v", err)
	}
}

func TestDumpsCommandSettingKeepsTheOutputAndAFailureKeepsNothing(t *testing.T) {
	f := &copyBackups{}
	rules := "version: 1\nbackup:\n  command: [dump-it]\n  database: command\n"
	h := settingHarness(t, f, rules, &fakeDocker{})
	var res control.BackupDumpsResult
	if err := h.call(control.BackupDumpsCommand, nil, &res); err != nil {
		t.Fatal(err)
	}
	if d, ok := dumpOf(res, "plain-stack", control.DumpKindCommand); !ok || d.State != control.DumpSaved || d.File != filepath.Join(h.state, "dumps", "plain-stack", "command.out") {
		t.Fatalf("result %+v", res)
	}
	f.copyErr = errors.New("exit status 3")
	res = control.BackupDumpsResult{}
	if err := h.call(control.BackupDumpsCommand, nil, &res); err != nil {
		t.Fatal(err)
	}
	if d, _ := dumpOf(res, "plain-stack", control.DumpKindCommand); d.State != control.DumpFailed || d.Error == "" {
		t.Fatalf("result %+v", res)
	}
	if _, err := os.Stat(filepath.Join(h.state, "dumps", "plain-stack")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("an older output stands in for the failed one: %v", err)
	}
}

func TestDumpsStackWithAKnownDatabaseAndTheSettingGetsBoth(t *testing.T) {
	f := &copyBackups{}
	fd := &fakeDocker{}
	h := settingHarness(t, f, "version: 1\nbackup:\n  paths: [data/db]\n  database: stop\n", fd)
	fd.list = []docker.Container{dbContainer("0000000000c2", "plain-stack", "db", "mariadb:11", filepath.Join(h.dir, "plain-stack"))}
	var res control.BackupDumpsResult
	if err := h.call(control.BackupDumpsCommand, nil, &res); err != nil {
		t.Fatal(err)
	}
	_, db := dumpOf(res, "plain-stack", "mariadb")
	_, cp := dumpOf(res, "plain-stack", control.DumpKindCopy)
	if !db || !cp || len(res.Dumps) != 2 {
		t.Fatalf("result %+v", res)
	}
}

func TestDumpsSettingIsLeftAloneForAStackWithItsBackupsOff(t *testing.T) {
	f := &copyBackups{}
	h := settingHarness(t, f, "version: 1\nbackup:\n  enabled: false\n  database: stop\n", &fakeDocker{})
	var res control.BackupDumpsResult
	if err := h.call(control.BackupDumpsCommand, nil, &res); err != nil || len(res.Dumps) != 0 || len(f.got()) != 0 {
		t.Fatalf("%+v, %v, %v", res, err, f.got())
	}
}
