package recipes

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

type hostPackages map[string]string

func (h hostPackages) Installed(_ context.Context, names []string) (map[string]string, error) {
	out := map[string]string{}
	for _, n := range names {
		if v, ok := h[n]; ok {
			out[n] = v
		}
	}
	return out, nil
}

func webHostPlan(t *testing.T, host hostPackages, st recipe.State, choice, settings map[string]string) ([]recipe.Member, error) {
	t.Helper()
	reg := Default()
	return WebHost().Plan(context.Background(), host, reg, st, choice, settings)
}

func plannedDo(steps []recipe.Member) string {
	var out []string
	for _, s := range steps {
		out = append(out, s.Recipe+":"+string(s.Do))
	}
	return strings.Join(out, " ")
}

func TestCollectionsAreValid(t *testing.T) {
	if _, ok := Collections().Get(WebHostName); !ok {
		t.Fatal("web-host is missing")
	}
	if err := WebHost().Validate(Default()); err != nil {
		t.Fatal(err)
	}
	bad := WebHost()
	bad.Slots = append(bad.Slots, recipe.Slot{Recipes: []string{DockerRecipeName}})
	if err := bad.Validate(Default()); err == nil {
		t.Error("a recipe used twice must be refused")
	}
	withTest, err := NewRegistry("demo-pkg")
	if err != nil {
		t.Fatal(err)
	}
	withSecret := recipe.Collection{Name: "x", Title: bad.Title, Summary: bad.Summary, Slots: []recipe.Slot{{Recipes: []string{TestRecipeName}}}}
	if err := withSecret.Validate(withTest); err == nil {
		t.Error("a recipe with a secret setting must be refused")
	}
}

func TestWebHostPlanKeepsTheOrderAndInstallsWhatIsMissing(t *testing.T) {
	steps, err := webHostPlan(t, hostPackages{}, recipe.NewState(), map[string]string{"proxy": "caddy"}, map[string]string{"acme-email": "ops@example.org"})
	if err != nil {
		t.Fatal(err)
	}
	if got := plannedDo(steps); got != "docker:install caddy:install fail2ban:install" {
		t.Fatalf("got %s", got)
	}
	if steps[1].Settings["acme-email"] != "ops@example.org" || steps[0].Settings != nil || steps[2].Settings != nil {
		t.Errorf("the settings belong to the proxy only: %+v", steps)
	}
}

func TestWebHostPlanTakesOverWhatIsThereAndKeepsWhatIsLed(t *testing.T) {
	host := hostPackages{"docker.io": "24.0", "fail2ban": "1.0", "python3-systemd": "1", "nftables": "1"}
	st := recipe.NewState().With("traefik", &recipe.Entry{Origin: recipe.OriginInstalled})
	steps, err := webHostPlan(t, host, st, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The proxy that qhost leads answers the question; Docker and fail2ban are there and only taken over.
	if got := plannedDo(steps); got != "docker:take-over traefik:keep fail2ban:take-over" {
		t.Fatalf("got %s", got)
	}
	led := recipe.NewState().
		With("docker", &recipe.Entry{Origin: recipe.OriginTakenOver}).With("traefik", &recipe.Entry{Origin: recipe.OriginInstalled}).
		With("fail2ban", &recipe.Entry{Origin: recipe.OriginInstalled})
	steps, err = webHostPlan(t, hostPackages{"docker.io": "24.0", "fail2ban": "1.0", "python3-systemd": "1", "nftables": "1"}, led, nil, nil)
	if got := plannedDo(steps); err != nil || got != "docker:keep traefik:keep fail2ban:keep" {
		t.Fatalf("%v %s", err, got)
	}
}

func TestWebHostPlanRefusesABadAnswer(t *testing.T) {
	led := recipe.NewState().With("traefik", &recipe.Entry{Origin: recipe.OriginInstalled})
	for name, tc := range map[string]struct {
		st       recipe.State
		choice   map[string]string
		settings map[string]string
		want     string
	}{
		"no answer":       {recipe.NewState(), nil, nil, "proxy=traefik|caddy"},
		"unknown proxy":   {recipe.NewState(), map[string]string{"proxy": "nginx"}, nil, "not a choice"},
		"second proxy":    {led, map[string]string{"proxy": "caddy"}, nil, "no second one"},
		"bad setting":     {recipe.NewState(), map[string]string{"proxy": "caddy"}, map[string]string{"acme-email": "x"}, "e-mail"},
		"unknown setting": {recipe.NewState(), map[string]string{"proxy": "caddy"}, map[string]string{"nope": "x"}, "no setting"},
		"led proxy":       {led, nil, map[string]string{"acme-email": "ops@example.org"}, "is there already"},
	} {
		if _, err := webHostPlan(t, hostPackages{}, tc.st, tc.choice, tc.settings); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", name, err, tc.want)
		}
	}
}
