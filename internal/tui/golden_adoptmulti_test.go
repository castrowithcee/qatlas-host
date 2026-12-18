package tui

import "testing"

// The goldens of taking over several projects, without root, at the narrow width: the table with a project that can
// move, one with downtime and one that is blocked, with the ticks, and the question over the ticked ones.

func goldenMulti(t *testing.T, prefix string, outcome string, steps ...string) {
	t.Helper()
	for name, lang := range goldenLangs {
		t.Run(name, func(t *testing.T) {
			m, _ := multiModelSized(t, lang, ctNarrow, sudoFolderRows, defaultPreviews(), outcome)
			send(m, steps...)
			screen := m.render()
			checkScreen(t, screen, ctNarrow, sudoFolderRows)
			checkGolden(t, prefix+"."+name+".narrow.golden", screen+"\n")
		})
	}
}

func TestGoldenMultiTable(t *testing.T) { goldenMulti(t, "containers.multi.table", "") }

func TestGoldenMultiTicked(t *testing.T) { goldenMulti(t, "containers.multi.ticked", "", "x") }

func TestGoldenMultiConfirm(t *testing.T) { goldenMulti(t, "containers.multi.confirm", "", "x", "Z") }
