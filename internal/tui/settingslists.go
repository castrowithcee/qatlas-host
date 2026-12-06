package tui

import (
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

// selectedCredential is the credential under the cursor.
func (m *Model) selectedCredential() (control.CredentialInfo, bool) {
	id, ok := m.set.credList.Selected()
	c, found := m.set.credData[id]
	return c, ok && found
}
