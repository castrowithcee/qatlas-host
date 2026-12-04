package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// withFiveNotUpdated gives the update function of the stack wiki five images the update leaves alone.
func withFiveNotUpdated(b *fakeBackend) {
	var list []control.NotUpdatedImage
	for i := 1; i <= 5; i++ {
		list = append(list, control.NotUpdatedImage{Service: fmt.Sprintf("svc%d", i), Image: fmt.Sprintf("example/img%d", i),
			Kind: "fixed-tag", Reason: fmt.Sprintf("reason %d", i), Fix: fmt.Sprintf("fix %d", i)})
	}
	for i := range b.check.Stacks {
		if b.check.Stacks[i].Stack != "wiki" {
			continue
		}
		for j := range b.check.Stacks[i].Functions {
			if b.check.Stacks[i].Functions[j].Function == "update" {
				b.check.Stacks[i].Functions[j].NotUpdated = list
			}
		}
	}
}

func TestDetailListsEveryNotUpdatedImage(t *testing.T) {
	for lang, heading := range map[i18n.Lang]string{i18n.English: "Images not updated (5)", i18n.German: "Nicht aktualisierte Images (5)"} {
		b := demoBackend()
		withFiveNotUpdated(b)
		m := newTestModel(t, lang, b, wideWidth, 120)
		send(m, "/", "w", "i", "k", "enter", "enter")
		screen := m.render()
		if !strings.Contains(screen, heading) {
			t.Errorf("%s: %q missing:\n%s", lang, heading, screen)
		}
		for i := 1; i <= 5; i++ {
			for _, want := range []string{fmt.Sprintf("svc%d", i), fmt.Sprintf("example/img%d", i), fmt.Sprintf("reason %d", i), fmt.Sprintf("fix %d", i)} {
				if !strings.Contains(screen, want) {
					t.Errorf("%s: %q missing:\n%s", lang, want, screen)
				}
			}
		}
	}
}

func TestStackListCountsTheNotUpdatedImages(t *testing.T) {
	b := demoBackend()
	withFiveNotUpdated(b)
	var wiki stackRow
	for _, r := range buildRows(snapshot{status: b.status, stacks: b.stacks, check: b.check}) {
		if r.name == "wiki" {
			wiki = r
		}
	}
	if wiki.notUpdated != 5 {
		t.Fatalf("notUpdated = %d", wiki.notUpdated)
	}
	for lang, want := range map[i18n.Lang]string{i18n.English: "5 not updated", i18n.German: "5 nicht aktualisiert"} {
		m := newTestModel(t, lang, b, wideWidth, 40)
		got := findingsCell(wiki, m.text, map[string]kittui.TextStyle{})
		if !strings.Contains(got, want) {
			t.Errorf("%s: cell = %q", lang, got)
		}
	}
	// A stack with only skipped images has no finding: the cell shows the count and stays plain.
	tones := map[string]kittui.TextStyle{}
	m := newTestModel(t, i18n.English, b, wideWidth, 40)
	if got := findingsCell(stackRow{notUpdated: 2}, m.text, tones); got != "2 not updated" || len(tones) != 0 {
		t.Errorf("cell = %q, tones %v", got, tones)
	}
}
