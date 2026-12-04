package stackcheck

import (
	"strings"
	"testing"
)

func TestNoContentCheckIsAHintNotAProblem(t *testing.T) {
	withPort := goodCompose + "    ports: ['8080:80']\n"
	r := report(t, with(demoFiles(), map[string]string{"compose.yaml": withPort}), fakeGit{})
	f := has(r.Findings, RuleNoContentCheck)
	if f == nil || f.Severity != SeverityHint {
		t.Fatalf("findings = %v", rules(r.Findings))
	}
	if r.Problems() != 0 {
		t.Errorf("a hint counts as a problem: %v", r.Findings)
	}
	if last := r.Findings[len(r.Findings)-1]; last.Rule != RuleNoContentCheck {
		t.Errorf("hints come last: %v", rules(r.Findings))
	}
}

func TestNoContentCheckQuietCases(t *testing.T) {
	const withHTTP = "version: 1\ncheck:\n  http:\n    url: http://localhost:8080/\n    contains: ok\n"
	quiet := map[string]map[string]string{
		"no port":       {},
		"http check":    {"compose.yaml": goodCompose + "    ports: ['8080:80']\n", settingsKey: withHTTP},
		"content check": {"compose.yaml": goodCompose + "    expose: ['80']\n    healthcheck:\n      test: [\"CMD\", \"/app/ready\"]\n"},
	}
	for name, over := range quiet {
		if f := has(checkFiles(t, with(demoFiles(), over), fakeGit{}), RuleNoContentCheck); f != nil {
			t.Errorf("%s: unexpected %+v", name, *f)
		}
	}
	// A healthcheck that only tests reachability is no check of the content.
	weak := goodCompose + "    expose: ['80']\n    healthcheck:\n      test: curl -f http://localhost\n"
	if has(checkFiles(t, with(demoFiles(), map[string]string{"compose.yaml": weak}), fakeGit{}), RuleNoContentCheck) == nil {
		t.Error("no hint for a reachability-only healthcheck")
	}
}

func TestUnmetHTTPTargetIsAWarning(t *testing.T) {
	const byService = "version: 1\ncheck:\n  http:\n    service: web\n    port: 8080\n"
	r := report(t, with(demoFiles(), map[string]string{settingsKey: byService}), fakeGit{})
	f := has(r.Findings, RuleUnmetHTTPTarget)
	if f == nil || f.Severity != SeverityWarning || !strings.Contains(f.Cause, `no service "web"`) || !strings.Contains(f.Cause, "not ready") {
		t.Fatalf("findings = %v", rules(r.Findings))
	}
}

func TestCalendarVersionLineHint(t *testing.T) {
	const app = "services:\n  app:\n    image: registry.example.test/demo/app:${APP_VERSION}\n"
	run := func(version, settings string) *Finding {
		files := map[string]string{"compose.yaml": app, ".env": "APP_VERSION=" + version + "\n"}
		if settings != "" {
			files[settingsKey] = settings
		}
		return has(checkFiles(t, with(demoFiles(), files), fakeGit{}), RuleCalendarVersionLine)
	}
	const manual = "version: 2\nupdate:\n  mode: manual\n"
	if f := run("2026.2.1", manual); f == nil || f.Severity != SeverityHint || !strings.Contains(f.Fix, "update.line.APP_VERSION: minor") {
		t.Fatalf("no hint: %+v", f)
	}
	r := report(t, with(demoFiles(), map[string]string{"compose.yaml": app, ".env": "APP_VERSION=2026.2.1\n", settingsKey: manual}), fakeGit{})
	if r.Problems() != 0 {
		t.Errorf("a hint counts as a problem: %v", r.Findings)
	}
	quiet := map[string][2]string{
		"line minor":     {"2026.2.1", manual + "  line:\n    APP_VERSION: minor\n"},
		"line major":     {"2026.2.1", manual + "  line:\n    APP_VERSION: major\n"},
		"semver":         {"24.11.1", manual},
		"two digit year": {"26.09.1", manual},
		"month 13":       {"2026.13.0", manual},
		"mode none":      {"2026.2.1", ""},
	}
	for name, c := range quiet {
		if f := run(c[0], c[1]); f != nil {
			t.Errorf("%s: unexpected %+v", name, *f)
		}
	}
}
