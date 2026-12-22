package uninstall

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
)

// writeOrder writes the files below root and, with link, links the first one, the timer, into timers.target.wants.
func writeOrder(t *testing.T, root string, link bool, files ...string) {
	t.Helper()
	for _, p := range files {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("invented"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if link {
		full := filepath.Join(root, files[0])
		if err := os.MkdirAll(filepath.Join(filepath.Dir(full), "timers.target.wants"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(files[0], filepath.Join(filepath.Dir(full), "timers.target.wants", filepath.Base(full))); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUninstallRemovesTheOpenOrders(t *testing.T) {
	f, _, bystanders := newHost(t)
	const id = "20300102T030405.000000Z-abcdef"
	files := roothelper.OrderFiles(id)
	writeOrder(t, f.root, true, files[1:]...)
	// Only the stamp is left of a second order, as after a removal that stopped half way.
	const stale = "20300102T030406.000000Z-123456"
	stamp := roothelper.OrderFiles(stale)[3]
	keep := []string{"/etc/systemd/system/other.timer", "/var/lib/systemd/timers/stamp-other.timer"}
	writeOrder(t, f.root, false, append(keep, stamp)...)

	plan := apply(t, f, false)
	if !slices.Equal(plan.Orders, []string{id, stale}) || !strings.Contains(plan.Sentence(), "take back the changes "+id+", "+stale) {
		t.Errorf("orders %q, sentence %q", plan.Orders, plan.Sentence())
	}
	stop := slices.Index(f.ran, "systemctl stop qhost-revert-"+id+".timer")
	if stop < 0 || stop > slices.Index(f.ran, "systemctl daemon-reload") || slices.Contains(f.ran, "systemctl stop qhost-revert-"+stale+".timer") {
		t.Errorf("commands %q", f.ran)
	}
	for _, p := range append(files, stamp) {
		if exists(f.root, p) {
			t.Errorf("%s was not removed", p)
		}
	}
	for _, p := range append(keep, bystanders...) {
		if !exists(f.root, p) {
			t.Errorf("%s was removed", p)
		}
	}
}

func TestUninstallEndsTheDeadlineOfTheOpenEntries(t *testing.T) {
	f, _, _ := newHost(t)
	j, err := hostchange.OpenJournal(filepath.Join(f.root, hostchange.DefaultJournalDir), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	open := hostchange.Entry{ID: "20300102T030405.000000Z-abcdef", Time: now, Result: hostchange.ResultApplied, RevertAt: now.Add(time.Hour)}
	confirmed := hostchange.Entry{ID: "20300102T030406.000000Z-123456", Time: now, Result: hostchange.ResultApplied, RevertAt: now.Add(time.Hour), ConfirmedAt: now}
	// The process of this one ended before the change did.
	unfinished := hostchange.Entry{ID: "20300102T030408.000000Z-a1b2c3", Time: now, Result: hostchange.ResultPending, RevertAt: now.Add(time.Hour)}
	for _, e := range []hostchange.Entry{open, confirmed, unfinished} {
		if err := j.Write(e); err != nil {
			t.Fatal(err)
		}
		writeOrder(t, f.root, false, roothelper.OrderFiles(e.ID)[1:3]...)
	}
	// An order whose entry is gone needs nothing.
	writeOrder(t, f.root, false, roothelper.OrderFiles("20300102T030407.000000Z-654321")[1:3]...)

	plan := apply(t, f, false)
	if !strings.Contains(plan.Sentence(), "not taken back any more") {
		t.Errorf("sentence %q", plan.Sentence())
	}
	for _, id := range []string{open.ID, unfinished.ID} {
		got, err := j.Get(id)
		if err != nil || got.RevertEndedAt.IsZero() || got.RevertOpen() {
			t.Errorf("open entry %+v, err %v", got, err)
		}
	}
	if got, err := j.Get(confirmed.ID); err != nil || !got.RevertEndedAt.IsZero() {
		t.Errorf("confirmed entry %+v, err %v", got, err)
	}
}
