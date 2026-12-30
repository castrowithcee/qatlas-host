package tui

import (
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// openCards unfolds every card of the page drawn last.
func openCards(m *Model) {
	m.render()
	m.cards.marks.ToggleAll(true, m.cards.area())
}

// demoTroubled is demoUpdates with a package list of nine days, so the page has a card for the restart and one for the list.
func demoTroubled() pkgmgr.Overview {
	ov := demoUpdates()
	ov.ListAge = 9 * 24 * time.Hour
	return ov
}

// troubledUpdates is Host > Updates with three cards: the restart, the package list and automatic updates that do not run.
func troubledUpdates(t *testing.T, height int) *Model {
	t.Helper()
	m, _ := systemModel(t, i18n.English, 86, height) // 80 cells beside the strip
	auto := demoAutoOwn(true)
	auto.Active = false
	m.autoSrc = autoSource(auto, nil)
	toUpdatesPage(t, m, demoTroubled(), nil)
	return m
}

const (
	titleOldList = "The package list was last refreshed 9 days ago."
	titleReboot  = "The host needs a restart."
	titleAutoOff = "Automatic updates are set up by Qatlas Host, but not running."
	textOldList  = "Newer updates are missing here."
	textReboot   = "1 package takes effect only after a restart."
)

func TestTheFirstCardIsOpenAndTheListKeepsItsRowsOnASmallScreen(t *testing.T) {
	m := troubledUpdates(t, 40)
	s := flat(m.render())
	lacks(t, "page", s, titleReboot, textReboot, "Restart host (B)", titleOldList, titleAutoOff, "libdemo1", "demo-server")
	fsHasNot(t, "page", s, textOldList, "last refreshed 9 days ago. Newer updates are not shown")

	// At 22 rows the open card closes first, and the list keeps its rows.
	m = troubledUpdates(t, 22)
	s = flat(m.render())
	lacks(t, "small page", s, titleOldList, titleReboot, titleAutoOff, "libdemo1", "demo-tools", "demo-server")
	fsHasNot(t, "small page", s, textReboot)

	// Where not even the titles fit, a line counts the others.
	m = troubledUpdates(t, 17)
	s = flat(m.render())
	lacks(t, "low page", s, titleReboot, "More notices need a taller window: 2.", "libdemo1")
}

func TestCardsAreReachedAndFoldedWithTheKeys(t *testing.T) {
	m := troubledUpdates(t, 40)
	send(m, "down", "up", "up")
	if !m.markedCard() || !m.cards.marks.Marked("auto.off") {
		t.Fatalf("up from the first row does not mark the last card:\n%s", m.render())
	}
	offers(t, m, m.text.Lookup(kittui.TextSectionsFold))
	send(m, "enter")
	lacks(t, "opened card", flat(m.render()), "Setting them up again turns them on.")
	send(m, "up", "enter")
	lacks(t, "opened card", flat(m.render()), textOldList)
	send(m, "up", "enter")
	fsHasNot(t, "closed card", flat(m.render()), textReboot)
	send(m, "up")
	if m.focus() == kittui.ZoneRows || m.markedCard() {
		t.Fatalf("up from the first card does not lead to the sidebar: %s", m.focus())
	}
	// What was folded stays, also after a read.
	send(m, "tab", "R")
	s := flat(m.render())
	lacks(t, "page read again", s, textOldList, "Setting them up again turns them on.")
	fsHasNot(t, "page read again", s, textReboot)
	// Down from the last card leads into the list, whose keys act again.
	send(m, "up", "down", "down")
	if id, _ := m.sys.upd.list.Selected(); m.markedCard() || id != "demo-tools" {
		t.Fatalf("the list does not take the keys: marked %v, row %q", m.markedCard(), id)
	}
}

func TestACardFoldsOnAClickAndItsButtonTakesTheWayOfItsKey(t *testing.T) {
	m := troubledUpdates(t, 40)
	m.mouseOn = true
	send(m, "B")
	want := m.render()
	send(m, "n")
	clickOn(t, m, "Restart host (B)")
	if got := m.render(); m.modal == nil || got != want {
		t.Fatalf("the button asks:\n%s\nwant what the key asks:\n%s", got, want)
	}
	send(m, "n")
	clickOn(t, m, titleOldList)
	lacks(t, "opened card", flat(m.render()), textOldList, "Refresh list (l)")
}

func TestACardGoesWithItsCause(t *testing.T) {
	m := troubledUpdates(t, 40)
	ov := demoUpdates()
	ov.Reboot = pkgmgr.Reboot{}
	m.autoSrc = autoSource(demoAutoOwn(true), nil)
	toUpdatesPageAgain(m, ov)
	s := flat(m.render())
	fsHasNot(t, "page", s, titleOldList, titleReboot, titleAutoOff, "restart host")
	lacks(t, "page", s, "Package list refreshed 2 days ago.", "libdemo1")
	send(m, "up")
	if m.focus() == kittui.ZoneRows {
		t.Fatal("up from the first row stays in the page although no card is left")
	}
}

func TestCardsOfAPageOfTextScrollWithItAndFoldWithTheKeys(t *testing.T) {
	orders := []roothelper.OpenOrder{{ID: revertID, Made: testNow, At: testNow.Add(7 * time.Minute)}}
	m, _ := sshPortModel(t, i18n.English, sshTrialJSON(`"22","40222"`, true, 0, revertID), orders)
	m.height = 20
	m.render()
	const way = "start Qatlas Host there"
	send(m, "tab", "down")
	if !m.markedCard() || !strings.Contains(flat(m.render()), way) {
		t.Fatalf("down does not mark the card:\n%s", m.render())
	}
	send(m, "enter")
	fsHasNot(t, "closed card", flat(m.render()), way)
	send(m, "enter", "end")
	if s := m.render(); m.sec.sshScroll.Offset() == 0 || !strings.Contains(flat(s), "within 10m.") {
		t.Fatalf("the end of the page is not reached:\n%s", s)
	}
	send(m, "home", "up", "up")
	if m.focus() == kittui.ZoneRows {
		t.Fatal("up at the top does not lead to the sidebar")
	}
	m.mouseOn = true
	m.render()
	clickOn(t, m, "Confirm port change (n)")
	if m.modal == nil || !strings.Contains(flat(m.render()), "qhost host confirm "+revertID) {
		t.Fatalf("the button does not ask as its key does:\n%s", m.render())
	}
}

func TestEveryCardTextIsInBothLanguagesWithoutSemicolonOrCommand(t *testing.T) {
	for id, pair := range joinPairs(cardTexts, pageCardTexts) {
		for i, text := range pair {
			if text == "" || strings.Contains(text, ";") || strings.Contains(text, "systemctl") || strings.Contains(text, "sudo qhost") || !strings.HasSuffix(text, ".") {
				t.Errorf("%s in language %d: %q", id, i, text)
			}
		}
		if strings.Count(pair[0], "%") != strings.Count(pair[1], "%") {
			t.Errorf("%s: the languages take different values: %q", id, pair)
		}
	}
}

func TestAListGetsItsCursorBackAfterACardWasMarked(t *testing.T) {
	m, _ := systemModel(t, i18n.English, pageWidth, 40)
	toProposalsPage(t, m, demoHostProposals(t))
	m.sys.prop.err = client.ErrNotRunning // the page keeps what it read before
	before := m.render()
	send(m, "up")
	if !m.markedCard() || m.render() == before {
		t.Fatalf("the card is not marked:\n%s", m.render())
	}
	send(m, "up", "tab")
	if got := m.render(); got != before {
		t.Fatalf("the page after the way up and back:\n%s\nwant:\n%s", got, before)
	}
}

func TestGoldenSystemUpdatesCards(t *testing.T) {
	goldenSystem(t, "system.updates.cards", func(t *testing.T, m *Model) {
		auto := demoAutoOwn(true)
		auto.Active = false
		m.autoSrc = autoSource(auto, nil)
		toUpdatesPage(t, m, demoTroubled(), nil)
		send(m, "up")
	})
}

func TestGoldenSecuritySSHPortWaits(t *testing.T) {
	goldenSystem(t, "security.ssh.port", func(t *testing.T, m *Model) {
		m.orders = func() ([]roothelper.OpenOrder, error) {
			return []roothelper.OpenOrder{{ID: revertID, Made: testNow, At: testNow.Add(7 * time.Minute)}}, nil
		}
		f := &fakeRoot{reports: func([]string) string { return sshTrialJSON(`"22","40222"`, false, 0, revertID) }}
		m.root = f.hook()
		send(m, "tab:security/ssh", "R")
	})
}

func joinPairs(sets ...map[kittui.TextID]tuiparts.Pair) map[kittui.TextID]tuiparts.Pair {
	all := map[kittui.TextID]tuiparts.Pair{}
	for _, set := range sets {
		maps.Copy(all, set)
	}
	return all
}
