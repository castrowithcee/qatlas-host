package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestNotificationsListShowsTheWait(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, toNotify...)
	contains(t, m, "WAIT", "0 s", "60 s")
}

func TestSlackChannelIsAddedWithTheDefaultsOfItsType(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	send(m, toNotify...)
	send(m, "n")
	send(m, typed("chat")...)
	send(m, "down", "right", "f2") // slack
	contains(t, m, "Wait (seconds)", "Immediate events", "60")
	send(m, typed(hiddenA)...)
	send(m, "f2", "y")
	if len(b.adds) != 1 {
		t.Fatalf("adds = %+v", b.adds)
	}
	got := b.adds[0]
	if got.DigestWait == nil || *got.DigestWait != 60 ||
		!slices.Equal(got.ImmediateEvents, []string{control.NotifyEventRollbackFailed, control.NotifyEventRecoveryFailed}) {
		t.Fatalf("add = %+v", got)
	}
}

func TestWebhookChannelShowsTheWaitFixed(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	send(m, toNotify...)
	send(m, "n")
	send(m, typed("hook")...)
	send(m, "f2")
	contains(t, m, "0 (a webhook sends every event at once)")
	if strings.Contains(m.render(), "Immediate events") {
		t.Fatalf("a webhook has no immediate events:\n%s", m.render())
	}
	send(m, typed(hiddenA)...)
	send(m, "down")
	send(m, typed(hiddenB)...)
	send(m, "f2", "y")
	if len(b.adds) != 1 || b.adds[0].DigestWait != nil || len(b.adds[0].ImmediateEvents) != 0 {
		t.Fatalf("adds = %+v", b.adds)
	}
}

func TestAddFormRefusesAWaitOutOfRange(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	send(m, toNotify...)
	send(m, "n")
	send(m, typed("chat")...)
	send(m, "down", "right", "f2")
	send(m, typed(hiddenA)...)
	send(m, "down", "backspace", "backspace", "backspace")
	send(m, typed("601")...)
	send(m, "f2")
	contains(t, m, "from 0 to 600")
	if m.modal != nil || len(b.adds) != 0 {
		t.Fatal("a refused wait went on")
	}
}

func TestChannelWaitIsChangedWithoutSecrets(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	send(m, toNotify...)
	send(m, "down", "e")
	contains(t, m, "Change the notification channel ops-mail", "mail.example.test", "Wait (seconds)", "Immediate events")
	if strings.Contains(m.render(), "Password") {
		t.Fatalf("an edit form asks for a secret:\n%s", m.render())
	}
	send(m, "down", "backspace", "backspace", "backspace")
	send(m, typed("120")...)
	send(m, "f2")
	if len(b.sets) != 0 {
		t.Fatal("changed before the confirmation")
	}
	send(m, "y")
	if len(b.sets) != 1 {
		t.Fatalf("sets = %+v", b.sets)
	}
	got := b.sets[0]
	if got.Name != "ops-mail" || got.DigestWait == nil || *got.DigestWait != 120 || len(got.Events) != 0 {
		t.Fatalf("set = %+v", got)
	}
	send(m, "enter")
	contains(t, m, "120 s")
}

func TestWebhookEditShowsTheWaitFixed(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, toNotify...)
	send(m, "e")
	contains(t, m, "ops-hook", "0 (a webhook sends every event at once)")
	if strings.Contains(m.render(), "Immediate events") {
		t.Fatalf("a webhook has no immediate events:\n%s", m.render())
	}
}

func TestNotifySetCommandCarriesNoSecret(t *testing.T) {
	wait := 0
	got := notifySetCommand(control.NotifySetArgs{Name: "ops-mail", Events: []string{"failed", "ready"}, DigestWait: &wait,
		ImmediateEvents: []string{"failed"}, Host: "mail.example.test", Port: 25, To: []string{"a@example.test", "b@example.test"}})
	want := []string{"notify", "set", "--events", "failed,ready", "--immediate-events", "failed", "--to", "a@example.test,b@example.test",
		"--digest-wait", "0", "--port", "25", "--host", "mail.example.test", "--output", "json", "--", "ops-mail"}
	if !slices.Equal(got, want) {
		t.Fatalf("argv = %q, want %q", got, want)
	}
}
