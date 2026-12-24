package profileoffer

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

func demoHost(t *testing.T) Host {
	t.Helper()
	reg := hostchange.NewRegistry()
	if err := hostchange.RegisterProfileActions(reg, hostchange.ProfileHost{}); err != nil {
		t.Fatal(err)
	}
	for id, after := range map[string]time.Duration{"demo.enable": time.Minute, "demo.open": 0, "demo.broken": 0} {
		if err := reg.Register(hostchange.Definition{ID: id, Plan: func([]string, []byte) (hostchange.Plan, error) {
			if id == "demo.broken" {
				return hostchange.Plan{}, hostchange.Argf("no plan")
			}
			return hostchange.Plan{Sentence: id, NotReversible: "a demo", RevertAfter: after}, nil
		}}); err != nil {
			t.Fatal(err)
		}
	}
	return Host{Dir: t.TempDir(), Registry: reg, Env: profile.Env{Root: true,
		Firewall: func(context.Context, profile.SSHWant) (profile.FirewallPlanner, error) {
			return func([]profile.FirewallPort) profile.FirewallNeed {
				return profile.FirewallNeed{Differences: []string{profile.FirewallOff}, Notes: []string{profile.FirewallScoped + "22/tcp"},
					Steps: []profile.Step{{Action: "demo.enable"}, {Action: "demo.broken"}, {Action: "demo.open"}, {Action: "demo.enable"}}}
			}, nil
		}}}
}

var demoOffer = Offer{Proposal: "h-0001", Fingerprint: "fp", Station: "office", Layer: profile.LayerRole, Profile: "format: 1\nfirewall: {ports: []}\n"}

func TestLookOrdersTheChangesAndNamesWhatStays(t *testing.T) {
	h := demoHost(t)
	p, err := Look(t.Context(), h, demoOffer)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Changes) != 3 || p.Changes[0].Action != "demo.open" || p.Changes[1].RevertAfter == "" || p.Changes[2].Number != 3 || p.Replaces != nil {
		t.Fatalf("changes %+v", p.Changes)
	}
	// A note is no difference; a step without a plan is one that stays.
	if len(p.Open) != 1 || p.Open[0].Message != "the change demo.broken cannot be planned: no plan" {
		t.Fatalf("open %+v", p.Open)
	}
	for _, c := range []struct {
		without []int
		want    []State
	}{{nil, []State{Runs, Runs, Waits}}, {[]int{2}, []State{Runs, LeftOut, Runs}}, {[]int{1, 3}, []State{LeftOut, Runs, LeftOut}}} {
		if got, err := p.States(c.without); err != nil || !slices.Equal(got, c.want) {
			t.Errorf("without %v: %v, %v", c.without, got, err)
		}
	}
	for _, n := range []int{0, -1, 4} {
		if _, err := p.States([]int{n}); err == nil {
			t.Errorf("change %d is known", n)
		}
	}
}

func TestTheEffectIsBoundToTheProposalAndTheProfilesOfAllLayers(t *testing.T) {
	h := demoHost(t)
	effect := func(o Offer) string {
		p, err := Look(t.Context(), h, o)
		if err != nil {
			t.Fatal(err)
		}
		return p.Effect
	}
	first := effect(demoOffer)
	if effect(demoOffer) != first {
		t.Fatal("the same state has two effects")
	}
	other := demoOffer
	other.Fingerprint = "fp-two"
	if effect(other) == first {
		t.Error("another proposal has the same effect")
	}
	seen := []string{first}
	for _, l := range profile.Layers {
		if err := os.WriteFile(filepath.Join(h.Dir, l.File()), []byte("format: 1\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if now := effect(demoOffer); slices.Contains(seen, now) {
			t.Errorf("a profile of the layer %s does not change the effect", l)
		} else {
			seen = append(seen, now)
		}
	}
	if err := os.WriteFile(filepath.Join(h.Dir, profile.LayerRole.OriginFile()), profile.Origin{Station: "desk"}.Encode(), 0o600); err != nil {
		t.Fatal(err)
	}
	if p, err := Look(t.Context(), h, demoOffer); err != nil || p.Replaces == nil || p.Replaces.Station != "desk" || slices.Contains(seen, p.Effect) {
		t.Errorf("replaces %+v, %v", p.Replaces, err)
	}
}

func TestAnOfferWithAControlCharacterIsRefused(t *testing.T) {
	o := demoOffer
	o.Profile += "# \x1b[2J\n"
	if _, err := Look(t.Context(), demoHost(t), o); err == nil {
		t.Fatal("not refused")
	}
}

func TestAPreviewReadFromJSONSaysTheSame(t *testing.T) {
	p, err := Look(t.Context(), demoHost(t), demoOffer)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var got Preview
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	again, _ := json.Marshal(got)
	if states, err := got.States(nil); err != nil || string(again) != string(data) || !slices.Equal(states, []State{Runs, Runs, Waits}) {
		t.Fatalf("%s\n%s\n%v", data, again, err)
	}
}
