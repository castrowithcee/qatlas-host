package hostservice

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/usagehistory"
)

func noTicks(time.Duration) (<-chan time.Time, func()) { return make(chan time.Time), func() {} }

func seconds(d time.Duration) *int64 { v := int64(d / time.Second); return &v }

func TestOnlyRootChangesTheHistorySettings(t *testing.T) {
	var peer atomic.Uint32
	e := startAs(t, &peer)
	off := false
	for uid, code := range map[uint32]string{4100: control.CodeNotRoot, 4102: control.CodeNotAdmin} {
		peer.Store(uid)
		wantCode(t, e.do(control.HostUsageHistorySetCommand, control.HostUsageHistorySetArgs{Enabled: &off}, nil), code)
	}
	peer.Store(4100)
	var got control.HostUsageHistorySettings
	if err := e.do(control.HostUsageHistorySettingsCommand, nil, &got); err != nil || got != settingsResult(usagehistory.DefaultConfig()) {
		t.Fatalf("settings = %+v, %v", got, err)
	}
	peer.Store(0)
	wantCode(t, e.do(control.HostUsageHistorySetCommand, map[string]any{"enabled": false, "x": 1}, nil), control.CodeBadRequest)
	wantCode(t, e.do(control.HostUsageHistorySetCommand, control.HostUsageHistorySetArgs{}, nil), control.CodeBadRequest)
}

func TestHistorySettingsAreCheckedAndStored(t *testing.T) {
	var peer atomic.Uint32
	e := startAs(t, &peer)
	peer.Store(0)
	raw := 2 * time.Hour
	var got control.HostUsageHistorySettings
	if err := e.do(control.HostUsageHistorySetCommand, control.HostUsageHistorySetArgs{RawSeconds: seconds(raw)}, &got); err != nil {
		t.Fatal(err)
	}
	if want := settingsResult(usagehistory.Config{Enabled: true, Raw: raw, Minutes: 7 * 24 * time.Hour, Hours: 365 * 24 * time.Hour}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	// Out of bounds and out of order are refused and change nothing.
	wantCode(t, e.do(control.HostUsageHistorySetCommand, control.HostUsageHistorySetArgs{RawSeconds: seconds(30 * 24 * time.Hour)}, nil), control.CodeBadRequest)
	wantCode(t, e.do(control.HostUsageHistorySetCommand, control.HostUsageHistorySetArgs{MinuteSeconds: seconds(time.Hour)}, nil), control.CodeBadRequest)
	var after control.HostUsageHistorySettings
	if err := e.do(control.HostUsageHistorySettingsCommand, nil, &after); err != nil || after != got {
		t.Fatalf("after = %+v, %v", after, err)
	}
}

// historyOnDisk starts a service that reads its settings file, with a store that counts how often it opens.
func historyOnDisk(t *testing.T, seed string) (e env, opened *atomic.Int32, file string) {
	t.Helper()
	opened = &atomic.Int32{}
	e = startCfg(t, func(net.Conn) (uint32, error) { return 0, nil }, func(dir string, c *Config) {
		file = filepath.Join(dir, usagehistory.SettingsFile)
		if seed != "" {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(seed), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		c.History = nil
		c.history = historyHooks{Ticker: noTicks, Open: func(string, usagehistory.Config) (historyStore, error) {
			opened.Add(1)
			return &fakeStore{}, nil
		}}
	})
	return e, opened, file
}

func waitNoHistory(t *testing.T, e env, part string) {
	t.Helper()
	for range 400 {
		err := e.do(control.HostUsageHistoryCommand, nil, nil)
		if ce, ok := err.(*control.Error); ok && ce.Code == control.CodeNoHistory && strings.Contains(ce.Message, part) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("usage.history never answered with no-history and %q", part)
}

func TestRunningCollectorFollowsASetAtOnce(t *testing.T) {
	e, opened, _ := historyOnDisk(t, "")
	waitOpenedCount(t, opened, 1)
	off := false
	if err := e.do(control.HostUsageHistorySetCommand, control.HostUsageHistorySetArgs{Enabled: &off}, nil); err != nil {
		t.Fatal(err)
	}
	waitNoHistory(t, e, "turned off")
	on := true
	if err := e.do(control.HostUsageHistorySetCommand, control.HostUsageHistorySetArgs{Enabled: &on}, nil); err != nil {
		t.Fatal(err)
	}
	waitOpenedCount(t, opened, 2)
}

func waitOpenedCount(t *testing.T, n *atomic.Int32, want int32) {
	t.Helper()
	for range 400 {
		if n.Load() == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("opened %d times, want %d", n.Load(), want)
}

func TestUnreadableSettingsFileRunsWithoutHistoryAndIsNeverReplaced(t *testing.T) {
	const doc = `{"schema":2,"enabled":true}`
	e, opened, file := historyOnDisk(t, doc)
	waitNoHistory(t, e, file)
	if err := e.status(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.logs.String(), file) {
		t.Fatalf("the service log does not name the file:\n%s", e.logs.String())
	}
	err := e.do(control.HostUsageHistorySettingsCommand, nil, nil)
	if ce, ok := err.(*control.Error); !ok || ce.Code != control.CodeNoHistory || !strings.Contains(ce.Message, file) {
		t.Fatalf("settings err = %v", err)
	}
	off := false
	wantCode(t, e.do(control.HostUsageHistorySetCommand, control.HostUsageHistorySetArgs{Enabled: &off}, nil), control.CodeNoHistory)
	if got, _ := os.ReadFile(file); string(got) != doc {
		t.Fatalf("the file changed: %s", got)
	}
	if opened.Load() != 0 {
		t.Fatalf("the store was opened %d times", opened.Load())
	}
}

func TestSettingsFileIsReadAtStart(t *testing.T) {
	e, opened, _ := historyOnDisk(t, `{"schema":1,"enabled":false,"raw_seconds":86400,"minute_seconds":604800,"hour_seconds":31536000}`)
	var got control.HostUsageHistorySettings
	if err := e.do(control.HostUsageHistorySettingsCommand, nil, &got); err != nil || got.Enabled {
		t.Fatalf("settings = %+v, %v", got, err)
	}
	waitNoHistory(t, e, "turned off")
	if opened.Load() != 0 {
		t.Fatal("a turned-off history was opened without a database")
	}
}

func TestTurnedOffHistoryStillPrunesAnExistingDatabase(t *testing.T) {
	r := newRig(t, usagehistory.DefaultConfig())
	if err := os.WriteFile(r.c.path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	r.c.SetConfig(usagehistory.Config{Enabled: false, Raw: time.Hour, Minutes: 24 * time.Hour, Hours: 7 * 24 * time.Hour})
	r.waitOpened(t, 2)
	r.waitRead = false
	r.tick(r.measure, 2) // no measurement while off
	r.tick(r.prune, 1)
	r.stop()
	if len(r.store.pruned) != 1 || len(r.store.batches) != 0 {
		t.Fatalf("pruned %v, batches %v", r.store.pruned, r.store.batches)
	}
}
