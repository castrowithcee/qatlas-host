package tui

import (
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const (
	rollRunA = "20261031T100000Z-demo-stack"
	rollRunB = "20261031T100100Z-mail-relay"
)

// rollReport is the report of a commit of three groups whose second one was rolled back.
var rollReport = `{"groups":[` +
	`{"index":0,"folder":"` + stackDir + `","stacks":["demo-stack"],"commit":"` + commitA + `","result":"succeeded","runs":[{"stack":"demo-stack","run":"` + rollRunA + `","result":"succeeded"}]},` +
	`{"index":1,"folder":"` + stackDir + `","stacks":["mail-relay"],"commit":"` + commitB + `","result":"rolled back","reason":"mail-relay: the container exited","runs":[{"stack":"mail-relay","run":"` + rollRunB + `","result":"rolled back","reason":"the container exited"}]},` +
	`{"index":2,"folder":"` + stackDir + `","stacks":["shop","shop-worker"],"commit":"","result":"not started","reason":"changed since it was selected","runs":[]}]}`

// heldRollout is a page whose background command stays under way: errOut is its standard error, and end ends it.
type heldRollout struct {
	m      *Model
	f      *fakeRoot
	errOut io.Writer
	held   []tea.Msg
	out    string
	err    error
	stdout io.Writer
}

// startHeld ticks the stacks, confirms the question and holds the end of the command back.
func startHeld(t *testing.T, b *fakeBackend, stacks ...string) *heldRollout {
	t.Helper()
	m, f := pageModel(t, i18n.English, b, false, wideWidth, 40)
	return holdRollout(t, m, f, stacks...)
}

// holdRollout is startHeld on a model that shows the page and runs commands through f.
func holdRollout(t *testing.T, m *Model, f *fakeRoot, stacks ...string) *heldRollout {
	t.Helper()
	m.now = func() time.Time { return progressNow }
	h := &heldRollout{m: m, f: f}
	m.root.bg = func(cmd *exec.Cmd) error {
		f.bgs = append(f.bgs, cmd)
		h.errOut, h.stdout = cmd.Stderr, cmd.Stdout
		return nil
	}
	for _, s := range stacks {
		markChange(t, m, s)
		send(m, "space")
	}
	send(m, "+")
	h.run(press(m, "y"))
	if len(h.held) != 1 || !m.chg.ro.running {
		t.Fatalf("no command is under way:\n%s", m.render())
	}
	return h
}

func (h *heldRollout) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			h.run(c)
		}
	case hostRanMsg:
		if len(h.f.bgs) > 0 {
			h.held = append(h.held, msg)
			return
		}
		_, next := h.m.Update(msg)
		h.run(next)
	default:
		_, next := h.m.Update(msg)
		h.run(next)
	}
}

// say writes progress and lets the interface look at it.
func (h *heldRollout) say(t *testing.T, text string) {
	t.Helper()
	if _, err := io.WriteString(h.errOut, text); err != nil {
		t.Fatal(err)
	}
	fireProgress(t, h.m)
	h.m.render()
}

func (h *heldRollout) end(out string, err error) {
	msg := h.held[0].(hostRanMsg)
	msg.out, msg.err = []byte(out), err
	drain(h.m, func() tea.Msg { return msg })
	h.m.render()
}

// flatCommand is the screen without blanks, so an argument longer than a line is found whole.
func flatCommand(m *Model) string {
	return strings.Join(strings.Fields(flat(m.render())), "")
}

func TestRolloutAsksOnceForAllWithTheExactCommand(t *testing.T) {
	for _, root := range []bool{false, true} {
		m, f := pageModel(t, i18n.English, pageBackend(), root, pageWidth, 60)
		markChange(t, m, "demo-stack")
		send(m, "space")
		markChange(t, m, "shop")
		send(m, "space")
		markChange(t, m, "")
		send(m, "space", "+")
		contains(t, m, "Commit 3 changes one after the other", "demo-stack", envFile, composeFile, "shop, shop-worker", "shared/app.env", "Other files", "README.md")
		groups := m.chg.groups
		want := []string{"source", "rollout", "--yes", "--output", "json", "--progress", "json", "--",
			stackDir + ":demo-stack@" + groups[0].State, stackDir + ":shop@" + groups[2].State, stackDir + ":@" + groups[4].State}
		if command := strings.Join(strings.Fields(sudoCommand(want)), ""); !strings.Contains(flatCommand(m), command) {
			t.Fatalf("the question lacks %q:\n%s", command, m.render())
		}
		if len(f.reqs) != 0 {
			t.Fatal("something ran before the answer")
		}
		f.report = rollReport
		send(m, "y")
		if got := commandsOf(f); len(got) != 1 || !slices.Equal(got[0], want) {
			t.Fatalf("root %v: commands %q, want %q", root, got, want)
		}
		if len(f.bgs) != 1 || len(f.execs) > 1 {
			t.Fatalf("%d background commands, the terminal was taken %d times", len(f.bgs), len(f.execs))
		}
	}
}

// Without a state the group is named alone; without a tick the marked row is committed, and a row that is not ready is not.
func TestRolloutArgumentsAndChoice(t *testing.T) {
	g := changeGroup{folder: "/srv/a:b", SourceChangeGroup: chgGroup("", []string{"web", "db"}, "x")}
	g.State = ""
	if got := rolloutArgs([]changeGroup{g}); got[len(got)-1] != "/srv/a:b:web" {
		t.Fatalf("args %v", got)
	}
	m, _ := pageModel(t, i18n.English, pageBackend(), false, wideWidth, 40)
	markChange(t, m, "wiki")
	send(m, "+")
	if m.modal != nil || !strings.Contains(toldNotice(m), "Tick at least one change") {
		t.Fatalf("notice %q", toldNotice(m))
	}
	markChange(t, m, "mail-relay")
	send(m, "+")
	containsFlat(t, m, "Commit mail-relay and roll it out?")
}

func TestRolloutShowsItsProgressWhileItRuns(t *testing.T) {
	b := pageBackend()
	b.setLog(rollRunA, "2026-10-31T10:00:00Z step run demo-stack at 0123456789ab (commit)\n2026-10-31T10:00:01Z info pulling\nhalf a li")
	h := startHeld(t, b, "demo-stack", "mail-relay", "shop")
	m := h.m
	contains(t, m, "Commit and roll out", "running 1/3", "waiting")
	// A line arrives in two pieces, beside lines that are no progress.
	h.say(t, "warning: not for the interface\n"+`{"index":0,"state":"committing","folder":"x"}`+"\n"+`{"index":0,"state":"run`)
	contains(t, m, "committing")
	h.say(t, `ning","stack":"demo-stack","commit":"`+commitA+`","run":"`+rollRunA+`"}`+"\n"+`{"index":9,"state":"running"}`+"\n")
	contains(t, m, "running", "Log of run "+rollRunA, "info pulling", "Commit "+short(commitA))
	if strings.Contains(m.render(), "half a li") {
		t.Fatal("a line still being written is shown")
	}
	head := strings.SplitN(m.render(), "\n", 2)[0]
	if !strings.Contains(head, "Commit 1/3: demo-stack") {
		t.Fatalf("the header does not name the work: %q", head)
	}
	// Closed, the work runs on: the key of the commit and the list of the work lead back to it.
	send(m, "esc")
	contains(t, m, "Commit 1/3: demo-stack is under way")
	send(m, "+")
	if m.shownRollout() == nil || m.modal != nil {
		t.Fatalf("the key did not open the progress:\n%s", m.render())
	}
	send(m, "go:stacks", "f3", "l")
	if m.shownRollout() == nil {
		t.Fatalf("the list of the work did not open the progress:\n%s", m.render())
	}
	// No other action on stacks begins meanwhile.
	send(m, "go:stacks", "a")
	if m.modal != nil || !strings.Contains(toldNotice(m), "still running") && toldNotice(m) == "" {
		t.Fatalf("a deploy was asked for during the commit:\n%s", m.render())
	}
	h.say(t, `{"index":0,"state":"done","result":"succeeded"}`+"\n"+`{"index":1,"state":"checking","folder":"x"}`+"\n")
	h.end(rollReport, exitCode(t, "1"))
	containsFlat(t, m, "Commit finished", "The commit has ended: 1 succeeded, 2 not.", "demo-stack: succeeded", "mail-relay: rolled back", "shop: not started")
	send(m, "l")
	contains(t, m, "finished: 1 succeeded, 2 not", "changed since it was selected")
}

func TestRolloutResultOfAFailedMiddle(t *testing.T) {
	b := pageBackend()
	b.setLog(rollRunB, "2026-10-31T10:01:00Z step up\n")
	h := startHeld(t, b, "demo-stack", "mail-relay", "shop")
	m := h.m
	h.say(t, `{"index":1,"state":"running","stack":"mail-relay","run":"`+rollRunB+`"}`+"\n")
	b.setLog(rollRunB, "2026-10-31T10:01:00Z step up\n2026-10-31T10:01:09Z result rolled-back\n")
	// The service has taken the first group and reverted the second by the end.
	folder := &b.allChanges[control.EngineSystem].Folders[0]
	folder.Groups = folder.Groups[2:]
	h.end(rollReport, exitCode(t, "1"))
	contains(t, m, "finished: 1 succeeded, 2 not", "the container exited", "not started", "changed since it was selected")
	m.chg.ro.list.Select("r1")
	// The log is read once more after the end, for its last lines.
	fireProgress(t, m)
	contains(t, m, "rolled-back")
	if n := len(timersOf[m].fns); n > 1 {
		t.Fatalf("%d timers are left", n)
	}
	// The log below has its own keys; esc ends its search before it closes the view.
	send(m, "/", "s", "t", "enter")
	if m.chg.ro.view.Query() != "st" {
		t.Fatalf("the log was not searched: %q", m.chg.ro.view.Query())
	}
	send(m, "esc")
	contains(t, m, "Commit "+short(commitB), "Run "+rollRunB)
	send(m, "enter")
	if m.area != areaRuns || m.log.row.id != rollRunB {
		t.Fatalf("enter did not open the run:\n%s", m.render())
	}
	send(m, "go:changes", "esc")
	wantTicked(t, m, "shop, shop-worker")
	if m.busy() || slices.ContainsFunc(m.workItems(), func(it workItem) bool { return strings.HasPrefix(it.label, "Commit") }) {
		t.Fatalf("work left: %+v", m.workItems())
	}
}

// A command that began nothing leaves the ticks and says why: no password, or a failure qhost names in its own line.
func TestRolloutThatNeverBegan(t *testing.T) {
	b := pageBackend()
	m, f := pageModel(t, i18n.English, b, false, wideWidth, 40)
	f.runErr, f.stderr = exitCode(t, "2"), "qhost: invalid-argument: invented reason\n"
	send(m, "a", "+", "y")
	if m.shownRollout() != nil || m.busy() || !strings.Contains(toldFailure(m), "invented reason") {
		t.Fatalf("failure %q:\n%s", toldFailure(m), m.render())
	}
	wantTicked(t, m, "demo-stack", "mail-relay", "shop, shop-worker", "Other files")
	f.stderr = "sudo: a password is required\n"
	send(m, "+", "y")
	if !strings.Contains(toldFailure(m), m.text.Lookup(textHostErrNoCredential)) {
		t.Fatalf("failure %q", toldFailure(m))
	}
}

// A command that broke off without its report keeps what the progress said and calls the rest by its name.
func TestRolloutThatBrokeOff(t *testing.T) {
	h := startHeld(t, pageBackend(), "demo-stack", "mail-relay", "shop")
	h.say(t, `{"index":0,"state":"done","commit":"`+commitA+`","result":"succeeded"}`+"\n"+`{"index":1,"state":"committing"}`+"\n")
	h.end("", exitCode(t, "130"))
	var got []string
	for _, it := range h.m.chg.ro.items {
		got = append(got, it.result)
	}
	if !slices.Equal(got, []string{rollSucceeded, rollUnknown, rollNotStarted}) || h.m.chg.ro.problem == "" {
		t.Fatalf("results %v, problem %q", got, h.m.chg.ro.problem)
	}
}

func TestQuitDuringARolloutNamesWhatIsLost(t *testing.T) {
	h := startHeld(t, pageBackend(), "demo-stack", "mail-relay", "shop")
	h.say(t, `{"index":1,"state":"running"}`+"\n")
	send(h.m, "q")
	containsFlat(t, h.m, "Quit anyway?", "Under way: Commit 2/3: mail-relay", "Stacks the action commit has not started yet: 1")
	notes := strings.Join(h.m.goingOn(), "\n")
	if !strings.Contains(notes, "Commit 2/3: mail-relay") || !strings.Contains(notes, "did not start on: shop, shop-worker") {
		t.Fatalf("notes %q", notes)
	}
}

// The feed is written by the goroutine of the command while the event loop reads it.
func TestRolloutFeedTakesWholeLinesFromAnotherGoroutine(t *testing.T) {
	var f rolloutFeed
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range 200 {
			line := fmt.Sprintf(`{"index":%d,"state":"running"}`+"\n", i)
			_, _ = f.Write([]byte(line[:7]))
			_, _ = f.Write([]byte(line[7:]))
		}
		_, _ = f.Write([]byte("{broken\n[1]\n{}\nqhost: runtime: 1 of 3 group(s) did not succeed"))
	})
	var got []rolloutLine
	for range 50 {
		got = append(got, f.take()...)
	}
	wg.Wait()
	other := f.end()
	got = append(got, f.take()...)
	if len(got) != 200 || got[199].Index != 199 {
		t.Fatalf("%d lines", len(got))
	}
	if !strings.HasSuffix(other, "qhost: runtime: 1 of 3 group(s) did not succeed\n") || !strings.Contains(other, "{broken") {
		t.Fatalf("other lines %q", other)
	}
}

func goldenChangesPage(t *testing.T, name string, act func(*testing.T, *Model, *fakeRoot)) {
	t.Helper()
	for langName, lang := range goldenLangs {
		for size, width := range goldenSizes {
			t.Run(langName+"."+size, func(t *testing.T) {
				b := pageBackend()
				b.setLog(rollRunB, "2026-10-31T10:01:00Z step run mail-relay at 222222222222 (commit)\n2026-10-31T10:01:09Z result rolled-back\n")
				m, f := pageModel(t, lang, b, false, width, settingsRows)
				m.now = func() time.Time { return progressNow }
				act(t, m, f)
				screen := m.render()
				checkScreen(t, screen, width, settingsRows)
				checkGolden(t, "changes."+name+"."+langName+"."+size+".golden", screen+"\n")
			})
		}
	}
}

func TestGoldenChangesPage(t *testing.T) {
	goldenChangesPage(t, "list", func(t *testing.T, m *Model, _ *fakeRoot) {
		markChange(t, m, "demo-stack")
		send(m, "space", "enter")
	})
}

func TestGoldenChangesPageHeld(t *testing.T) {
	goldenChangesPage(t, "held", func(t *testing.T, m *Model, _ *fakeRoot) { markChange(t, m, "wiki") })
}

func TestGoldenChangesPageQuestion(t *testing.T) {
	goldenChangesPage(t, "question", func(_ *testing.T, m *Model, _ *fakeRoot) { send(m, "a", "+") })
}

func TestGoldenChangesPageResult(t *testing.T) {
	goldenChangesPage(t, "result", func(t *testing.T, m *Model, f *fakeRoot) {
		f.report, f.runErr = rollReport, exitCode(t, "1")
		f.stderr = `{"index":1,"state":"running","stack":"mail-relay","run":"` + rollRunB + `"}` + "\n"
		for _, s := range []string{"demo-stack", "mail-relay", "shop"} {
			markChange(t, m, s)
			send(m, "space")
		}
		send(m, "+", "y")
		fireProgress(t, m)
		m.chg.ro.list.Select(kittui.ItemID("r1"))
	})
}
