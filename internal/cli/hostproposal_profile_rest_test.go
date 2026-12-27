package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// restFixture is a host whose layer role the order of the station office assigned: updates could run at once, SSH and the
// firewall wait.
func restFixture(t *testing.T) *offerFixture {
	t.Helper()
	f := startOffer(t)
	f.shown = profileProposalOf(t, control.ProposalStationProfile{Layer: "role", Profile: offeredText, Order: "0123456789abcdef0123456789abcdef"})
	f.steps["updates"] = []profile.Step{{Action: hostchange.ActionUpdatesAutoSetup}}
	d := demoStep(hostchange.ActionUpdatesAutoSetup, 0)
	d.Plan = func([]string, []byte) (hostchange.Plan, error) {
		return hostchange.Plan{Sentence: "Invented.", Commands: []hostchange.Command{{Argv: []string{"demo-set", "step", "direct"}}}, NotReversible: "a demo"}, nil
	}
	if err := changeEnv.registry().Register(d); err != nil {
		t.Fatal(err)
	}
	f.assign(t, profile.LayerRole, offeredText)
	if err := os.WriteFile(filepath.Join(f.dir, profile.LayerRole.OriginFile()), profile.Origin{Station: "office"}.Encode(), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestTheRestOfAProfileRunsOnlyWhatNeedsAnApprovalAndAssignsNothing(t *testing.T) {
	f := restFixture(t)
	p, errOut := f.preview(t)
	if order := actionsOf(p); order != "ssh.harden,firewall.close,ssh.port,firewall.enable" {
		t.Fatalf("order %s", order)
	}
	if strings.Contains(errOut, "Assign the profile,") || !strings.Contains(errOut, "Nothing is assigned again.") || !strings.Contains(errOut, "The assigned profile") {
		t.Fatalf("preview:\n%s", errOut)
	}
	code, out, errOut := f.apply(t, "--expect-effect", p.Effect, "--without", "1", "--confirm", "--output", "json")
	if code != 0 || f.ran() != "firewall.close,ssh.port" {
		t.Fatalf("code %d, ran %q, err %q", code, f.ran(), errOut)
	}
	if got := offerResults(t, out); got != "ssh.harden left-out,firewall.close applied,ssh.port applied,firewall.enable waits" {
		t.Fatalf("results %s", got)
	}
	f.outcome(t, 2, 3)
	j, err := changeEnv.openJournal()
	if err != nil {
		t.Fatal(err)
	}
	if entries, _ := j.List(); len(entries) != 2 {
		t.Fatalf("journal %+v", entries)
	}
}

func TestTheRestOfAProfileIsRefusedOnceTheLayerOrTheStationChanged(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(t *testing.T, f *offerFixture)
		want   string
	}{
		"another profile": {func(t *testing.T, f *offerFixture) { f.assign(t, profile.LayerRole, "format: 1\n") }, "out of date"},
		"another origin": {func(t *testing.T, f *offerFixture) {
			if err := os.Remove(filepath.Join(f.dir, profile.LayerRole.OriginFile())); err != nil {
				t.Fatal(err)
			}
		}, "out of date"},
		"a removed station": {func(*testing.T, *offerFixture) {
			proposingStation = func(string) error { return hostchange.Refusef("the control station office is not coupled any more") }
		}, "not coupled"},
	} {
		t.Run(name, func(t *testing.T) {
			f := restFixture(t)
			p, _ := f.preview(t)
			tc.change(t, f)
			code, _, errOut := f.apply(t, "--expect-effect", p.Effect, "--confirm")
			if code == 0 || !strings.Contains(errOut, tc.want) || len(f.w.calls) != 0 || len(f.reports) != 0 {
				t.Fatalf("code %d, ran %v, err %q", code, f.w.calls, errOut)
			}
		})
	}
}

func TestARestProposalSaysWhatItIs(t *testing.T) {
	f := restFixture(t)
	fields := stationProfileFields(f.shown)
	raw, _ := json.Marshal(fields)
	if !strings.Contains(string(raw), "left waiting") {
		t.Fatalf("fields %s", raw)
	}
}
