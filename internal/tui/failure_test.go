package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/resourcecheck"
	"github.com/castrowithcee/qatlas-kit/i18n"
)

func TestContainerFailureRanksBehindTheOperatorMarksAndBeforeTheRunResult(t *testing.T) {
	hold := &control.HoldInfo{Since: at(29, 16, 40)}
	fail := &control.FailureInfo{Kind: "exited", Container: "app-1", Since: at(30, 1, 0)}
	for _, tt := range []struct {
		name string
		st   control.StackStatus
		want stackState
	}{
		{"failure", control.StackStatus{Failure: fail}, stateContainerFailed},
		{"no field", control.StackStatus{LastRun: "succeeded", Deployed: commitA}, stateDeployed},
		{"running", control.StackStatus{Failure: fail, ActiveRun: "r"}, stateRunning},
		{"rollback", control.StackStatus{Failure: fail, Paused: &control.PauseInfo{}}, stateRollbackPause},
		{"removed", control.StackStatus{Failure: fail, Removed: true}, stateRemoved},
		{"stopped", control.StackStatus{Failure: fail, Stopped: hold}, stateStopped},
		{"paused", control.StackStatus{Failure: fail, OperatorPause: hold}, statePaused},
		{"pinned", control.StackStatus{Failure: fail, Pinned: hold}, statePinned},
		{"run failed", control.StackStatus{Failure: fail, LastRun: "failed"}, stateContainerFailed},
		{"pending", control.StackStatus{Failure: fail, Pending: commitB}, stateContainerFailed},
	} {
		if got := stateOf(tt.st); got != tt.want {
			t.Errorf("%s: state %d, want %d", tt.name, got, tt.want)
		}
	}
}

func TestContainerFailureIsNotCountedAsAnError(t *testing.T) {
	b := failedContainerBackend()
	rows := buildRows(snapshot{status: b.status})
	for _, r := range rows {
		if r.name == "mail-relay" && (r.errors != 0 || r.state != stateContainerFailed) {
			t.Fatalf("row = %+v", r)
		}
	}
	// Without the structured field the finding alone changes nothing about the state.
	b.status.Engine.Stacks[1].Failure = nil
	for _, r := range buildRows(snapshot{status: b.status}) {
		if r.name == "mail-relay" && r.state == stateContainerFailed {
			t.Fatalf("state from the finding text: %+v", r)
		}
	}
}

func TestDetailShowsTheFailureKindContainerAndStart(t *testing.T) {
	for _, tt := range []struct {
		lang i18n.Lang
		kind string
		want string
	}{
		{i18n.English, "exited", "Failure"},
		{i18n.English, "unhealthy", "unhealthy: mail-relay-relay-1, since 10-30 11:05"},
		{i18n.English, "restart-loop", "restart loop: mail-relay-relay-1, since 10-30 11:05"},
		{i18n.English, "missing", "missing: mail-relay-relay-1, since 10-30 11:05"},
		{i18n.German, "exited", "beendet: mail-relay-relay-1, seit 10-30 11:05"},
		{i18n.German, "unhealthy", "nicht gesund: mail-relay-relay-1, seit 10-30 11:05"},
		{i18n.German, "restart-loop", "Neustartschleife: mail-relay-relay-1, seit 10-30 11:05"},
		{i18n.German, "missing", "fehlt: mail-relay-relay-1, seit 10-30 11:05"},
	} {
		b := failedContainerBackend()
		b.status.Engine.Stacks[1].Failure.Kind = tt.kind
		m := newTestModel(t, tt.lang, b, wideWidth, detailRows)
		send(m, "down", "enter")
		if got := m.render(); !strings.Contains(got, tt.want) {
			t.Errorf("%s %s: no %q in\n%s", tt.lang, tt.kind, tt.want, got)
		}
	}
}

func TestDetailWithoutFailureHasNoFailureLine(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, detailRows)
	send(m, "down", "enter")
	if got := m.render(); strings.Contains(got, "Failure") {
		t.Fatalf("failure line without a failure:\n%s", got)
	}
}

func TestFailureContainerNameIsEscapedAndShortened(t *testing.T) {
	b := failedContainerBackend()
	b.status.Engine.Stacks[1].Failure.Container = "app\x1b[31m-1" + strings.Repeat("x", 300)
	m := newTestModel(t, i18n.English, b, narrowWidth, detailRows)
	send(m, "down", "enter")
	got := m.render()
	if strings.Contains(got, "\x1b[31m") || strings.Contains(got, strings.Repeat("x", 200)) {
		t.Fatalf("unescaped or unshortened name:\n%s", got)
	}
}

func TestSelectedContainerFailedEventIsSentWithTheChannel(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	hidden := []string{hiddenA, hiddenB}
	send(m, toNotify...)
	send(m, "n")
	sendHidden(t, m, hidden, typed("deploy-hook")...)
	// The events are listed in the order of the notifier; container-failed is the fifth.
	sendHidden(t, m, hidden, "down", "down", "right", "right", "right", "right", "space", "ctrl+s")
	sendHidden(t, m, hidden, typed(hiddenA)...)
	sendHidden(t, m, hidden, "down")
	sendHidden(t, m, hidden, typed(hiddenB)...)
	sendHidden(t, m, hidden, "ctrl+s", "y")
	if len(b.adds) != 1 || !slices.Equal(b.adds[0].Events, []string{control.NotifyEventContainerFailed}) {
		t.Fatalf("adds = %+v", b.adds)
	}
}

func TestDetailShowsSkippedVersions(t *testing.T) {
	for _, tt := range []struct {
		lang i18n.Lang
		want string
	}{
		{i18n.English, "APP_VERSION=1.1.0 failed"},
		{i18n.German, "APP_VERSION=1.1.0 gescheitert"},
	} {
		b := demoBackend()
		b.status.Engine.Stacks[1].FailedVersions = map[string]string{"APP_VERSION": "1.1.0"}
		m := newTestModel(t, tt.lang, b, wideWidth, detailRows)
		send(m, "down", "enter")
		if got := m.render(); !strings.Contains(got, tt.want) {
			t.Errorf("%s: no %q in\n%s", tt.lang, tt.want, got)
		}
	}
}

func TestDetailAndOverviewShowTheCauseOfAFailure(t *testing.T) {
	probe := &control.FailureFinding{State: "running", Health: "unhealthy", Restarts: 2,
		Probes: []control.FailureProbe{{ExitCode: 1, Output: "old"}, {ExitCode: -1, Output: "cannot fork\x1b[31m"}}, Lines: []string{"one", "two", "three", "four"}}
	exit := &control.FailureFinding{State: "exited", ExitCode: 137, OOMKilled: true, Restarts: 4}
	for _, tt := range []struct {
		lang     i18n.Lang
		kind     string
		cause    string
		finding  *control.FailureFinding
		want     []string
		overview string
	}{
		{i18n.English, "unhealthy", "", probe, []string{"healthcheck exit code -1, 2 restarts", "Healthcheck: cannot fork", "Log: two", "Log: four"}, "container: healthcheck exit code -1"},
		{i18n.German, "unhealthy", "", probe, []string{"Ursache", "Healthcheck mit Exit-Code -1, 2 Neustarts"}, "Container: Healthcheck mit Exit-Code -1"},
		{i18n.English, "exited", "oom", exit, []string{"killed for lack of memory, exit code 137, 4 restarts"}, "container: killed for lack of memory"},
		{i18n.German, "exited", "", &control.FailureFinding{State: "exited", ExitCode: 3}, []string{"Exit-Code 3, 0 Neustarts"}, "Container: Exit-Code 3"},
	} {
		b := failedContainerBackend()
		f := b.status.Engine.Stacks[1].Failure
		f.Kind, f.Cause, f.Finding = tt.kind, tt.cause, tt.finding
		m := newTestModel(t, tt.lang, b, wideWidth, detailRows)
		var words []string
		for _, l := range m.deployHints(buildRows(m.snap)) {
			words = append(words, l.word)
		}
		if !slices.Contains(words, tt.overview) {
			t.Errorf("%s %s: overview words %q lack %q", tt.lang, tt.kind, words, tt.overview)
		}
		send(m, "down", "enter")
		got := m.render()
		for _, w := range tt.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s %s: no %q in\n%s", tt.lang, tt.kind, w, got)
			}
		}
		if strings.Contains(got, "\x1b[31m") || strings.Contains(got, "Log: one") {
			t.Errorf("%s %s: raw text or too many lines in\n%s", tt.lang, tt.kind, got)
		}
	}
}

func TestDetailShowsTheResourceAtItsLimitAndWhatWasNotChecked(t *testing.T) {
	pids := &resourcecheck.Check{Bottlenecks: []resourcecheck.Bottleneck{{Kind: resourcecheck.Pids, Used: 253, Limit: 256, Hits: 12}}}
	for _, tt := range []struct {
		lang  i18n.Lang
		cause string
		check *resourcecheck.Check
		want  []string
	}{
		{i18n.English, resourcecheck.Pids, pids, []string{"process limit reached, 0 restarts", "Processes: 253 of 256 in use, 12 could not start", "Open files cannot be determined"}},
		{i18n.German, resourcecheck.Pids, pids, []string{"Prozessgrenze erreicht, 0 Neustarts", "Prozesse: 253 von 256 belegt", "Offene Dateien sind nicht ermittelbar"}},
		{i18n.English, "", &resourcecheck.Check{Skipped: resourcecheck.SkippedCgroupV1}, []string{"the host uses cgroup v1"}},
		{i18n.German, "", &resourcecheck.Check{Skipped: resourcecheck.SkippedCgroupV1}, []string{"Der Host nutzt cgroup v1"}},
	} {
		b := failedContainerBackend()
		f := b.status.Engine.Stacks[1].Failure
		f.Cause, f.Finding = tt.cause, &control.FailureFinding{State: "running", Resources: tt.check}
		m := newTestModel(t, tt.lang, b, wideWidth, detailRows)
		send(m, "down", "enter")
		got := m.render()
		for _, w := range tt.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: no %q in\n%s", tt.lang, w, got)
			}
		}
	}
}

func TestEveryBottleneckHasATextInBothLanguages(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		m := newTestModel(t, lang, demoBackend(), wideWidth, detailRows)
		for kind := range causeTexts {
			for _, place := range []string{resourcecheck.PlaceStack, resourcecheck.PlaceDocker} {
				got := m.bottleneckText(resourcecheck.Bottleneck{Kind: kind, Place: place, Used: 2048, Limit: 4096, Hits: 3})
				if got == "" || strings.Contains(got, "%!") || strings.Contains(got, "failresource.") {
					t.Errorf("%s %s: %q", lang, kind, got)
				}
			}
		}
	}
}

func TestDetailShowsAContainerThatFailsAgainAndAgain(t *testing.T) {
	for _, tt := range []struct {
		lang i18n.Lang
		want []string
	}{
		{i18n.English, []string{"Pattern", "mail-relay-relay-1 fails again and again around 03:12", "4 failures in 7 days, latest 10-28 03:10, 10-29 03:12, 10-30 03:11", "scheduled job"}},
		{i18n.German, []string{"Muster", "mail-relay-relay-1 fällt immer wieder gegen 03:12 Uhr aus", "4 Ausfälle in 7 Tagen, zuletzt", "zeitgesteuerter Job", "alle 7 Tage gesammelt"}},
	} {
		b := demoBackend()
		b.status.Engine.Stacks[1].Recurring = []control.RecurringFailure{{Container: "mail-relay-relay-1", Usual: at(29, 3, 12),
			Failures: []time.Time{at(27, 3, 12), at(28, 3, 10), at(29, 3, 12), at(30, 3, 11)}}}
		m := newTestModel(t, tt.lang, b, 80, detailRows)
		send(m, "down", "enter")
		got := m.render()
		for _, w := range tt.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: no %q in\n%s", tt.lang, w, got)
			}
		}
	}
}
