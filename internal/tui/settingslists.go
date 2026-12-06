package tui

import (
	"fmt"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func (m *Model) setCredentials(list []control.CredentialInfo) {
	s := m.set
	s.credRead = list
	s.credData = map[kittui.ItemID]control.CredentialInfo{}
	items := make([]kittui.ListItem, len(list))
	for i, c := range list {
		id := kittui.ItemID(c.Name)
		s.credData[id] = c
		items[i] = kittui.ListItem{ID: id, Cells: []string{c.Name, c.Modified.In(m.loc).Format(modifiedLayout)}}
	}
	if err := s.credList.SetItems(items); err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
	}
}

// modifiedLayout is the time a credential was stored.
const modifiedLayout = "2006-01-02 15:04"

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

// selectedCredential is the credential under the cursor.
func (m *Model) selectedCredential() (control.CredentialInfo, bool) {
	id, ok := m.set.credList.Selected()
	c, found := m.set.credData[id]
	return c, ok && found
}

func (m *Model) selectedChannel() (control.NotifyChannelInfo, bool) {
	id, ok := m.set.notifyList.Selected()
	c, found := m.set.notifyData[id]
	return c, ok && found
}
