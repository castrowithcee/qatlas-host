package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

var cancelSudo = []string{"stack", "cancel", "--yes", "--output", "json", "--", "web-shop"}

// toActiveStack marks the stack with the active run, the last row but one of the list.
func toActiveStack(m *Model) {
	send(m, "end", "up")
}

// toActiveRun moves the cursor of the Runs list to the active run.
func toActiveRun(t *testing.T, m *Model) {
	t.Helper()
	send(m, "go:runs")
	for range 20 {
		if r, ok := m.selectedRun(); ok && r.active {
			return
		}
		send(m, "down")
	}
	t.Fatal("no active run in the list")
}

func rootModel(t *testing.T) (*Model, *fakeBackend) {
	t.Helper()
	b := demoBackend()
	m := newTestModel(t, i18n.English, b, wideWidth, 40)
	m.euid = func() int { return 0 }
	return m, b
}

func TestCancelRunIsOfferedOnlyWithAnActiveRun(t *testing.T) {
	m, b := rootModel(t)
	send(m, "!")
	if m.modal != nil || len(b.actions()) != 0 || strings.Contains(m.render(), "cancel run") {
		t.Fatalf("offered on a stack without an active run:\n%s", m.render())
	}
	toActiveStack(m)
	contains(t, m, "cancel run")
	send(m, "enter")
	contains(t, m, "cancel run")
	send(m, "esc", "home", "enter")
	if strings.Contains(m.render(), "cancel run") {
		t.Fatalf("offered in the detail of a stack without an active run:\n%s", m.render())
	}
	send(m, "!")
	if m.modal != nil {
		t.Fatal("the key opened a question in the detail of a stack without an active run")
	}
	send(m, "esc")
	send(m, "go:runs")
	for r, ok := m.selectedRun(); ok && r.active; r, ok = m.selectedRun() {
		send(m, "down")
	}
	send(m, "!")
	if m.modal != nil {
		t.Fatal("the key acts on a run that is over")
	}
}

func TestCancelRunAsksWithTheConsequenceFromEveryScreen(t *testing.T) {
	for name, to := range map[string]func(*testing.T, *Model){
		"stacks": func(_ *testing.T, m *Model) { toActiveStack(m) },
		"detail": func(_ *testing.T, m *Model) { toActiveStack(m); send(m, "enter") },
		"runs":   toActiveRun,
	} {
		t.Run(name, func(t *testing.T) {
			m, b := rootModel(t)
			to(t, m)
			send(m, "!")
			contains(t, m, "Cancel the run of stack web-shop?", "The run ends as cancelled")
			send(m, "n")
			if len(b.actions()) != 0 {
				t.Fatalf("cancelled before the confirmation: %v", b.actions())
			}
			send(m, "!", "y")
			if got := b.actions(); !slices.Equal(got, []string{"cancel:web-shop"}) {
				t.Fatalf("calls %v", got)
			}
			contains(t, m, "is told to end")
		})
	}
}

func TestCancelRunWithoutRootRunsTheCommandThroughSudo(t *testing.T) {
	b := demoBackend()
	m, f := sudoDetailModel(t, i18n.English, b, wideWidth, 40)
	f.report = `{"stack":"web-shop","run":"20261030T150000Z-0000000b","cancelled":true}`
	toActiveStack(m)
	send(m, "!")
	showsCommand(t, m, cancelSudo)
	if len(f.reqs) != 0 {
		t.Fatalf("sudo ran before the answer: %+v", f.reqs)
	}
	send(m, "y")
	if got := commandsOf(f); len(got) != 1 || !slices.Equal(got[0], cancelSudo) {
		t.Fatalf("commands %v", got)
	}
	if len(b.actions()) != 0 {
		t.Fatalf("the service was called directly: %v", b.actions())
	}
	contains(t, m, "is told to end")
}

func TestCancelRunFailureIsShown(t *testing.T) {
	m, b := rootModel(t)
	b.errs = map[string]error{"cancel:web-shop": errors.New("no run in progress")}
	toActiveStack(m)
	send(m, "!", "y")
	contains(t, m, "no run in progress")
}

func TestCancelRunIsGermanToo(t *testing.T) {
	b := demoBackend()
	m := newTestModel(t, i18n.German, b, wideWidth, 40)
	m.euid = func() int { return 0 }
	toActiveStack(m)
	contains(t, m, "Lauf abbrechen")
	send(m, "!")
	contains(t, m, "Den Lauf des Stacks web-shop abbrechen?", "Der Lauf endet als abgebrochen")
}

func TestGoldenCancelRunQuestion(t *testing.T) {
	goldenScreens(t, "cancelrun.question", detailEditRows, demoBackend, "end", "up", "!")
}
