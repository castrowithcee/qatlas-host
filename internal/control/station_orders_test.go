package control

import "testing"

// A host may claim anything about the run of a profile.
func TestTheNumbersOfAProfileRunAreBounded(t *testing.T) {
	for run, want := range map[StationProfileRun]bool{
		{}: true, {Aligned: 2, Waiting: 1, Open: ProfileOutcomeMax}: true,
		{Aligned: -1}: false, {Waiting: ProfileOutcomeMax + 1}: false, {Open: -1}: false,
	} {
		if got := (StationOrderResult{Profile: &run}).Bounded().Profile; (got != nil) != want {
			t.Errorf("%+v: %+v", run, got)
		}
	}
}

func TestAnOrderForAProfileNamesTheChecksumOfItsText(t *testing.T) {
	const sum = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got := StationProfileOrderArgs("role", "abc"); len(got) != 2 || got[0] != "role" || got[1] != sum {
		t.Errorf("%q", got)
	}
}

func TestTheProposalOfARunIsBounded(t *testing.T) {
	for id, want := range map[string]string{"h-0123456789abcdef": "h-0123456789abcdef", "h-01\x1b[2J": "", "p-0123456789abcdef": ""} {
		got := StationOrderResult{Profile: &StationProfileRun{Waiting: 1, Proposal: id}}.Bounded()
		if got.Profile == nil || got.Profile.Proposal != want || got.Profile.Waiting != 1 {
			t.Errorf("%q: %+v", id, got.Profile)
		}
	}
}
