package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// answer calls the command, holds the answer to the size a client reads and decodes it.
func answer[T any](t *testing.T, f *fleet, command string, args any) (out T) {
	t.Helper()
	raw := f.call(command, args)
	if len(raw) > control.MaxStacksResponseBytes-envelopeReserve {
		t.Fatalf("%s answers %d bytes, more than a client reads", command, len(raw))
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// gitCalls runs fn and fails when it runs git more often than most: one process per stack holds the working copy for
// minutes.
func (f *fleet) gitCalls(t *testing.T, most int64, fn func()) {
	t.Helper()
	before := f.git.calls.Load()
	fn()
	if n := f.git.calls.Load() - before; n > most {
		t.Errorf("%d git calls for %d stacks, want at most %d", n, fleetSize, most)
	}
}

func checkFleetStatus(t *testing.T, f *fleet) {
	t.Helper()
	got := answer[control.StatusResult](t, f, control.StatusCommand, nil)
	if len(got.Engine.Stacks) != fleetSize {
		t.Errorf("%d stacks", len(got.Engine.Stacks))
	}
	for _, st := range got.Engine.Stacks {
		if st.LastRun == "" || st.LastRunAt.IsZero() {
			t.Fatalf("the status of %s does not name its last run with its start", st.Name)
		}
	}
}

func TestAHostWithAThousandStacks(t *testing.T) {
	f := newFleet(t, 1)
	eng := f.poll.upd.eng
	ctx, cancel := context.WithTimeout(context.Background(), testwait.Scale(2*time.Minute))
	defer cancel()

	t.Run("status", func(t *testing.T) { checkFleetStatus(t, f) })
	t.Run("containers", func(t *testing.T) {
		if got := answer[control.ContainerListResult](t, f, control.ContainerListCommand, control.ContainerListArgs{}); len(got.Groups) != fleetSize {
			t.Errorf("%d groups", len(got.Groups))
		}
	})
	t.Run("stack list and check", func(t *testing.T) {
		f.gitCalls(t, 10, func() {
			if got := answer[control.StacksResult](t, f, control.StacksListCommand, nil); len(got.Stacks) != fleetSize {
				t.Errorf("%d stacks listed", len(got.Stacks))
			}
			if got := answer[control.StacksCheckResult](t, f, control.StacksCheckCommand, control.StacksCheckArgs{}); len(got.Stacks) != fleetSize {
				t.Errorf("%d stacks checked", len(got.Stacks))
			}
		})
	})
	t.Run("runs", func(t *testing.T) {
		seen, parts := map[string]bool{}, 0
		list := runsHandler(eng, 100<<10)
		for a, more := (control.RunsArgs{}), true; more; parts++ {
			raw, err := json.Marshal(a)
			if err != nil {
				t.Fatal(err)
			}
			v, err := list(ctx, raw)
			if err != nil {
				t.Fatal(err)
			}
			got := v.(control.RunsResult)
			for _, r := range got.Runs {
				seen[r.ID], a.Before = true, r.ID
			}
			more = got.More && len(got.Runs) > 0
		}
		if len(seen) != fleetSize || parts < 2 {
			t.Errorf("%d runs in %d parts", len(seen), parts)
		}
	})
	t.Run("poll", func(t *testing.T) {
		f.gitCalls(t, 10, func() {
			if _, err := eng.sources()[0].eng.Poll(ctx); err != nil {
				t.Error(err)
			}
		})
	})
	t.Run("monitor", func(t *testing.T) { f.monitored(ctx, t) })
	t.Run("update of all", func(t *testing.T) { f.updated(t) })
}

// monitored has a new monitor read the host twice: every stack gets its readiness, with one list of the containers for
// each reading and nothing asked per stack.
func (f *fleet) monitored(ctx context.Context, t *testing.T) {
	eng := f.poll.upd.eng
	quiet := slog.New(slog.DiscardHandler)
	mon := newContainerMonitor(monitorConfig{Docker: f.docker, Engine: eng, Interval: time.Hour, Log: quiet,
		StackDirs: func() map[string]string { return f.repo.stackDirs(quiet, nil) }, HTTPChecks: eng.httpChecks,
		Probe: func(context.Context, string, stacks.HTTPCheck) bool { return true }})
	before := f.docker.requests.Load()
	mon.step(ctx)
	mon.step(ctx)
	if n := f.docker.requests.Load() - before; n > 2*(fleetSize+1) {
		t.Errorf("%d requests to Docker for two readings of %d containers", n, fleetSize)
	}
	snap, err := eng.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	ready := 0
	for _, st := range snap.State.Stacks {
		if st.Readiness != nil && st.Readiness.Ready {
			ready++
		}
	}
	if ready != fleetSize {
		t.Errorf("%d stacks have a readiness", ready)
	}
}

// updated asks for an update of every stack at once; only a few have a newer version, so that the test is quick.
func (f *fleet) updated(t *testing.T) {
	names := make([]string, fleetSize)
	for i := range names {
		names[i] = fleetName(i)
	}
	lists := f.lists.Load()
	got := answer[control.UpdateRunResult](t, f, control.UpdateRunCommand, control.UpdateRunArgs{Stacks: names})
	if len(got.Stacks) != fleetSize {
		t.Fatalf("%d stacks answered", len(got.Stacks))
	}
	done := 0
	for _, st := range got.Stacks {
		if st.Error != "" {
			t.Fatalf("%s: %s", st.Name, st.Error)
		}
		for _, s := range st.Steps {
			if s.Result == engine.ResultSucceeded {
				done++
			}
		}
	}
	if done != fleetNewer {
		t.Errorf("%d stacks updated, want %d", done, fleetNewer)
	}
	if n := f.lists.Load() - lists; n > 20 {
		t.Errorf("the registry was asked %d times for the tags of two images", n)
	}
}
