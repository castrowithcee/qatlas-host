package tui

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/approval"
	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The ways to the check form of the first stack and from there to its fields: container check, HTTP check,
// address, service with port, path and scheme, status and timeout.
var (
	toCheckForm = keys("enter", "H")
	toHTTP      = seq(toCheckForm, keys("down"))
	toURL       = seq(toCheckForm, keys("down", "down"))
	toService   = seq(toCheckForm, keys("down", "down", "down"))
	toStatus    = seq(toCheckForm, downs(7))
	toTimeout   = seq(toCheckForm, downs(8))
)

func downs(n int) []string { return slices.Repeat([]string{"down"}, n) }

func backspaces(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "backspace"
	}
	return out
}

func TestCheckFormShowsTheStoredValues(t *testing.T) {
	b := updateBackend()
	s := b.stackSettings["demo-stack"]
	f := false
	s.Check = &control.StackCheckSettings{Containers: &f, HTTP: &control.StackHTTPSettings{URL: "http://localhost:8080/health", Status: 204, ReadyWithin: "30s"}}
	b.stackSettings["demo-stack"] = s
	m := newSettingsModel(t, b)
	send(m, toCheckForm...)
	contains(t, m, "Check of a stack", "demo-stack", "Container check", "off", "HTTP check", "on", "http://localhost:8080/health", "204", "30s")
}

func TestCheckFormOfAStackWithoutSettingsShowsTheDefaults(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, toCheckForm...)
	contains(t, m, "Container check", "on", "200", "5m")
}

func TestCheckSavedWithoutChangeIsRefused(t *testing.T) {
	b := updateBackend()
	m := newSettingsModel(t, b)
	send(m, toCheckForm...)
	send(m, "ctrl+s")
	contains(t, m, "Nothing differs from the saved settings")
	if m.modal != nil || len(b.settingsSets) != 0 {
		t.Fatal("a save without a change reached the confirmation or the service")
	}
}

func TestCheckSavedWithAChangeListsOnlyThatChange(t *testing.T) {
	b := updateBackend()
	m := newSettingsModel(t, b)
	send(m, toCheckForm...)
	send(m, "pick:next", "ctrl+s")
	contains(t, m, "Save the check of the stack demo-stack?", "pushed to its remote", "check.containers: true -> false")
	if screen := m.render(); strings.Contains(screen, "check.http") {
		t.Fatalf("an unchanged field is listed:\n%s", screen)
	}
	if len(b.settingsSets) != 0 {
		t.Fatal("saved before the confirmation")
	}
	send(m, "y")
	if len(b.settingsSets) != 1 {
		t.Fatalf("sets %+v", b.settingsSets)
	}
	off := false
	want := updateBackend().stackSettings["demo-stack"]
	want.Check.Containers = &off
	if !reflect.DeepEqual(b.settingsSets[0].Settings, want) {
		t.Fatalf("set %+v\nwant %+v", b.settingsSets[0].Settings, want)
	}
}

func TestCheckConfirmationShowsAnAddressWithCredentialsOnlyAsChanged(t *testing.T) {
	b := updateBackend()
	m := newSettingsModel(t, b)
	send(m, toURL...)
	send(m, backspaces(40)...)
	send(m, typed("https://demo-user:demo-pass@example.test/up")...)
	send(m, "ctrl+s")
	contains(t, m, "check.http.url: changed")
	// The form itself shows what is typed; the confirmation must not.
	lines, _ := m.settingsChangeLines([]approval.Change{{Path: "check.http.url", Before: `"http://example.test/"`, After: `"https://demo-user:demo-pass@example.test/up"`}})
	if len(lines) != 1 || strings.Contains(lines[0].Text, "demo-") || !strings.Contains(lines[0].Text, "changed") {
		t.Fatalf("lines %+v", lines)
	}
}

func TestCheckSavesTheChosenValuesAndLeavesTheOtherSections(t *testing.T) {
	b := updateBackend()
	m := newSettingsModel(t, b)
	send(m, toCheckForm...)
	send(m, "pick:next") // container check off
	send(m, "down", "down")
	send(m, backspaces(40)...)
	send(m, typed("https://example.test/up")...)
	send(m, downs(5)...)
	send(m, "backspace", "backspace", "backspace", "2", "0", "4", "down", "backspace", "backspace", "backspace", "3", "0", "s")
	send(m, "ctrl+s", "y")
	if len(b.settingsSets) != 1 {
		t.Fatalf("sets %+v", b.settingsSets)
	}
	off := false
	want := updateBackend().stackSettings["demo-stack"]
	want.Check = &control.StackCheckSettings{Containers: &off, HTTP: &control.StackHTTPSettings{URL: "https://example.test/up", Status: 204, ReadyWithin: "30s"}}
	if got := b.settingsSets[0].Settings; !reflect.DeepEqual(got, want) {
		t.Fatalf("set %+v %+v\nwant %+v %+v", *got.Check.Containers, *got.Check.HTTP, *want.Check.Containers, *want.Check.HTTP)
	}
	contains(t, m, "Check of the stack demo-stack saved")
	wantFormReadAgain(t, m, formCheck)
}

func TestCheckWithTheHTTPCheckOffDropsTheProbe(t *testing.T) {
	b := updateBackend()
	m := newSettingsModel(t, b)
	send(m, toHTTP...)
	send(m, "pick:next", "ctrl+s")
	contains(t, m, "check.http.url:", "check.http.status:")
	send(m, "y")
	if got := b.settingsSets[0].Settings; got.Check != nil || got.Backup == nil {
		t.Fatalf("set %+v", got)
	}
}

func TestCheckRefusesLocalErrorsAtTheField(t *testing.T) {
	for name, tc := range map[string]struct {
		to    []string
		edit  []string
		want  string
		field string
	}{
		"status low":   {toStatus, append(backspaces(3), "9", "9"), "whole number from 100 to 599", "status"},
		"status high":  {toStatus, append(backspaces(3), "6", "0", "0"), "whole number from 100 to 599", "status"},
		"status text":  {toStatus, append(backspaces(3), "x"), "whole number from 100 to 599", "status"},
		"timeout low":  {toTimeout, append(backspaces(3), "5", "0", "0", "m", "s"), "duration from 1s to 60m", "timeout"},
		"timeout high": {toTimeout, append(backspaces(3), "6", "1", "m"), "duration from 1s to 60m", "timeout"},
		"timeout text": {toTimeout, append(backspaces(3), "s", "o", "o", "n"), "duration from 1s to 60m", "timeout"},
		"url empty":    {toURL, backspaces(40), "needs an address", "url"},
		"url relative": {toURL, append(backspaces(40), typed("/health")...), "absolute http or https URL", "url"},
		"url scheme":   {toURL, append(backspaces(40), typed("ftp://example.test/")...), "absolute http or https URL", "url"},
	} {
		t.Run(name, func(t *testing.T) {
			b := updateBackend()
			m := newSettingsModel(t, b)
			send(m, tc.to...)
			send(m, tc.edit...)
			send(m, "ctrl+s")
			contains(t, m, tc.want)
			if m.modal != nil || len(b.settingsSets) != 0 || string(m.set.form.form.Focused()) != tc.field {
				t.Fatalf("a refused form reached the confirmation or the service, or the problem is not at %s", tc.field)
			}
		})
	}
}

func TestCheckIgnoresTheProbeFieldsWhileTheProbeIsOff(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	send(m, toStatus...)
	send(m, backspaces(3)...)
	send(m, "ctrl+s")
	contains(t, m, "Nothing differs from the saved settings")
	if m.modal != nil || len(b.settingsSets) != 0 {
		t.Fatalf("the probe fields counted while the probe is off: %+v", b.settingsSets)
	}
}

func TestCheckRefusesWhatTheServiceRefusesAtTheField(t *testing.T) {
	for msg, field := range map[string]string{
		"stack settings: check.http.url: must be an absolute http or https URL (got \"x\")":            "url",
		"stack settings: check.http.status: must be between 100 and 599 (got 7)":                       "status",
		"stack settings: check.http.ready_within: must be a duration between 1s and 1h0m0s (got \"\")": "timeout",
		"stack settings: check.containers: not a boolean":                                              "containers",
	} {
		b := updateBackend()
		b.errs["settingsset:demo-stack"] = control.NewError(control.CodeInvalid, msg)
		m := newSettingsModel(t, b)
		send(m, toCheckForm...)
		send(m, "pick:next", "ctrl+s", "y")
		contains(t, m, "the service refused the request", "check.")
		if m.set.form == nil || string(m.set.form.form.Focused()) != field {
			t.Fatalf("%s: the problem is not at the %s field", msg, field)
		}
	}
}

func TestCheckShowsAnotherServiceRefusalAboveTheForm(t *testing.T) {
	b := updateBackend()
	b.errs["settingsset:demo-stack"] = control.NewError(control.CodeInvalid, "stack settings: update.mode: unknown")
	m := newSettingsModel(t, b)
	send(m, toCheckForm...)
	send(m, "pick:next", "ctrl+s", "y")
	if m.set.form == nil || m.set.form.form.Focused() != "containers" {
		t.Fatal("an unrelated refusal moved to a field")
	}
	contains(t, m, "update.mode")
}

func TestDetailOffersTheCheckFormAndTheRemoval(t *testing.T) {
	m := newTestModel(t, i18n.English, updateBackend(), footerWidth, 40)
	send(m, "enter")
	contains(t, m, "checks", "clear settings")
}

func TestRemovingTheSettingsCallsTheServiceOnlyAfterTheQuestion(t *testing.T) {
	b := updateBackend()
	m := newSettingsModel(t, b)
	send(m, "enter", "s")
	contains(t, m, "Remove all settings of the stack demo-stack?", "deletes the settings file", "Afterwards")
	if m.modal == nil || m.modal.dialog == nil {
		t.Fatal("no question")
	}
	if len(b.settingsRemoves) != 0 {
		t.Fatal("removed before the answer")
	}
	send(m, "y")
	if !reflect.DeepEqual(b.settingsRemoves, []string{"demo-stack"}) {
		t.Fatalf("removes %v", b.settingsRemoves)
	}
	if _, ok := b.stackSettings["demo-stack"]; ok {
		t.Fatal("the settings are still there")
	}
	contains(t, m, "Settings of the stack demo-stack removed", "deploy only")
}

func TestCancellingTheRemovalChangesNothing(t *testing.T) {
	for _, no := range []string{"n", "esc", "enter"} {
		b := updateBackend()
		m := newSettingsModel(t, b)
		send(m, "enter", "s", no)
		if m.modal != nil || len(b.settingsRemoves) != 0 || len(b.stackSettings) != 1 {
			t.Fatalf("%s: modal %v, removes %v", no, m.modal, b.settingsRemoves)
		}
	}
}

func TestRemovingNoSettingsSaysSoPlainly(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	send(m, "enter", "s", "y")
	contains(t, m, "The stack demo-stack has no settings", "already deploy only")
	if len(b.settingsRemoves) != 0 || m.modal != nil {
		t.Fatalf("removes %v", b.settingsRemoves)
	}
}

func TestAClickOnTheHintsOpensTheCheckFormAndTheRemovalLikeTheKeys(t *testing.T) {
	b := updateBackend()
	m := newTestModel(t, i18n.English, b, footerWidth, 40)
	m.mouseOn = true
	send(m, "enter")
	x, y := cellOf(t, m, "checks")
	clickAt(m, x, y)
	if m.set.form == nil || m.set.form.kind != formCheck {
		t.Fatal("the click did not open the check form")
	}
	// Esc leaves the form for the sidebar, where home and enter lead to an entry; the overview of the stack has its bar.
	send(m, "esc", "prev", "prev", "prev", "prev")
	m.render()
	x, y = cellOf(t, m, "clear settings")
	clickAt(m, x, y)
	if m.modal == nil {
		t.Fatal("the click did not open the question")
	}
	if len(b.settingsRemoves) != 0 {
		t.Fatal("the click removed without the question")
	}
}

func TestCheckSavesTheResponseTexts(t *testing.T) {
	b := updateBackend()
	m := newSettingsModel(t, b)
	send(m, toCheckForm...)
	send(m, downs(9)...) // to contains
	send(m, typed("ready")...)
	send(m, "down")
	send(m, typed("in progress")...)
	send(m, "ctrl+s")
	contains(t, m, "check.http.contains", "ready", "check.http.excludes", "in progress")
	send(m, "y")
	if len(b.settingsSets) != 1 {
		t.Fatalf("sets %+v", b.settingsSets)
	}
	if h := b.settingsSets[0].Settings.Check.HTTP; h.Contains != "ready" || h.Excludes != "in progress" {
		t.Fatalf("http %+v", *h)
	}
}

func TestCheckSavesAServiceInPlaceOfTheAddress(t *testing.T) {
	b := updateBackend()
	m := newSettingsModel(t, b)
	send(m, toCheckForm...)
	send(m, "down", "down")
	send(m, backspaces(40)...)
	send(m, "down")
	send(m, typed("app")...)
	send(m, "down")
	send(m, typed("8080")...)
	send(m, "down", "down", "pick:next") // scheme https, the path stays /
	send(m, "ctrl+s")
	contains(t, m, "check.http.service", "check.http.port", "check.http.scheme")
	send(m, "y")
	if len(b.settingsSets) != 1 {
		t.Fatalf("sets %+v", b.settingsSets)
	}
	got := b.settingsSets[0].Settings.Check.HTTP
	if got.URL != "" || got.Service != "app" || got.Port != 8080 || got.Path != "" || got.Scheme != "https" {
		t.Fatalf("http %+v", *got)
	}
}

func TestCheckRefusesBothFormsAndNeitherAndAWrongPort(t *testing.T) {
	for name, c := range map[string]struct {
		keys []string
		want string
	}{
		"both":         {append(append(slices.Clone(toService), typed("app")...), "ctrl+s"), "either an address or a service"},
		"neither":      {append(append(slices.Clone(toURL), backspaces(40)...), "ctrl+s"), "needs an address or a service"},
		"port missing": {append(append(append(append(slices.Clone(toURL), backspaces(40)...), "down"), typed("app")...), "ctrl+s"), "port is a whole number"},
	} {
		t.Run(name, func(t *testing.T) {
			b := updateBackend()
			m := newSettingsModel(t, b)
			send(m, c.keys...)
			contains(t, m, c.want)
			if len(b.settingsSets) != 0 {
				t.Fatal("a refused form must send nothing")
			}
		})
	}
}
