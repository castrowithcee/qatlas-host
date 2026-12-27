package stationtui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// openMessages opens the window of the messages.
func (m *model) openMessages() {
	keys := m.keys.Page(tuiparts.MessagesPage)
	v, err := kittui.NewInboxView(&m.msgs.Inbox, kittui.InboxViewSpec{Keys: tuiparts.InboxKeys(), CloseOutside: true}, keys, m.text)
	if err != nil {
		m.failed(err)
		return
	}
	m.windows.Open(v, func(act kittui.ActionID) (tea.Cmd, bool) { return nil, act == kittui.ActionBack }).
		Keys(keys).Screen(tuiparts.MessagesScreen)
}
