package station

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// ProposeProfile asks each host of a whether it takes the profile and which way it goes there. With a.Confirm it sends it
// once to every one that does: as an order to those named in a.Direct, else as a proposal. A host that is not reached or takes none is named with the reason and holds up no other. The caller has checked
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
	}
	h.Way, h.KeyFingerprint = control.ProfileWayProposal, p.KeyFingerprint
	if !a.Confirm {
		if s.permitsProfile(p) {
			h.Way = control.ProfileWayDirect
		}
		return h
	}
	if slices.Contains(a.Direct, h.Name) {
		return s.assignAt(p, h, a)
	}
	return s.proposeAt(p, h, a)
}

// permitsProfile says the host of p assigns a profile from an order right now. A host that does not say permits nothing.
func (s *Station) permitsProfile(p pairings.Pairing) bool {
	res, err := s.Hosts.Permissions(p)
	return err == nil && slices.ContainsFunc(res.Groups, func(g control.StationPermission) bool {
		return slices.Contains(g.Actions, control.ActionStationProfile)
	})
}

// assignAt sends the order for the profile once. A host that says it runs nothing gets the proposal instead; nothing is
// sent again where the order may run.
func (s *Station) assignAt(p pairings.Pairing, h control.ProfileHost, a control.ProfileProposeArgs) control.ProfileHost {
	var raw [16]byte
	_, _ = rand.Read(raw[:]) // never fails
	number := hex.EncodeToString(raw[:])
	res, err := s.Hosts.SendProfileOrder(p, number, a.Layer, a.Profile)
	if err == nil {
		h.Way, h.Number = control.ProfileWayDirect, number
		return h.Ordered(res)
	}
	var ce *control.Error
	if !errors.As(err, &ce) {
		ce = control.NewError(control.CodeOrderUnclear, "no valid answer came back, so it may run")
	}
	switch ce.Code {
	case control.CodeOrderNotPermitted, control.CodeOrderNeedsApproval, control.CodeOrderUnavailable, control.CodeCoupledUnsupported:
		h = s.proposeAt(p, h, a)
		if h.State == control.ProfileHostSubmitted {
			h.Message = "nothing ran directly: " + ce.Message
		}
		return h
	}
	h.Way, h.Code, h.Message = control.ProfileWayDirect, ce.Code, ce.Message
	if _, order := control.ErrOrder(ce.Code); !order {
		h = failedProfile(h, ce)
		if h.State == control.ProfileHostUnclear {
			h.Number = number
		}
		return h
	}
	switch ce.Code {
	case control.CodeOrderUnclear, control.CodeOrderUsed:
		h.State, h.Number = control.ProfileHostUnclear, number
	default:
		h.State = control.ProfileHostRefused
	}
	return h
}

// proposeAt sends the proposal of the profile once.
func (s *Station) proposeAt(p pairings.Pairing, h control.ProfileHost, a control.ProfileProposeArgs) control.ProfileHost {
	h.Way = control.ProfileWayProposal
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
