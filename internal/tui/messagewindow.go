package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// messageState are the messages of the interface and their open window, nil when closed.
type messageState struct {
	tuiparts.Messages
	window *kittui.InboxView
}

// The window of the messages lies over whatever is shown, so it takes every key and click until it is closed.

func (m *Model) openMessages() {
	v, err := kittui.NewInboxView(&m.msgs.Inbox, kittui.InboxViewSpec{Keys: tuiparts.InboxKeys(), CloseOutside: true},
		m.keys.Page(tuiparts.MessagesPage), m.text)
	if err != nil {
		m.fail(err.Error())
		return
	}
	m.msgs.window = v
}

// messagesKey gives a key to the open window of the messages, or opens it on its key where the key types nothing;
// taken is false for any other key.
func (m *Model) messagesKey(msg tea.KeyPressMsg) (cmd tea.Cmd, taken bool) {
	if m.msgs.window == nil {
		id, ok := m.pageKeys().Match(msg, m.input())
		if !ok || id != kittui.ActionInbox || m.modal != nil || m.helpOpen || m.input() == kittui.InputText {
			return nil, false
		}
		m.openMessages()
		return nil, true
	}
	if m.helpOpen {
		cmd, _ = m.helpKey(msg)
		return cmd, true
	}
	if m.openByKey(msg) {
		return nil, true
	}
	if act, _ := m.msgs.window.Update(msg); act == actBack {
		m.msgs.window = nil
	} else if id, ok := m.pageKeys().Match(msg, kittui.InputNavigation); ok && (id == actQuit || id == actForceQuit) {
		return m.quit(), true
	}
	return nil, true
}

// overlayMouse is mouse with the window of the messages over it.
func (m *Model) overlayMouse(msg tea.MouseMsg, res kittui.MouseResult) tea.Cmd {
	if m.msgs.window == nil || m.helpOpen {
		return m.mouse(msg, res)
	}
	if !res.Handled {
		return nil
	}
	if m.openBar(res.Action) {
		return nil
	}
	if res.WheelSteps != 0 {
		m.msgs.window.Wheel(res.WheelSteps)
	} else if act, _ := m.msgs.window.Click(res); act == actBack {
		m.msgs.window = nil
	}
	return nil
}
