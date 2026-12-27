package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

func TestResultWithoutDetailsIsAToastThatExpires(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, toCreds...)
	send(m, "d", "y")
	if m.modal != nil {
		t.Fatal("a result without details opened a dialog")
	}
	if toldResult(m) == "" || !strings.Contains(shown(m), toldResult(m)) {
		t.Fatalf("the screen lacks the result %q:\n%s", toldResult(m), m.render())
	}
	text, clock := toldResult(m), m.now
	m.now = func() time.Time { return clock().Add(time.Minute) }
	if strings.Contains(flat(m.render()), text) {
		t.Errorf("the toast still stands after its time:\n%s", m.render())
	}
}

func TestResultWithDetailsIsACalmNotice(t *testing.T) {
	m := newSettingsModel(t, foldersBackend())
	send(m, toFolders...)
	onFolder(t, m, stackDir)
	send(m, "F", "y")
	if m.modal == nil {
		t.Fatal("no notice dialog")
	}
	screen := m.render()
	for _, bad := range []string{"The service has made the change.", "!"} {
		if strings.Contains(screen, bad) {
			t.Errorf("the notice contains %q:\n%s", bad, screen)
		}
	}
	if !strings.Contains(screen, "newer commits") {
		t.Errorf("the notice lacks the details:\n%s", screen)
	}
}

func TestAProblemOfTheRefreshIsToldOnceUntilItIsGone(t *testing.T) {
	b := demoBackend()
	m := newTestModel(t, i18n.English, b, wideWidth, 40)
	b.statusErr = errors.New("no answer")
	load(t, m)
	if toldFailure(m) == "" || !strings.Contains(shown(m), "no answer") {
		t.Fatalf("the failure is not told: %q\n%s", toldFailure(m), m.render())
	}
	m.msgs.Drop()
	if load(t, m); toldFailure(m) != "" {
		t.Fatalf("the same failure was told again: %q", toldFailure(m))
	}
	b.statusErr = nil
	load(t, m)
	b.statusErr = errors.New("no answer")
	if load(t, m); toldFailure(m) == "" {
		t.Fatal("a failure that came back was not told")
	}
}

func TestAClickClosesTheToastAndNothingElse(t *testing.T) {
	m, _ := newMouseModel(t)
	send(m, "a") // the question stands under the toast
	m.done("invented result")
	x, y := cellOf(t, m, "invented result")
	clickAt(m, x, y)
	if toldResult(m) != "" || m.modal == nil {
		t.Fatalf("toast %q, question open %v", toldResult(m), m.modal != nil)
	}
}

// styleBefore is the last escape sequence before the first rune of text on the screen, so indentation and
// frame do not count.
func styleBefore(t *testing.T, screen, text string) string {
	t.Helper()
	i := strings.Index(screen, text)
	if i < 0 {
		t.Fatalf("no %q on the screen:\n%s", text, screen)
	}
	j := strings.LastIndex(screen[:i], "\x1b[")
	if j < 0 || strings.Contains(screen[j:i], "\n") {
		t.Fatalf("%q has no style of its own:\n%s", text, screen)
	}
	return screen[j:i]
}

func TestFinalQuestionsShowTheirConsequenceInWarnColour(t *testing.T) {
	colored := func(keys [][]string, what kittui.TextID) string {
		m := newSettingsModel(t, settingsBackend())
		m.profile = kittui.ProfileTrueColor
		m.restyle()
		for _, k := range keys {
			send(m, k...)
		}
		words := strings.Fields(m.text.Lookup(what))
		return styleBefore(t, m.render(), strings.Join(words[:min(len(words), 2)], " "))
	}
	plain := colored([][]string{toNotify, {"t"}}, textWhatNotifyTest)
	cases := []struct {
		name string
		keys [][]string
		what kittui.TextID
	}{
		{"credential", [][]string{toCreds, {"d"}}, textWhatCredDelete},
		{"channel", [][]string{toNotify, {"down", "d"}}, textWhatNotifyRemove},
		{"secret", [][]string{toSecretPick, {"down", "enter"}}, textWhatSecretDelete},
		{"restore", [][]string{toRestore, {"enter"}}, textWhatRestore},
	}
	for _, c := range cases {
		if got := colored(c.keys, c.what); got == plain || !strings.Contains(got, "\x1b[") {
			t.Errorf("%s: consequence style %q does not differ from %q", c.name, got, plain)
		}
	}
}
