package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-kit/i18n"
)

func windowModel(t *testing.T, lang i18n.Lang, w control.WindowResult, width int) *Model {
	t.Helper()
	b := demoBackend()
	b.status.Window = &w
	return newTestModel(t, lang, b, width, goldenRows)
}

func headerOf(m *Model) string { return strings.SplitN(m.render(), "\n", 2)[0] }

func TestHeaderMarksOnlyAnOpenWindow(t *testing.T) {
	closed := windowModel(t, i18n.English, control.WindowResult{NextOpening: at(31, 3, 0)}, wideWidth)
	if h := headerOf(closed); strings.Contains(h, "Maintenance") || strings.Contains(h, "window") {
		t.Errorf("a closed window shows a mark: %q", h)
	}
	open := control.WindowResult{Open: true, OpenUntil: at(30, 16, 0), NextOpening: at(31, 3, 0)}
	if h := headerOf(windowModel(t, i18n.English, open, wideWidth)); !strings.Contains(h, "Maintenance active") {
		t.Errorf("an open window shows no mark: %q", h)
	}
	if h := headerOf(windowModel(t, i18n.German, open, wideWidth)); !strings.Contains(h, "Wartung aktiv") {
		t.Errorf("an open window shows no German mark: %q", h)
	}
	if h := headerOf(windowModel(t, i18n.English, open, minWidth+10)); !strings.Contains(h, "Maintenance") {
		t.Errorf("the narrow header lost the mark: %q", h)
	}
}

func TestWindowEdgeReadsAtOpeningAndClosing(t *testing.T) {
	for name, w := range map[string]control.WindowResult{
		"closed": {NextOpening: at(30, 16, 0)},
		"open":   {Open: true, OpenUntil: at(30, 16, 0), NextOpening: at(31, 3, 0)},
	} {
		m := windowModel(t, i18n.English, w, wideWidth)
		r := timersOf[m]
		// testNow is 15:00:42; the one edge timer waits until 16:00:00 plus the slack.
		if len(r.edges) != 1 || r.edges[0] != 59*time.Minute+18*time.Second+windowEdgeSlack {
			t.Fatalf("%s: edge timers %v", name, r.edges)
		}
		load(t, m)
		if len(r.edges) != 1 {
			t.Fatalf("%s: a refresh of the same edge armed another timer: %v", name, r.edges)
		}
		// The message is delivered without draining, so the started read stays visible.
		_, cmd := m.Update(windowEdgeMsg{at: m.edge.armed})
		if !m.loading || cmd == nil {
			t.Fatalf("%s: the edge did not read the service", name)
		}
		m.Update(cmd())
		if len(r.edges) != 1 {
			t.Fatalf("%s: a service still reporting the fired edge armed it again: %v", name, r.edges)
		}
	}
}

func TestWindowEdgeNotAheadArmsNothing(t *testing.T) {
	m := windowModel(t, i18n.English, control.WindowResult{Open: true, OpenUntil: at(30, 14, 0)}, wideWidth)
	if len(timersOf[m].edges) != 0 {
		t.Fatalf("an edge in the past armed a timer: %v", timersOf[m].edges)
	}
}
