package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

func reactionModel(t *testing.T, set *control.HostReactionSetting) (*Model, *fakeRoot) {
	t.Helper()
	h := demoAnomalies(t)
	h.res.Reaction = set
	m, f := anomaliesModel(t, i18n.English, 1000, h)
	f.report = appliedReport(hostchange.ActionSecurityReaction)
	return m, f
}

func TestReactionSwitchSaysTheStateAndAsksBeforeItIsSwitchedOn(t *testing.T) {
	m, f := reactionModel(t, &control.HostReactionSetting{BlockSeconds: 3600})
	if screen := flat(m.render()); !strings.Contains(screen, "Automatic reaction: off.") {
		t.Fatalf("no state:\n%s", m.render())
	}
	send(m, "e", "enter", "down", "enter", "ctrl+s")
	screen := flat(m.render())
	for _, w := range []string{"Switch the automatic reaction on?", "blocks its address for 1 h", "lock out an administrator", "known first (M on this page)",
		"$ [builtin] file-write /etc/qhost/break-in-reaction.json"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the question lacks %q:\n%s", w, m.render())
		}
	}
	if len(f.reqs) != 0 {
		t.Fatalf("ran before the yes: %v", f.reqs)
	}
	send(m, "y")
	if !slices.ContainsFunc(f.reqs, func(r HostRequest) bool { return slices.Contains(r.Args, "3600s") }) {
		t.Fatalf("requests %v", f.reqs)
	}
}

func TestReactionSwitchedOffKeepsNoTimeAndRefusesABadOne(t *testing.T) {
	m, f := reactionModel(t, &control.HostReactionSetting{On: true, BlockSeconds: 1800})
	if screen := flat(m.render()); !strings.Contains(screen, "Automatic reaction: on. An address is blocked for 30 min.") {
		t.Fatalf("no state:\n%s", m.render())
	}
	send(m, "e", "tab")
	send(m, clearAndType(3, "25h")...)
	send(m, "ctrl+s")
	if screen := flat(m.render()); !strings.Contains(screen, "Give a time from 1m to 24h") || len(f.reqs) != 0 {
		t.Fatalf("a time over a day was taken:\n%s", m.render())
	}
	send(m, "esc", "y", "e", "enter", "up", "enter", "ctrl+s")
	if screen := flat(m.render()); !strings.Contains(screen, "Switch the automatic reaction off?") || len(f.reqs) != 0 {
		t.Fatalf("no question to switch off:\n%s", m.render())
	}
	send(m, "y")
	if !slices.ContainsFunc(f.reqs, func(r HostRequest) bool {
		return slices.Contains(r.Args, "security.reaction") && slices.Contains(r.Args, "off")
	}) {
		t.Fatalf("requests %v", f.reqs)
	}
}

func TestReactionThatCannotBeReadSaysSoAndOffersNoSwitch(t *testing.T) {
	m, _ := reactionModel(t, nil)
	if screen := flat(m.render()); !strings.Contains(screen, "The automatic reaction cannot be read") || strings.Contains(screen, "Automatic reaction:") {
		t.Fatalf("no honest card:\n%s", m.render())
	}
	if send(m, "e"); m.set.form != nil {
		t.Fatal("a switch without a state")
	}
}

func TestSuspicionShowsWhatWasDoneByItselfAndHowTheBlockIsLifted(t *testing.T) {
	h := demoFindings(t)
	h.res.Suspicions[0].Reactions = []control.HostReaction{
		{Action: hostchange.ActionSessionEnd, Args: []string{"deploy", "42", "2030-01-02T03:04:05Z"}, JournalID: "j-6"},
		{Action: hostchange.ActionAddressBlock, Args: []string{"203.0.113.9", "1h"}, JournalID: "j-7", Until: at(31, 10, 30)}}
	m, _ := anomaliesModel(t, i18n.English, 1000, h)
	m.now = at(30, 10, 0).Local
	send(m, "down")
	screen := flat(m.render())
	for _, w := range []string{"done by itself", "Ended the session of deploy", "Blocked 203.0.113.9 until", "undo entry j-7 on Host > Changes"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the page lacks %q:\n%s", w, m.render())
		}
	}
}

func TestJournalNamesAChangeQatlasHostMadeByItself(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toChangesPage(t, m)
	f.report = `[{"id":"j-7","time":"2026-11-02T09:00:00Z","action":"address.block","sentence":"Block it.","result":"applied","automatic":true}]`
	send(m, "R")
	if screen := flat(m.render()); !strings.Contains(screen, "Qatlas Host itself") {
		t.Fatalf("no origin:\n%s", m.render())
	}
}
