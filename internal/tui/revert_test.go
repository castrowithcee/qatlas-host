package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
)

const revertID = "20261030T145000.000000Z-abcdef"

// revertModel is the overview of a host with one change that waits for a confirmation until deadline.
func revertModel(t *testing.T, lang i18n.Lang, width int, deadline time.Time) (*Model, *fakeRoot) {
	t.Helper()
	return ordersModel(t, lang, width, roothelper.OpenOrder{ID: revertID, Made: time.Date(2026, 10, 30, 14, 50, 0, 0, time.UTC), At: deadline})
}

const unfinishedID = "20261030T144000.000000Z-123456"

// unfinishedOrder is the order of a change that was cut off.
func unfinishedOrder() roothelper.OpenOrder {
	return roothelper.OpenOrder{ID: unfinishedID, Made: time.Date(2026, 10, 30, 14, 40, 0, 0, time.UTC), At: testNow.Add(4 * time.Minute), Unfinished: true}
}

// ordersModel is the overview of a host with these open orders.
func ordersModel(t *testing.T, lang i18n.Lang, width int, orders ...roothelper.OpenOrder) (*Model, *fakeRoot) {
	t.Helper()
	m := newTestModel(t, lang, demoBackend(), width, goldenRows)
	m.euid = func() int { return 1000 }
	f := &fakeRoot{report: "{}"}
	m.root = f.hook()
	m.orders = func() ([]roothelper.OpenOrder, error) {
		return orders, nil
	}
	send(m, "go:overview")
	drain(m, m.readRevert())
	return m, f
}

func TestRevertNoticeAtStartAndOverviewSection(t *testing.T) {
	m, _ := revertModel(t, i18n.English, wideWidth, testNow.Add(8*time.Minute+20*time.Second))
	if !strings.Contains(toldNotice(m), "10-30 15:09") || !strings.Contains(toldNotice(m), "new SSH login") {
		t.Errorf("notice %q", toldNotice(m))
	}
	// The two lines of the notice and the sub-tabs leave the explanation one line less than it needs.
	m.Update(tea.WindowSizeMsg{Width: wideWidth, Height: goldenRows + 1})
	m.msgs.Drop()
	screen := m.render()
	for _, want := range []string{"Waiting for your confirmation", "9 min left", "enter: confirm", "tmux, screen"} {
		if !strings.Contains(flat(screen), want) {
			t.Errorf("%q missing:\n%s", want, screen)
		}
	}
}

func TestRevertPastDeadlineIsBeingTakenBack(t *testing.T) {
	m, f := revertModel(t, i18n.English, wideWidth, testNow.Add(-time.Minute))
	screen := m.render()
	if !strings.Contains(screen, "being taken back now") || strings.Contains(screen, "left") || strings.Contains(screen, "-") && strings.Contains(screen, "-1") {
		t.Errorf("overdue order:\n%s", screen)
	}
	m.ov.key = "revert:" + revertID
	m.overviewOpen()
	if m.modal != nil || len(f.reqs) != 0 || !strings.Contains(toldNotice(m), "nothing left to confirm") {
		t.Errorf("modal %v, requests %v, notice %q", m.modal, f.reqs, toldNotice(m))
	}
}

func TestRevertConfirmHandsTheTerminalToSudo(t *testing.T) {
	m, f := revertModel(t, i18n.German, wideWidth, testNow.Add(5*time.Minute))
	m.render()
	send(m, "enter")
	if m.modal == nil || !strings.Contains(flat(m.render()), "qhost host confirm "+revertID) {
		t.Fatalf("no question with the command:\n%s", m.render())
	}
	send(m, "y")
	if len(f.reqs) != 1 || strings.Join(f.reqs[0].Args, " ") != "host confirm "+revertID || !f.reqs[0].Terminal {
		t.Fatalf("requests %+v", f.reqs)
	}
	if len(f.execs) != 1 || f.execs[0].Args[0] != "sudo-fake" {
		t.Errorf("not handed to sudo: %v", f.execs)
	}
	if !strings.Contains(toldResult(m), "bleibt") {
		t.Errorf("result %q", toldResult(m))
	}
}

func goldenRevert(t *testing.T, name string, left time.Duration) {
	for lname, lang := range goldenLangs {
		for size, width := range goldenSizes {
			t.Run(lname+"."+size, func(t *testing.T) {
				m, _ := revertModel(t, lang, width, testNow.Add(left))
				m.msgs.Drop()
				screen := m.render()
				checkScreen(t, screen, width, goldenRows)
				checkGolden(t, name+"."+lname+"."+size+".golden", screen+"\n")
			})
		}
	}
}

func TestGoldenOverviewRevert(t *testing.T) { goldenRevert(t, "overview.revert", 8*time.Minute) }
func TestGoldenOverviewRevertOverdue(t *testing.T) {
	goldenRevert(t, "overview.revert.overdue", -time.Minute)
}

func TestUnfinishedChangeLeadsToTheJournalAndIsNotConfirmed(t *testing.T) {
	m, f := ordersModel(t, i18n.English, wideWidth, unfinishedOrder())
	if !strings.Contains(toldNotice(m), "did not finish") || strings.Contains(toldNotice(m), "confirm") {
		t.Errorf("notice %q", toldNotice(m))
	}
	screen := flat(m.render())
	if strings.Contains(screen, "Waiting for your confirmation") || strings.Contains(screen, "enter: confirm") ||
		!strings.Contains(screen, "Changes that did not finish") || !strings.Contains(screen, "taken back 10-30 15:0") {
		t.Errorf("overview:\n%s", m.render())
	}
	m.ov.key = unfinishedKey + unfinishedID
	send(m, "enter")
	if m.modal != nil || len(f.reqs) != 0 || m.area != areaSystem || m.sys.page != pageChanges {
		t.Errorf("modal %v, requests %v, page %s/%s", m.modal, f.reqs, m.area, m.sys.page)
	}
}

func TestOnlyTheChangeThatStandsIsOfferedForConfirmation(t *testing.T) {
	stands := roothelper.OpenOrder{ID: revertID, Made: testNow, At: testNow.Add(8 * time.Minute)}
	m, _ := ordersModel(t, i18n.English, wideWidth, unfinishedOrder(), stands)
	if a, b := m.revertLines(), m.unfinishedLines(); len(a) != 1 || a[0].key != "revert:"+revertID || len(b) != 1 || b[0].key != unfinishedKey+unfinishedID {
		t.Fatalf("lines %+v, %+v", a, b)
	}
	// The pages of the SSH server open an order by its id.
	drain(m, m.revertOpen(unfinishedID))
	if m.modal != nil || m.area != areaSystem || m.sys.page != pageChanges {
		t.Errorf("modal %v, page %s/%s", m.modal, m.area, m.sys.page)
	}
}

func TestGoldenOverviewUnfinishedChange(t *testing.T) {
	for lname, lang := range goldenLangs {
		for size, width := range goldenSizes {
			t.Run(lname+"."+size, func(t *testing.T) {
				m, _ := ordersModel(t, lang, width, unfinishedOrder())
				m.msgs.Drop()
				screen := m.render()
				checkScreen(t, screen, width, goldenRows)
				checkGolden(t, "overview.unfinished."+lname+"."+size+".golden", screen+"\n")
			})
		}
	}
}
