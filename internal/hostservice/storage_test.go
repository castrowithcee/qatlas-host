package hostservice

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/usagehistory"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// storageRig is a server with a running history on a seeded state directory; readBase+1500 raw intervals is
// its clock.
type storageRig struct {
	dir string
	s   *server
	st  storage
}

func newStorageRig(t *testing.T, cfg usagehistory.Config) storageRig {
	t.Helper()
	dir := t.TempDir()
	seedHistory(t, dir, cfg, 1500, 5)
	c := runningCollector(t, dir, cfg, historyHooks{})
	logDir := LogDir(dir)
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		t.Fatal(err)
	}
	s := &server{history: c, now: c.now, logDir: logDir, historyCfg: usagehistory.NewSettings(dir),
		commandSwitch: proposals.NewCommandSwitch(dir)}
	store := proposals.New(dir, "", c.now, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	return storageRig{dir: dir, s: s, st: storage{s: s, props: store}}
}

func (r storageRig) writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(r.dir, path), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestStorageOverviewNamesEveryStoreWithSizeOldestAndRetention(t *testing.T) {
	cfg := usagehistory.DefaultConfig()
	r := newStorageRig(t, cfg)
	r.writeFile(t, "logs/2025-12-01.jsonl", "{}\n")
	r.writeFile(t, "logs/2025-12-05.jsonl", "{}\n")
	r.writeFile(t, "notify-channels.json", "{\"schema\":1}\n")
	if _, err := r.s.historyCfg.Update(func(*usagehistory.Config) {}); err != nil {
		t.Fatal(err)
	}
	if err := r.s.commandSwitch.Set(true); err != nil {
		t.Fatal(err)
	}
	v, err := r.st.overview(nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]control.StorageInfo{}
	for _, info := range v.(control.StorageResult).Stores {
		if info.Name == "" {
			t.Errorf("%s has no name", info.Key)
		}
		got[info.Key] = info
	}
	for _, key := range []string{"metrics.db", "usage-history.json", "logs", "proposals", "proposal-commands.json", "notify-channels.json"} {
		if _, ok := got[key]; !ok {
			t.Errorf("the overview lacks %s", key)
		}
	}
	checkOverview(t, got, cfg)
}

func checkOverview(t *testing.T, got map[string]control.StorageInfo, cfg usagehistory.Config) {
	t.Helper()
	m := got["metrics.db"]
	if m.SizeBytes == 0 || m.Oldest == nil || !m.Oldest.Equal(readBase) || m.Retention.Seconds != int64(cfg.Hours/time.Second) {
		t.Errorf("metrics.db = %+v", m)
	}
	l := got["logs"]
	if l.SizeBytes != 6 || l.Oldest == nil || l.Oldest.Format(time.DateOnly) != "2025-12-01" || l.Retention.Seconds != 90*86400 {
		t.Errorf("logs = %+v", l)
	}
	if p := got["proposals"]; p.Oldest != nil || p.Retention.None() {
		t.Errorf("proposals = %+v", p)
	}
	for _, key := range []string{"usage-history.json", "proposal-commands.json", "notify-channels.json"} {
		if g := got[key]; g.SizeBytes == 0 || !g.Retention.None() || g.Oldest != nil {
			t.Errorf("%s = %+v", key, g)
		}
	}
}

func TestStorageCleanupDeletesOnlyExpiredAndShrinksTheDatabase(t *testing.T) {
	r := newStorageRig(t, usagehistory.Config{Enabled: true, Raw: time.Minute, Minutes: time.Hour, Hours: 48 * time.Hour})
	// The first file is older than 90 days; the second is inside the retention.
	r.s.now = func() time.Time { return time.Date(2030, 4, 2, 12, 0, 0, 0, time.UTC) }
	r.writeFile(t, "logs/2030-01-01.jsonl", "{}\n")
	r.writeFile(t, "logs/2030-01-02.jsonl", "{}\n")
	r.s.storageFree = func(string) (uint64, error) { return 1 << 40, nil }
	before, _ := r.st.overview(nil)
	v, err := r.st.cleanup(nil)
	if err != nil {
		t.Fatal(err)
	}
	freed := map[string]control.StorageCleanupInfo{}
	for _, c := range v.(control.StorageCleanupResult).Stores {
		freed[c.Key] = c
		if c.Code != "" {
			t.Errorf("%s: %s %s", c.Key, c.Code, c.Message)
		}
	}
	if freed["metrics.db"].FreedBytes <= 0 || freed["logs"].FreedBytes != 3 {
		t.Errorf("freed = %+v", freed)
	}
	after, _ := r.st.overview(nil)
	b, a := sizeOf(before, "metrics.db"), sizeOf(after, "metrics.db")
	if a >= b || b-a != freed["metrics.db"].FreedBytes {
		t.Errorf("metrics.db was %d and is %d, freed %d", b, a, freed["metrics.db"].FreedBytes)
	}
}

func sizeOf(v any, key string) int64 {
	for _, s := range v.(control.StorageResult).Stores {
		if s.Key == key {
			return s.SizeBytes
		}
	}
	return -1
}

func TestStorageCleanupReportsTooLittleFreeSpaceBeforeCompacting(t *testing.T) {
	r := newStorageRig(t, usagehistory.Config{Enabled: true, Raw: time.Minute, Minutes: time.Hour, Hours: 48 * time.Hour})
	r.s.storageFree = func(string) (uint64, error) { return 1, nil }
	v, err := r.st.cleanup(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := v.(control.StorageCleanupResult).Stores[0]
	if m.Key != "metrics.db" || m.Code != control.CodeNoSpace || m.Message == "" {
		t.Fatalf("metrics.db = %+v", m)
	}
}

func TestOnlyRootCleansUpAndTheCleanupIsLogged(t *testing.T) {
	var peer atomic.Uint32
	e := startAs(t, &peer)
	for uid, code := range map[uint32]string{4100: control.CodeNotRoot, 4102: control.CodeNotAdmin} {
		peer.Store(uid)
		wantCode(t, e.do(control.StorageCleanupCommand, nil, nil), code)
	}
	peer.Store(4100)
	var list control.StorageResult
	if err := e.do(control.StorageCommand, nil, &list); err != nil || len(list.Stores) == 0 {
		t.Fatalf("overview = %+v, %v", list, err)
	}
	peer.Store(0)
	var res control.StorageCleanupResult
	if err := e.do(control.StorageCleanupCommand, nil, &res); err != nil || len(res.Stores) == 0 {
		t.Fatalf("cleanup = %+v, %v", res, err)
	}
	var cleanups int
	for _, rec := range e.entries(t) {
		if rec.Entry.Action == auditlog.OperationStorageCleanup && rec.Entry.Result == auditlog.ResultSuccess {
			cleanups++
		}
	}
	if cleanups != 1 {
		t.Fatalf("%d cleanup entries in the log", cleanups)
	}
}
