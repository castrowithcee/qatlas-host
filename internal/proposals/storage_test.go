package proposals

import (
	"os"
	"testing"
	"time"
)

func TestCleanupRemovesOnlyProposalsPastTheRetention(t *testing.T) {
	h := newHarness(t)
	old, err := h.submit(admin, kindExample, okContent)
	if err != nil {
		t.Fatal(err)
	}
	h.now = h.now.Add(20 * 24 * time.Hour)
	recent, err := h.submit(admin, kindExample, `{"name":"example-two"}`)
	if err != nil {
		t.Fatal(err)
	}
	u, err := h.p.Usage()
	if err != nil || u.Size == 0 || u.Oldest.IsZero() || u.Keep != keep {
		t.Fatalf("usage = %+v, %v", u, err)
	}

	if freed, err := h.p.Cleanup(); err != nil || freed != 0 {
		t.Fatalf("freed %d, %v before the retention is over", freed, err)
	}
	h.now = h.now.Add(9 * 24 * time.Hour) // the first is now 29 days old
	freed, err := h.p.Cleanup()
	if err != nil || freed <= 0 {
		t.Fatalf("freed %d, %v", freed, err)
	}
	if _, err := os.Stat(h.p.path(old.ID)); !os.IsNotExist(err) {
		t.Fatalf("the old proposal is still there: %v", err)
	}
	if _, err := os.Stat(h.p.path(recent.ID)); err != nil {
		t.Fatalf("the recent proposal was removed: %v", err)
	}
}
