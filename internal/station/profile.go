package station

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// ProposeProfile asks each host of a whether it takes the profile and, with a.Confirm, proposes it once to every one that
// does. A host that is not reached or takes none is named with the reason and holds up no other. The caller has checked
// the profile and read its format version, since a station builds without the format.
func (s *Station) ProposeProfile(a control.ProfileProposeArgs, format int) (control.ProfileProposeResult, error) {
	var none control.ProfileProposeResult
	if err := a.Check(); err != nil {
		return none, err
	}
	list, err := s.profileHosts(a)
	if err != nil {
		return none, err
	}
	res := control.ProfileProposeResult{Format: format, Hosts: make([]control.ProfileHost, len(list))}
	atOnce(list, func(i int, p pairings.Pairing) { res.Hosts[i] = s.profileAt(p, a, format) })
	return res, nil
}

// profileHosts returns the pairings a names, each once. A name that is not coupled refuses them all.
func (s *Station) profileHosts(a control.ProfileProposeArgs) ([]pairings.Pairing, error) {
	list, err := s.Hosts.Pairings()
	if err != nil {
		return nil, err
	}
	if a.Group != nil {
		return inGroup(list, *a.Group)
	}
	for _, name := range a.Hosts {
		if !slices.ContainsFunc(list, func(p pairings.Pairing) bool { return stationquery.Name(p) == name }) {
			return nil, control.NewError(control.CodeNotCoupled, "this control station is not coupled to a host named "+strconv.Quote(name)+". Nothing was sent")
		}
	}
	return slices.DeleteFunc(list, func(p pairings.Pairing) bool { return !slices.Contains(a.Hosts, stationquery.Name(p)) }), nil
}

// profileAt asks the host of p whether it takes the profile of a and sends it when a is confirmed. The host learns the
// layer, the text and the reason.
func (s *Station) profileAt(p pairings.Pairing, a control.ProfileProposeArgs, format int) control.ProfileHost {
	h := control.ProfileHost{Name: stationquery.Name(p), Group: p.Group, State: control.ProfileHostReady}
	if p.Role != control.StationRolePropose {
		h.State, h.Code, h.Message = control.ProfileHostReadOnly, control.CodeCoupledReadOnly, "it gave this control station the role read, which may not send proposals"
		return h
	}
	list, err := s.Hosts.Proposals(p)
	switch {
	case err != nil:
		return failedProfile(h, err)
	case list.ProfileFormat == 0:
		return tooOldForProfiles(h)
	case format > list.ProfileFormat:
		h.State, h.HostFormat = control.ProfileHostFormat, list.ProfileFormat
		h.Message = fmt.Sprintf("the profile has the format version %d, and its release reads versions up to %d", format, list.ProfileFormat)
		return h
	case !a.Confirm:
		return h
	}
	sent, err := s.Hosts.ProposeProfile(p, control.StationProfileArgs{Layer: a.Layer, Profile: a.Profile, Reason: a.Reason})
	if err != nil {
		return failedProfile(h, err)
	}
	h.State, h.ID = control.ProfileHostSubmitted, sent.ID
	return h
}

// failedProfile is h with what err says about the question or the proposal.
func failedProfile(h control.ProfileHost, err error) control.ProfileHost {
	var ce *control.Error
	if !errors.As(err, &ce) {
		ce = control.NewError(control.CodeInternal, "the profile could not be sent")
	}
	h.State, h.Code, h.Message = control.ProfileHostNotReached, ce.Code, ce.Message
	switch ce.Code {
	case control.CodeCoupledUnsupported:
		return tooOldForProfiles(h)
	case control.CodeCoupledRefused:
		h.State = control.ProfileHostRefused
	case control.CodeCoupledUnclear:
		h.State = control.ProfileHostUnclear
	}
	return h
}

func tooOldForProfiles(h control.ProfileHost) control.ProfileHost {
	h.State, h.Code, h.NeedsVersion = control.ProfileHostTooOld, control.CodeCoupledUnsupported, control.StationProfileSince
	h.Message = "it runs an earlier release and needs qhost " + h.NeedsVersion + " or newer to take a profile"
	return h
}
