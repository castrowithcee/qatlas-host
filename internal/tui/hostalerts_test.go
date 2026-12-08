package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
)

func TestOverviewNamesFailedServicesAndKillsAlsoWithoutDeployment(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	m.deploy, m.choice = &fakeDeploy{hidden: true}, AreaInfo{On: false, Chosen: true}
	m.loc = time.UTC
	now := time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	if hints := m.overviewHints(nil); len(hints) != 0 {
		t.Fatalf("hints without an alert: %+v", hints)
	}
	msg := alertsMsg{alertsRead{failedRead: true, oomRead: true,
		failed: []hostservices.Service{
			{Unit: "demo-a.service", Since: now.Add(-time.Hour)}, {Unit: "demo-b.service"}, {Unit: "demo-c.service"}},
		oom: []roothelper.OOMEvent{
			{Time: now.Add(-48 * time.Hour), Program: "ancient"},
			{Time: now.Add(-3 * time.Hour), Program: "first", Service: "first.service"},
			{Time: now.Add(-time.Hour), Program: "demo", Service: "demo-app.service"}}}}
	msg.applyTo(m)
	hints := m.overviewHints(nil)
	if len(hints) != 2 || hints[0].key != failedKey || hints[1].key != oomKey {
		t.Fatalf("hints: %+v", hints)
	}
	if want := "demo-a.service (since 2026-03-04 11:00), demo-b.service and 1 more"; !strings.Contains(hints[0].word, want) {
		t.Errorf("failed line %q lacks %q", hints[0].word, want)
	}
	if want := "demo (demo-app.service) ended at 2026-03-04 11:00 (memory full) and 1 more"; !strings.Contains(hints[1].word, want) {
		t.Errorf("kill line %q lacks %q", hints[1].word, want)
	}
	if screen := flat(m.render()); !strings.Contains(screen, "Failed services") || !strings.Contains(screen, "Out of memory") {
		t.Fatalf("the Overview does not show the lines:\n%s", screen)
	}

	// The service runs again, and the kill is older than the window.
	alertsMsg{alertsRead{failedRead: true}}.applyTo(m)
	now = now.Add(23 * time.Hour)
	hints = m.overviewHints(nil)
	if len(hints) != 1 || hints[0].key != oomKey || strings.Contains(hints[0].word, "more") {
		t.Fatalf("hints: %+v", hints)
	}
	now = now.Add(2 * time.Hour)
	if hints = m.overviewHints(nil); len(hints) != 0 {
		t.Fatalf("an old kill is still named: %+v", hints)
	}
}

func TestAnUnreadPartKeepsWhatWasKnown(t *testing.T) {
	m := overviewModel(t, i18n.German, wideWidth, overviewRows)
	alertsMsg{alertsRead{failedRead: true, failed: []hostservices.Service{{Unit: "demo-a.service"}}}}.applyTo(m)
	alertsMsg{alertsRead{oomRead: true}}.applyTo(m)
	hints := m.overviewHints(nil)
	if len(hints) != 1 || hints[0].label != "Fehlgeschlagene Dienste" {
		t.Fatalf("hints: %+v", hints)
	}
}
