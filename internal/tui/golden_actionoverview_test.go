package tui

import "testing"

func TestGoldenActionOverviewStacks(t *testing.T) {
	goldenScreens(t, "keys.stacks", detailRows, demoBackend, "k")
}

func TestGoldenActionOverviewDetail(t *testing.T) {
	goldenScreens(t, "keys.detail", detailRows, demoBackend, "enter", "k")
}
