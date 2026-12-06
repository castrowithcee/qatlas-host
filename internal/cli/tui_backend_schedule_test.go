package cli

import (
	"context"
	"os"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

func TestTUIBackendScheduleReadsSetsAndFollowsTheDeploymentTime(t *testing.T) {
	useHostWindow(t)
	b := &engineBackend{}
	ctx := context.Background()
	starts := func() [3]string {
		t.Helper()
		info, err := b.Schedule(ctx)
		if err != nil || info.Problem != "" || len(info.Places) != 3 {
			t.Fatalf("schedule: %+v, %v", info, err)
		}
		return [3]string{info.Places[0].Start, info.Places[1].Start, info.Places[2].Start}
	}
	if got := starts(); got != [3]string{"01:00", "03:00", "05:00"} {
		t.Fatalf("default places %v", got)
	}
	info, err := b.ScheduleSet(ctx, tui.ScheduleSetArgs{Anchor: "02:00", Gap: "1h"})
	if err != nil || info.Gap != "1h" || info.Places[2].Start != "04:00" {
		t.Fatalf("set: %+v, %v", info, err)
	}
	// The deployment time moves the anchor, keeping the gap.
	if _, err := b.HostWindowSet(ctx, control.WindowSetArgs{Start: "06:00"}); err != nil {
		t.Fatal(err)
	}
	if got := starts(); got != [3]string{"05:00", "06:00", "07:00"} {
		t.Fatalf("places after the window set %v", got)
	}
	if _, err := b.ScheduleSet(ctx, tui.ScheduleSetArgs{Gap: "10m"}); err == nil {
		t.Fatal("a gap below the limit was accepted")
	}
}

func TestTUIBackendScheduleReportsAnUnreadableFileAsProblem(t *testing.T) {
	useHostWindow(t)
	file := scheduleFile()
	if err := os.WriteFile(file, []byte("{not json"), 0o640); err != nil {
		t.Fatal(err)
	}
	info, err := (&engineBackend{}).Schedule(context.Background())
	if err != nil || info.Problem == "" || len(info.Places) != 0 {
		t.Fatalf("schedule: %+v, %v", info, err)
	}
}
