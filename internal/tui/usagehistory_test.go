package tui

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// fakeUsageHistory is the fake host service with the settings of the usage history.
type fakeUsageHistory struct {
	*fakeHostProposals
	settings control.HostUsageHistorySettings
	err      error
}

func (f *fakeUsageHistory) UsageHistorySettings(context.Context) (control.HostUsageHistorySettings, error) {
	return f.settings, f.err
}

func demoHistory(t *testing.T) *fakeUsageHistory {
	t.Helper()
	return &fakeUsageHistory{fakeHostProposals: demoFreeProposals(t, false),
		settings: control.HostUsageHistorySettings{Enabled: true, RawSeconds: 86400, MinuteSeconds: 7 * 86400, HourSeconds: 365 * 86400}}
}

// toHistoryField opens General with the settings read and the cursor on the field of the usage history.
func toHistoryField(t *testing.T, m *Model, h *fakeUsageHistory) {
	t.Helper()
	m.hostProps = h
	drain(m, m.readFreeSwitch())
	m.savePrefs = func(uiprefs.Prefs) error { return nil }
	send(m, "go:settings", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down")
}

func clearAndType(n int, text string) []string {
	return seq(slices.Repeat(keys("backspace"), n), typed(text))
}

func TestGoldenSettingsUsageHistory(t *testing.T) {
	goldenSystem(t, "settings.history", func(t *testing.T, m *Model) { toHistoryField(t, m, demoHistory(t)) })
}

func TestGoldenSettingsUsageHistoryQuestion(t *testing.T) {
	goldenSystem(t, "settings.history.ask", func(t *testing.T, m *Model) {
		toHistoryField(t, m, demoHistory(t))
		if m.lang == i18n.German { // saving the form applies its language
			m.prefs.Language = uiprefs.LanguageGerman
			m.set.form = m.generalForm()
			send(m, "go:settings", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down")
		}
		send(m, "right", "down", "down", "down")
		send(m, clearAndType(4, "730d")...)
		send(m, "f2")
	})
}

func TestGoldenSettingsUsageHistoryBroken(t *testing.T) {
	goldenSystem(t, "settings.history.broken", func(t *testing.T, m *Model) {
		h := demoHistory(t)
		h.err = control.NewError(control.CodeNoHistory, "the settings file /var/lib/qhost/usage-history.json of the usage history cannot be used (invalid). "+
			"Fix or remove the file; until then the host service runs without a history")
		m.hostProps = h
		drain(m, m.readFreeSwitch())
		send(m, "go:settings", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down")
	})
}

func TestUsageHistoryOffAsksAndRunsTheSetCommandOverSudo(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toHistoryField(t, m, demoHistory(t))
	contains(t, m, "Usage history", "Keep raw values", "Keep minutes", "Keep hours")
	f.report = `{"enabled":false}`
	send(m, "right", "f2")
	screen := flat(m.render())
	for _, want := range []string{"Change the settings of the usage history?", "$ sudo qhost host usage-history-settings set --enabled=false"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the question lacks %q:\n%s", want, screen)
		}
	}
	if len(f.reqs) != 0 {
		t.Fatalf("something ran before the answer: %v", f.reqs)
	}
	send(m, "y")
	want := []string{"sudo-fake", "qhost-fake", "host", "usage-history-settings", "set", "--enabled=false", "--output", "json"}
	if len(f.execs) != 1 || !slices.Equal(f.execs[0].Args, want) {
		t.Fatalf("commands %v, want %q", f.execs, want)
	}
	if !strings.Contains(flat(m.render()), "settings of the usage history are saved") {
		t.Fatalf("no result:\n%s", m.render())
	}
}

func TestUsageHistoryWithoutChangeAsksNothing(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toHistoryField(t, m, demoHistory(t))
	send(m, "f2")
	if m.modal != nil || len(f.reqs) != 0 {
		t.Fatalf("saving without a change asked or ran something: %v", f.reqs)
	}
}

func TestUsageHistoryRetentionIsSentAsTyped(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toHistoryField(t, m, demoHistory(t))
	f.report = `{"enabled":true}`
	send(m, "down", "down")
	send(m, clearAndType(2, "30d")...)
	send(m, "f2", "y")
	want := []string{"sudo-fake", "qhost-fake", "host", "usage-history-settings", "set", "--minutes", "30d", "--output", "json"}
	if len(f.execs) != 1 || !slices.Equal(f.execs[0].Args, want) {
		t.Fatalf("commands %v, want %q", f.execs, want)
	}
}

func TestUsageHistoryRefusesTextThatIsNoDurationBeforeAsking(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toHistoryField(t, m, demoHistory(t))
	send(m, "down")
	send(m, clearAndType(2, "soon")...)
	send(m, "f2")
	if m.modal != nil || len(f.reqs) != 0 || !strings.Contains(flat(m.render()), "Keep raw values is not a duration: soon") {
		t.Fatalf("a text that is no duration was not refused in the form:\n%s", m.render())
	}
}

func TestUsageHistoryShowsTheMessageOfTheServiceForABadValue(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toHistoryField(t, m, demoHistory(t))
	f.report, f.runErr = "", &hostRunError{err: exitError(t, 1), stderr: "qhost: bad-request: the retention of raw must be between 1h0m0s and 168h0m0s\n"}
	send(m, "down")
	send(m, clearAndType(2, "30d")...)
	send(m, "f2", "y")
	if screen := flat(m.render()); !strings.Contains(screen, "the retention of raw must be between") {
		t.Fatalf("the message of the service is not shown:\n%s", screen)
	}
}

func TestUsageHistoryWithAnUnusableFileNamesItAndOffersNoChange(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	h := demoHistory(t)
	h.err = control.NewError(control.CodeNoHistory, "the settings file /var/lib/qhost/usage-history.json of the usage history cannot be used")
	toHistoryField(t, m, h)
	screen := flat(m.render())
	if !strings.Contains(screen, "/var/lib/qhost/usage-history.json") || strings.Contains(screen, "Keep raw values") {
		t.Fatalf("the form does not name the file or still offers fields:\n%s", screen)
	}
	send(m, "f2")
	if m.modal != nil || len(f.reqs) != 0 {
		t.Fatalf("saving asked or ran something: %v", f.reqs)
	}
}

func TestUsageHistoryTextsExistInBothLanguages(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		m, _ := systemModel(t, lang, wideWidth, 40)
		for id := range historyEnglish() {
			if m.text.Lookup(id) == "" {
				t.Errorf("%s: no text for %s", lang, id)
			}
		}
	}
	if len(historyEnglish()) != len(historyGerman()) {
		t.Errorf("%d English texts, %d German", len(historyEnglish()), len(historyGerman()))
	}
}

// bothChanged turns the switch for free proposals on and the history off in one save.
func bothChanged(t *testing.T, m *Model, h *fakeUsageHistory) {
	t.Helper()
	toHistoryField(t, m, h)
	send(m, "right", "up", "up", "up", "left", "f2") // the usage line and the footer stand between
}

func TestSavingBothSwitchesAsksForEachAndRunsBoth(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	bothChanged(t, m, demoHistory(t))
	contains(t, m, "Allow agents to propose free commands?")
	f.report = `{"enabled":true}`
	send(m, "y")
	contains(t, m, "Change the settings of the usage history?")
	f.report = `{"enabled":false}`
	send(m, "y")
	enable := []string{"sudo-fake", "qhost-fake", "proposal", "commands", "enable", "--output", "json"}
	set := []string{"sudo-fake", "qhost-fake", "host", "usage-history-settings", "set", "--enabled=false", "--output", "json"}
	if len(f.execs) != 2 || !slices.Equal(f.execs[0].Args, enable) || !slices.Equal(f.execs[1].Args, set) {
		t.Fatalf("commands %v", f.execs)
	}
}

func TestHistoryIsStillAskedWhenTheSwitchQuestionIsCancelled(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	bothChanged(t, m, demoHistory(t))
	send(m, "n")
	contains(t, m, "Change the settings of the usage history?")
	send(m, "y")
	if len(f.execs) != 1 || !slices.Contains(f.execs[0].Args, "usage-history-settings") {
		t.Fatalf("commands %v", f.execs)
	}
}
