package stationtui

import (
	"testing"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tuitest"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

func TestIconsFollowTheStandard(t *testing.T) {
	keys, err := tuiparts.NewKeymap(keyTable(true), kittui.CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	meanings := tuiparts.ActionMeanings()
	// The table of a host has actions of its own.
	known := map[kittui.ActionID]bool{}
	for _, a := range keys.Actions() {
		known[a.ID] = true
	}
	for id := range meanings {
		if !known[id] {
			delete(meanings, id)
		}
	}
	tuitest.CheckIcons(t, tuitest.IconApp{Actions: keys.Actions(), Meanings: meanings, Places: []tuitest.IconPlace{
		{Name: "area/control", Meaning: kittui.MeaningMachines, Icon: controlIcon},
		{Name: "area/platform", Meaning: kittui.MeaningSettings, Icon: platformIcon},
	}})
}
