package hostservice

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

const offeredProfile = "format: 1\nupdates:\n  automatic: true\n"

func (p proposing) profile(id string, args any) (control.StationProposal, error) {
	var out control.StationProposal
	err := ask(context.Background(), p.endpoint, id, control.StationProfileCommand, args, &out)
	return out, err
}

func codeOfError(err error) string {
	var ce *control.Error
	if errors.As(err, &ce) {
		return ce.Code
	}
	return ""
}

func TestAStationProposesAProfileAndReadsItsOutcome(t *testing.T) {
	p := startProposing(t, "laptop")
	got, err := p.profile("laptop", control.StationProfileArgs{Layer: "role", Profile: offeredProfile, Reason: "web hosts"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Action != "profile.receive" || len(got.Args) != 1 || got.Profile == nil || got.Profile.Layer != "role" || got.Profile.Result != nil {
		t.Fatalf("proposal = %+v", got)
	}
	list := func() control.StationProposalsResult {
		var res control.StationProposalsResult
		if err := ask(context.Background(), p.endpoint, "laptop", control.StationProposalsCommand, nil, &res); err != nil {
			t.Fatal(err)
		}
		return res
	}
	if res := list(); res.ProfileFormat != 1 || len(res.Proposals) != 1 {
		t.Fatalf("list = %+v", res)
	}

	var shown control.ProposalShowResult
	root := func(name string, args, out any) error {
		return p.as(0, func() error { return p.do(name, args, out) })
	}
	if err := root(control.ProposalShowCommand, control.ProposalIDArgs{ID: got.ID}, &shown); err != nil {
		t.Fatal(err)
	}
	if err := root(control.ProposalApproveCommand, control.ProposalApproveArgs{ID: got.ID, Fingerprint: shown.Fingerprint}, nil); err != nil {
		t.Fatal(err)
	}
	report := control.ProposalResultArgs{ID: got.ID, Fingerprint: shown.Fingerprint, Applied: true}
	if err := root(control.ProposalResultCommand, report, nil); err != nil {
		t.Fatal(err)
	}
	// Approved, and no run has told its numbers.
	if o := list().Proposals[0]; o.State != control.ProposalApplied || o.Profile.Result != nil {
		t.Fatalf("after the approval: %+v", o)
	}

	p.reportOutcome(t, report, list)
}

// reportOutcome sends the numbers of the run of the approved proposal of report: only root, plausible ones, once.
func (p proposing) reportOutcome(t *testing.T, report control.ProposalResultArgs, list func() control.StationProposalsResult) {
	t.Helper()
	root := func(name string, args, out any) error {
		return p.as(0, func() error { return p.do(name, args, out) })
	}
	report.Profile = &control.ProposalProfileOutcome{Aligned: -1}
	if err := root(control.ProposalResultCommand, report, nil); codeOfError(err) != control.CodeInvalid {
		t.Fatalf("negative numbers: %v", err)
	}
	report.Profile = &control.ProposalProfileOutcome{Aligned: 3, Open: 1}
	if err := p.as(proposeUID, func() error { return p.do(control.ProposalResultCommand, report, nil) }); err == nil {
		t.Fatal("the account of the stations reported an outcome")
	}
	if err := root(control.ProposalResultCommand, report, nil); err != nil {
		t.Fatal(err)
	}
	if o := list().Proposals[0]; o.Profile.Result == nil || *o.Profile.Result != *report.Profile {
		t.Fatalf("outcome: %+v", o.Profile)
	}
	if err := root(control.ProposalResultCommand, report, nil); codeOfError(err) != control.CodeInvalid {
		t.Fatalf("a second report of numbers: %v", err)
	}
}

func TestAProposedProfileIsCheckedOnSubmission(t *testing.T) {
	p := startProposing(t, "laptop")
	const marker = "zz-marker"
	for name, tc := range map[string]struct {
		args any
		want string
	}{
		"too large":         {control.StationProfileArgs{Layer: "role", Profile: "format: 1\n#" + strings.Repeat("x", control.ProposalMaxBytes)}, ""},
		"no layer":          {control.StationProfileArgs{Layer: marker, Profile: offeredProfile}, "layer"},
		"not YAML":          {control.StationProfileArgs{Layer: "role", Profile: marker + ": ["}, "not valid YAML"},
		"unknown entry":     {control.StationProfileArgs{Layer: "role", Profile: "format: 1\n" + marker + ": true\n"}, "unknown entry"},
		"password":          {control.StationProfileArgs{Layer: "base", Profile: "format: 1\nadmin:\n  user: demo\n  password: " + marker + "\n"}, "password"},
		"newer format":      {control.StationProfileArgs{Layer: "role", Profile: "format: 9\n"}, "versions 1 to 1"},
		"unknown recipe":    {control.StationProfileArgs{Layer: "role", Profile: "format: 1\nrecipes: [" + marker + "]\n"}, "recipe"},
		"control character": {control.StationProfileArgs{Layer: "role", Profile: offeredProfile + "#\x1b[2J\n"}, "control character"},
		"unknown field":     {map[string]any{"layer": "role", "profile": offeredProfile, "password": marker}, ""},
	} {
		_, err := p.profile("laptop", tc.args)
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), marker) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A user of the host, and so an agent on it, has no way to the kind.
	err := p.as(0, func() error {
		content := []byte(`{"layer":"role","profile":"format: 1\n"}`)
		return p.do(control.ProposalSubmitCommand, control.ProposalSubmitArgs{Kind: control.ProposalKindStationProfile, Content: content}, nil)
	})
	if codeOfError(err) != control.CodeInvalid {
		t.Errorf("a user of the host: %v", err)
	}
}

func TestTheApprovalOfAProfileNeedsTheCouplingThatProposedIt(t *testing.T) {
	h := startDevices(t, "", office(t, ""))
	sent, err := h.profile("office", control.StationProfileArgs{Layer: "role", Profile: offeredProfile})
	if err != nil {
		t.Fatal(err)
	}
	shown := h.shown(t, sent.ID)
	// Another station gets the id of the removed one, which ends what the first one proposed.
	h.write(t, h.proposeFile, stationkeys.Invitation{ID: "office", Expires: time.Now().Add(100 * 365 * 24 * time.Hour), Key: newBlob(t), Role: "propose"}.Line()+"\n")
	_ = ask(context.Background(), h.endpoint, "office", control.StationPairCommand, control.StationPairArgs{Key: newBlob(t)}, nil)
	h.write(t, h.proposeFile, office(t, ""))
	wantCode(t, h.approve(shown), control.CodeInvalid)
	if got := h.shown(t, sent.ID); got.State != control.ProposalOpen {
		t.Fatalf("state %s", got.State)
	}
}
