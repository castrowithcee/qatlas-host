package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// keysLimit bounds a few dozen key presses with their drawings. They take well below a second; work that grows with the
// square of the number of stacks takes many times the limit.
const keysLimit = 10 * time.Second

// inTime runs fn and fails when it took longer than keysLimit.
func inTime(t *testing.T, what string, fn func()) {
	t.Helper()
	end := testwait.Deadline(keysLimit)
	fn()
	if late := time.Since(end); late > 0 {
		t.Errorf("%s took %s longer than %s", what, late, testwait.Scale(keysLimit))
	}
}

func TestEveryAreaWithAThousandStacksStaysUsable(t *testing.T) {
	m, b := fleetModel(t)
	for _, place := range []string{"go:overview", "go:stacks", "go:containers", "go:runs", "go:changes", "tab:software/routes", "tab:network/addresses"} {
		send(m, place)
		m.setZone(kittui.ZoneRows)
		inTime(t, "moving in "+place, func() { send(m, slices.Repeat([]string{"down", "pgdown"}, 20)...) })
	}
	send(m, "go:overview")
	inTime(t, "taking refreshes", func() {
		for range 10 {
			m.Update(fetch(m.ctx, b))
			m.render()
		}
	})
}

func TestAThousandStacksAreListedFilteredAndTicked(t *testing.T) {
	m, _ := fleetModel(t)
	for _, tt := range []struct {
		place string
		list  func() *kittui.List
		all   int
		found int
	}{
		{"go:stacks", func() *kittui.List { return m.list }, fleetSize, 10},
		{"go:containers", func() *kittui.List { return m.ctList }, fleetSize, 10},
		{"go:runs", func() *kittui.List { return m.runsList }, 2 * fleetRunsListed, 20},
		{"go:changes", func() *kittui.List { return m.chg.list }, fleetSize, 10},
	} {
		send(m, tt.place)
		m.setZone(kittui.ZoneRows)
		if n := len(tt.list().Shown()); n != tt.all {
			t.Errorf("%s lists %d rows, want %d", tt.place, n, tt.all)
		}
		inTime(t, "filtering in "+tt.place, func() { send(m, "/", "s", "h", "o", "p", "-", "0", "7", "3") })
		if n := len(tt.list().Shown()); n != tt.found {
			t.Errorf("%s: the filter finds %d rows, want %d", tt.place, n, tt.found)
		}
		send(m, "esc", "esc")
	}
	send(m, "go:stacks")
	m.setZone(kittui.ZoneRows)
	inTime(t, "ticking stacks", func() { send(m, "home", "down", "space", "down", "space", "home", "space") })
	if n := len(m.tickedStacks()); n != fleetSize {
		t.Errorf("%d stacks ticked, want all", n)
	}
	send(m, "go:changes")
	m.setZone(kittui.ZoneRows)
	inTime(t, "ticking changes", func() { send(m, "a") })
	if n := len(m.chosenChanges()); n != fleetSize {
		t.Errorf("%d changes ticked, want all", n)
	}
	// The command carries every group; the kernel takes 128 KiB for one argument and about 2 MiB for all.
	total := 0
	for _, arg := range rolloutArgs(m.chosenChanges()) {
		total += len(arg) + 1
	}
	if total > 1<<20 {
		t.Errorf("the command that commits every stack has %d bytes", total)
	}
}

func TestTheRunsOfAStackAreCompleteWhereTheListOfAllIsNot(t *testing.T) {
	m, b := fleetModel(t)
	old := fleetName(fleetSize - 1)
	send(m, "go:runs")
	contains(t, m, "The newest 1800 runs are listed")
	id, ok := m.stackOf("", old)
	if !ok {
		t.Fatal("no such stack")
	}
	if at := m.rows[id].lastAt; !at.Equal(b.runsOf[old].Runs[0].Started) {
		t.Errorf("the last run of %s started %v", old, at)
	}
	drain(m, m.open(id))
	_, cmd := m.Update(nil) // what follows every key
	drain(m, cmd)
	if got := m.render() + strings.Join(m.runLines("", old, 100), "\n"); !strings.Contains(got, b.runsOf[old].Runs[1].ID) {
		t.Errorf("the page of the stack lacks its older run:\n%s", got)
	}
	if r, ok := m.lastUpdateRun(old, ""); !ok || r.id != b.runsOf[old].Runs[0].ID {
		t.Errorf("the update to return from is %+v", r)
	}
	asked := b.called("runs:" + old)
	if asked != 1 {
		t.Errorf("the runs of the stack were read %d times", asked)
	}
	drain(m, m.reload())
	if b.called("runs:"+old) <= asked {
		t.Error("a refresh does not read the runs of the stack again")
	}
	send(m, "go:runs")
	if n := len(m.runsList.Shown()); n != 2*fleetRunsListed {
		t.Errorf("the list of all has %d runs after a stack was opened", n)
	}
	m.toggleStackOnly()
	if n := len(m.runsList.Shown()); n != 2 {
		t.Errorf("%d runs of the stack, want 2", n)
	}
	contains(t, m, "Runs of "+old+" only")
}

// answerSteps delivers the answers of the calls of a sequence until it ends, without the refreshes between them.
func answerSteps(m *Model, cmd tea.Cmd) {
	queue := []tea.Cmd{cmd}
	for len(queue) > 0 && m.run != nil {
		cmd, queue = queue[0], queue[1:]
		if cmd == nil {
			continue
		}
		switch msg := cmd().(type) {
		case tea.BatchMsg:
			queue = append(queue, msg...)
		case stepMsg, hostRanMsg:
			_, next := m.Update(msg)
			queue = append(queue, next)
		}
	}
}

func TestAThousandStacksAreUpdatedAtOnce(t *testing.T) {
	const failing = fleetSize - 5
	for _, sudo := range []bool{false, true} {
		m, b := fleetModel(t)
		var f *fakeRoot
		if sudo {
			m.euid = func() int { return 1000 }
			f = &fakeRoot{reports: func(argv []string) string {
				if stack := argv[len(argv)-1]; stack != fleetName(failing) {
					return `[{"stack":"` + stack + `","variable":"WEB_VERSION","from":"1.4.2","to":"1.5.0","result":"succeeded"}]`
				}
				return `[{"stack":"` + fleetName(failing) + `","result":"refused","error":"the folder has changes"}]`
			}}
			m.root = f.hook()
		} else {
			m.euid = func() int { return 0 }
			b.errs["update:"+fleetName(failing)] = noRepoError()
		}
		send(m, "go:stacks")
		m.setZone(kittui.ZoneRows)
		send(m, "home", "space")
		inTime(t, "updating every stack", func() {
			pressKey(m, "u")
			contains(t, m, "Update 1000 stacks")
			if b.called("changelog") != 0 {
				t.Error("the question waits for changelogs")
			}
			cmd := pressKey(m, "y")
			if sudo {
				contains(t, m, "Update 1000 stacks", "and 994 more")
				cmd = pressKey(m, "y")
			}
			contains(t, m, "running 1/1000", "… and 9")
			m.loading = true // no refresh between two stacks
			answerSteps(m, cmd)
		})
		contains(t, m, "finished: 999 ok, 1 failed", fleetName(failing)+"  failed", "more")
		if got := m.tickedStacks(); len(got) != 1 || m.rows[got[0]].name != fleetName(failing) {
			t.Errorf("%d stacks stay ticked, want the one that failed", len(got))
		}
		if !sudo {
			if n := b.called("update.call"); n != fleetSize {
				t.Errorf("%d stacks updated", n)
			}
			continue
		}
		commands := commandsOf(f)
		if len(commands) != fleetSize {
			t.Errorf("%d commands", len(commands))
		}
		for _, args := range commands {
			if len(strings.Join(args, " ")) > 1<<10 {
				t.Fatalf("a command has more than the arguments of one stack: %q", args)
			}
		}
	}
}
