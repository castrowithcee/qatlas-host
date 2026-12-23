package tui

import (
	"slices"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/usage"
)

func loadModel(t *testing.T, width int) *Model {
	t.Helper()
	m := overviewModel(t, i18n.English, width, overviewRows)
	m.ov.usage.cur = ptr(sample())
	return m
}

func TestOverviewLoadCardsShowPercentAndTheSizesAsNote(t *testing.T) {
	m := loadModel(t, wideWidth)
	m.ov.usage.cur.Swap = &usage.Memory{}
	cards, notes := m.usageCards(wideWidth)
	var got []string
	for _, c := range cards {
		got = append(got, c.title+"="+c.value+"|"+c.note)
	}
	want := []string{"CPU=42 %|", "Load=1.00|4 cores", "Memory=25 %|2.0/8.0 GiB", "Swap=-|", "/srv/example=95 %|95.0/100.0 GiB"}
	if !slices.Equal(got, want) || len(notes) != 0 {
		t.Errorf("cards %v, notes %v", got, notes)
	}
	if cards[0].tone != kittui.StyleText || cards[4].tone != kittui.StyleFail || usageTone(usageWarnAt) != kittui.StyleWarn {
		t.Errorf("tones: %q %q", cards[0].tone, cards[4].tone)
	}
}

func TestOverviewLoadFallsBackToLinesWhereNoCardFits(t *testing.T) {
	for _, width := range []int{narrowWidth, wideWidth} {
		m := loadModel(t, width)
		for height := 2; height <= overviewRows; height++ {
			block := m.overviewLayout(m.overviewData(), width, height, "")
			text := strings.Join(block.lines, "\n")
			if strings.Count(text, "╭") != strings.Count(text, "╰") {
				t.Fatalf("width %d height %d: a card is cut:\n%s", width, height, text)
			}
			if height >= 3 && !strings.Contains(text, "CPU") {
				t.Fatalf("width %d height %d: no load:\n%s", width, height, text)
			}
		}
	}
}

func TestOverviewLinesShareTheLabelColumnAndWrap(t *testing.T) {
	m := loadModel(t, narrowWidth)
	long := ovLine{key: "a", label: "a label far too long for its column", word: "one"}
	short := ovLine{key: "b", label: "b", word: "two"}
	d := ovData{sections: []ovSection{{groups: []ovGroup{{lines: []ovLine{long}}}}, {groups: []ovGroup{{lines: []ovLine{short}}}}}}
	labelW := labelWidth(d, narrowWidth)
	rows := append(m.lineRows(long, false, labelW, 0, narrowWidth), m.lineRows(short, false, labelW, 0, narrowWidth)...)
	if len(rows) < 3 {
		t.Fatalf("the long label does not wrap: %q", rows)
	}
	for _, i := range []int{0, len(rows) - 1} {
		word := map[bool]string{true: "one", false: "two"}[i == 0]
		if at := strings.Index(rows[i], word); at < 0 || lipgloss.Width(rows[i][:at]) != 2+labelW+2 {
			t.Errorf("row %d: %q", i, rows[i])
		}
	}
}
