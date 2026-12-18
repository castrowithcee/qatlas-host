package station

import (
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// SetGroup puts the hosts of a into a group of this station, or out of any group. A group changes nothing on a host and
// decides nothing, so it works with the purpose area off.
func (s *Station) SetGroup(a control.GroupSetArgs) error {
	return s.changeGroups(func(st *pairings.Store) error { return st.SetGroup(a.Group, a.Hosts, stationquery.Name) })
}

// RenameGroup renames a group of this station.
func (s *Station) RenameGroup(a control.GroupRenameArgs) error {
	return s.changeGroups(func(st *pairings.Store) error { return st.RenameGroup(a.From, a.To) })
}

// changeGroups runs change under the lock of the keys, since the swap writes the same list.
func (s *Station) changeGroups(change func(*pairings.Store) error) error {
	s.Hosts.KeyMu.Lock()
	defer s.Hosts.KeyMu.Unlock()
	err := change(pairings.Open(s.Hosts.Files))
	switch {
	case err == nil:
		return nil
	case errors.Is(err, pairings.ErrGroupName):
		return control.NewError(control.CodeGroupInvalid, err.Error())
	case errors.Is(err, pairings.ErrNoGroup):
		return control.NewError(control.CodeNoSuchGroup, err.Error())
	case errors.Is(err, pairings.ErrGroupTaken):
		return control.NewError(control.CodeGroupTaken, err.Error())
	case errors.Is(err, pairings.ErrUnknownHost):
		return control.NewError(control.CodeNotCoupled, err.Error())
	}
	return s.Internal("the groups cannot be changed", err)
}
