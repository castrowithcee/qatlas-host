package service_test

import (
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/service"
)

// oneBackup is a backup store with a single backup of a stack.
type oneBackup struct {
	service.Backups
	created time.Time
}

func (b oneBackup) List(stack string) ([]backup.Meta, error) {
	return []backup.Meta{{ID: "20200101T000000Z-aaaa", Stack: stack, Created: b.created}}, nil
}

// storageFixture seeds a state directory with expired and fresh entries of every store that has a
// retention, and starts a service on it.
type storageFixture struct {
	h          *harness
	p          *peers
	old, fresh time.Time
	staleCache string
	freshCache string
	staleLog   string
	freshLog   string
}

func newStorageFixture(t *testing.T) *storageFixture {
	t.Helper()
	f := &storageFixture{p: &peers{}, old: time.Now().AddDate(0, 0, -400).UTC().Truncate(time.Second), fresh: time.Now()}
	h := newHarness(t)
	f.h = h
	// The service prunes its caches and logs when it starts, so the entries are seeded once it runs.
	h.run(nil, withPeers(t, f.p, &atomic.Pointer[control.Registry]{}), func(c *service.Config) {
		c.Backups = oneBackup{created: f.old}
	})
	write := func(path, content string, mtime time.Time) string {
		path = filepath.Join(h.state, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, mtime, mtime); err != nil {
			t.Fatal(err)
		}
		return path
	}
	f.staleCache = write("changelog-cache/old_repo.json", `{"version":3,"repo":"old/repo"}`, f.old)
	f.freshCache = write("changelog-cache/new_repo.json", `{"version":3,"repo":"new/repo"}`, f.fresh)
	f.staleLog = write(fmt.Sprintf("service-log/%020d.jsonl", f.old.UnixNano()), "{\"schema\":1}\n", f.old)
	f.freshLog = write(fmt.Sprintf("service-log/%020d.jsonl", f.fresh.Add(-time.Hour).UnixNano()), "{\"schema\":1}\n", f.fresh)
	write("backups/demo-stack/data", "0123456789", f.fresh)
	write("sizes.json", `{"schema":1,"stacks":{}}`, f.fresh)
	return f
}

func (f *storageFixture) overview(t *testing.T) map[string]control.StorageInfo {
	t.Helper()
	var res control.StorageResult
	if err := f.h.call(control.StorageCommand, nil, &res); err != nil {
		t.Fatal(err)
	}
	got := map[string]control.StorageInfo{}
	for _, s := range res.Stores {
		if s.Name == "" {
			t.Errorf("%s has no name", s.Key)
		}
		got[s.Key] = s
	}
	return got
}

func TestInstanceStorageOverviewNamesEveryStoreWithSizeOldestAndRetention(t *testing.T) {
	f := newStorageFixture(t)
	got := f.overview(t)
	for _, key := range []string{"deploy/state.json", "deploy/runs", "audit", "service-log", "backups", "changelog-cache", "sizes.json", "runtime.db"} {
		if _, ok := got[key]; !ok {
			t.Errorf("the overview lacks %s", key)
		}
	}
	f.checkRetained(t, got)
	if r := got["deploy/state.json"]; r.Retention.Count != 50 {
		t.Errorf("deploy/state.json = %+v", r)
	}
	if r := got["runtime.db"]; r.SizeBytes == 0 || r.Oldest != nil {
		t.Errorf("runtime.db = %+v", r)
	}
	if s := got["sizes.json"]; s.SizeBytes == 0 || !s.Retention.None() {
		t.Errorf("sizes.json = %+v", s)
	}
}

func (f *storageFixture) checkRetained(t *testing.T, got map[string]control.StorageInfo) {
	t.Helper()
	for key, want := range map[string]control.StorageRetention{
		"audit":           {Seconds: 90 * 86400},
		"service-log":     {Seconds: 14 * 86400, Count: 5, Detail: "files of 1 MiB"},
		"changelog-cache": {Seconds: 30 * 86400},
		"backups":         {Detail: "per stack rules"},
	} {
		if got[key].Retention != want {
			t.Errorf("%s keeps %+v, want %+v", key, got[key].Retention, want)
		}
	}
	for _, key := range []string{"service-log", "backups", "changelog-cache"} {
		if o := got[key].Oldest; got[key].SizeBytes == 0 || o == nil || !o.Equal(f.old) {
			t.Errorf("%s = %+v, want oldest %v", key, got[key], f.old)
		}
	}
}

func TestInstanceStorageCleanupDeletesOnlyExpiredAndNeedsRoot(t *testing.T) {
	f := newStorageFixture(t)
	exists := func(path string) bool { _, err := os.Stat(path); return err == nil }

	f.p.as(exampleAdmin)
	wantCode(t, f.h.call(control.StorageCleanupCommand, nil, nil), control.CodeNotRoot)
	if !exists(f.staleCache) || !exists(f.staleLog) {
		t.Fatal("a refused cleanup deleted data")
	}
	f.overview(t) // an administrator without root may read

	f.p.as(0)
	var res control.StorageCleanupResult
	if err := f.h.call(control.StorageCleanupCommand, nil, &res); err != nil {
		t.Fatal(err)
	}
	freed := map[string]control.StorageCleanupInfo{}
	for _, s := range res.Stores {
		freed[s.Key] = s
		if s.Code != "" {
			t.Errorf("%s: %s %s", s.Key, s.Code, s.Message)
		}
	}
	if _, ok := freed["runtime.db"]; !ok {
		t.Error("the cleanup does not report the runtime data")
	}
	if freed["service-log"].FreedBytes == 0 || freed["changelog-cache"].FreedBytes == 0 {
		t.Errorf("freed = %+v", freed)
	}
	if _, ok := freed["backups"]; ok {
		t.Error("the cleanup reports backups, which follow their own rules")
	}
	if exists(f.staleCache) || exists(f.staleLog) {
		t.Error("an expired file is still there")
	}
	if !exists(f.freshCache) || !exists(f.freshLog) {
		t.Error("a file inside its retention was deleted")
	}
}
