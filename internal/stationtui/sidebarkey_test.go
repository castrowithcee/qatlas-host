package stationtui

import (
	"testing"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The key of the sidebar is the same in both interfaces, so it has to be free here as well: NewKeymap rejects a key
// that two actions of a page share.
func TestTheSidebarKeyIsFreeOnEveryPage(t *testing.T) {
	for _, host := range []bool{false, true} {
		if _, err := kittui.NewKeymap(append(keyTable(host), tuiparts.SidebarAction()), kittui.CharsetASCII); err != nil {
			t.Errorf("host %v: %v", host, err)
		}
	}
}
