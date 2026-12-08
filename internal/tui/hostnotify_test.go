package tui

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The way to the page of the host channels: the last sub-tab, reached by left from the first.
var toHostNotify = keys("go:settings", "up", "left", "left", "left", "down") // Areas is the last tab, Storage and Host channels the ones before

func hostChannelBackend() *fakeBackend {
	b := settingsBackend()
	b.notifyBy = map[string][]control.NotifyChannelInfo{
		engineHost:           {{Name: "host-hook", Type: control.NotifyWebhook, Events: []string{"failed"}}},
		control.EngineSystem: {{Name: "inst-hook", Type: control.NotifyWebhook}},
	}
	return b
}

func TestHostChannelsPageListsOnlyTheChannelsOfTheHost(t *testing.T) {
	b := hostChannelBackend()
	m := newSettingsModel(t, b)
	send(m, toHostNotify...)
	if m.set.page != pageHostNotify {
		t.Fatalf("page %q, want the host channels", m.set.page)
	}
	contains(t, m, "Host channels", "host-hook")
	if got := m.render(); strings.Contains(got, "inst-hook") {
		t.Fatalf("the page shows a channel of an instance:\n%s", got)
	}
	if !slices.Contains(b.engineLog, "notifications:@host") || slices.Contains(b.engineLog, "notifications:@"+control.EngineSystem) {
		t.Fatalf("log %v", b.engineLog)
	}
}

func TestHostChannelsPageDoesNotKeepTheListOfAnInstancePage(t *testing.T) {
	m := newSettingsModel(t, hostChannelBackend())
	send(m, toNotify...)
	send(m, "up", "right", "right", "right") // hooks, backups, host channels
	contains(t, m, "host-hook")
	if strings.Contains(m.render(), "ops-hook") {
		t.Fatalf("the host page shows the channels read for the instance page:\n%s", m.render())
	}
}

func TestHostChannelIsAddedAndRemovedThroughTheHost(t *testing.T) {
	b := hostChannelBackend()
	m := newSettingsModel(t, b)
	send(m, toHostNotify...)
	send(m, "n")
	send(m, typed("chat")...)
	send(m, "down", "right", "f2") // slack
	send(m, typed(hiddenA)...)
	send(m, "f2", "y")
	if len(b.adds) != 1 || !slices.Contains(b.engineLog, "notifyadd:chat@host") {
		t.Fatalf("adds %+v, log %v", b.adds, b.engineLog)
	}
	send(m, "d", "y")
	if !slices.ContainsFunc(b.engineLog, func(e string) bool { return e == "notifyremove:chat@host" || e == "notifyremove:host-hook@host" }) {
		t.Fatalf("log %v", b.engineLog)
	}
}

func TestHostChannelsCommandsCarryNoEngine(t *testing.T) {
	m := newSettingsModel(t, hostChannelBackend())
	send(m, toHostNotify...)
	args := []string{"notify", "remove", "--yes", "--", "x"}
	if got := m.settingsArgs(args); !slices.Equal(got, args) {
		t.Fatalf("args %v", got)
	}
	if got := withEngineFlag(args, engineHost); !slices.Equal(got, args) {
		t.Fatalf("flag %v", got)
	}
	if m.settingsCtx() == m.ctx || !HostOf(m.settingsCtx()) {
		t.Fatal("the context of the page does not name the host")
	}
}

func TestHostChannelProposalIsShownAndAsksForTheSecrets(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	b := m.backend.(*fakeBackend)
	raw, _ := json.Marshal(control.ProposalNotifyChannel{Name: "host-chat", Type: control.NotifySlack})
	info := control.ProposalInfo{ID: "h-0009", Kind: control.ProposalKindHostNotifyChannel, State: control.ProposalOpen,
		Fingerprint: "fp-h-0009", SubmitterUID: 1001, SubmitterName: "ana", Submitted: at(30, 15, 0), Expires: at(30, 15, 0).Add(control.ProposalLifetime)}
	b.proposals = append(b.proposals, info)
	b.proposalContents = map[string]string{}
	b.proposalContents["h-0009"] = string(raw)
	hp := &fakeHostProposals{list: []control.ProposalInfo{info}}
	toProposalsPage(t, m, hp)
	contains(t, m, "host notification channel")
	send(m, "enter")
	contains(t, m, "host-chat", "no channel of this name exists now")
	send(m, "y")
	contains(t, m, "Secret parts of the channel")
	if got := b.proposalEngines; len(got) == 0 || got[0] != "show:h-0009@host" {
		t.Fatalf("proposal calls %v", got)
	}
}
