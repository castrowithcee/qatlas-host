package tui

import (
	tea "charm.land/bubbletea/v2"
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
		m.fail(err.Error())
	}
}

// modifiedLayout is the time a credential was stored.
const modifiedLayout = "2006-01-02 15:04"

// selectedCredential is the credential under the cursor.
func (m *Model) selectedCredential() (control.CredentialInfo, bool) {
	id, ok := m.set.credList.Selected()
	c, found := m.set.credData[id]
	return c, ok && found
}

// settingsTyped gives a key to the list of the page that has the text focus.
func (m *Model) settingsTyped(msg tea.KeyPressMsg) (cmd tea.Cmd, handled bool) {
	if l := m.set.activeList(); l != nil && m.set.form == nil {
		if !searchable(l) && m.keys.Is(msg, actSearch, l.Input()) {
			return nil, false
		}
		_, handled := l.Update(msg)
		return nil, handled
	}
	return nil, false
}

// searchable reports whether the search of a list has something to act on: rows, or a filter that hides them all.
func searchable(l *kittui.List) bool {
	return l.Searching() || l.Query() != "" || len(l.Shown()) > 0
}
