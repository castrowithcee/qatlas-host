package heavy

import (
	"context"
	"math/rand/v2"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// testLine is a line of its own per test, so tests and parallel runs on one host never meet.
func testLine(t *testing.T) Line {
	t.Helper()
	return Line{Name: "qhost-heavy-test-" + strconv.FormatUint(rand.Uint64(), 36), Poll: 5 * time.Millisecond}
}

func take(t *testing.T, l Line, kind Kind, until time.Time) *Turn {
	t.Helper()
	turn, err := l.Take(context.Background(), kind, until, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(turn.Release)
	return turn
}

func TestFreeLineIsTakenAtOnce(t *testing.T) {
	l := testLine(t)
	turn := take(t, l, Window, testwait.Deadline(time.Minute))
	if !turn.Held() || turn.Late || turn.Waited != 0 || len(turn.For) != 0 || turn.Note() != "" {
		t.Fatalf("turn = %+v, note %q; want held at once", turn, turn.Note())
	}
	turn.Release()
	turn.Release()
	again := take(t, l, Backup, time.Now())
	if !again.Held() {
		t.Fatalf("after release the line is still held: %+v", again)
	}
}

func TestTasksRunOneAfterAnother(t *testing.T) {
	l := testLine(t)
	first := take(t, l, Window, testwait.Deadline(time.Minute))
	var released atomic.Bool
	go func() {
		time.Sleep(50 * time.Millisecond)
		released.Store(true)
		first.Release()
	}()
	var seen []Kind
	second, err := l.Take(context.Background(), Window, testwait.Deadline(time.Minute), func(k Kind) { seen = append(seen, k) })
	if err != nil {
		t.Fatal(err)
	}
	defer second.Release()
	if !released.Load() {
		t.Fatal("the second task began while the first held the line")
	}
	if !second.Held() || second.Late || second.Waited <= 0 {
		t.Fatalf("second = %+v; want held after a wait", second)
	}
	if len(second.For) != 1 || second.For[0] != Window || len(seen) != 1 || seen[0] != Window {
		t.Fatalf("for %v, seen %v; want the window run once", second.For, seen)
	}
	if note := second.Note(); !strings.HasPrefix(note, "waited ") || !strings.Contains(note, "a run in a maintenance window") ||
		strings.Contains(note, "slot") {
		t.Fatalf("note = %q", note)
	}
}

func TestReleaseBeforeTheLookIsNotAnUnknownHolder(t *testing.T) {
	l := testLine(t)
	first := take(t, l, Window, testwait.Deadline(time.Minute))
	// The holder releases the line after the failed bind and before the look at it.
	l.ask = func(name string, by time.Time) Kind {
		first.Release()
		return holder(name, by)
	}
	var seen []Kind
	second, err := l.Take(context.Background(), Window, testwait.Deadline(time.Minute), func(k Kind) { seen = append(seen, k) })
	if err != nil {
		t.Fatal(err)
	}
	defer second.Release()
	if !second.Held() || second.Late || len(second.For) != 0 || len(seen) != 0 {
		t.Fatalf("second = %+v, seen %v; want held without waiting for anyone", second, seen)
	}
}

func TestDeadlineEndsTheWait(t *testing.T) {
	l := testLine(t)
	take(t, l, Backup, testwait.Deadline(time.Minute))
	until := time.Now().Add(100 * time.Millisecond)
	late := take(t, l, Window, until)
	if since := time.Since(until); since > answerLeast+time.Second/2 {
		t.Fatalf("the wait ended %s after the deadline", since)
	}
	if late.Held() || !late.Late || len(late.For) != 1 || late.For[0] != Backup {
		t.Fatalf("late = %+v; want late after waiting for the backup", late)
	}
	if note := late.Note(); !strings.Contains(note, "a backup") || !strings.Contains(note, "end of its slot") {
		t.Fatalf("note = %q", note)
	}
}

func TestPastDeadlineDoesNotWait(t *testing.T) {
	l := testLine(t)
	take(t, l, HostUpdate, testwait.Deadline(time.Minute))
	start := time.Now()
	late := take(t, l, Window, start.Add(-time.Hour))
	if !late.Late || late.For[0] != HostUpdate || time.Since(start) > answerLeast+time.Second/2 {
		t.Fatalf("late = %+v after %s", late, time.Since(start))
	}
}

// squat holds the line of l as any local process could, without taking a turn.
func squat(t *testing.T, l Line, how string) {
	t.Helper()
	if how == "bound" {
		fd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { syscall.Close(fd) })
		if err := syscall.Bind(fd, &syscall.SockaddrUnix{Name: "@" + l.Name}); err != nil {
			t.Fatal(err)
		}
		return
	}
	ln, err := net.Listen("unix", "@"+l.Name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	if how == "silent" {
		return
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Write([]byte(how))
			if how != "hang" {
				c.Close()
			}
		}
	}()
}

func TestSquatterHoldsAtMostToTheDeadline(t *testing.T) {
	for _, how := range []string{"bound", "silent", "hang", "window\x1b[2J\n", strings.Repeat("backup", 100) + "\n", "backup"} {
		t.Run(strconv.Quote(how)[:min(len(strconv.Quote(how)), 20)], func(t *testing.T) {
			l := testLine(t)
			squat(t, l, how)
			until := time.Now().Add(150 * time.Millisecond)
			late := take(t, l, Window, until)
			if since := time.Since(until); since > answerLeast+time.Second/2 {
				t.Fatalf("the wait ended %s after the deadline", since)
			}
			if late.Held() || !late.Late || len(late.For) != 1 || late.For[0] != Unknown {
				t.Fatalf("late = %+v; want late after waiting for an unknown task", late)
			}
			if !strings.Contains(late.Note(), "another heavy task") {
				t.Fatalf("note = %q", late.Note())
			}
		})
	}
}

func TestContextEndsTheWait(t *testing.T) {
	l := testLine(t)
	take(t, l, Window, testwait.Deadline(time.Minute))
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	turn, err := l.Take(ctx, Window, testwait.Deadline(time.Minute), nil)
	if err == nil || turn != nil {
		t.Fatalf("turn %+v, error %v; want the context error", turn, err)
	}
}

func TestUnusableLineRunsUnordered(t *testing.T) {
	l := Line{Name: strings.Repeat("x", 200)}
	turn := take(t, l, Window, testwait.Deadline(time.Minute))
	if turn.Held() || turn.Late || turn.Unordered == nil || len(turn.For) != 0 {
		t.Fatalf("turn = %+v; want unordered without a wait", turn)
	}
	if !strings.Contains(turn.Note(), "runs without waiting") {
		t.Fatalf("note = %q", turn.Note())
	}
}

func TestTheReportIsNamedToWaitersButIsNoKindOfAUnit(t *testing.T) {
	l := testLine(t)
	take(t, l, Report, testwait.Deadline(time.Minute))
	late := take(t, l, Backup, time.Now())
	if len(late.For) != 1 || late.For[0] != Report || !strings.Contains(late.Note(), "the security report") {
		t.Fatalf("for %v, note %q", late.For, late.Note())
	}
	if _, ok := ParseKind(string(Report)); ok {
		t.Fatal("the report is no kind a unit of the system holds")
	}
}
