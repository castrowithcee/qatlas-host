package tuiparts

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

const cardText = "The text of this card is long enough to take more than one line in a narrow window, so the card folds."

func cardLook(t *testing.T) CardLook {
	t.Helper()
	keys, err := kittui.NewKeymap(CommonActions(), kittui.CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	text, err := kittui.NewTranslator(i18n.English, i18n.Catalogs[kittui.TextID]{i18n.English: Texts(i18n.English), i18n.German: Texts(i18n.German)}, keys)
	if err != nil {
		t.Fatal(err)
	}
	return CardLook{Keys: keys, Text: text, Width: 60}
}

func testCard(id string, kind kittui.NoticeKind) Card {
	return Card{ID: id, Kind: kind, Title: "Title " + id + ".", Text: cardText, Button: kittui.Hint{Action: kittui.ActionReload, Label: TextKeySave}}
}

// threeCards name the least severe first.
func threeCards() []Card {
	return []Card{testCard("info", kittui.NoticeInfo), testCard("warn", kittui.NoticeWarning), testCard("fail", kittui.NoticeError)}
}

func plain(lines []string) string { return ansi.Strip(strings.Join(lines, "\n")) }

// openIDs are the cards on the lines in their order, an open one with a plus.
func openIDs(f *FoldMarks) string {
	var out []string
	for _, m := range f.marks {
		id := m.ID
		if m.Fold.Open() {
			id += "+"
		}
		out = append(out, id)
	}
	return strings.Join(out, " ")
}

func TestCardsStandBySeverityWithTheFirstOpenAndTheOthersAsTitles(t *testing.T) {
	var c Cards
	var f FoldMarks
	lines := c.Rows(cardLook(t), &f, threeCards())
	if got := openIDs(&f); got != "fail+ warn info" {
		t.Fatalf("cards %q", got)
	}
	screen := plain(lines)
	if strings.Count(screen, "long enough") != 1 || !strings.Contains(screen, "Title warn.") || !strings.Contains(screen, "Title info.") {
		t.Fatalf("not one open card and two titles:\n%s", screen)
	}
	if !strings.Contains(screen, "Save (R)") {
		t.Errorf("the button does not name its key:\n%s", screen)
	}
}

func TestCardsCloseBeforeTheListLosesItsRows(t *testing.T) {
	l := cardLook(t)
	for _, tc := range []struct {
		room, calm int
		opened     string // opened by the person last
		want       string
		hidden     int
	}{
		{room: 40, calm: 2, want: "fail+ warn info"},
		{room: 14, calm: 0, want: "fail+ warn info"},
		{room: 13, calm: 3, want: "fail warn info"},
		{room: 9, want: "fail warn info"},
		{room: 8, want: "fail warn", hidden: 1},
		{room: 14, opened: "info", want: "fail warn info+"},
		{room: 11, opened: "info", want: "fail info+", hidden: 1},
		{room: 5, opened: "info", want: "fail", hidden: 2},
		{room: 1, want: "", hidden: 3},
		{room: 0, want: ""},
	} {
		t.Run(fmt.Sprint(tc.room, tc.opened), func(t *testing.T) {
			var c Cards
			var f FoldMarks
			if tc.opened != "" {
				c.Above(l, &f, threeCards(), 100, 0)
				for _, m := range f.marks {
					if m.ID == tc.opened {
						m.Fold.Toggle()
					}
				}
				f.Reset(0)
			}
			lines := c.Above(l, &f, threeCards(), tc.room, tc.calm)
			if got := openIDs(&f); got != tc.want {
				t.Errorf("cards %q, want %q", got, tc.want)
			}
			if len(lines) > tc.room {
				t.Errorf("%d lines in %d rows:\n%s", len(lines), tc.room, plain(lines))
			}
			if want := fmt.Sprintf("taller window: %d.", tc.hidden); tc.hidden > 0 != strings.Contains(plain(lines), want) {
				t.Errorf("the hidden cards are not counted:\n%s", plain(lines))
			}
		})
	}
}

func TestAFoldStaysWithItsCardAndACardGoesWithItsCause(t *testing.T) {
	var c Cards
	var f FoldMarks
	l := cardLook(t)
	draw := func(cards ...Card) string {
		f.Reset(0)
		c.Above(l, &f, cards, 100, 0)
		return openIDs(&f)
	}
	fail, warn := testCard("fail", kittui.NoticeError), testCard("warn", kittui.NoticeWarning)
	draw(warn, fail)
	f.marks[0].Fold.Toggle()
	f.marks[1].Fold.Toggle()
	if got := draw(warn, fail); got != "fail warn+" {
		t.Fatalf("after folding both: %q", got)
	}
	if got := draw(warn); got != "warn+" {
		t.Fatalf("the card outlives its cause: %q", got)
	}
	fail.Text += " It has news."
	if got := draw(warn, fail); got != "fail warn+" {
		t.Fatalf("the fold is lost with new content: %q", got)
	}
}

func TestAShortCardHasNoFoldAndShowsItsTitleAloneInALowRoom(t *testing.T) {
	var c Cards
	var f FoldMarks
	l := cardLook(t)
	short := testCard("short", kittui.NoticeWarning)
	short.Text = "One line."
	if screen := plain(c.Above(l, &f, []Card{short}, 5, 0)); !strings.Contains(screen, "One line.") || f.Len() != 0 || len(f.Targets()) == 0 {
		t.Fatalf("%d marks, targets %v:\n%s", f.Len(), f.Targets(), screen)
	}
	f.Reset(0)
	if screen := plain(c.Above(l, &f, []Card{short}, 4, 0)); strings.Contains(screen, "One line.") || !strings.Contains(screen, "Title short.") {
		t.Fatalf("a low room:\n%s", screen)
	}
}

func TestDataOfACardIsEscaped(t *testing.T) {
	var c Cards
	var f FoldMarks
	card := testCard("data", kittui.NoticeError)
	card.Title, card.Text = "Bad \x1b[2J name.", "cause \x1b]0;x\x07\n"+cardText
	if out := strings.Join(c.Rows(cardLook(t), &f, []Card{card}), "\n"); strings.Contains(out, "\x1b[2J") || strings.Contains(out, "\x1b]0") {
		t.Fatalf("control characters reach the screen: %q", out)
	}
}
