package service_test

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func lastOf(t *testing.T, h *harness) control.BackupDumpsLastResult {
	t.Helper()
	var res control.BackupDumpsLastResult
	if err := h.call(control.BackupDumpsLastCommand, nil, &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func TestDumpsLastShowsTheSettingBeforeAnyRunAndTheStateAfterIt(t *testing.T) {
	f := &copyBackups{}
	fd := &fakeDocker{}
	h := settingHarness(t, f, "version: 1\nbackup:\n  paths: [data/db]\n  database: stop\n", fd)
	res := lastOf(t, h)
	if !res.Finished.IsZero() {
		t.Fatalf("a run is shown before any: %+v", res)
	}
	for _, s := range res.Stacks {
		if s.Stack == "plain-stack" && (s.Way != control.DumpWayStop || s.State != "") {
			t.Fatalf("before a run: %+v", s)
		}
	}
	if err := h.call(control.BackupDumpsCommand, nil, new(control.BackupDumpsResult)); err != nil {
		t.Fatal(err)
	}
	res = lastOf(t, h)
	var found bool
	for _, s := range res.Stacks {
		if s.Stack == "plain-stack" {
			found = true
			if s.Way != control.DumpWayStop || s.State != control.DumpSaved || s.DowntimeMillis != 1500 || res.Finished.IsZero() {
				t.Fatalf("after a run: %+v", s)
			}
		}
	}
	if !found {
		t.Fatalf("no plain-stack in %+v", res)
	}
}

func TestDumpsLastNamesTheDumpByImageAndTheFilesOtherwise(t *testing.T) {
	fd := &fakeDocker{}
	h := settingHarness(t, &copyBackups{}, "version: 1\nbackup:\n  paths: [data/db]\n", fd)
	fd.list = []docker.Container{dbContainer("0000000000c1", "plain-stack", "db", "postgres:16", h.dir+"/plain-stack")}
	for _, s := range lastOf(t, h).Stacks {
		if s.Stack == "plain-stack" && (s.Way != control.DumpWayDump || len(s.Kinds) != 1 || s.Kinds[0] != "postgresql") {
			t.Fatalf("with a database image: %+v", s)
		}
	}
	fd.list = nil
	for _, s := range lastOf(t, h).Stacks {
		if s.Way != control.DumpWayFiles {
			t.Fatalf("without a database: %+v", s)
		}
	}
}
