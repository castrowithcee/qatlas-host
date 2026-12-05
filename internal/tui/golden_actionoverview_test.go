package tui

import "testing"

func TestGoldenActionOverviewStacks(t *testing.T) {
	goldenScreens(t, "keys.stacks", detailRows, demoBackend, "k")
}

func TestGoldenActionOverviewDetail(t *testing.T) {
	goldenScreens(t, "keys.detail", detailRows, demoBackend, "enter", "k")
}

// Under a question "This screen" lists its answers.
func TestGoldenActionOverviewQuestion(t *testing.T) {
	goldenScreens(t, "keys.question", detailRows, demoBackend, "u", "k")
}

// In a form "This screen" lists the keys of the form.
func TestGoldenActionOverviewForm(t *testing.T) {
	goldenScreens(t, "keys.form", detailRows, demoBackend, "enter", "b", "f4")
}
