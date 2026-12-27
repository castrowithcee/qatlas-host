package stationquery

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func profileJSON(state, layer string) string {
	return strings.TrimSuffix(proposalJSON(state, "profile.receive", `["`+layer+`"]`), "}") + `,"profile":{"layer":"` + layer + `"}}`
}

func TestAProfileIsSentOnceAndOnlyAnOpenProposalForItsLayerCounts(t *testing.T) {
	args := control.StationProfileArgs{Layer: "role", Profile: "format: 1\n", Reason: "web hosts"}
	for name, tc := range map[string]struct {
		answer string
		reason Reason
	}{
		"kept":            {okAnswer(profileJSON("open", "role")), ""},
		"another layer":   {okAnswer(profileJSON("open", "base")), ReasonUnclear},
		"no profile":      {okAnswer(proposalJSON("open", "profile.receive", `["role"]`)), ReasonUnclear},
		"another state":   {okAnswer(profileJSON("applied", "role")), ReasonUnclear},
		"nonsense":        {"hello\n", ReasonUnclear},
		"earlier release": {refusal(control.CodeNotAllowed, "x"), ReasonUnsupported},
		"refused":         {refusal(control.CodeInvalid, "a recipe it does not have"), ReasonRefused},
	} {
		t.Run(name, func(t *testing.T) {
			keys := newKeys(t)
			host, p := proposeFixture(t, []byte(tc.answer), keys.Current)
			got, err := ProposeProfile(context.Background(), p, keys, args)
			if tc.reason != "" {
				wantReason(t, err, tc.reason)
			} else if err != nil || got.ID != testID {
				t.Fatalf("propose = %+v, %v", got, err)
			}
			if line := <-host.Lines; line != `{"v":1,"question":"station.propose-profile","args":{"layer":"role","profile":"format: 1\n","reason":"web hosts"}}` || lines(host) != 0 {
				t.Fatalf("sent %q and %d more", line, lines(host))
			}
		})
	}
}

func TestTheListTellsTheProfileFormatOfTheHost(t *testing.T) {
	for claimed, want := range map[string]int{`,"profile_format":2`: 2, "": 0, `,"profile_format":-1`: 0, `,"profile_format":1000000`: 0} {
		keys := newKeys(t)
		_, p := proposeFixture(t, []byte(okAnswer(`{"proposals":[]`+claimed+`}`)), keys.Current)
		if got, err := Proposals(context.Background(), p, keys); err != nil || got.ProfileFormat != want {
			t.Errorf("%q: %+v, %v", claimed, got, err)
		}
	}
}
