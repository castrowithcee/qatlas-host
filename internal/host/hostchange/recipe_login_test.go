package hostchange

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

const demoAuthKey = "tskey-auth-example0123456789"

// loginWorld wraps the recipe world with a recipe that has a TailscaleUp step and an invented client.
type loginWorld struct {
	*recipeWorld
	ups     []Command
	logouts int
	state   recipe.TailscaleState
}

func (l *loginWorld) Run(ctx context.Context, c Command) ([]byte, error) {
	switch {
	case c.Builtin && c.Argv[0] == stepTailscaleLogout:
		l.logouts++
		return nil, nil
	case c.Argv[0] == "tailscale":
		l.ups = append(l.ups, Command{Argv: c.Argv, Secret: append([]byte(nil), c.Secret...)})
		return nil, nil
	}
	return l.recipeWorld.Run(ctx, c)
}

func newLoginWorld(t *testing.T) *loginWorld {
	t.Helper()
	w := newRecipeWorld(t)
	rec := recipe.Recipe{
		Name: "demo-vpn", Title: recipe.Text{EN: "Demo VPN", DE: "Demo-VPN"}, Summary: recipe.Text{EN: "A demo.", DE: "Ein Demo."},
		Settings: []recipe.Setting{
			{Key: "auth-key", Kind: tui.FieldMasked, Label: recipe.Text{EN: "Key", DE: "Schlüssel"}, Help: recipe.Text{EN: "Secret.", DE: "Geheim."}},
			{Key: "login-server", Kind: tui.FieldText, Valid: recipe.CheckServerURL, Label: recipe.Text{EN: "Server", DE: "Server"}, Help: recipe.Text{EN: "Server.", DE: "Server."}},
		},
		Steps: []recipe.Step{
			recipe.Package{Names: []string{"demo-tool"}},
			recipe.Service{Unit: demoUnit},
			recipe.TailscaleUp{KeySetting: "auth-key", ServerSetting: "login-server"},
			recipe.Verify{Units: []string{demoUnit}},
		},
	}
	reg, err := recipe.NewRegistry(rec)
	if err != nil {
		t.Fatal(err)
	}
	r := NewRegistry()
	if err := RegisterRecipeActions(r, RecipeHost{Env: w.env, Services: hostservices.Reader{Exec: w.sd.show}, Recipes: reg}); err != nil {
		t.Fatal(err)
	}
	l := &loginWorld{recipeWorld: w, state: recipe.TailscaleConnected}
	w.runner.Registry, w.runner.Exec = r, l
	old := tailscaleState
	tailscaleState = func(context.Context) (recipe.TailscaleStatus, error) {
		return recipe.TailscaleStatus{State: l.state}, nil
	}
	t.Cleanup(func() { tailscaleState = old })
	return l
}

func (l *loginWorld) applyWithKey(action string, args ...string) (Result, error) {
	ctx := WithRecipeSecrets(context.Background(), map[string]string{"auth-key": demoAuthKey})
	return l.runner.Apply(ctx, action, args, nil)
}

func TestRecipeLoginSendsTheKeyOnStandardInputOnly(t *testing.T) {
	l := newLoginWorld(t)
	res, err := l.applyWithKey(ActionRecipeInstall, "demo-vpn", "login-server=https://headscale.example.org")
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	if len(l.ups) != 1 || string(l.ups[0].Secret) != demoAuthKey {
		t.Fatalf("tailscale calls %v", l.ups)
	}
	argv := strings.Join(l.ups[0].Argv, " ")
	if !strings.Contains(argv, "--auth-key=file:/dev/stdin") || !strings.Contains(argv, "--login-server=https://headscale.example.org") || strings.Contains(argv, demoAuthKey) {
		t.Fatalf("argv %q", argv)
	}
	entry, _ := json.Marshal(res.Entry)
	state, _ := os.ReadFile(recipeStatePath)
	files, _ := filepath.Glob(filepath.Join(l.root, "host", "journal", "*"))
	for _, f := range files {
		b, _ := os.ReadFile(f)
		state = append(state, b...)
	}
	if strings.Contains(string(entry)+string(state)+strings.Join(l.calls, "\n"), demoAuthKey) {
		t.Fatal("the auth key reached the journal, the state or a displayed command")
	}
	if !strings.Contains(strings.Join(res.Entry.Commands, "\n"), "< <auth key>") || l.recipeWorld.state().Recipes["demo-vpn"].Settings["login-server"] != "https://headscale.example.org" {
		t.Fatalf("commands %q", res.Entry.Commands)
	}
}

func TestRecipeLoginWithoutKeyInstallsOnly(t *testing.T) {
	l := newLoginWorld(t)
	l.mustApply(ActionRecipeInstall, "demo-vpn")
	if len(l.ups) != 0 {
		t.Fatalf("signed in without a key: %v", l.ups)
	}
}

func TestRecipeLoginIsTakenBackWhenTheClientDoesNotConnect(t *testing.T) {
	l := newLoginWorld(t)
	l.state = recipe.TailscaleNeedsLogin
	res, err := l.applyWithKey(ActionRecipeInstall, "demo-vpn")
	if err != nil || res.Entry.Result == ResultApplied || !strings.Contains(res.Entry.Error, "not connected") {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	if len(l.installed) != 0 || l.logouts != 1 {
		t.Fatalf("installed %v, logouts %d", l.installed, l.logouts)
	}
}

func TestRecipeLoginUndoRemoveAndConfigure(t *testing.T) {
	l := newLoginWorld(t)
	if res, err := l.applyWithKey(ActionRecipeInstall, "demo-vpn"); err != nil || res.Entry.Result != ResultApplied {
		t.Fatal(err, res.Entry)
	}
	cfg, err := l.applyWithKey(ActionRecipeConfigure, "demo-vpn", "login-server=https://hs.example.org:8443")
	if err != nil || cfg.Entry.Result != ResultApplied || !slicesContains(l.ups[1].Argv, "--force-reauth") {
		t.Fatalf("%v %+v %v", err, cfg.Entry, l.ups)
	}
	l.mustApply(ActionRecipeRemove, "demo-vpn")
	if l.logouts != 1 {
		t.Fatalf("remove: logouts %d", l.logouts)
	}
}

func TestRecipeLoginUndoOfInstallSignsOut(t *testing.T) {
	l := newLoginWorld(t)
	res, err := l.applyWithKey(ActionRecipeInstall, "demo-vpn")
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatal(err, res.Entry)
	}
	if _, err := l.runner.Undo(context.Background(), res.Entry.ID); err != nil || l.logouts != 1 || len(l.installed) != 0 {
		t.Fatalf("%v logouts %d installed %v", err, l.logouts, l.installed)
	}
}

func TestRecipeTakeOverDoesNotSignIn(t *testing.T) {
	l := newLoginWorld(t)
	l.installed["demo-tool"] = "1.0"
	l.sd.units[demoUnit] = [2]string{"active", "enabled"}
	if _, err := l.applyWithKey(ActionRecipeTakeOver, "demo-vpn"); err != nil || len(l.ups) != 0 {
		t.Fatalf("%v %v", err, l.ups)
	}
}

func TestRecipeLoginRefusesTheKeyAsArgumentAndABadServer(t *testing.T) {
	l := newLoginWorld(t)
	for _, arg := range []string{"auth-key=" + demoAuthKey, "login-server=http://hs.example.org", "login-server=https://user:pw@hs.example.org", "login-server=https://hs.example.org --accept-routes"} {
		_, err := l.apply(ActionRecipeInstall, "demo-vpn", arg)
		if err == nil || strings.Contains(err.Error(), demoAuthKey) || strings.Contains(err.Error(), "pw") {
			t.Fatalf("%s: %v", arg, err)
		}
	}
	if len(l.calls) != 0 {
		t.Fatalf("something ran: %v", l.calls)
	}
}
