package hostservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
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
	layer, err := profile.ParseLayer(c.Layer)
	if err != nil {
		return nil, proposals.Invalid("the layer of a profile is one of base, role and deviation")
	}
	if err := checkProfileText(layer, c.Profile); err != nil {
		return nil, proposals.Invalid("%s", err.Error())
	}
	return c, nil
}

// checkProfileText checks text as profile.assign does, and that this host has every recipe it names.
func checkProfileText(layer profile.Layer, text string) error {
	hidden := func(r rune) bool { return !unicode.IsGraphic(r) && !strings.ContainsRune("\n\r\t", r) }
	if !utf8.ValidString(text) || strings.ContainsFunc(text, hidden) {
		return errors.New("the profile holds a control character or is no UTF-8 text")
	}
	data := []byte(text)
	report, err := profile.Check(data, profile.Options{})
	switch {
	case err != nil && report.Format != 0:
		return fmt.Errorf("this host reads the profile format versions 1 to %d; the profile has another one", profile.FormatVersion)
	case err != nil:
		return err
	}
	if !report.Fits() {
		return invalidEntries(report)
	}
	if err := profile.Validate(layer, data); err != nil {
		return errors.New("the profile does not fit the format")
	}
	if known, err := profile.Check(data, profile.Options{KnownRecipes: true}); err != nil || !known.Fits() {
		return errors.New("the profile names a recipe that this host does not have")
	}
	return nil
}

// invalidEntries names the building blocks that do not fit. Their messages and the names of unknown entries can carry
// text of the profile, so neither is passed on.
func invalidEntries(report profile.Report) error {
	var bad []string
	for _, e := range report.Entries {
		if e.Status != profile.StatusInvalid {
			continue
		}
		if strings.Contains(e.Message, "a password is only allowed") {
			return errors.New("the profile holds a password, which a proposal never carries")
		}
		if slices.Contains(profile.BlockNames(), e.Name) {
			bad = append(bad, e.Name)
		} else {
			bad = append(bad, "an unknown entry")
		}
	}
	return fmt.Errorf("the profile does not fit the format in: %s", strings.Join(slices.Compact(bad), ", "))
}

// profileProposal puts the profile of the proposal o in the place of a change.
func profileProposal(p control.StationProposal, o proposals.Owned) (control.StationProposal, error) {
	var c control.ProposalStationProfile
	if err := json.Unmarshal(o.Content, &c); err != nil {
		return p, fmt.Errorf("read the profile of the proposal %s: %w", p.ID, err)
	}
	p.Action, p.Args = hostproposal.ProfileAction, []string{c.Layer}
	p.Profile = &control.StationProfile{Layer: c.Layer, Result: o.Outcome}
	return p, nil
}
