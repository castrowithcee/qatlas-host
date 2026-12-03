package tui

import "testing"

func TestGoldenKeyOverviewStacks(t *testing.T) {
	goldenScreens(t, "keys.stacks", detailRows, demoBackend, "k")
}

func TestGoldenKeyOverviewDetail(t *testing.T) {
	goldenScreens(t, "keys.detail", detailRows, demoBackend, "enter", "k")
}
