package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// toldFailure, toldNotice and toldResult are the text of the standing toast where it is an error, a warning or an
// information, and a success or an information; empty otherwise.
func toldFailure(m *Model) string { return toldAs(m, kittui.MessageError) }

func toldNotice(m *Model) string { return toldAs(m, kittui.MessageWarning, kittui.MessageStatus) }

func toldResult(m *Model) string { return toldAs(m, kittui.MessageResult, kittui.MessageStatus) }

func toldAs(m *Model, kinds ...kittui.MessageKind) string {
	toast := m.msgs.Toast()
	for _, kind := range kinds {
		if toast.Kind == kind {
			return toast.Text
		}
	}
	return ""
}

func TestCopyInATextFieldReachesTheClipboardAndSaysSo(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, seq(toFolders, keys("n"), typed("/srv/demo"), keys("ctrl+a"))...)
	_, cmd := m.Update(keyMsg("ctrl+c"))
	copied := false
	for _, msg := range messagesOf(cmd) {
		copied = copied || fmt.Sprint(msg) == "/srv/demo"
		if _, quit := msg.(tea.QuitMsg); quit {
			t.Fatal("ctrl+c quit from a text field")
		}
	}
	if !copied || toldResult(m) == "" {
		t.Fatalf("clipboard %v, toast %+v", copied, m.msgs.Toast())
	}
}

// messagesOf runs cmd and the commands of its batches once and gives their messages.
func messagesOf(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}
	var out []tea.Msg
	for _, c := range batch {
		out = append(out, messagesOf(c)...)
	}
	return out
}

func TestAPasteReachesTheSearchOfAList(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, "go:stacks")
	paste(m, "ignored") // nothing takes text yet
	send(m, "/")
	paste(m, "demo")
	if m.list.Query() != "demo" {
		t.Fatalf("query %q", m.list.Query())
	}
}

func TestASavedPageShowsNoSaveBarAnyMore(t *testing.T) {
	m := generalModel(t, &savedPrefs{})
	send(m, toGeneral...)
	if strings.Contains(m.render(), "unsaved change") {
		t.Fatal("an unchanged page shows the save bar")
	}
	send(m, "pick:next")
	contains(t, m, "1 unsaved change")
	send(m, save...)
	if strings.Contains(m.render(), "unsaved change") {
		t.Fatalf("the save bar stands after the save:\n%s", m.render())
	}
}
