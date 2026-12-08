package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The invented runs of the updates of these tests; the first is the one the fake service answers for demo-stack.
const (
	progressRunA = "20261031T100000Z-demo-stack"
	progressRunB = "20261031T100200Z-demo-stack"
)

// progressLogA is the log of the first run while it pulls; its last line is still being written.
const progressLogA = `2026-10-31T10:00:00Z step run demo-stack at 0123456789ab (update APP_VERSION 1.4.2 -> 1.5.0)
2026-10-31T10:00:00Z step data-dirs
2026-10-31T10:00:01Z step backup
2026-10-31T10:00:09Z info backup 20261031T100001Z-0123abcd, 12.0 MiB
2026-10-31T10:00:10Z step pull
2026-10-31T10:00:11Z info pulling example/app:1.5.0
2026-10-31T10:00:12Z info half a li`

// progressNow is the clock of these tests: 20 seconds into the pull.
var progressNow = time.Date(2026, 10, 31, 10, 0, 30, 0, time.UTC)

// runHeld runs cmd as drain does but holds back the answers of the stack calls, so the update stays under way.
func runHeld(m *Model, cmd tea.Cmd, held *[]tea.Msg) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			runHeld(m, c, held)
		}
	case stepMsg:
		*held = append(*held, msg)
	default:
		_, next := m.Update(msg)
		runHeld(m, next, held)
	}
}

// answerHeld delivers the oldest held answer; the call of the next stack is held again.
func answerHeld(t *testing.T, m *Model, held *[]tea.Msg) {
	t.Helper()
	if len(*held) == 0 {
		t.Fatal("no stack call is under way")
	}
	msg := (*held)[0]
	*held = (*held)[1:]
	_, next := m.Update(msg)
	runHeld(m, next, held)
}

// setActive marks the run as the active run of the stack in the fake status, or clears it for an empty run.
func setActive(b *fakeBackend, stack, run string) {
	for i := range b.status.Engine.Stacks {
		if b.status.Engine.Stacks[i].Name == stack {
			b.status.Engine.Stacks[i].ActiveRun = run
		}
	}
}

// startUpdate ticks the stacks, confirms their update and returns the held answers; the first stack runs progressRunA.
func startUpdate(t *testing.T, m *Model, b *fakeBackend, stacks ...string) []tea.Msg {
	t.Helper()
	m.now = func() time.Time { return progressNow }
	setActive(b, "demo-stack", progressRunA)
	b.setLog(progressRunA, progressLogA)
	for _, name := range stacks {
		selectStack(t, m, name)
		send(m, "space")
	}
	send(m, "home", "u")
	var held []tea.Msg
	runHeld(m, press(m, "y"), &held)
	return held
}

// fireProgress fires the timer of the next read of the progress view.
func fireProgress(t *testing.T, m *Model) {
	t.Helper()
	r := timersOf[m]
	for len(r.fns) > 1 {
		r.waits, r.fns = r.waits[1:], r.fns[1:]
	}
	r.fire(t, m)
}

func TestUpdateProgressShowsTheStepsTheirDurationAndTheLogAsTheyGrow(t *testing.T) {
	b := demoBackend()
	m := newActionModel(t, b)
	held := startUpdate(t, m, b, "demo-stack")
	if m.shownProgress() == nil || m.modal != nil {
		t.Fatalf("no progress view after the confirmation:\n%s", m.render())
	}
	contains(t, m, "Update of demo-stack", "running 1/1", "APP_VERSION 1.4.2 -> 1.5.0  running", "data-dirs  1s",
		"backup  9s", "pull  running 20s", "info pulling example/app:1.5.0", "Log of run "+progressRunA)
	if strings.Contains(m.render(), "half a li") {
		t.Fatal("a line still being written is shown")
	}
	// The run goes on: the next read adds the step and the lines that arrived, and the pull got its end.
	b.setLog(progressRunA, progressLogA+"ne\n2026-10-31T10:00:25Z step up\n2026-10-31T10:00:26Z info up -d\n")
	fireProgress(t, m)
	contains(t, m, "pull  15s", "up  running 5s", "half a line", "info up -d")
	if m.sf.progress.view.Len() != 9 {
		t.Errorf("%d log lines, want each once", m.sf.progress.view.Len())
	}
	// The run ends: its result stands at the run, and the answer of the stack ends the update in the view.
	setActive(b, "demo-stack", "")
	b.setLog(progressRunA, progressLogA+"ne\n2026-10-31T10:00:25Z step up\n2026-10-31T10:00:26Z info up -d\n"+
		"2026-10-31T10:00:40Z result succeeded \n")
	fireProgress(t, m)
	contains(t, m, "up  15s", "succeeded")
	answerHeld(t, m, &held)
	contains(t, m, "finished: 1 ok, 0 failed", "APP_VERSION: 1.4.2 -> 1.5.0, succeeded")
	if m.modal != nil || m.busy() {
		t.Fatalf("modal %v, busy %v after the end in the view", m.modal != nil, m.busy())
	}
	// The timer armed while the update ran finds nothing more to read and arms no other.
	fireProgress(t, m)
	if len(timersOf[m].fns) != 0 {
		t.Error("the view reads on after the update ended and its run is final")
	}
}

// The run log is text of others: it is shown escaped, never as control sequences.
func TestUpdateProgressEscapesTheRunLog(t *testing.T) {
	b := demoBackend()
	m := newActionModel(t, b)
	startUpdate(t, m, b, "demo-stack")
	b.setLog(progressRunA, "2026-10-31T10:00:00Z step pu\x1b[31mll\n2026-10-31T10:00:01Z info a\x1b]0;title\x07b\n")
	fireProgress(t, m)
	if screen := m.render(); strings.ContainsAny(screen, "\x1b\x07") {
		t.Fatalf("a control character of the log reached the screen: %q", screen)
	}
}

func TestUpdateProgressShowsAQueueAndTheRunsOfMajorSteps(t *testing.T) {
	b := demoBackend()
	b.updateRuns = map[string]control.StackUpdateRun{"demo-stack": {Name: "demo-stack", Steps: []control.UpdateStepInfo{
		{Variable: "APP_VERSION", From: "1.4.2", To: "2.0.0", Run: progressRunA, Result: "succeeded"},
		{Variable: "APP_VERSION", From: "2.0.0", To: "3.0.0", Run: progressRunB, Result: "succeeded"}}}}
	m := newActionModel(t, b)
	held := startUpdate(t, m, b, "demo-stack", "mail-relay")
	contains(t, m, "Update of 2 stacks", "running 1/2", "mail-relay  waiting")
	screen := m.render()
	if strings.Index(screen, "demo-stack  running") > strings.Index(screen, "mail-relay  waiting") {
		t.Fatalf("the running stack does not stand first:\n%s", screen)
	}
	// The second major step is a run of its own after the first.
	b.setLog(progressRunA, progressLogA+"ne\n2026-10-31T10:01:00Z result succeeded \n")
	b.setLog(progressRunB, "2026-10-31T10:02:00Z step run demo-stack at 89abcdef0123 (update APP_VERSION 2.0.0 -> 3.0.0)\n"+
		"2026-10-31T10:02:00Z step pull\n")
	setActive(b, "demo-stack", progressRunB)
	fireProgress(t, m)
	screen = m.render()
	first, second := strings.Index(screen, "APP_VERSION 1.4.2 -> 1.5.0  succeeded"), strings.Index(screen, "APP_VERSION 2.0.0 -> 3.0.0  running")
	if first < 0 || second < first {
		t.Fatalf("the runs do not stand in their order:\n%s", screen)
	}
	contains(t, m, "Log of run "+progressRunB)
	// The first stack answers: the second runs and the first shows its result in the queue.
	setActive(b, "demo-stack", "")
	answerHeld(t, m, &held)
	contains(t, m, "running 2/2", "mail-relay  running", "demo-stack  ok", "APP_VERSION: 2.0.0 -> 3.0.0, succeeded")
	answerHeld(t, m, &held)
	contains(t, m, "finished: 2 ok, 0 failed")
}

func TestClosedUpdateProgressRunsOnAndTheTableLeadsBack(t *testing.T) {
	b := demoBackend()
	m := newActionModel(t, b)
	held := startUpdate(t, m, b, "demo-stack")
	send(m, "esc")
	if m.shownProgress() != nil || !m.busy() {
		t.Fatalf("view shown %v, update running %v after esc", m.shownProgress() != nil, m.busy())
	}
	if len(timersOf[m].fns) == 0 {
		t.Fatal("the closed view stopped reading the run")
	}
	// Enter on another stack opens its detail; on the stack of the update it opens the view again.
	selectStack(t, m, "mail-relay")
	send(m, "enter")
	if m.area != areaDetail {
		t.Fatalf("enter on a stack outside the update did not open the detail:\n%s", m.render())
	}
	send(m, "go:stacks")
	selectStack(t, m, "demo-stack")
	send(m, "enter")
	if m.shownProgress() == nil {
		t.Fatalf("enter on the running stack did not open the view:\n%s", m.render())
	}
	contains(t, m, "pull  running 20s")
	// Closed at the end, the update ends with a message with its title and the way to the log.
	send(m, "esc")
	answerHeld(t, m, &held)
	if m.modal == nil || m.modal.screen != titleScreen(textTitleUpdateDone) {
		t.Fatalf("no message at the end of the update:\n%s", m.render())
	}
	contains(t, m, "Update finished", "Update of demo-stack finished: 1 ok, 0 failed", "demo-stack: ok", "show log")
	if strings.Contains(m.render(), "update finished:") {
		t.Fatal("the summary page of other actions is shown")
	}
	send(m, "l")
	if m.area != areaRuns || !m.log.open || m.log.row.id != progressRunA {
		t.Fatalf("show log did not open the run in Runs:\n%s", m.render())
	}
}

// Enter in the view opens the run it shows in Runs.
func TestUpdateProgressEnterOpensTheRunInRuns(t *testing.T) {
	b := demoBackend()
	m := newActionModel(t, b)
	startUpdate(t, m, b, "demo-stack")
	send(m, "enter")
	if m.area != areaRuns || !m.log.open || m.log.row.id != progressRunA {
		t.Fatalf("enter did not open the run in Runs:\n%s", m.render())
	}
}

// Without root the update runs through sudo without the terminal once the password is checked, so the view shows
// while it runs.
func TestUpdateWithoutRootRunsInTheBackgroundUnderTheView(t *testing.T) {
	b := demoBackend()
	m, f := sudoStackModel(t, i18n.English, b, wideWidth, 60)
	f.reports = func([]string) string {
		return `[{"stack":"mail-relay","variable":"RELAY_VERSION","from":"3.1","to":"3.2","run":"20261031T100000Z-mail-relay",` +
			`"commit":"abcdef0123456789","result":"succeeded","error":""}]`
	}
	selectStack(t, m, "mail-relay")
	send(m, "u", "y", "y")
	if len(f.execs) != 1 || !slices.Contains(f.execs[0].Args, "-v") {
		t.Fatalf("the terminal was handed to more than the password check: %v", f.execs)
	}
	update := []string{"sudo-fake", "-n", "qhost-fake", "stack", "update", "--output", "json", "--", "mail-relay"}
	if len(f.bgs) != 1 || !slices.Equal(f.bgs[0].Args, update) {
		t.Fatalf("background commands %v, want %v", f.bgs, update)
	}
	if m.shownProgress() == nil {
		t.Fatalf("no progress view:\n%s", m.render())
	}
	contains(t, m, "Update of mail-relay", "finished: 1 ok, 0 failed")
}

func TestRunChangeAndStepEnd(t *testing.T) {
	for head, want := range map[string]string{
		"run demo-stack at 0123 (update APP_VERSION 1.4.2 -> 1.5.0)": "APP_VERSION 1.4.2 -> 1.5.0",
		"run demo-stack at 0123 (manual)":                            "",
		"run odd (name) at 0123 (update V 1 -> 2)":                   "V 1 -> 2",
		"run without trigger":                                        "",
	} {
		if got := runChange(head); got != want {
			t.Errorf("runChange(%q) = %q, want %q", head, got, want)
		}
	}
	at := func(s int) time.Time { return time.Date(2026, 10, 31, 10, 0, s, 0, time.UTC) }
	r := progressRun{steps: []runStep{{"pull", at(0)}, {"up", at(5)}}, last: at(8)}
	if got := r.stepEnd(0, at(30)); !got.Equal(at(5)) {
		t.Errorf("a step ends when the next starts, got %v", got)
	}
	if got := r.stepEnd(1, at(30)); !got.Equal(at(30)) {
		t.Errorf("the step under way lasts until now, got %v", got)
	}
	r.final = true
	if got := r.stepEnd(1, at(30)); !got.Equal(at(8)) {
		t.Errorf("the last step of a run without result ends with its last line, got %v", got)
	}
	r.ended = at(9)
	if got := r.stepEnd(1, at(30)); !got.Equal(at(9)) {
		t.Errorf("the last step ends with the result, got %v", got)
	}
}
