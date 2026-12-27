package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// observeAsks are the ways to the question of each action that touches an observation, with the words of its
// consequence in English and German.
var observeAsks = []struct {
	name   string
	keys   []string
	en, de string
}{
	{"stop", keys("S"), "Stopping turns off the monitoring", "Stoppen schaltet die Überwachung ab"},
	{"restart", keys("ctrl+r"), "interrupts a data migration", "unterbricht eine Datenmigration"},
	{"deploy", keys("a"), "A run ends the observation", "Ein Lauf beendet die Beobachtung"},
	{"rollback", seq(rollbackFromRuns, keys("v")), "The return is a run", "Der Rückweg ist ein Lauf"},
	{"restore", seq(toRestore, keys("enter")), "Restoring replaces the current data", "Wiederherstellen ersetzt die aktuellen Daten"},
	{"settings", seq(toCheckForm, keys("pick:next", "ctrl+s")), "committed to the stack's repository", "in das Repository des Stacks committet"},
}

// unwrapped is the text inside the dialog borders without the blanks and hyphens it wraps its lines at, so a sentence
// is found where it breaks and what lies behind the dialog is left out.
func unwrapped(screen string) string {
	var in strings.Builder
	for _, line := range strings.Split(screen, "\n") {
		if first, last := strings.Index(line, "║"), strings.LastIndex(line, "║"); first >= 0 && last > first {
			in.WriteString(line[first+len("║") : last])
		}
	}
	return squash(in.String())
}

func squash(s string) string { return strings.NewReplacer(" ", "", "-", "").Replace(s) }

func observedBackend(observed bool) *fakeBackend {
	b := returnBackend()
	b.status.Engine.Sources = []control.SourceStatus{{ID: "src1", Path: "/srv/stacks", Kind: control.SourceKindRemote, URL: "ssh://git@example.test/ops/stacks.git"}}
	for i := range b.stacks.Stacks {
		b.stacks.Stacks[i].Source = "src1"
	}
	if observed {
		for i, st := range b.status.Engine.Stacks {
			if st.Name == "demo-stack" {
				b.status.Engine.Stacks[i].Observe = &control.ObserveInfo{Commit: commitA, Until: at(30, 12, 0)}
			}
		}
	}
	return b
}

func TestQuestionsWarnOnlyDuringAnObservation(t *testing.T) {
	for _, tt := range observeAsks {
		for _, root := range []bool{false, true} {
			for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
				for _, observed := range []bool{true, false} {
					m := newTestModel(t, lang, observedBackend(observed), wideWidth, 60)
					if root {
						m.euid = func() int { return 0 }
					}
					send(m, tt.keys...)
					screen := unwrapped(m.render())
					if m.modal == nil {
						t.Fatalf("%s: no question\n%s", tt.name, screen)
					}
					consequence, until := tt.en, "demo-stack is under observation after an update until 10-30 12:00"
					if lang == i18n.German {
						consequence, until = tt.de, "demo-stack steht nach einem Update unter Beobachtung bis 10-30 12:00"
					}
					if got := strings.Contains(screen, squash(until)) && strings.Contains(screen, squash(consequence)); got != observed {
						t.Errorf("%s root=%v %s observed=%v: warning shown = %v\n%s", tt.name, root, lang, observed, got, m.render())
					}
				}
			}
		}
	}
}

func TestAnObservationDoesNotBlockTheAction(t *testing.T) {
	b := observedBackend(true)
	m := newTestModel(t, i18n.English, b, wideWidth, 60)
	m.euid = func() int { return 0 }
	drain(m, press(m, "S", "y"))
	if got := b.actions(); len(got) != 1 || got[0] != "stop:demo-stack" {
		t.Fatalf("calls = %v", got)
	}
}

// Deploying after saved secrets starts at once as root, but during an observation it asks first with the warning.
func TestDeployNowAsRootAsksOnlyDuringAnObservation(t *testing.T) {
	for _, observed := range []bool{true, false} {
		b := observedBackend(observed)
		m := newTestModel(t, i18n.English, b, wideWidth, 60)
		m.euid = func() int { return 0 }
		cmd := m.deployNow("demo-stack", m.stackEngineOf("demo-stack"))
		if (m.modal != nil) != observed {
			t.Fatalf("observed=%v: question shown = %v", observed, m.modal != nil)
		}
		if !observed {
			drain(m, cmd)
			continue
		}
		if screen := unwrapped(m.render()); !strings.Contains(screen, squash("A run ends the observation")) {
			t.Fatalf("no warning in the question:\n%s", m.render())
		}
		drain(m, press(m, "y"))
		if got := b.actions(); len(got) != 1 || got[0] != "deploy:demo-stack" {
			t.Fatalf("calls = %v", got)
		}
	}
}
