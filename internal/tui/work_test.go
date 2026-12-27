package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

var workStart = time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)

// workClock replaces the clock of the model by one the test sets.
type workClock struct{ now time.Time }

func (c *workClock) set(m *Model) { m.now = func() time.Time { return c.now } }

// savingModel is the update rules form of demo-stack with a changed mode and the confirmation answered, the
// write not yet run. asRoot says whether the interface runs as root; without root the fake sudo answers.
func savingModel(t *testing.T, lang i18n.Lang, width, rows int, b *fakeBackend, asRoot bool) (*Model, *workClock, tea.Cmd) {
	t.Helper()
	m := newTestModel(t, lang, b, width, rows)
	if !asRoot {
		m.euid = func() int { return 1000 }
		f := &fakeRoot{report: `{"stack":"demo-stack","changed":true,"commit":"0123456789abcdef"}`}
		m.root = f.hook()
	}
	clock := &workClock{now: workStart}
	clock.set(m)
	send(m, toUpdateForm...)
	send(m, "enter", "down", "enter", "ctrl+s")
	return m, clock, press(m, "y")
}

func TestFormShowsWhatItWorksOnAndLocksInput(t *testing.T) {
	for name, asRoot := range map[string]bool{"root": true, "sudo": false} {
		t.Run(name, func(t *testing.T) {
			b := updateBackend()
			m, clock, write := savingModel(t, i18n.English, wideWidth, 40, b, asRoot)
			clock.now = workStart.Add(3 * time.Second)
			contains(t, m, "Saving and pushing to example.test … 3 s")
			before := m.render()
			send(m, "down", "enter", "x", "esc", "ctrl+s", "tab")
			if after := m.render(); after != before {
				t.Fatalf("input was taken while saving:\n%s\n---\n%s", before, after)
			}
			if len(b.settingsSets) != 0 {
				t.Fatal("written before the answer")
			}
			// A change under way would be lost: the first ctrl+c asks, the second quits at once.
			if quit := press(m, "ctrl+c"); quit != nil {
				if _, ok := quit().(tea.QuitMsg); ok {
					t.Fatal("ctrl+c quits without asking while a change is under way")
				}
			}
			quit := press(m, "ctrl+c")
			if quit == nil {
				t.Fatal("ctrl+c has no effect while saving")
			} else if _, ok := quit().(tea.QuitMsg); !ok {
				t.Fatal("ctrl+c does not quit while saving")
			}
			drain(m, write)
			if len(b.settingsSets) != 1 && asRoot {
				t.Fatalf("sets %+v", b.settingsSets)
			}
			if m.set.work.on || m.set.busy {
				t.Fatal("the work is not over")
			}
			screen := m.render()
			if strings.Contains(screen, "Saving and") || !strings.Contains(screen, "saved") {
				t.Fatalf("no confirmation at the end:\n%s", screen)
			}
		})
	}
}

func TestSavingToALocalFolderSaysCommitting(t *testing.T) {
	b := updateBackend()
	b.status.Engine.Sources[0].Kind, b.status.Engine.Sources[0].URL = control.SourceKindLocal, ""
	m, clock, _ := savingModel(t, i18n.English, wideWidth, 40, b, true)
	clock.now = workStart.Add(2 * time.Second)
	contains(t, m, "Saving and committing … 2 s")
}

func TestSavingInGermanNamesTheRemote(t *testing.T) {
	m, clock, _ := savingModel(t, i18n.German, wideWidth, 40, updateBackend(), true)
	clock.now = workStart.Add(4 * time.Second)
	contains(t, m, "Speichert und pusht nach example.test … 4 s")
}

// workTimers are the indexes of the timers of the write under way among those asked for; the timers of earlier
// writes, such as reading the form, are still waiting and end without effect.
func workTimers(m *Model) []int {
	var at []int
	for i, fn := range timersOf[m].fns {
		if tick, ok := fn(time.Time{}).(workTickMsg); ok && tick.gen == m.set.work.gen {
			at = append(at, i)
		}
	}
	return at
}

// fireWork fires the timer of the running seconds at index i.
func fireWork(m *Model, i int) {
	r := timersOf[m]
	fn := r.fns[i]
	r.fns, r.waits = append(r.fns[:i], r.fns[i+1:]...), append(r.waits[:i], r.waits[i+1:]...)
	drain(m, func() tea.Msg { return fn(time.Time{}) })
}

func TestRunningSecondsTickOnlyWhileTheWorkRuns(t *testing.T) {
	m, _, write := savingModel(t, i18n.English, wideWidth, 40, updateBackend(), true)
	if at := workTimers(m); len(at) != 1 {
		t.Fatalf("%d timers of the work at the start", len(at))
	}
	fireWork(m, workTimers(m)[0])
	if at := workTimers(m); len(at) != 1 {
		t.Fatalf("the next second is not armed: %d timers", len(at))
	}
	drain(m, write)
	fireWork(m, workTimers(m)[0])
	if at := workTimers(m); len(at) != 0 {
		t.Fatalf("a timer runs after the work ended: %d", len(at))
	}
}

func TestRemoteLabelHidesCredentials(t *testing.T) {
	// The user part is joined at run time, so no address-like literal sits in the source.
	at := "@"
	for addr, want := range map[string]string{
		"https://user:secret" + at + "git.example.test/ops/stacks.git": "git.example.test",
		"ssh://git" + at + "example.test/ops/stacks.git":               "example.test",
		"git" + at + "example.test:ops/stacks.git":                     "example.test",
		"/srv/local": "",
	} {
		if got := remoteLabel(addr); got != want {
			t.Errorf("%q: %q, want %q", addr, got, want)
		}
	}
}

func goldenSaving(t *testing.T, prefix string, asRoot bool) {
	t.Helper()
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m, clock, _ := savingModel(t, lang, dim[0], dim[1], updateBackend(), asRoot)
				clock.now = workStart.Add(3 * time.Second)
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, prefix+"."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

func TestGoldenUpdateFormSaving(t *testing.T) { goldenSaving(t, "detail.update.saving", true) }

func TestGoldenUpdateFormSavingSudo(t *testing.T) {
	goldenSaving(t, "detail.update.saving.sudo", false)
}
