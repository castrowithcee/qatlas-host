package tui

import (
	"testing"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tuitest"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

func TestIconsFollowTheStandard(t *testing.T) {
	keys, err := tuiparts.NewKeymap(keyTable(), kittui.CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	meanings := tuiparts.ActionMeanings()
	// The table of the control station has actions of its own.
	known := map[kittui.ActionID]bool{}
	for _, a := range keys.Actions() {
		known[a.ID] = true
	}
	for id := range meanings {
		if !known[id] {
			delete(meanings, id)
		}
	}
	place := func(id kittui.AreaID, meaning kittui.Meaning) tuitest.IconPlace {
		return tuitest.IconPlace{Name: "area/" + string(id), Meaning: meaning, Icon: areaIcons[id]}
	}
	tuitest.CheckIcons(t, tuitest.IconApp{Actions: keys.Actions(), Meanings: meanings, Places: []tuitest.IconPlace{
		place(areaOverview, kittui.MeaningOverview), place(areaBackups, kittui.MeaningBackup),
		place(areaControl, kittui.MeaningMachines), place(areaPlatform, kittui.MeaningSettings),
	}})
}
