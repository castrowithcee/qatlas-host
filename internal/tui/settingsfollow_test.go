package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestNotificationsPageShowsWhetherTheInstanceFollowsTheHost(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	send(m, toNotify...)
	contains(t, m, "sends through its own channels", "follow host")
	b.followBy = map[string]bool{"": true}
	send(m, "R")
	contains(t, m, "follows the channels of the host", "own channels")
}

func TestNotificationsPageHidesTheSettingWhenTheServiceCannotAnswer(t *testing.T) {
	b := settingsBackend()
	b.followErr = control.NewError(control.CodeUnknownCommand, "unknown command")
	m := newSettingsModel(t, b)
	send(m, toNotify...)
	contains(t, m, "ops-hook")
	if s := flat(m.render()); strings.Contains(s, "This instance") || strings.Contains(s, "follow host") {
		t.Fatalf("the setting is shown without an answer:\n%s", m.render())
	}
}

func TestFollowIsSwitchedAfterAQuestion(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	send(m, toNotify...)
	send(m, "F", "n")
	if len(b.actions()) != 0 {
		t.Fatalf("calls %v", b.actions())
	}
	send(m, "F", "y", "enter")
	contains(t, m, "Its own channels below rest", "own channels")
	if got := b.actions(); !slices.Equal(got, []string{"notifyfollow:on"}) {
		t.Fatalf("calls = %v", got)
	}
}

func TestFollowIsRefusedWhenTheServiceRefuses(t *testing.T) {
	b := settingsBackend()
	b.errs["notifyfollow:on"] = control.NewError(control.CodeNotRoot, "only root may switch")
	m := newSettingsModel(t, b)
	send(m, toNotify...)
	send(m, "F", "y")
	if b.followBy[""] {
		t.Fatal("the refused switch took effect")
	}
}

func TestFollowWithoutRootRunsTheCommandThroughSudoForTheChosenInstance(t *testing.T) {
	b := twoEnginesBackend()
	m, f := sudoStackModel(t, i18n.English, b, wideWidth, settingsRows)
	f.reports = func([]string) string { return `{"follow_host":true}` }
	send(m, "go:settings", "up", "right", "right", "right", "right", "down", "I", "F")
	if !shows(m.render(), "sudo qhost notify follow on --output json --engine rootless:alice") {
		t.Fatalf("the question lacks the command:\n%s", m.render())
	}
	send(m, "y")
	if got := commandsOf(f); len(got) != 1 || !slices.Contains(got[0], "rootless:alice") || !slices.Contains(got[0], "follow") {
		t.Fatalf("commands %v", got)
	}
}
