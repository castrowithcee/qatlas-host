package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/cgroup"
	"github.com/castrowithcee/qatlas-host/internal/containermetrics"
	"github.com/castrowithcee/qatlas-host/internal/runtimedb"
)

// A complete removal takes the stored container metrics of the stack and leaves those of the others.
func TestRemoveTakesTheContainerMetricsOfTheStack(t *testing.T) {
	r, _ := fullRig(t)
	rt, err := runtimedb.Open(filepath.Join(t.TempDir(), runtimedb.File))
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	store := containermetrics.New(rt)
	at := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	if _, err := store.Write(context.Background(), at, []containermetrics.Sample{
		{Stack: "shop", Container: "shop-web-1", ID: "aaaa", Stats: cgroup.Stats{Pids: 1}},
		{Stack: "blog", Container: "blog-app-1", ID: "bbbb", Stats: cgroup.Stats{Pids: 1}}}); err != nil {
		t.Fatal(err)
	}
	r.metrics = store
	r.mustRemove(false)
	left, err := store.Read(context.Background(), "", at.Add(-time.Hour), at.Add(time.Hour))
	if err != nil || len(left) != 1 || left[0].Stack != "blog" {
		t.Fatalf("left = %+v, %v", left, err)
	}
}
