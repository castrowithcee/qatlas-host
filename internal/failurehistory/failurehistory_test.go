package failurehistory

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/runtimedb"
)

func TestRestartsAreCountedPerContainerSinceATime(t *testing.T) {
	rt, err := runtimedb.Open(filepath.Join(t.TempDir(), runtimedb.File))
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	s, ctx := New(rt), context.Background()
	now := time.Date(2030, 1, 10, 3, 0, 0, 0, time.UTC)
	add := func(ago time.Duration, stack string, names ...string) {
		t.Helper()
		if err := s.AddRestarts(ctx, now.Add(-ago), stack, names); err != nil {
			t.Fatal(err)
		}
	}
	add(8*24*time.Hour, "shop", "shop-web-1")
	add(6*24*time.Hour, "shop", "shop-web-1", "shop-db-1")
	add(time.Hour, "shop", "shop-web-1")
	add(time.Hour, "blog", "blog-app-1")
	if err := s.AddFailures(ctx, now, "shop", []string{"shop-db-1"}); err != nil {
		t.Fatal(err)
	}
	want := func(want map[Container]int) {
		t.Helper()
		got, err := s.Restarts(ctx, now.AddDate(0, 0, -7))
		if err != nil || len(got) != len(want) {
			t.Fatalf("restarts = %v, %v, want %v", got, err, want)
		}
		for c, n := range want {
			if got[c] != n {
				t.Fatalf("restarts = %v, want %v", got, want)
			}
		}
	}
	want(map[Container]int{{"shop", "shop-web-1"}: 2, {"shop", "shop-db-1"}: 1, {"blog", "blog-app-1"}: 1})
	if err := s.Forget(ctx, "shop"); err != nil {
		t.Fatal(err)
	}
	want(map[Container]int{{"blog", "blog-app-1"}: 1})
	var left int
	if err := rt.DB().QueryRow("SELECT count(*) FROM container_failures").Scan(&left); err != nil || left != 0 {
		t.Fatalf("failures left = %d, %v", left, err)
	}
}
