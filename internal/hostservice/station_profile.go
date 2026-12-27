package hostservice

import (
	"context"
	"encoding/json"
	"fmt"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// stationProposeProfile stores the profile the control station of c proposes. It assigns and changes nothing.
func (s *server) stationProposeProfile(c *call) (any, error) {
	if len(c.args) > control.ProposalMaxBytes {
		return nil, control.NewError(control.CodeTooLarge, "a proposal may hold at most 64 KiB")
	}
	var a control.StationProfileArgs
	// Invalid UTF-8 is refused before decoding replaces it.
	if !utf8.Valid(c.args) || control.DecodeStrict(c.args, &a) != nil {
		return nil, badRequest()
	}
	content, err := json.Marshal(control.ProposalStationProfile{Layer: a.Layer, Profile: a.Profile})
	if err != nil {
		return nil, fmt.Errorf("encode the proposal: %w", err)
	}
	p, err := s.proposals.SubmitAs(control.WithPeer(context.Background(), c.uid), c.submitter(),
		control.ProposalSubmitArgs{Kind: control.ProposalKindStationProfile, Content: content, Reason: a.Reason})
	if err != nil {
		return nil, err
	}
	return stationProposal(p)
}

// fromStationOnly reports whether only a control station submits a proposal of kind.
func fromStationOnly(kind string) bool {
	return kind == control.ProposalKindStationDevice || kind == control.ProposalKindStationProfile
}

// normalizeStationProposal checks a proposal of a kind of fromStationOnly that the control station by submits.
func normalizeStationProposal(check hostproposal.Checker, kind, by string, content json.RawMessage) (any, *control.Error) {
	if kind == control.ProposalKindStationDevice {
		return normalizeDeviceProposal(check, by, content)
	}
	return normalizeProfileProposal(by, content)
}

// normalizeProfileProposal checks a proposal of ProposalKindStationProfile, which only the control station by submits.
// No refusal repeats anything of the profile.
func normalizeProfileProposal(by string, content json.RawMessage) (any, *control.Error) {
	if by == "" {
		return nil, proposals.Invalid("a proposal of the kind %s comes from a control station, not from a user of the host", control.ProposalKindStationProfile)
	}
	var c control.ProposalStationProfile
	if err := proposals.DecodeStrict(content, &c); err != nil {
		return nil, proposals.Invalid("the content of the %s proposal is not valid", control.ProposalKindStationProfile)
	}
	if c.Order != "" && !orderNumberForm.MatchString(c.Order) {
		return nil, proposals.Invalid("the content of the %s proposal is not valid", control.ProposalKindStationProfile)
	}
	layer, err := profile.ParseLayer(c.Layer)
	if err != nil {
		return nil, proposals.Invalid("the layer of a profile is one of base, role and deviation")
	}
	if err := profile.CheckForeign(layer, c.Profile); err != nil {
		return nil, proposals.Invalid("%s", err.Error())
	}
	return c, nil
}

// profileProposal puts the profile of the proposal o in the place of a change.
func profileProposal(p control.StationProposal, o proposals.Owned) (control.StationProposal, error) {
	var c control.ProposalStationProfile
	if err := json.Unmarshal(o.Content, &c); err != nil {
		return p, fmt.Errorf("read the profile of the proposal %s: %w", p.ID, err)
	}
	p.Action, p.Args = hostproposal.ProfileAction, []string{c.Layer}
	p.Profile = &control.StationProfile{Layer: c.Layer, Rest: c.Order != "", Result: o.Outcome}
	return p, nil
}
