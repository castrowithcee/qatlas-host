package uninstall

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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
