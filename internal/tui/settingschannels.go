package tui

import (
	"fmt"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The list of notification channels, shared by the page of a deploy service and the page of the host.

func (m *Model) setChannels(list []control.NotifyChannelInfo) {
	s := m.set
	s.notifyRead = list
	s.notifyData = map[kittui.ItemID]control.NotifyChannelInfo{}
	items := make([]kittui.ListItem, len(list))
	for i, c := range list {
		id := kittui.ItemID(c.Name)
		s.notifyData[id] = c
		events := m.text.Lookup(textEventsAll)
		if len(c.Events) > 0 {
			events = strings.Join(c.Events, ",")
		}
		items[i] = kittui.ListItem{ID: id, Cells: []string{c.Name, c.Type, events, m.text.Lookup(textSecondsFormat, c.DigestWait), channelTarget(c, m.text.Lookup(textNoValue))}}
	}
	if err := s.notifyList.SetItems(items); err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
	}
}

// channelTarget is where a channel sends to, without any secret part.
func channelTarget(c control.NotifyChannelInfo, none string) string {
	switch c.Type {
	case control.NotifySMTP:
		target := c.Host
		if c.Port > 0 {
			target = fmt.Sprintf("%s:%d", c.Host, c.Port)
		}
		if len(c.To) > 0 {
			target += " -> " + strings.Join(c.To, ",")
		}
		return target
	case control.NotifyTelegram:
		return "chat " + c.ChatID
	}
	return none
}

func (m *Model) selectedChannel() (control.NotifyChannelInfo, bool) {
	id, ok := m.set.notifyList.Selected()
	c, found := m.set.notifyData[id]
	return c, ok && found
}

// swapChannels forgets the list when the page changes between the channels of the host and those of an instance, so
// that neither page shows the other's.
func (m *Model) swapChannels(page settingsPage) {
	if page == pageHostNotify || m.set.page == pageHostNotify {
		m.set.notify, m.set.vault = part{}, part{}
		m.setChannels(nil)
	}
}
