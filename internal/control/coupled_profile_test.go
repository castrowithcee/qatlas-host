package control

import (
	"errors"
	"strings"
	"testing"
)

func TestTheOutcomeOfAProfileFollowsStateAndNumbers(t *testing.T) {
	numbers := func(aligned, open int) *StationProfile {
		return &StationProfile{Layer: "role", Result: &ProposalProfileOutcome{Aligned: aligned, Open: open}}
	}
	for name, tc := range map[string]struct {
		state   string
		profile *StationProfile
		outcome string
		open    int
	}{
		"another kind":  {ProposalApplied, nil, "", 0},
		"open":          {ProposalOpen, &StationProfile{Layer: "role"}, "", 0},
		"rejected":      {ProposalRejected, numbers(1, 1), "", 0},
		"approving":     {ProposalApproving, &StationProfile{Layer: "role"}, ProfileOutcomeNone, 0},
		"no result":     {ProposalApplied, &StationProfile{Layer: "role"}, ProfileOutcomeNone, 0},
		"aligned":       {ProposalApplied, numbers(3, 0), ProfileOutcomeAligned, 0},
		"nothing to do": {ProposalApplied, numbers(0, 0), ProfileOutcomeAligned, 0},
		"partly":        {ProposalApplied, numbers(3, 2), ProfileOutcomePartly, 2},
	} {
		if outcome, open := ProfileOutcome(tc.state, tc.profile); outcome != tc.outcome || open != tc.open {
			t.Errorf("%s: %q, %d", name, outcome, open)
		}
	}
}

func TestAProfileNamesItsHostsAndFitsIntoOneRequest(t *testing.T) {
	group := ""
	for name, tc := range map[string]struct {
		args ProfileProposeArgs
		code string
	}{
		"hosts":           {ProfileProposeArgs{Hosts: []string{"a"}}, ""},
		"without a group": {ProfileProposeArgs{Group: &group}, ""},
		"neither":         {ProfileProposeArgs{}, CodeInvalid},
		"both":            {ProfileProposeArgs{Hosts: []string{"a"}, Group: &group}, CodeInvalid},
		"long reason":     {ProfileProposeArgs{Hosts: []string{"a"}, Reason: strings.Repeat("x", ProposalMaxReasonChars+1)}, CodeInvalid},
		// A line end takes two bytes in JSON.
		"escaped": {ProfileProposeArgs{Hosts: []string{"a"}, Profile: strings.Repeat("\n", ProfileProposeMaxBytes/2)}, CodeTooLarge},
	} {
		var ce *Error
		err := tc.args.Check()
		if tc.code == "" && err != nil || tc.code != "" && (!errors.As(err, &ce) || ce.Code != tc.code) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
