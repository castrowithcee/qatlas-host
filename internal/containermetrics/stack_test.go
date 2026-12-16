package containermetrics

import (
	"context"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/cgroup"
)

func two(id, name string, mem, pids int64) Sample {
	return Sample{Stack: "shop", Container: name, Service: name, ID: id, Stats: cgroup.Stats{MemoryNoCache: mem, Pids: pids}}
}

func TestTotalAddsTheContainersAtTheSameTimeNotTheirPeaks(t *testing.T) {
	s, _, _ := open(t)
	// a peaks in minute 1, b in minute 0: the sums are 110, 110 and 20, never 200.
	for i, m := range [][2]int64{{10, 100}, {100, 10}, {10, 10}} {
		write(t, s, t0.Add(time.Duration(i)*time.Minute), two("a", "a", m[0], 1), two("b", "b", m[1], 2))
	}
	got, total, err := s.ReadStack(context.Background(), "shop", t0, t0.Add(time.Hour))
	if err != nil || len(got) != 2 || got[0].Memory.Max != 100 {
		t.Fatalf("read = %+v, %v", got, err)
	}
	// Nearest rank of 3 values: the 3rd, which is 110.
	want := Total{Memory: Peak{110, 110}, Pids: Peak{3, 3}, Oldest: t0}
	if total != want {
		t.Fatalf("total = %+v, want %+v", total, want)
	}
}

func TestTotalOverHoursAndMinutesIsAnUpperBoundAndKnowsTheOldestValue(t *testing.T) {
	s, _, _ := open(t)
	for i := 0; i < 70; i++ {
		at := t0.Add(time.Duration(i) * time.Minute)
		write(t, s, at, two("a", "a", int64(i%60+1), 10), two("b", "b", int64(i%60+1), 10))
	}
	if err := s.Compact(context.Background(), t0.Add(time.Hour+30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("DELETE FROM "+rawTable+" WHERE ts < ?", t0.Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	// The hour holds 1..60 per container: its sums are 120 and 114 (57+57). Ten minutes follow with 1..10.
	_, total, err := s.ReadStack(context.Background(), "shop", t0.Add(30*time.Minute), t0.Add(3*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	// Ranks: 10 minutes with weight 1 and the hour with weight 60; the 67th of 70 is the hour.
	want := Total{Memory: Peak{120, 114}, Pids: Peak{20, 20}, Hourly: true, Oldest: t0.Add(30 * time.Minute)}
	if total != want {
		t.Fatalf("total = %+v, want %+v", total, want)
	}
	// Only the minutes: exact, and the oldest is the first minute.
	_, total, err = s.ReadStack(context.Background(), "shop", t0.Add(time.Hour), t0.Add(3*time.Hour))
	want = Total{Memory: Peak{20, 20}, Pids: Peak{20, 20}, Oldest: t0.Add(time.Hour)}
	if err != nil || total != want {
		t.Fatalf("total = %+v, %v, want %+v", total, err, want)
	}
}

func TestTotalOfAStackWithoutDataIsZero(t *testing.T) {
	s, _, _ := open(t)
	got, total, err := s.ReadStack(context.Background(), "shop", t0, t0.Add(time.Hour))
	if err != nil || len(got) != 0 || total != (Total{}) {
		t.Fatalf("read = %+v, %+v, %v", got, total, err)
	}
}
