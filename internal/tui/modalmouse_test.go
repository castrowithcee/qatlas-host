package tui

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

func TestAClickOnAnAnswerActsLikeItsKey(t *testing.T) {
	m, b := newMouseModel(t)
	send(m, "a")
	x, y := cellOf(t, m, "Cancel")
	clickAt(m, x, y)
	if m.modal != nil || len(b.actions()) != 0 {
		t.Fatalf("cancel by click: modal=%v calls=%v", m.modal != nil, b.actions())
	}
	send(m, "a")
	x, y = cellOf(t, m, "Yes, do it ]")
	clickAt(m, x, y)
	if got := b.actions(); !slices.Equal(got, []string{"deploy:demo-stack"}) {
		t.Fatalf("calls = %v", got)
	}
}

func TestAClickOnADestructiveAnswerTakesTheFollowUpQuestion(t *testing.T) {
	m, _ := newMouseModel(t)
	followed := 0
	m.ask(textAnswerYes, "Remove the thing?", "It is gone.", nil, true, func() tea.Cmd {
		m.ask(textAnswerYes, "Really remove it?", "Really gone.", nil, true, func() tea.Cmd { followed++; return nil })
		return nil
	})
	m.render()
	x, y := cellOf(t, m, "Yes, do it ]")
	clickAt(m, x, y)
	if m.modal == nil || !strings.Contains(shown(m), "Really remove it?") || followed != 0 {
		t.Fatalf("the follow-up question did not come:\n%s", m.render())
	}
	m.clicks = kittui.Clicks{} // else the second click is a double click
	x, y = cellOf(t, m, "Yes, do it ]")
	clickAt(m, x, y)
	if followed != 1 || m.modal != nil {
		t.Fatalf("followed = %d", followed)
	}
}

func TestAClickOutsideTheDialogClosesItAndActsOnNothingBeneath(t *testing.T) {
	m, b := newMouseModel(t)
	for _, needle := range []string{"Runs", "[?]", "photo-album"} {
		send(m, "a")
		if !strings.Contains(m.render(), needle) {
			send(m, "n")
			continue
		}
		x, y := cellOf(t, m, needle)
		clickAt(m, x, y)
		if m.modal != nil || m.area != areaStacks || m.helpOpen || len(b.actions()) != 0 {
			t.Fatalf("a click on %q: modal=%v area=%s help=%v calls=%v", needle, m.modal != nil, m.area, m.helpOpen, b.actions())
		}
	}
}

func TestAClickAnswersADialogWithTextInput(t *testing.T) {
	m, _ := newMouseModel(t)
	d, err := kittui.NewDialog(kittui.DialogSpec{Title: textAnswerYes, Question: "Name?",
		Input:   &kittui.DialogInput{},
		Answers: []kittui.Answer{{Action: actEnter, Label: textAnswerYes}, {Action: actBack, Label: textAnswerCancel}}}, m.keys, m.text)
	if err != nil {
		t.Fatal(err)
	}
	m.modal = &modal{kind: modalAsk, dialog: d}
	clickOn(t, m, "Cancel ]")
	if m.modal != nil {
		t.Fatalf("a click did not answer a dialog whose field has the focus:\n%s", m.render())
	}
}

func TestAFooterAnswerInTheNarrowFallbackIsClickable(t *testing.T) {
	for _, width := range []int{minWidth, 44, 56} {
		b := demoBackend()
		m := newTestModel(t, i18n.English, b, width, minHeight)
		m.mouseOn = true
		send(m, "a")
		m.render()
		needle := "Yes"
		if !strings.Contains(m.render(), needle) {
			needle = "✓" // where space is short the button keeps its icon alone
		}
		x, y := cellOf(t, m, needle)
		clickAt(m, x, y)
		if got := b.actions(); !slices.Equal(got, []string{"deploy:demo-stack"}) {
			t.Fatalf("width %d: calls = %v", width, got)
		}
	}
}

func TestASheetFooterAnswerCanBeClicked(t *testing.T) {
	m, b := newMouseModel(t)
	cmd := press(m, "u")
	drain(m, cmd)
	m.render()
	x, y := cellOf(t, m, "Yes, do it")
	clickAt(m, x, y)
	if got := b.actions(); !slices.Equal(got, []string{"update:demo-stack"}) {
		t.Fatalf("calls = %v", got)
	}
}

func TestTheWheelScrollsASheetAndStopsAtBothEnds(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 14)
	m.mouseOn = true
	drain(m, press(m, "u"))
	m.render()
	at := &m.modal.view
	if !barShown(m) {
		t.Fatal("the sheet fits, so this proves nothing about the wheel")
	}
	wheelAt(m, 5, 5, tea.MouseWheelUp)
	if top := offsetOf(m, at); top != 0 {
		t.Fatalf("top = %d above the start", top)
	}
	wheelAt(m, 5, 5, tea.MouseWheelDown)
	m.render()
	if top := offsetOf(m, at); top == 0 || top > kittui.WheelTextLines {
		t.Fatalf("top = %d after one notch", top)
	}
	for range 100 {
		wheelAt(m, 5, 5, tea.MouseWheelDown)
	}
	m.render()
	end := offsetOf(m, at)
	send(m, "home", "end")
	m.render()
	if top := offsetOf(m, at); top != end {
		t.Fatalf("top = %d at the end, the key says %d", end, top)
	}
	for range 100 {
		wheelAt(m, 5, 5, tea.MouseWheelUp)
	}
	if top := offsetOf(m, at); top != 0 {
		t.Fatalf("top = %d at the start", top)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestTheWheelUnderAQuestionScrollsNoBackground(t *testing.T) {
	m, _ := newMouseModel(t)
	before := m.render()
	send(m, "a")
	m.render()
	for range 5 {
		wheelAt(m, 5, 10, tea.MouseWheelDown)
	}
	send(m, "esc")
	if got := m.render(); got != before {
		t.Fatalf("the background moved:\n%s\nwas:\n%s", got, before)
	}
}

func TestATargetOfAnEarlierFrameDoesNotAnswer(t *testing.T) {
	m, b := newMouseModel(t)
	send(m, "a")
	x, y := cellOf(t, m, "Yes, do it")
	send(m, "esc")
	clickAt(m, x, y)
	if len(b.actions()) != 0 {
		t.Fatalf("a target of the closed question acted: %v", b.actions())
	}
}
