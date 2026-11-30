package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// progressRows is the height of the goldens of the progress view: the stacks, the steps and some lines of the log.
const progressRows = 26

// goldenProgress fixes the screen of an update of demo-stack and mail-relay after then acted on it.
func goldenProgress(t *testing.T, prefix string, then func(t *testing.T, m *Model, b *fakeBackend, held *[]tea.Msg)) {
	t.Helper()
	for name, lang := range goldenLangs {
		for size, width := range goldenSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				b := demoBackend()
				m := newTestModel(t, lang, b, width, progressRows)
				held := startUpdate(t, m, b, "demo-stack", "mail-relay")
				then(t, m, b, &held)
				screen := m.render()
				checkScreen(t, screen, width, progressRows)
				checkGolden(t, prefix+"."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

// While the first stack pulls, the second waits.
func TestGoldenUpdateProgress(t *testing.T) {
	goldenProgress(t, "update.progress", func(*testing.T, *Model, *fakeBackend, *[]tea.Msg) {})
}

// Once both answered, the view holds the result.
func TestGoldenUpdateProgressDone(t *testing.T) {
	goldenProgress(t, "update.progress.done", func(t *testing.T, m *Model, b *fakeBackend, held *[]tea.Msg) {
		setActive(b, "demo-stack", "")
		b.setLog(progressRunA, progressLogA+"ne\n2026-10-31T10:00:40Z step up\n2026-10-31T10:00:52Z result succeeded \n")
		fireProgress(t, m)
		answerHeld(t, m, held)
		answerHeld(t, m, held)
	})
}

// Closed before the end, the update ends with a message.
func TestGoldenUpdateDoneMessage(t *testing.T) {
	goldenProgress(t, "update.done", func(t *testing.T, m *Model, b *fakeBackend, held *[]tea.Msg) {
		send(m, "esc")
		answerHeld(t, m, held)
		answerHeld(t, m, held)
	})
}
