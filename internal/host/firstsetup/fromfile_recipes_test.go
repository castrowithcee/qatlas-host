package firstsetup

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// webPart opens the ports of the web, whose list needs the folder of the deploy service.
const webPart = "firewall:\n  ports:\n    - {port: 80, reason: web}\n    - {port: 443, reason: web}"

// readyState is a host with the required steps done and ufw on, and without Docker and deploy service.
func readyState() State {
	s := doneRequired(freshState())
	s.Port, s.Ports, s.UFW, s.NoDeploy, s.Backend = PortMoved, []int{40222}, true, true, "apt"
	s.Recipes = map[string]recipe.Detection{}
	return s
}

func noListInput() FileInput {
	in := fileInput()
	in.NoPortList = true
	return in
}

// recipeLines are the actions as "<id> <args>".
func recipeLines(p FilePlan) []string {
	var out []string
	for _, a := range p.Actions {
		out = append(out, a.ID+" "+strings.Join(a.Args, " "))
	}
	return out
}

func wantLines(t *testing.T, p FilePlan, want ...string) {
	t.Helper()
	if got := recipeLines(p); !slices.Equal(got, want) {
		t.Fatalf("actions %q, want %q, open %+v", got, want, p.Open)
	}
}

func TestFileInstallsDockerAndAProxyWithTheDeployServiceBeforeThePorts(t *testing.T) {
	p := plan(t, readyState(), noListInput(), webPart, "recipes: [traefik, fail2ban, docker, traefik]")
	wantLines(t, p, "recipe.install docker", "recipe.install fail2ban", "recipe.install traefik --enable-deploy", "firewall.open 80 tcp web", "firewall.open 443 tcp web")
	if status(p, "recipes") != EntryRuns || status(p, "firewall") != EntryRuns || slices.Contains(openSteps(p), StepBans) {
		t.Fatalf("entries %+v open %+v", p.Entries, p.Open)
	}
	for _, o := range p.Open {
		if o.Entry != "" {
			t.Errorf("open entry %+v", o)
		}
	}
}

func TestFileTakesOverWhatIsThereAndKeepsWhatQhostLeads(t *testing.T) {
	s := readyState()
	s.NoDeploy = false
	s.Recipes["docker"] = recipe.Detection{Status: recipe.Foreign}
	s.Recipes["tmux"] = recipe.Detection{Status: recipe.Installed, Entry: &recipe.Entry{}}
	wantLines(t, plan(t, s, fileInput(), "recipes: [tmux, docker, caddy]"), "recipe.take-over docker", "recipe.install caddy")
	s.Recipes["docker"] = recipe.Detection{Status: recipe.TakenOver, Entry: &recipe.Entry{}}
	p := plan(t, s, fileInput(), "recipes: [tmux, docker]")
	wantLines(t, p)
	if status(p, "recipes") != EntryDone {
		t.Errorf("entries %+v", p.Entries)
	}
}

func TestFileLeavesARecipeOpenThatTheActionWouldRefuse(t *testing.T) {
	led := recipe.Detection{Status: recipe.Installed, Entry: &recipe.Entry{}}
	for what, c := range map[string]struct {
		change func(*State)
		names  string
		run    []string
		reason string
	}{
		"no Docker":    {func(*State) {}, "traefik", nil, "traefik: it needs Docker"},
		"second proxy": {func(*State) {}, "docker, caddy, traefik", []string{"recipe.install docker", "recipe.install caddy --enable-deploy"}, "traefik: caddy is the reverse proxy already"},
		"led proxy":    {func(s *State) { s.Recipes["docker"], s.Recipes["traefik"] = led, led }, "caddy", nil, "caddy: traefik is the reverse proxy already"},
		"foreign stack": {func(s *State) {
			s.Recipes["docker"], s.Recipes["caddy"] = led, recipe.Detection{Status: recipe.Foreign}
		}, "caddy", nil, "caddy: it is there and not led by qhost"},
		"no packages": {func(s *State) { s.Bans, s.Backend = false, "" }, "tmux", nil, "tmux: this host has no package manager"},
	} {
		s := readyState()
		c.change(&s)
		p := plan(t, s, noListInput(), "recipes: ["+c.names+"]")
		if got := recipeLines(p); !slices.Equal(got, c.run) {
			t.Errorf("%s: actions %q, want %q", what, got, c.run)
		}
		if !slices.ContainsFunc(p.Open, func(o OpenPoint) bool {
			return o.Entry == "recipes" && strings.HasPrefix(o.Reason, c.reason) && o.Way == wayAllRecipes
		}) {
			t.Errorf("%s: open %+v, want %q", what, p.Open, c.reason)
		}
		want := EntryRuns
		if len(c.run) == 0 {
			want = EntryElsewhere
		}
		if got := status(p, "recipes"); got != want {
			t.Errorf("%s: the entry is %s, want %s", what, got, want)
		}
	}
}

func TestFileWithAnUnknownRecipeNamesItAndRunsNone(t *testing.T) {
	p := plan(t, readyState(), fileInput(), "recipes: [docker, nginx]")
	wantLines(t, p)
	i := slices.IndexFunc(p.Entries, func(e EntryResult) bool { return e.Name == "recipes" })
	if e := p.Entries[i]; e.Status != EntryNoFit || !strings.Contains(e.Reason, `"nginx" is not a recipe`) {
		t.Fatalf("entry %+v", e)
	}
}

// A plan that the host refuses, such as a package source for an unknown release, leaves that recipe and those that need
// it open; the rest runs.
func TestFileLeavesARecipeOpenWhosePlanTheHostRefuses(t *testing.T) {
	in := noListInput()
	in.Refusal = func(_ string, args []string) string {
		if args[0] == "docker" {
			return "unknown release"
		}
		return ""
	}
	p := plan(t, readyState(), in, "recipes: [docker, tmux, traefik]")
	wantLines(t, p, "recipe.install tmux")
	var reasons []string
	for _, o := range p.Open {
		if o.Entry == "recipes" {
			reasons = append(reasons, o.Reason)
		}
	}
	if len(reasons) != 2 || reasons[0] != "docker: unknown release" || !strings.HasPrefix(reasons[1], "traefik: it needs Docker") {
		t.Fatalf("open %q", reasons)
	}
}

func TestFileSetsUpTheDeployServiceWithTheFirstContainerOnly(t *testing.T) {
	p := plan(t, readyState(), noListInput(), "recipes: [docker, traefik, netbird]")
	wantLines(t, p, "recipe.install docker", "recipe.install traefik --enable-deploy", "recipe.install netbird")
}

func TestARecipeThatNeedsASecretIsPlannedWithoutAnAction(t *testing.T) {
	reg, err := recipe.NewRegistry(recipe.Recipe{Name: "demo-secret", Title: recipe.Text{EN: "Demo", DE: "Demo"},
		Summary: recipe.Text{EN: "Demo.", DE: "Demo."}, Steps: []recipe.Step{recipe.Package{Names: []string{"demo"}}},
		Settings: []recipe.Setting{{Key: "token", Kind: tui.FieldMasked, Required: true,
			Label: recipe.Text{EN: "Token", DE: "Token"}, Help: recipe.Text{EN: "The token.", DE: "Das Token."}}}})
	if err != nil {
		t.Fatal(err)
	}
	b := &fileBuilder{s: State{Facts: Facts{Bans: true, Backend: "apt"}}}
	changes, err := b.planRecipes(reg, []string{"demo-secret"})
	if err != nil || len(changes) != 1 || changes[0].Open == "" || changes[0].Action.ID != "" || len(b.acts) != 0 {
		t.Fatalf("%+v, %v", changes, err)
	}
}
