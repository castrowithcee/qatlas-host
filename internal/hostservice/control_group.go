package hostservice

import (
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// controlGroupSet puts the hosts into a group of this station, or out of any group. A group changes nothing on a host
// and decides nothing, so it works with the purpose area off.
func (s *server) controlGroupSet(c *call) (any, error) {
	var a control.GroupSetArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	if len(a.Hosts) == 0 {
		return nil, badRequest()
	}
	return struct{}{}, s.changeGroups(func(st *pairings.Store) error { return st.SetGroup(a.Group, a.Hosts, stationquery.Name) })
}

// controlGroupRename renames a group of this station.
func (s *server) controlGroupRename(c *call) (any, error) {
	var a control.GroupRenameArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return struct{}{}, s.changeGroups(func(st *pairings.Store) error { return st.RenameGroup(a.From, a.To) })
}

// changeGroups runs change under the lock of the keys, since the swap writes the same file.
func (s *server) changeGroups(change func(*pairings.Store) error) error {
	s.keyMu.Lock()
	defer s.keyMu.Unlock()
	store, err := pairings.Open(s.stateDir)
	if err != nil {
		return s.redeemInternal("the list of pairings cannot be used", err)
	}
	err = change(store)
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
	return s.redeemInternal("the groups cannot be changed", err)
}
