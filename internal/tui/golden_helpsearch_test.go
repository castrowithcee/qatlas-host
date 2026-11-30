package tui

import "testing"

// The hits of the help search come from the kit: each hit shows where it lies, topic, page and section.
func TestGoldenHelpSearch(t *testing.T) {
	goldenScreens(t, "help.search", goldenRows, demoBackend, "?", "/", "b", "a", "c", "k", "u", "p")
}
