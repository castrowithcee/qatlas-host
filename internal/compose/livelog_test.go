package compose

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func newTestLineWriter(log Logger, clock *time.Time) *lineWriter {
	return &lineWriter{log: log, now: func() time.Time { return *clock }}
}

func TestLineWriterNeverLogsPartialLines(t *testing.T) {
	log := &fakeLog{}
	clock := time.Unix(1000, 0)
	w := newTestLineWriter(log, &clock)
	// A secret split over writes must reach the logger as one piece.
	_, _ = w.Write([]byte("token=s3cr"))
	if len(log.lines) != 0 {
		t.Fatalf("partial line logged: %q", log.lines)
	}
	_, _ = w.Write([]byte("et-value\nrest-without-end"))
	if got := strings.Join(log.lines, "|"); got != "output:|token=s3cret-value" {
		t.Fatalf("lines = %q", got)
	}
	w.flush()
	if got := log.lines[len(log.lines)-1]; got != "rest-without-end" {
		t.Errorf("tail = %q", got)
	}
}

func TestLineWriterCoalescesProgressAndKeepsFinalState(t *testing.T) {
	log := &fakeLog{}
	clock := time.Unix(1000, 0)
	w := newTestLineWriter(log, &clock)
	_, _ = w.Write([]byte("a 10%\r"))
	_, _ = w.Write([]byte("a 20%\r")) // same instant: held back
	clock = clock.Add(2 * progressInterval)
	_, _ = w.Write([]byte("a 30%\ra 40%\r\n"))
	_, _ = w.Write([]byte("done\r\n\r\n\r\n"))
	w.flush()
	if got := strings.Join(log.lines, "|"); got != "output:|a 10%|a 30%|a 40%|done" {
		t.Errorf("lines = %q", got)
	}
}

func TestLineWriterBlankLinesInsideKeptTrailingDropped(t *testing.T) {
	log := &fakeLog{}
	clock := time.Unix(1000, 0)
	w := newTestLineWriter(log, &clock)
	_, _ = w.Write([]byte("\none\n\ntwo\n\n"))
	w.flush()
	if got := strings.Join(log.lines, "|"); got != "output:||one||two" {
		t.Errorf("lines = %q", got)
	}
}

func TestLineWriterDropsOverlongLineWhole(t *testing.T) {
	log := &fakeLog{}
	clock := time.Unix(1000, 0)
	w := newTestLineWriter(log, &clock)
	_, _ = w.Write([]byte(strings.Repeat("x", maxLiveLine+500)))
	_, _ = w.Write([]byte("tail-of-secret\nok\n"))
	got := strings.Join(log.lines, "|")
	if strings.Contains(got, "xxx") || strings.Contains(got, "tail-of-secret") || !strings.Contains(got, "omitted]|ok") {
		t.Errorf("lines = %q", got)
	}
	// Without a line end, the flush replaces the overlong rest the same way.
	log2 := &fakeLog{}
	w = newTestLineWriter(log2, &clock)
	_, _ = w.Write([]byte(strings.Repeat("y", 3*maxLiveLine)))
	w.flush()
	if got := log2.text(); strings.Contains(got, "yyy") || !strings.Contains(got, "omitted]") {
		t.Errorf("flush = %q", got)
	}
}

func TestRunLiveWritesWhileTheProgramRuns(t *testing.T) {
	log := &syncLog{}
	x := &Executor{Runner: &ExecRunner{}}
	c := Command{Name: "/bin/sh", Args: []string{"-c", "echo first; sleep 1; echo second"}, Env: []string{}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = x.runLive(context.Background(), log, c, time.Minute, "t")
	}()
	deadline := time.Now().Add(800 * time.Millisecond)
	seen := false
	for time.Now().Before(deadline) {
		if log.has("first") {
			seen = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	<-done
	if !seen {
		t.Errorf("first line not logged before the program ended: %q", log.text())
	}
	if got := log.text(); !strings.Contains(got, "output:\nfirst\nsecond") {
		t.Errorf("log = %q", got)
	}
}

// syncLog is a Logger that tolerates the reader running beside the writer.
type syncLog struct {
	mu    sync.Mutex
	lines []string
}

func (l *syncLog) Step(string) {}
func (l *syncLog) Printf(format string, args ...any) {
	l.mu.Lock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
	l.mu.Unlock()
}
func (l *syncLog) has(s string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Contains(strings.Join(l.lines, "\n"), s)
}
func (l *syncLog) text() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}
