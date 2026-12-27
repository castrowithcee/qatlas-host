package tui

import (
	"net/url"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-host/internal/control"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// opNone is the operation of a write that names none; it is shown as plain work.
const opNone settingOp = -1

// workKind tells how the write under way is shown.
type workKind int

const (
	workGeneric workKind = iota
	workSaveRemote
	workSaveLocal
)

// workState is the write under way: what it does, to which remote, since when and the state of its timer.
type workState struct {
	on     bool
	kind   workKind
	target string
	start  time.Time
	// gen separates the timer of this write from one of an earlier write; armed says a timer is running.
	gen   int
	armed bool
}

// workTickMsg is the timer that redraws the running seconds.
type workTickMsg struct{ gen int }

// step lets the next timer be armed once the form was drawn with the new second.
func (t workTickMsg) step(m *Model) tea.Cmd {
	if t.gen == m.set.work.gen {
		m.set.work.armed = false
	}
	return nil
}

// readOps are the operations that only read; they block the form for a moment and show no work.
var readOps = map[settingOp]bool{opProbe: true, opInspect: true, opKeyCheck: true, opCompare: true, opStackSettings: true,
	opStackSettingsBackup: true, opStackSettingsCompose: true, opStackSettingsCheck: true, opStackSettingsGrant: true,
	opMovePreview: true, opMultiPreview: true, opLimitsRead: true}

// workBegin marks a write as under way and records what it does.
func (m *Model) workBegin(op settingOp, name string) {
	s := m.set
	s.busy = true
	w := workState{on: !readOps[op], start: m.now(), gen: s.work.gen + 1}
	if op == opStackSettingsSet || op == opStackSettingsRemove {
		if src, ok := m.sourceOf(name); ok && src.Kind == control.SourceKindRemote {
			w.kind, w.target = workSaveRemote, remoteLabel(src.URL)
		} else if ok && src.Kind == control.SourceKindLocal {
			w.kind = workSaveLocal
		}
	}
	s.work = w
}

// restart counts the running time from now on, as when the password prompt of a run as root is over.
func (w *workState) restart(now time.Time) {
	if w.on {
		w.start = now
	}
}

// finish ends the write under way; a timer that is still running ends with its next tick and arms no other.
func (s *settingsState) finish() {
	s.busy = false
	s.work.on = false
}

// workCmd arms the timer of the next second while a write runs; it returns nil otherwise.
func (m *Model) workCmd() tea.Cmd {
	w := &m.set.work
	if !w.on || w.armed {
		return nil
	}
	w.armed = true
	gen := w.gen
	return m.after(time.Second, func(time.Time) tea.Msg { return workTickMsg{gen: gen} })
}

// workLines is the line of the form while a write is under way and the form takes no input.
func (m *Model) workLines(width int) []string {
	w := m.set.work
	if !w.on || !m.formBlocked() {
		return nil
	}
	secs := max(int(m.now().Sub(w.start)/time.Second), 0)
	text := m.text.Lookup(textWorkLine, m.workLabel(w), secs)
	return append(m.wrapped(detailMargin, kittui.StyleActive, text, width), "")
}

// workLabel says what the write under way does.
func (m *Model) workLabel(w workState) string {
	switch {
	case w.kind == workSaveRemote && w.target != "":
		return m.text.Lookup(textWorkSavePush, w.target)
	case w.kind == workSaveRemote:
		return m.text.Lookup(textWorkSavePushNamed)
	case w.kind == workSaveLocal:
		return m.text.Lookup(textWorkSaveCommit)
	}
	return m.text.Lookup(textWorkGeneric)
}

// remoteLabel is the host of a repository address, without any credentials; empty when none can be read.
func remoteLabel(addr string) string {
	if u, err := url.Parse(addr); err == nil && u.Host != "" {
		return u.Hostname()
	}
	// The short form user@host:path.
	if _, rest, ok := strings.Cut(addr, "@"); ok {
		host, _, _ := strings.Cut(rest, ":")
		return host
	}
	return ""
}

const (
	textWorkSavePush      kittui.TextID = "work.save.push"
	textWorkSavePushNamed kittui.TextID = "work.save.pushnamed"
	textWorkSaveCommit    kittui.TextID = "work.save.commit"
	textWorkGeneric       kittui.TextID = "work.generic"
	textWorkLine          kittui.TextID = "work.line"
)

func workEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textWorkSavePush:      "Saving and pushing to %s",
		textWorkSavePushNamed: "Saving and pushing to the remote",
		textWorkSaveCommit:    "Saving and committing",
		textWorkGeneric:       "Working",
		textWorkLine:          "%s … %d s",
	}
}

func workGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textWorkSavePush:      "Speichert und pusht nach %s",
		textWorkSavePushNamed: "Speichert und pusht zur Gegenstelle",
		textWorkSaveCommit:    "Speichert und committet",
		textWorkGeneric:       "Arbeitet",
		textWorkLine:          "%s … %d s",
	}
}
