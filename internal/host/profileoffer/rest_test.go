package profileoffer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

func restHost(t *testing.T) Host {
	t.Helper()
	reg := hostchange.NewRegistry()
	for _, id := range []string{hostchange.ActionUpdatesAutoSetup, hostchange.ActionRecipeInstall} {
		if err := reg.Register(hostchange.Definition{ID: id, Plan: func([]string, []byte) (hostchange.Plan, error) {
			return hostchange.Plan{Sentence: id, NotReversible: "a demo"}, nil
		}}); err != nil {
			t.Fatal(err)
		}
	}
	return Host{Dir: t.TempDir(), Registry: reg, Env: profile.Env{Root: true,
		Updates: func(context.Context) (pkgmgr.AutoUpdates, error) { return pkgmgr.AutoUpdates{Supported: true}, nil },
		SetUpUpdates: func(context.Context, pkgmgr.AutoUpdates) (profile.Step, error) {
			return profile.Step{Action: hostchange.ActionUpdatesAutoSetup, Args: autoArgs(false)}, nil
		},
		Recipes: func(context.Context) (profile.RecipePlanner, error) {
			return func(names []string) (out []profile.RecipeNeed, err error) {
				for _, n := range names {
					out = append(out, profile.RecipeNeed{Recipe: n, Step: profile.Step{Action: hostchange.ActionRecipeInstall, Args: []string{n}}})
				}
				return out, nil
			}, nil
		},
	}}
}

func TestARestHoldsOnlyWhatNeedsAnApprovalOfTheLayerAsAssigned(t *testing.T) {
	h := restHost(t)
	o := demoOffer
	o.Order, o.Profile = "0123456789abcdef0123456789abcdef", "format: 1\nupdates: {automatic: true}\nrecipes: [tmux, docker]\n"
	assign := func(text, station string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(h.Dir, profile.LayerRole.File()), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(h.Dir, profile.LayerRole.OriginFile()), profile.Origin{Station: station}.Encode(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	assign(o.Profile, "office")
	p, err := Look(t.Context(), h, o)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Changes) != 1 || p.Changes[0].Number != 1 || p.Changes[0].Args[0] != "docker" || p.Assign.Action != "" || p.Replaces != nil {
		t.Fatalf("preview %+v", p)
	}
	for name, now := range map[string][2]string{"another profile": {o.Profile + "# new\n", "office"}, "another origin": {o.Profile, "desk"}} {
		assign(now[0], now[1])
		if _, err := Look(t.Context(), h, o); !errors.Is(err, ErrLayerChanged) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
