package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestNotificationsListShowsNoWait(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, toNotify...)
	contains(t, m, "NAME", "TARGET")
	if strings.Contains(m.render(), "WAIT") {
		t.Fatalf("the list shows a wait:\n%s", m.render())
	}
}

func TestSlackChannelIsAddedWithoutImmediateEvents(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	send(m, toNotify...)
	send(m, "n")
	send(m, typed("chat")...)
	send(m, "down", "pick:next", "ctrl+s") // slack
	contains(t, m, "Immediate events")
	send(m, typed(hiddenA)...)
	send(m, "ctrl+s", "y")
	if len(b.adds) != 1 {
		t.Fatalf("adds = %+v", b.adds)
	}
	got := b.adds[0]
	if len(got.ImmediateEvents) != 0 {
		t.Fatalf("add = %+v", got)
	}
}

func TestWebhookChannelHasNoImmediateEvents(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	send(m, toNotify...)
	send(m, "n")
	send(m, typed("hook")...)
	send(m, "ctrl+s")
	if strings.Contains(m.render(), "Immediate events") || strings.Contains(m.render(), "Wait") {
		t.Fatalf("a webhook has no immediate events:\n%s", m.render())
	}
	send(m, typed(hiddenA)...)
	send(m, "down")
	send(m, typed(hiddenB)...)
	send(m, "ctrl+s", "y")
	if len(b.adds) != 1 || len(b.adds[0].ImmediateEvents) != 0 {
		t.Fatalf("adds = %+v", b.adds)
	}
}

func TestChannelImmediateEventsAreChangedWithoutSecrets(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	send(m, toNotify...)
	send(m, "down", "e")
	contains(t, m, "Change the notification channel ops-mail", "mail.example.test", "Immediate events")
	if strings.Contains(m.render(), "Password") {
		t.Fatalf("an edit form asks for a secret:\n%s", m.render())
	}
	send(m, "down", "space")
	send(m, "ctrl+s")
	if len(b.sets) != 0 {
		t.Fatal("changed before the confirmation")
	}
	send(m, "y")
	if len(b.sets) != 1 {
		t.Fatalf("sets = %+v", b.sets)
	}
	got := b.sets[0]
	if got.Name != "ops-mail" || len(got.Events) != 0 || !slices.Equal(got.ImmediateEvents, []string{"succeeded", "failed"}) {
		t.Fatalf("set = %+v", got)
	}
	send(m, "enter")
}

func TestWebhookEditHasNoImmediateEvents(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, toNotify...)
	send(m, "e")
	contains(t, m, "ops-hook")
	if strings.Contains(m.render(), "Immediate events") {
		t.Fatalf("a webhook has no immediate events:\n%s", m.render())
	}
}

func TestNotifySetCommandCarriesNoSecret(t *testing.T) {
	got := notifySetCommand(control.NotifySetArgs{Name: "ops-mail", Events: []string{"failed", "ready"},
		ImmediateEvents: []string{"failed"}, Host: "mail.example.test", Port: 25, To: []string{"a@example.test", "b@example.test"}}, "")
	want := []string{"notify", "set", "--events", "failed,ready", "--immediate-events", "failed", "--to", "a@example.test,b@example.test",
		"--port", "25", "--host", "mail.example.test", "--output", "json", "--", "ops-mail"}
	if !slices.Equal(got, want) {
		t.Fatalf("argv = %q, want %q", got, want)
	}
}

func TestOnlyChannelsOfTheHostOfferTheResourceEvents(t *testing.T) {
	events := []string{control.NotifyEventResourceWarning, control.NotifyEventResourceCritical, control.NotifyEventResourceResolved}
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 40)
	m.set.page = pageNotify
	for _, e := range events {
		if slices.Contains(m.channelEvents(), e) {
			t.Errorf("a deploy service channel offers %s", e)
		}
	}
	m.set.page = pageHostNotify
	for _, e := range events {
		if !slices.Contains(m.channelEvents(), e) {
			t.Errorf("a channel of the host lacks %s", e)
		}
	}
}

// A channel without a stored list shows every event of its page ticked but proposal-submitted, which is offered on
// both pages and ticked only on purpose.
func TestProposalSubmittedIsOfferedButNotTickedByDefault(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	for _, page := range []settingsPage{pageNotify, pageHostNotify} {
		m.set.page = page
		if !slices.Contains(m.channelEvents(), control.NotifyEventProposalSubmitted) {
			t.Errorf("page %v does not offer proposal-submitted", page)
		}
		def := m.defaultEvents()
		if slices.Contains(def, control.NotifyEventProposalSubmitted) || len(def) != len(m.channelEvents())-1 {
			t.Errorf("page %v ticks %v", page, def)
		}
	}
}
