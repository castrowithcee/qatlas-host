package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// useCollectionActions replaces recipe.install and recipe.take-over by actions that only record their recipe:
// the collection decides which one runs for which recipe, the actions themselves are tested elsewhere. A recipe in
// refuse is refused when its change is captured.
func useCollectionActions(t *testing.T, installed map[string]string, st recipe.State, refuse string) *changeFixture {
	t.Helper()
	f := newChangeFixture(t, 0)
	useSoftwareEnv(t, installed, st)
	reg := hostchange.NewRegistry()
	for _, id := range []string{hostchange.ActionRecipeInstall, hostchange.ActionRecipeTakeOver} {
		if err := reg.Register(hostchange.Definition{ID: id,
			Plan: func(args []string, _ []byte) (hostchange.Plan, error) {
				return hostchange.Plan{
					Sentence: id + " " + strings.Join(args, " ") + ".",
					Commands: []hostchange.Command{{Argv: []string{"demo-set", args[0], id}}},
					Capture: func(context.Context) (json.RawMessage, error) {
						if args[0] == refuse {
							return nil, hostchange.Refusef("%s cannot be set up now", args[0])
						}
						return json.RawMessage(`{}`), nil
					},
				}, nil
			},
			Inverse: func(json.RawMessage) (hostchange.Plan, error) { return hostchange.Plan{}, nil }}); err != nil {
			t.Fatal(err)
		}
	}
	changeEnv.registry = func() *hostchange.Registry { return reg }
	return f
}

func TestSoftwareInstallWebHostRunsOneChangePerRecipeInOrder(t *testing.T) {
	f := useCollectionActions(t, map[string]string{"docker.io": "24.0"}, recipe.NewState(), "")
	code, out, errOut := run(t, "software", "install", "web-host", "proxy=caddy", "acme-email=ops@example.org", "--confirm", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	want := "demo-set docker recipe.take-over|demo-set caddy recipe.install|demo-set fail2ban recipe.install"
	if got := strings.Join(f.w.calls, "|"); got != want {
		t.Errorf("commands %s, want %s", got, want)
	}
	m := decode(t, out)
	steps := fmt.Sprint(m["steps"])
	if len(f.audited) != 3 || m["result"] != "applied" || m["journal_id"] == "" ||
		!strings.Contains(steps, "docker take-over: applied") || !strings.Contains(steps, "caddy install: applied") {
		t.Errorf("each recipe is a journal entry: %d audited, report %v", len(f.audited), m)
	}
}

func TestSoftwareKnowsFail2banOfTheRHELFamilyByItsServerPackage(t *testing.T) {
	f := useCollectionActions(t, nil, recipe.NewState(), "")
	softwareEnv.pkg = func() pkgmgr.Env {
		return pkgmgr.Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte("ID=rocky\nVERSION_ID=\"9.4\"\n")}}, Now: time.Now,
			Run: func(context.Context, string, ...string) ([]byte, error) {
				return []byte("fail2ban-server 0:1.1.0-6.el9\npython3-systemd 0:234-19.el9\nnftables 1:1.0.9-9.el9\n"), nil
			}}
	}
	if code, _, errOut := run(t, "software", "install", "web-host", "proxy=caddy", "--confirm"); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	want := "demo-set docker recipe.install|demo-set caddy recipe.install|demo-set fail2ban recipe.take-over"
	if got := strings.Join(f.w.calls, "|"); got != want {
		t.Errorf("commands %s, want %s", got, want)
	}
	if _, out, _ := run(t, "software", "show", "fail2ban", "--output", "json"); decode(t, out)["status"] != "foreign" {
		t.Errorf("software show: %s", out)
	}
}

func TestSoftwareInstallWebHostPreviewShowsEveryStepAndChangesNothing(t *testing.T) {
	st := recipe.NewState().With("fail2ban", &recipe.Entry{Origin: recipe.OriginInstalled})
	f := useCollectionActions(t, map[string]string{"fail2ban": "1.0", "python3-systemd": "1", "nftables": "1"}, st, "")
	code, _, errOut := run(t, "software", "install", "web-host", "proxy=traefik")
	if code != 2 || len(f.w.calls) != 0 || len(f.audited) != 0 {
		t.Fatalf("code %d, calls %v", code, f.w.calls)
	}
	for _, want := range []string{"Step 1 of 3, docker: install", "recipe.install docker.", "Step 2 of 3, traefik: install", "Step 3 of 3, fail2ban: keep", "stays as it is", "stay and none after it runs"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("missing %q in:\n%s", want, errOut)
		}
	}
}

func TestSoftwareInstallWebHostStopsAtTheFailedStepAndKeepsTheFinishedOnes(t *testing.T) {
	f := useCollectionActions(t, nil, recipe.NewState(), "caddy")
	code, out, errOut := run(t, "software", "install", "web-host", "proxy=caddy", "--confirm", "--output", "json")
	if code == 0 {
		t.Fatal("a stopped run must fail")
	}
	if !strings.Contains(errOut, "stopped at step 2 of 3, caddy") || !strings.Contains(errOut, "Done and kept: docker") || !strings.Contains(errOut, "Not run: fail2ban") {
		t.Errorf("the stop is not named: %q", errOut)
	}
	if got := strings.Join(f.w.calls, "|"); got != "demo-set docker recipe.install" || len(f.audited) != 1 {
		t.Errorf("only docker may have run: %s, audited %d", got, len(f.audited))
	}
	if m := decode(t, out); m["result"] != "failed" || !strings.Contains(m["error"].(string), "cannot be set up now") {
		t.Errorf("the report names the reason: %s", out)
	}
}

func TestSoftwareInstallWebHostRefusesWhatIsNotAnAnswer(t *testing.T) {
	st := recipe.NewState().With("traefik", &recipe.Entry{Origin: recipe.OriginInstalled})
	f := useCollectionActions(t, nil, st, "")
	for _, args := range [][]string{
		{"web-host", "proxy=caddy"}, {"web-host", "proxy=nginx"}, {"web-host", "proxy"}, {"web-host", "--secrets-stdin"},
	} {
		code, _, errOut := run(t, append([]string{"software", "install"}, append(args, "--confirm")...)...)
		if code == 0 || errOut == "" {
			t.Errorf("%v: code %d, stderr %q", args, code, errOut)
		}
	}
	if len(f.w.calls) != 0 {
		t.Errorf("nothing may run: %v", f.w.calls)
	}
}
