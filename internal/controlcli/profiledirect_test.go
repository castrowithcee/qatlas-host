package controlcli

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// waysFake answers the look with way for one host and the send with sent for it.
type waysFake struct {
	fakeBackend
	way  string
	sent control.ProfileHost
}

func (f waysFake) Run(ctx context.Context, d time.Duration, command string, args, result any) error {
	a, ok := args.(control.ProfileProposeArgs)
	if ok {
		h := control.ProfileHost{Name: "web.example.org", State: control.ProfileHostReady, Way: f.way, KeyFingerprint: "SHA256:invented"}
		if a.Confirm {
			h = f.sent
		}
		f.answers[command] = control.ProfileProposeResult{Format: 1, Hosts: []control.ProfileHost{h}}
	}
	return f.fakeBackend.Run(ctx, d, command, args, result)
}

func assigned(state string, run *control.StationProfileRun) control.ProfileHost {
	return control.ProfileHost{Name: "web.example.org", Way: control.ProfileWayDirect, State: state, Number: "0123456789abcdef0123456789abcdef", Run: run}
}

func TestAProfileIsSaidToBeDirectBeforeItIsConfirmedAndFollowed(t *testing.T) {
	quicken(t)
	proposed := control.ProfileHost{Name: "web.example.org", Way: control.ProfileWayProposal, State: control.ProfileHostSubmitted, ID: "h-0123456789abcdef"}
	run := &control.StationProfileRun{Aligned: 2, Waiting: 3, Open: 1, Proposal: "h-fedcba9876543210"}
	for name, c := range map[string]struct {
		way    string
		sent   control.ProfileHost
		args   []string
		code   int
		assign bool
		want   []string
	}{
		"look":        {control.ProfileWayDirect, proposed, nil, 2, false, []string{"assigned directly", "Directly means", "not sent"}},
		"direct":      {control.ProfileWayDirect, assigned(control.ProfileHostRunning, nil), []string{"--confirm"}, 0, true, []string{"2 matched directly, 3 waiting", "h-fedcba9876543210"}},
		"failed":      {control.ProfileWayDirect, assigned(control.ProfileHostFailed, nil), []string{"--confirm"}, 1, true, []string{"did not confirm"}},
		"unclear":     {control.ProfileWayDirect, assigned(control.ProfileHostUnclear, nil), []string{"--confirm"}, 1, true, []string{"qhost control order 0123"}},
		"as proposal": {control.ProfileWayDirect, proposed, []string{"--confirm", "--as-proposal"}, 0, false, []string{"--as-proposal asks for one"}},
		"not permitted": {control.ProfileWayProposal, proposed, []string{"--confirm"}, 0, false,
			[]string{"does not permit", "permission add <id> profiles --key SHA256:invented"}},
	} {
		b := waysFake{newFake(false, map[string]any{control.ControlOrderStatusCommand: control.StationOrderResult{
			Number: "0123456789abcdef0123456789abcdef", State: control.StationOrderDone, Profile: run}}), c.way, c.sent}
		code, stdout, stderr := proposeTheProfile(t, b, webProfile, append([]string{"role", "--file", "-", "--host", "web.example.org"}, c.args...)...)
		asked := slices.ContainsFunc(*b.asked, func(l string) bool { return strings.HasPrefix(l, control.ControlProfileAssignCommand+" ") })
		got, _ := sentProfile(t, b.fakeBackend)
		if code != c.code || asked != c.assign || (len(got.Direct) > 0) != c.assign {
			t.Errorf("%s: code %d, asked %q, stderr %q", name, code, *b.asked, stderr)
		}
		for _, w := range c.want {
			if !strings.Contains(stdout+stderr, w) {
				t.Errorf("%s: no %q in %q and %q", name, w, stdout, stderr)
			}
		}
		if name == "direct" || name == "look" {
			t.Logf("%s\n%s\n%s", name, stderr, stdout)
		}
	}
}

func TestAProfileIsNotAssignedWithoutRoot(t *testing.T) {
	f := newFake(false, nil)
	f.allowed = control.NewError(control.CodeNotRoot, "needs root")
	b := waysFake{f, control.ProfileWayDirect, assigned(control.ProfileHostDone, nil)}
	code, _, stderr := proposeTheProfile(t, b, webProfile, "role", "--file", "-", "--host", "web.example.org", "--confirm")
	if got, _ := sentProfile(t, b.fakeBackend); code == 0 || got.Confirm {
		t.Errorf("code %d, sent %+v, %q", code, got, stderr)
	}
}

func TestAnOrderForAProfileIsListedWithItsNumbersAndWithoutItsChecksum(t *testing.T) {
	b := newFake(false, map[string]any{control.ControlOrdersCommand: control.StationOrdersResult{Orders: []control.StationOrder{{
		Number: "0123456789abcdef0123456789abcdef", Action: control.ActionStationProfile, Args: []string{"role", "checksum-marker"},
		State: control.StationOrderDone, Reason: "a text of the host", Profile: &control.StationProfileRun{Aligned: 2, Waiting: 1, Proposal: "not an id"}}}}})
	code, stdout, stderr := runControl(t, b, terminalOf(), "order", "--host", "web.example.org", "--output", "json")
	if code != 0 || !strings.Contains(stdout, `"waiting":1`) || strings.Contains(stdout, "marker") || strings.Contains(stdout, "a text") || strings.Contains(stdout, "not an id") {
		t.Errorf("code %d, %q, %q", code, stdout, stderr)
	}
}
