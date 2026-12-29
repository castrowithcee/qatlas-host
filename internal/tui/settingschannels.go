package tui

import (
	"fmt"
	"slices"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The list of notification channels, shared by the page of a deploy service and the section of the host in the settings.

// channelList is a list of channels with what was read for it.
type channelList struct {
	*kittui.List
	read []control.NotifyChannelInfo
}

func newChannelList(search kittui.ListSearch, keys *kittui.Keymap, text kittui.Translator) (*kittui.List, error) {
	l, err := kittui.NewList(kittui.ListSpec{Menu: true, Columns: []kittui.Column{{Title: textColName}, {Title: textColType},
		{Title: textColEvents, Optional: true}, {Title: textColReport, Optional: true}, {Title: textColTarget, Flex: true}},
		Keys: listKeys(), Search: search, Empty: textNotifyEmpty}, keys, text)
	if err == nil {
		l.SetFocused(true)
	}
	return l, err
}

func (m *Model) setChannels(to *channelList, list []control.NotifyChannelInfo) {
	to.read = list
	items := make([]kittui.ListItem, len(list))
	for i, c := range list {
		events := m.text.Lookup(textEventsAll)
		if len(c.Events) > 0 {
			events = strings.Join(c.Events, ",")
		}
		items[i] = kittui.ListItem{ID: kittui.ItemID(c.Name), Cells: []string{c.Name, c.Type, events, m.reportLabel(c.Report), channelTarget(c, m.text.Lookup(textNoValue))}}
	}
	if err := to.SetItems(items); err != nil {
		m.fail(err.Error())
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

// selectedChannel is the marked channel, of the host while the settings are open.
func (m *Model) selectedChannel() (control.NotifyChannelInfo, bool) {
	l := &m.set.notifyList
	if m.set.pane.open {
		l = &m.set.hostChannels
	}
	id, _ := l.Selected()
	if i := slices.IndexFunc(l.read, func(c control.NotifyChannelInfo) bool { return kittui.ItemID(c.Name) == id }); i >= 0 {
		return l.read[i], true
	}
	return control.NotifyChannelInfo{}, false
}
