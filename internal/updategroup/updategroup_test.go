package updategroup

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/updates"
)

func TestMergeJoinsImagesOfOneResult(t *testing.T) {
	up := func(image, current string) control.UpdateInfo {
		return control.UpdateInfo{Variable: "V", Image: image, Current: current, Selected: "2.0.0", Status: "update"}
	}
	rows := Merge([]control.UpdateInfo{up("a", "1.0.0"), up("b", "1.0.0"), up("c", "1.1.0"), {Variable: "W", Image: "a", Status: "current"}})
	if len(rows) != 3 || !slices.Equal(rows[0].Images, []string{"a", "b"}) || !slices.Equal(rows[1].Images, []string{"c"}) {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestMergeShowsTheRealErrorWithItsImage(t *testing.T) {
	fail := func(image, text string) control.UpdateInfo {
		return control.UpdateInfo{Variable: "V", Image: image, Status: "error", Error: text}
	}
	for _, items := range [][]control.UpdateInfo{
		{fail("a", updates.TextPeerFailed), fail("b", "registry down"), fail("c", updates.TextPeerFailed)},
		{fail("b", "registry down"), fail("a", updates.TextPeerFailed)},
	} {
		rows := Merge(items)
		if len(rows) != 1 || rows[0].Error != "b: registry down" {
			t.Fatalf("rows = %+v", rows)
		}
	}
	if rows := Merge([]control.UpdateInfo{fail("a", "registry down")}); rows[0].Error != "registry down" {
		t.Fatalf("single image error = %q", rows[0].Error)
	}
}
