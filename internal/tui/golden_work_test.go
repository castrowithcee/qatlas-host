package tui

import "testing"

// goldenWork fixes the Stacks screen of the backend after then acted on it. One running work is in every golden of
// the demo backend.
func goldenWork(t *testing.T, prefix string, backend func() *fakeBackend, then func(t *testing.T, m *Model, b *fakeBackend)) {
	t.Helper()
	for name, lang := range goldenLangs {
		for size, width := range goldenSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				b := backend()
				m := newTestModel(t, lang, b, width, goldenRows)
				then(t, m, b)
				screen := m.render()
				checkScreen(t, screen, width, goldenRows)
				checkGolden(t, prefix+"."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

// At rest the header shows no work.
func TestGoldenWorkRest(t *testing.T) {
	goldenWork(t, "work.rest", quietBackend, func(*testing.T, *Model, *fakeBackend) {})
}

// Several works are counted behind the first.
func TestGoldenWorkSeveral(t *testing.T) {
	goldenWork(t, "work.several", busyBackend, func(*testing.T, *Model, *fakeBackend) {})
}

// The list shows every work with its running time.
func TestGoldenWorkList(t *testing.T) {
	goldenWork(t, "work.list", busyBackend, func(_ *testing.T, m *Model, _ *fakeBackend) { send(m, "f3") })
}

// An ended run shows its result for a moment.
func TestGoldenWorkEnd(t *testing.T) {
	goldenWork(t, "work.end", demoBackend, func(t *testing.T, m *Model, b *fakeBackend) {
		endRun(b, "web-shop")
		b.runs.Runs[0].Result = "rolled-back"
		load(t, m)
	})
}
