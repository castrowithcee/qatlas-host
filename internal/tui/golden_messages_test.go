package tui

import "testing"

// The window of the messages holds a warning and an error with their details.
func TestGoldenMessageWindow(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, width := range goldenSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m := newTestModel(t, lang, demoBackend(), width, goldenRows)
				m.warn("the folder was not fetched\nThe last successful fetch is 2 hours old.")
				m.fail("cannot reach git.example.test\ndial tcp 192.0.2.10:443: connection refused")
				m.msgs.Drop()
				send(m, "!", "enter")
				screen := m.render()
				checkScreen(t, screen, width, goldenRows)
				checkGolden(t, "messages."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}
