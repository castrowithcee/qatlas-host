package tuiparts

import (
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

var now = time.Date(2026, 10, 30, 15, 0, 0, 0, time.UTC)

func TestAToastHasOneTimerUntilItEnds(t *testing.T) {
	timers := 0
	s := Messages{After: func(time.Duration, func(time.Time) tea.Msg) tea.Cmd {
		timers++
		return func() tea.Msg { return toastTick{} }
	}}
	if s.Cmd(nil, now) != nil {
		t.Fatal("a timer without a toast")
	}
	s.Tell(now, kittui.MessageResult, "saved")
	if got := s.Toast(); got.Text != "saved" || !got.Active(now.Add(3*time.Second)) || got.Active(now.Add(5*time.Second)) {
		t.Fatalf("toast %+v", got)
	}
	if s.Cmd(nil, now) == nil || s.Cmd(nil, now) != nil || timers != 1 {
		t.Fatalf("%d timers for one toast", timers)
	}
	if s.Cmd(toastTick{}, now) == nil {
		t.Fatal("no timer while the toast stands")
	}
	if s.Cmd(toastTick{}, now.Add(time.Minute)) != nil {
		t.Fatal("a timer after the end of the toast")
	}

}

func TestJoinedMessagesTakeTheGravestKind(t *testing.T) {
	var s Messages
	s.Tell(now, kittui.MessageResult, "saved")
	s.Join(now, kittui.MessageResult, "none left")
	if got := s.Toast().Text; got != "saved\nnone left" {
		t.Fatalf("joined %q", got)
	}
	s.Join(now, kittui.MessageWarning, "careful")
	s.Join(now, kittui.MessageStatus, "by the way")
	if got := s.Toast(); got.Kind != kittui.MessageWarning || got.Text != "saved\nnone left\ncareful\nby the way" || !got.Active(now.Add(6*time.Second)) {
		t.Fatalf("joined kinds: %+v", got)
	}

}

func TestAProblemThatHoldsIsToldOnce(t *testing.T) {
	var s Messages
	s.Hold(now, "service", kittui.MessageError, "down")
	s.Drop()
	if s.Hold(now, "service", kittui.MessageError, "down"); s.Toast().Text != "" {
		t.Fatal("a problem that holds was told again")
	}
	if s.Hold(now, "service", kittui.MessageError, "denied"); s.Toast().Text != "denied" {
		t.Fatal("another problem was not told")
	}
	s.Drop()
	s.Settle("service")
	if s.Hold(now, "service", kittui.MessageError, "denied"); s.Toast().Text != "denied" {
		t.Fatal("the problem came back and was not told")
	}
}

func TestAClickClosesTheToast(t *testing.T) {
	var s Messages
	s.Tell(now, kittui.MessageResult, "saved")
	if !s.Click(kittui.MouseResult{Item: kittui.ItemToast}) || s.Toast().Text != "" {
		t.Fatal("a click does not close the toast")
	}
}

func TestOnlyProblemsStayInTheInboxUntilTheirCauseIsGone(t *testing.T) {
	var s Messages
	titles := func() (got []string) {
		for _, e := range s.Inbox.Entries() {
			got = append(got, e.Title)
		}
		slices.Sort(got)
		return got
	}
	s.Tell(now, kittui.MessageResult, "saved")
	s.Tell(now, kittui.MessageStatus, "nothing ticked")
	if got := titles(); len(got) != 0 {
		t.Fatalf("a success or information stays: %q", got)
	}
	s.Tell(now, kittui.MessageWarning, "careful")
	s.Tell(now, kittui.MessageWarning, "careful")
	s.Join(now, kittui.MessageError, "broken")
	s.Report(now, "fetch:a", kittui.MessageError, "no answer")
	s.Report(now, "fetch:a", kittui.MessageError, "refused")
	if got := titles(); !slices.Equal(got, []string{"broken", "careful", "refused"}) {
		t.Fatalf("messages %q", got)
	}
	s.Settle("fetch:a")
	if got := titles(); !slices.Equal(got, []string{"broken", "careful"}) || s.Toast().Text != "" {
		t.Fatalf("after the cause is gone: %q, toast %q", got, s.Toast().Text)
	}
	known := s.Known()
	s.Hold(now, "service", kittui.MessageError, "host demo-one is down")
	s.Forget(known)
	if got := titles(); !slices.Equal(got, []string{"broken", "careful"}) {
		t.Fatalf("after Forget: %q", got)
	}
}
