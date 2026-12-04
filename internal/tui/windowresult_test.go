package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// withWindow gives the stack wiki the result of a maintenance window.
func withWindow(b *fakeBackend, w *control.WindowResultInfo) {
	for i := range b.status.Engine.Stacks {
		if b.status.Engine.Stacks[i].Name == "wiki" {
			b.status.Engine.Stacks[i].Window = w
		}
	}
}

func wikiRow(b *fakeBackend) stackRow {
	for _, r := range buildRows(snapshot{status: b.status, stacks: b.stacks}) {
		if r.name == "wiki" {
			return r
		}
	}
	return stackRow{}
}

func TestDetailShowsTheLastWindow(t *testing.T) {
	at := time.Date(2026, 3, 4, 2, 10, 0, 0, time.UTC)
	w := &control.WindowResultInfo{At: at, Result: "skipped", Reason: "the registry could not be asked", SkippedInRow: 3}
	want := map[i18n.Lang][]string{
		i18n.English: {"Last window", "skipped 03-04", "the registry could not be asked", "3 windows in a row"},
		i18n.German:  {"Letztes Fenster", "übersprungen 03-04", "the registry could not be asked", "3 Fenster in Folge"},
	}
	for lang, parts := range want {
		b := demoBackend()
		withWindow(b, w)
		m := newTestModel(t, lang, b, wideWidth, 120)
		send(m, "/", "w", "i", "k", "enter", "enter")
		screen := m.render()
		for _, p := range parts {
			if !strings.Contains(screen, p) {
				t.Errorf("%s: %q missing:\n%s", lang, p, screen)
			}
		}
	}
}

func TestDetailShowsNoLastWindowWithoutAResult(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		m := newTestModel(t, lang, demoBackend(), wideWidth, 120)
		send(m, "/", "w", "i", "k", "enter", "enter")
		if screen := m.render(); strings.Contains(screen, "Last window") || strings.Contains(screen, "Letztes Fenster") {
			t.Errorf("%s: a stack without a window result shows the line:\n%s", lang, screen)
		}
	}
}

func TestStackListMarksTwoSkippedWindowsInARow(t *testing.T) {
	for _, tc := range []struct {
		inRow int
		want  map[i18n.Lang]string
	}{
		{1, map[i18n.Lang]string{i18n.English: "", i18n.German: ""}},
		{2, map[i18n.Lang]string{i18n.English: "2 windows skipped in a row", i18n.German: "2 Fenster in Folge übersprungen"}},
	} {
		b := demoBackend()
		withWindow(b, &control.WindowResultInfo{Result: "skipped", Reason: "r", SkippedInRow: tc.inRow})
		for lang, want := range tc.want {
			m := newTestModel(t, lang, b, wideWidth, 40)
			tones := map[string]kittui.TextStyle{}
			got := findingsCell(wikiRow(b), m.text, tones)
			marked := strings.Contains(got, "skipped") || strings.Contains(got, "übersprungen")
			if (want == "") == marked || (want != "" && !strings.Contains(got, want)) {
				t.Errorf("%s, %d in a row: cell = %q", lang, tc.inRow, got)
			}
			if want != "" && tones[got] != kittui.StyleWarn && tones[got] != kittui.StyleFail {
				t.Errorf("%s: the mark is not toned: %v", lang, tones)
			}
		}
	}
}
