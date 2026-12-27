// Package heavy lets the heavy scheduled tasks of a host run one after another, across services, engines and
// users: the runs in a window of every deploy service, and later backups and host updates. A task holds its turn
// by binding an abstract unix socket of the host's network namespace. Every process may bind it, root, the user
// of a rootless engine and the host service alike, and nothing on disk can be created, replaced, removed or
// left behind: the kernel frees the name when the holder releases it or dies. Since anyone may hold the name,
// the wait always ends at the deadline the caller gives, the end of its own slot, and the task runs anyway.
package heavy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"syscall"
	"time"
)

// Kind is the kind of a heavy task, the only thing a holder tells those who wait: never a user, a stack or an
// instance.
type Kind string

// The kinds of heavy tasks. Unknown stands for a holder whose answer is missing or not one of these.
const (
	Unknown    Kind = ""
	Window     Kind = "window"
	Backup     Kind = "backup"
	HostUpdate Kind = "host-update"
	// Report is the security report of the host service. It is short, but it must not run during a backup.
	Report Kind = "report"
	// ProgramCheck compares the installed programs with their packages, see Strict.
	ProgramCheck Kind = "program-check"
	// FileCheck looks for changed system files with AIDE, see Strict.
	FileCheck Kind = "file-check"
)

var kinds = []Kind{Window, Backup, HostUpdate, Report, ProgramCheck, FileCheck}

// BackupCheckWait is how long the turn of the weekly check of the backups (ownunits.BackupCheckTurn) waits for the
// line: the check has no slot in the schedule. The turn announces the kind Backup.
const BackupCheckWait = 12 * time.Hour

// ProgramCheckWait is how long the comparison of the installed programs and the look for changed system files wait for the
// line: their start lies beside the places of the schedule, and they run again the next day.
const ProgramCheckWait = 12 * time.Hour

// Strict reports whether a task of the kind must not run beside another heavy task. When the wait ends while a known
// kind holds the line, it leaves the run out. A holder that names no kind may be any process, so it stops nothing.
func (k Kind) Strict() bool { return k == ProgramCheck || k == FileCheck }

// ParseKind returns the kind of a unit of the system named s, or false when s is none of them. Report is no such
// kind: only the host service takes it, and ProgramCheck and FileCheck belong to one unit each, which names itself.
func ParseKind(s string) (Kind, bool) {
	k := Kind(s)
	return k, k != Unknown && k != Report && k != ProgramCheck && k != FileCheck && slices.Contains(kinds, k)
}

// DefaultName is the abstract socket name of the line of a host, without the leading '@'.
const DefaultName = "qhost-heavy-tasks"

// DefaultPoll is how often a waiting task tries again; heavy tasks take minutes, so a few seconds lost after
// the end of the one before do not matter.
const DefaultPoll = 5 * time.Second

// answerWait bounds a look at the holder and the holder's answer to one look, so neither a holder nor a waiter
// that does not answer or read holds the other.
const answerWait = time.Second

// answerLeast is the time a look at the holder gets at the deadline, so a late task still learns what it waited
// for; it is all a task may run past its deadline.
const answerLeast = 100 * time.Millisecond

// Clock is the time the line reads; the clock of the engine fits.
type Clock interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

type realClock struct{}

func (realClock) Now() time.Time                         { return time.Now() }
func (realClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

// Line is the line of the heavy tasks of a host. The zero value is the line of the host.
type Line struct {
	// Name is the abstract socket name without '@'; empty means DefaultName.
	Name string
	// Poll is the time between two tries; zero means DefaultPoll.
	Poll time.Duration
	// Clock is nil for the system clock.
	Clock Clock

	// ask looks at the holder; nil means holder. A seam for tests.
	ask func(name string, by time.Time) Kind
}

// Turn is the outcome of Take. A task runs after Take in every case and calls Release when it is done.
type Turn struct {
	ln net.Listener
	// Waited is how long the task waited, zero when it had its turn at once.
	Waited time.Duration
	// For lists the kinds of the tasks it waited for, in the order first seen; untrusted, for display only.
	For []Kind
	// Late says the wait ended at the deadline: the task runs without its turn, and another may run meanwhile.
	Late bool
	// Unordered is why the line could not be used: the task runs without it and nothing was waited for.
	Unordered error
}

// Held says the task has its turn, so no other task that takes its turn runs meanwhile.
func (t *Turn) Held() bool { return t != nil && t.ln != nil }

// Release gives the turn back; it does nothing without one and may be called more than once.
func (t *Turn) Release() {
	if t != nil && t.ln != nil {
		t.ln.Close()
		t.ln = nil
	}
}

// Note is the text of the turn for a run log, empty when the task had its turn at once.
func (t *Turn) Note() string {
	switch {
	case t.Unordered != nil:
		return "the line of heavy tasks cannot be used, so the task runs without waiting for others: " + t.Unordered.Error()
	case len(t.For) == 0:
		return ""
	}
	names := make([]string, len(t.For))
	for i, k := range t.For {
		names[i] = k.Text()
	}
	text := fmt.Sprintf("waited %s for %s", t.Waited.Round(time.Second), strings.Join(names, ", "))
	if t.Late {
		text += "; the end of its slot has come, so the task runs while the other one still holds the line"
	}
	return text
}

// Text names the kind in a sentence.
func (k Kind) Text() string {
	switch k {
	case Window:
		return "a run in a maintenance window"
	case Backup:
		return "a backup"
	case HostUpdate:
		return "a host update"
	case Report:
		return "the security report"
	case ProgramCheck:
		return "the comparison of the installed programs with their packages"
	case FileCheck:
		return "the look for changed system files"
	}
	return "another heavy task"
}

// Take waits for the turn of a task of kind until it is free or until has come, whichever is first, and always
// returns a Turn to run with; it returns an error only when ctx ends, and then the task must not begin. waiting,
// when set, learns the kind of the holder whenever it changes. A process that holds a turn waits for itself when
// it takes another, so heavy tasks of one process must not nest.
func (l Line) Take(ctx context.Context, kind Kind, until time.Time, waiting func(Kind)) (*Turn, error) {
	clock, name, poll := l.settings()
	t, start := &Turn{}, clock.Now()
	var last Kind
	for {
		ln, err := net.Listen("unix", name)
		if err == nil {
			t.ln = ln
			go serve(ln, kind)
			break
		}
		if !errors.Is(err, syscall.EADDRINUSE) {
			t.Unordered = err
			return t, nil
		}
		left := until.Sub(clock.Now())
		k, ln := l.look(name, kind, time.Now().Add(min(answerWait, max(left, answerLeast))))
		if ln != nil {
			t.ln = ln
			break
		}
		if waiting != nil && (len(t.For) == 0 || k != last) {
			waiting(k)
		}
		if !slices.Contains(t.For, k) {
			t.For = append(t.For, k)
		}
		last = k
		left = until.Sub(clock.Now())
		if left <= 0 {
			t.Late = true
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-clock.After(min(poll, left)):
		}
	}
	if len(t.For) > 0 {
		t.Waited = clock.Now().Sub(start)
	}
	return t, nil
}

// settings returns the clock, the socket name with its '@' and the poll time of the line, defaults filled in.
func (l Line) settings() (Clock, string, time.Duration) {
	clock, name, poll := l.Clock, "@"+l.Name, l.Poll
	if clock == nil {
		clock = realClock{}
	}
	if l.Name == "" {
		name = "@" + DefaultName
	}
	if poll <= 0 {
		poll = DefaultPoll
	}
	return clock, name, poll
}

// look asks the holder for its kind. When there is no known kind, it binds once more and returns the listener on
// success: the holder may have released the line between the failed bind and the look, and that is no unknown task.
func (l Line) look(name string, kind Kind, by time.Time) (Kind, net.Listener) {
	ask := l.ask
	if ask == nil {
		ask = holder
	}
	k := ask(name, by)
	if k != Unknown {
		return k, nil
	}
	ln, err := net.Listen("unix", name)
	if err != nil {
		return k, nil
	}
	go serve(ln, kind)
	return k, ln
}

// serve tells everyone who looks the kind of the task that holds the turn, until the turn is released.
func serve(ln net.Listener, kind Kind) {
	for {
		c, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(answerWait / 10) // out of descriptors or the like: try again without spinning
			continue
		}
		c.SetWriteDeadline(time.Now().Add(answerWait))
		io.WriteString(c, string(kind)+"\n")
		c.Close()
	}
}

// holder asks the holder of the line for its kind, giving up at by. The answer counts only when it is exactly one of the known
// kinds, since anyone may hold the line and answer.
func holder(name string, by time.Time) Kind {
	d := net.Dialer{Deadline: by}
	c, err := d.Dial("unix", name)
	if err != nil {
		return Unknown
	}
	defer c.Close()
	c.SetReadDeadline(by)
	b, _ := io.ReadAll(io.LimitReader(c, 32))
	answer, ok := strings.CutSuffix(string(b), "\n")
	if k := Kind(answer); ok && slices.Contains(kinds, k) {
		return k
	}
	return Unknown
}
