package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func yes(b bool) *bool { return &b }

// suggestingBackend is a stack without settings whose service suggests the known check of one service and the
// weak one of another; probes answers the live request.
func suggestingBackend() *fakeBackend {
	b := settingsBackend()
	b.checkSuggest = control.CheckSuggestResult{Choose: true, Suggestions: []control.CheckSuggestion{
		{Service: "app", Image: "example/cloud", Port: 80, PortSource: "compose-ports", Path: "/status.php", Status: 200,
			Contains: `"maintenance":false`, Excludes: `"needsDbUpgrade":true`,
			Probe: &control.CheckProbe{Status: 200, ContainsFound: yes(true), ExcludesFound: yes(false), Matches: true}},
		{Service: "web", Image: "example/other", Port: 8080, PortSource: "container", Path: "/", Status: 200, Weak: true,
			Probe: &control.CheckProbe{Status: 503, Matches: false}},
	}}
	return b
}

var toSuggestChoice = seq(toCheckForm, downs(12))

func TestCheckFormShowsTheSuggestionMarkedAndKeepsTheFieldsUntouched(t *testing.T) {
	b := suggestingBackend()
	m := newSettingsModel(t, b)
	send(m, toCheckForm...)
	contains(t, m, "Suggested HTTP check, not saved", "Service app, port 80, path /status.php, status 200.", "With a text check.",
		"Service web, port 8080, path /, status 200.", "Weak:", "ctrl+x")
	if a := b.checkSuggests; len(a) != 1 || a[0].Probe || a[0].Service != "" {
		t.Fatalf("the form asked %+v", a)
	}
	// Nothing is part of the check before it is chosen: saving what was shown commits nothing.
	send(m, "ctrl+s")
	contains(t, m, "Nothing differs from the saved settings")
	if len(b.settingsSets) != 0 {
		t.Fatal("a suggestion was saved without being taken")
	}
}

func TestCheckSuggestionBecomesASettingOnlyAfterSaving(t *testing.T) {
	b := suggestingBackend()
	m := newSettingsModel(t, b)
	send(m, seq(toSuggestChoice, keys("pick:next"))...)
	send(m, "ctrl+s")
	contains(t, m, "Save the check of the stack demo-stack?", "check.http.service: none -> \"app\"", "check.http.port: none -> \"80\"", "check.http.path: none -> \"/status.php\"",
		"check.http.contains", "check.http.excludes")
	if len(b.settingsSets) != 0 {
		t.Fatal("saved before the confirmation")
	}
	send(m, "y")
	if len(b.settingsSets) != 1 {
		t.Fatalf("sets %+v", b.settingsSets)
	}
	h := b.settingsSets[0].Settings.Check.HTTP
	if h == nil || h.Service != "app" || h.Port != 80 || h.Path != "/status.php" || h.Contains != `"maintenance":false` || h.URL != "" {
		t.Fatalf("saved %+v", h)
	}
}

func TestCheckWeakSuggestionIsMarkedWeakInTheChoice(t *testing.T) {
	m := newSettingsModel(t, suggestingBackend())
	send(m, seq(toSuggestChoice, keys("pick:next", "pick:next"))...)
	contains(t, m, "web, port 8080, /", "(weak)")
}

func TestCheckLiveRequestShowsStatusAndTextsNeverContent(t *testing.T) {
	b := suggestingBackend()
	b.checkSuggest.Suggestions[0].Probe.Failure = "answer body\x1b[31m"
	m := newSettingsModel(t, b)
	send(m, toCheckForm...)
	send(m, "ctrl+x")
	contains(t, m, "Asked: status 200, text found, excluded text absent, as expected")
	last := b.checkSuggests[len(b.checkSuggests)-1]
	if !last.Probe || last.Service != "app" || last.Port != 80 || last.Stack != "demo-stack" {
		t.Fatalf("the live request was %+v", last)
	}
	if strings.Contains(m.render(), "\x1b[31m") {
		t.Fatal("foreign text reached the screen unescaped")
	}
	// The second suggestion is asked for after it is chosen, and says its failure plainly.
	send(m, seq(downs(12), keys("pick:next", "pick:next", "ctrl+x"))...)
	contains(t, m, "Asked: status 503, not as expected")
}

func TestCheckLiveRequestFailureIsShown(t *testing.T) {
	b := suggestingBackend()
	m := newSettingsModel(t, b)
	send(m, toCheckForm...)
	b.errs["checksuggest:demo-stack"] = control.NewError(control.CodeInvalid, "no such service")
	send(m, "ctrl+x")
	contains(t, m, "The request could not be made")
}

func TestCheckFormWithoutSuggestionsHasNoChoice(t *testing.T) {
	b := settingsBackend()
	b.checkSuggest = control.CheckSuggestResult{Reason: "no service of the stack names a port that qhost can reach"}
	m := newSettingsModel(t, b)
	send(m, toCheckForm...)
	if screen := m.render(); strings.Contains(screen, "Suggested") {
		t.Fatalf("a suggestion without one:\n%s", screen)
	}
}

func TestCheckFormOfAStackWithAnHTTPCheckAsksForNoSuggestion(t *testing.T) {
	b := suggestingBackend()
	b.stackSettings = map[string]control.StackSettings{"demo-stack": {Version: 1,
		Check: &control.StackCheckSettings{HTTP: &control.StackHTTPSettings{URL: "http://localhost:8080/health"}}}}
	m := newSettingsModel(t, b)
	send(m, toCheckForm...)
	if len(b.checkSuggests) != 0 {
		t.Fatalf("asked %+v", b.checkSuggests)
	}
}

func TestCheckSuggestionOfTheServiceIsCleaned(t *testing.T) {
	got := cleanSuggestions(control.CheckSuggestResult{Suggestions: []control.CheckSuggestion{
		{Service: "app", Port: 80, Path: "/", Status: 200},
		{Service: "bad name", Port: 80, Path: "/", Status: 200},
		{Service: "app", Port: 0, Path: "/", Status: 200},
		{Service: "app", Port: 80, Path: "x", Status: 200},
		{Service: "app", Port: 80, Path: "/\x1b", Status: 200},
		{Service: "app", Port: 80, Path: "/", Status: 20},
	}})
	if len(got) != 1 {
		t.Fatalf("kept %+v", got)
	}
}

func TestStackCheckHintCountsAsNoWarning(t *testing.T) {
	var s snapshot
	s.check = control.StacksCheckResult{Stacks: []control.StackReport{
		{Stack: "a", Findings: []control.CheckFinding{{Stack: "a", Rule: "no-content-check", Severity: "hint"}}},
		{Stack: "b", Findings: []control.CheckFinding{{Stack: "b", Rule: "no-content-check", Severity: "hint"}, {Stack: "b", Rule: "x", Severity: "warning"}}},
	}}
	for _, r := range buildRows(s) {
		if r.errors != 0 || (r.name == "a" && r.warnings != 0) || (r.name == "b" && r.warnings != 1) {
			t.Fatalf("row %s counts %d errors, %d warnings", r.name, r.errors, r.warnings)
		}
	}
}

func TestStackDetailShowsAHintAsHint(t *testing.T) {
	b := demoBackend()
	b.check.Stacks[2].Findings = append(b.check.Stacks[2].Findings, control.CheckFinding{Stack: "wiki", Rule: "no-content-check", Severity: "hint", Cause: "port 80 has no content check"})
	m := newTestModel(t, i18n.English, b, wideWidth, 90)
	send(m, "/", "w", "i", "k", "enter", "enter")
	screen := m.render()
	if !strings.Contains(screen, "no-content-check  hint") || strings.Contains(screen, "no-content-check  warning") {
		t.Fatalf("the hint is not shown as a hint:\n%s", screen)
	}
}
