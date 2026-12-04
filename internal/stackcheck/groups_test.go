package stackcheck

import (
	"strings"
	"testing"
)

func TestGroupSuggestionAndMismatch(t *testing.T) {
	const compose = "services:\n  sched:\n    image: registry.example.test/acme/sched:${SCHED_VERSION}\n" +
		"  runner:\n    image: registry.example.test/acme/runner:${RUNNER_VERSION}\n" +
		"  db:\n    image: registry.example.test/other/db:${DB_VERSION}\n"
	const env = "SCHED_VERSION=1.0.0\nRUNNER_VERSION=1.0.0\nDB_VERSION=1.0.0\n"
	const manual = "version: 2\nupdate:\n  mode: manual\n"
	run := func(envText, settings string) Report {
		return report(t, with(demoFiles(), map[string]string{"compose.yaml": compose, ".env": envText, settingsKey: settings}), fakeGit{})
	}
	r := run(env, manual)
	f := has(r.Findings, RuleSuggestVersionGroup)
	if f == nil || f.Severity != SeverityHint || !strings.Contains(f.Cause, "RUNNER_VERSION, SCHED_VERSION") || strings.Contains(f.Cause, "DB_VERSION") {
		t.Fatalf("no suggestion: %v", r.Findings)
	}
	if r.Problems() != 0 {
		t.Errorf("a hint counts as a problem: %v", r.Findings)
	}
	const group = manual + "  groups:\n    acme: [SCHED_VERSION, RUNNER_VERSION]\n"
	r = run(env, group)
	if has(r.Findings, RuleSuggestVersionGroup) != nil || has(r.Findings, RuleGroupVersionMismatch) != nil {
		t.Errorf("a group is quiet: %v", r.Findings)
	}
	r = run("SCHED_VERSION=1.0.0\nRUNNER_VERSION=1.1.0\nDB_VERSION=1.0.0\n", group)
	if f := has(r.Findings, RuleGroupVersionMismatch); f == nil || f.Severity != SeverityWarning || !strings.Contains(f.Cause, "update.groups.acme") {
		t.Errorf("mismatch: %v", r.Findings)
	}
	if has(run(env, "-").Findings, RuleSuggestVersionGroup) != nil {
		t.Error("no settings: no suggestion")
	}
}
