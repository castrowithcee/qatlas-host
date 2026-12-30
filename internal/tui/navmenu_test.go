package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

func TestTheFrameTakesTheSidebar(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	m.setZone(kittui.ZoneSidebar)
	m.render()
	if err := kittui.CheckFrame(m.frameSpec()); err != nil {
		t.Fatal(err)
	}
}
