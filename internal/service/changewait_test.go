package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"
)

func TestChangeWaitLosesNoChangeBetweenTwoCalls(t *testing.T) {
	var s changeSignal
	first := s.wait(context.Background(), 0, time.Hour)
	if !first.Changed {
		t.Fatal("a caller without a version got no answer at once")
	}
	s.Bump()
	s.Bump()
	next := s.wait(context.Background(), first.Version, time.Hour)
	if !next.Changed || next.Version != first.Version+2 {
		t.Fatalf("change between two calls lost: %+v after %+v", next, first)
	}
}

func TestChangeWaitWakesOnAChange(t *testing.T) {
	var s changeSignal
	v := s.wait(context.Background(), 0, 0).Version
	got := make(chan bool)
	for range 3 {
		go func() { got <- s.wait(context.Background(), v, time.Hour).Changed }()
	}
	time.Sleep(20 * time.Millisecond)
	s.Bump()
	for range 3 {
		select {
		case changed := <-got:
			if !changed {
				t.Fatal("a waiter woke without a change")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("a change did not wake every waiter")
		}
	}
}

func TestChangeWaitAnswersWithoutChangeAfterTheLongestWait(t *testing.T) {
	var s changeSignal
	v := s.wait(context.Background(), 0, 0).Version
	start := time.Now()
	res := s.wait(context.Background(), v, 30*time.Millisecond)
	if res.Changed || res.Version != v || time.Since(start) < 25*time.Millisecond {
		t.Fatalf("answer %+v after %v", res, time.Since(start))
	}
}

func TestChangeWaitEndsWithTheContext(t *testing.T) {
	var s changeSignal
	v := s.wait(context.Background(), 0, 0).Version
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() { defer wg.Done(); s.wait(ctx, v, time.Hour) }()
	}
	cancel()
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a cancelled wait keeps its goroutine")
	}
}

func TestContainerDigestTellsOnlyAChangeOfAContainer(t *testing.T) {
	calls := 0
	m := &containerMonitor{monitorConfig: monitorConfig{Changed: func() { calls++ }}}
	a := docker.Container{ID: "a", State: "running"}
	b := docker.Container{ID: "b", State: "running", Health: "healthy"}
	m.noteContainers([]docker.Container{a, b})
	m.noteContainers([]docker.Container{b, a})
	if calls != 1 {
		t.Fatalf("same containers told %d changes", calls)
	}
	b.Health = "unhealthy"
	m.noteContainers([]docker.Container{a, b})
	b.RestartCount++
	m.noteContainers([]docker.Container{a, b})
	m.noteContainers([]docker.Container{a})
	if calls != 4 {
		t.Fatalf("changes told: %d, want 4", calls)
	}
}
