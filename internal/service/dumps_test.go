package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/dbdump"
	"github.com/castrowithcee/qatlas-host/internal/service"
)

// fakeDumps stands in for docker exec: it records the calls and answers each container with its dump or error.
type fakeDumps struct {
	mu    sync.Mutex
	calls []string
	fail  map[string]error
}

func (f *fakeDumps) exec(_ context.Context, container string, argv []string, out io.Writer) error {
	f.mu.Lock()
	f.calls = append(f.calls, container+" "+strings.Join(argv[:2], " "))
	err := f.fail[container]
	f.mu.Unlock()
	if err != nil {
		return err
	}
	_, werr := io.WriteString(out, "dump of "+container)
	return werr
}

func dbContainer(id, stack, service, image, dir string) docker.Container {
	c := running(id, stack+"-"+service+"-1", map[string]string{lblProject: stack, lblDir: dir, "com.docker.compose.service": service})
	c.Image = image
	return c
}

func dumpsHarness(t *testing.T, f *fakeDumps, fd *fakeDocker) *harness {
	t.Helper()
	return boundWith(t, nil, nil, withDocker(fd), func(c *service.Config) { c.DumpExec = f.exec })
}

func TestDumpsCoverTheKnownDatabasesOfTheOwnStacksOnly(t *testing.T) {
	f := &fakeDumps{fail: map[string]error{"0000000000c2": errors.New("exit status 1: access denied")}}
	fd := &fakeDocker{}
	h := dumpsHarness(t, f, fd)
	demo, plain := filepath.Join(h.dir, "demo-stack"), filepath.Join(h.dir, "plain-stack")
	stopped := dbContainer("0000000000c3", "plain-stack", "cache", "redis:7", plain)
	stopped.State = "exited"
	fd.list = []docker.Container{
		dbContainer("0000000000c1", "demo-stack", "db", "postgres:16", demo),
		dbContainer("0000000000c2", "plain-stack", "db", "mariadb:11", plain),
		stopped,
		dbContainer("0000000000c4", "demo-stack", "app", "registry.example.test/demo/app:1", demo),
		dbContainer("0000000000c5", "other", "db", "postgres:16", "/srv/other"),
	}
	var res control.BackupDumpsResult
	err := h.call(control.BackupDumpsCommand, nil, &res)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"0000000000c1 sh -c", "0000000000c2 sh -c"}; !slices.Equal(f.calls, want) {
		t.Fatalf("dumped %v, want %v", f.calls, want)
	}
	dir := filepath.Join(h.state, "dumps")
	checkDumps(t, res, dir)
	checkKeptResult(t, dir)

	// A database that is gone takes its dump along: the folder holds the last run only.
	fd.list = fd.list[1:]
	if err := h.call(control.BackupDumpsCommand, nil, &res); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 || entries[0].Name() != dbdump.ResultFile {
		t.Fatalf("the folder holds %v", entries)
	}
}

func checkDumps(t *testing.T, res control.BackupDumpsResult, dir string) {
	t.Helper()
	got := map[string]control.DumpInfo{}
	for _, d := range res.Dumps {
		got[d.Stack+"/"+d.Service] = d
	}
	if d := got["demo-stack/db"]; d.State != control.DumpSaved || d.Kind != "postgresql" || d.File != filepath.Join(dir, "demo-stack", "db.sql") || d.Size == 0 {
		t.Errorf("postgres dump = %+v", d)
	}
	if d := got["plain-stack/db"]; d.State != control.DumpFailed || !strings.Contains(d.Error, "access denied") {
		t.Errorf("failed dump = %+v", d)
	}
	if d := got["plain-stack/cache"]; d.State != control.DumpSkipped || d.Kind != "redis" {
		t.Errorf("stopped dump = %+v", d)
	}
	if len(res.Dumps) != 3 || res.Dir != dir {
		t.Fatalf("result = %+v", res)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "demo-stack", "db.sql")); string(b) != "dump of 0000000000c1" {
		t.Fatalf("the dump holds %q", b)
	}
}

func checkKeptResult(t *testing.T, dir string) {
	t.Helper()
	var kept struct {
		Format int                `json:"format"`
		Dumps  []control.DumpInfo `json:"dumps"`
	}
	b, err := os.ReadFile(filepath.Join(dir, dbdump.ResultFile))
	if err != nil || json.Unmarshal(b, &kept) != nil || kept.Format != 1 || len(kept.Dumps) != 3 {
		t.Fatalf("kept result %s, %v", b, err)
	}
}

func TestDumpsAreUnavailableWithoutAWayIntoTheContainers(t *testing.T) {
	h := boundWith(t, nil, nil, withDocker(&fakeDocker{}))
	wantCode(t, h.call(control.BackupDumpsCommand, nil, nil), control.CodeNoBackups)
	wantCode(t, h.call(control.BackupDumpsCommand, map[string]string{"stack": "demo-stack"}, nil), control.CodeBadRequest)
}
