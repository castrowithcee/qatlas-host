package tui

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// collectionModel is the interface on Software with the four recipes of the collection Web host and the host the
// arguments describe, on an invented Debian host. A fixed set keeps the screens the same whatever recipes a release brings.
func collectionModel(t *testing.T, lang i18n.Lang, width, height int, pkgs fakePackages, st recipe.State) (*Model, *fakeRoot) {
	t.Helper()
	reg, err := recipe.NewRegistry(recipes.DockerRecipe(), recipes.TraefikRecipe(), recipes.CaddyRecipe(), recipes.Fail2ban())
	if err != nil {
		t.Fatal(err)
	}
	cols, err := recipe.NewCollections(reg, recipes.WebHost())
	if err != nil {
		t.Fatal(err)
	}
	m := newTestModel(t, lang, demoBackend(), width, height)
	m.euid = func() int { return 1000 }
	f := &fakeRoot{report: appliedReport("software.install")}
	m.root = f.hook()
	m.sw.src = func(ctx context.Context) (softwareRead, error) {
		found, err := detectRecipes(ctx, reg, pkgs, st, "apt")
		found.cols = cols
		return found, err
	}
	r := hostchange.NewRegistry()
	host := hostchange.RecipeHost{Env: pkgmgr.Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte("ID=debian\nVERSION_CODENAME=bookworm\n")}}}, Recipes: reg}
	if err := hostchange.RegisterRecipeActions(r, host); err != nil {
		t.Fatal(err)
	}
	m.hostReg = r
	send(m, "go:software")
	return m, f
}

func TestSoftwareListsTheCollectionNextToTheRecipes(t *testing.T) {
	for lang, want := range map[i18n.Lang][]string{
		i18n.English: {"Web host (collection)", "missing", "Docker", "Traefik", "Caddy", "fail2ban"},
		i18n.German:  {"Web-Host (Sammlung)", "fehlt", "Docker", "Traefik"},
	} {
		m, _ := collectionModel(t, lang, wideWidth, 30, fakePackages{}, recipe.NewState())
		contains(t, m, want...)
	}
}

func TestCollectionStateWordFollowsWhatTheHostHas(t *testing.T) {
	led := recipe.NewState().
		With("docker", &recipe.Entry{Origin: recipe.OriginInstalled}).With("traefik", &recipe.Entry{Origin: recipe.OriginInstalled}).
		With("fail2ban", &recipe.Entry{Origin: recipe.OriginInstalled})
	pkgs := fakePackages{"docker-ce": "1", "docker-ce-cli": "1", "containerd.io": "1", "docker-buildx-plugin": "1", "docker-compose-plugin": "1",
		"fail2ban": "1", "python3-systemd": "1", "nftables": "1"}
	for name, c := range map[string]struct {
		pkgs fakePackages
		st   recipe.State
		want string
	}{"nothing": {fakePackages{}, recipe.NewState(), "missing"}, "all led": {pkgs, led, "installed"},
		"docker there": {fakePackages{"docker.io": "24"}, recipe.NewState(), "partly present"}} {
		m, _ := collectionModel(t, i18n.English, wideWidth, 30, c.pkgs, c.st)
		c0, _ := m.sw.found.cols.Get(recipes.WebHostName)
		if got := m.collectionState(c0); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestCollectionViewShowsEveryStepInOrder(t *testing.T) {
	m, _ := collectionModel(t, i18n.English, wideWidth, 40, fakePackages{"docker.io": "24"}, recipe.NewState())
	markRecipe(t, m, collectionPrefix+recipes.WebHostName)
	send(m, "enter")
	screen := flat(m.render())
	order := []string{"1. Docker: is there and will be taken over", "2. Reverse proxy: Traefik / Caddy, your choice: will be installed", "3. fail2ban: will be installed"}
	last := -1
	for _, want := range order {
		i := strings.Index(screen, want)
		if i < last || i < 0 {
			t.Fatalf("%q is missing or out of order:\n%s", want, screen)
		}
		last = i
	}
}

func TestCollectionAsksTheProxyThenEveryStepAndHandsOverToSudo(t *testing.T) {
	m, f := collectionModel(t, i18n.English, wideWidth, 50, fakePackages{}, recipe.NewState())
	markRecipe(t, m, collectionPrefix+recipes.WebHostName)
	send(m, "I")
	contains(t, m, "Set up Web host", "Reverse proxy", "E-mail for Let's Encrypt")
	send(m, seq(keys("pick:next"), keys("ctrl+s"))...)
	screen := flat(m.render())
	for _, want := range []string{"Set up Web host?", "1. Docker: will be installed", "2. Caddy: will be installed", "3. fail2ban: will be installed",
		"qhost-docker.sources", "Each step is its own change"} {
		if !strings.Contains(strings.Join(strings.Fields(screen), " "), want) {
			t.Errorf("the question lacks %q:\n%s", want, screen)
		}
	}
	if len(f.reqs) != 0 {
		t.Fatalf("nothing may run before y: %v", f.reqs)
	}
	send(m, "y")
	i := slices.IndexFunc(f.reqs, func(r HostRequest) bool {
		return len(r.Args) > 3 && slices.Equal(r.Args[:3], []string{"software", "install", "web-host"})
	})
	if i < 0 || !slices.Contains(f.reqs[i].Args, "proxy=caddy") || !slices.Contains(f.reqs[i].Args, "--confirm") {
		t.Fatalf("requests %v", f.reqs)
	}
}

func TestCollectionWithALedProxyAsksNothingAndKeepsIt(t *testing.T) {
	st := recipe.NewState().With("traefik", &recipe.Entry{Origin: recipe.OriginInstalled, Settings: map[string]string{"acme-email": "ops@example.org"}})
	m, f := collectionModel(t, i18n.English, wideWidth, 50, fakePackages{}, st)
	markRecipe(t, m, collectionPrefix+recipes.WebHostName)
	send(m, "I")
	screen := strings.Join(strings.Fields(flat(m.render())), " ")
	for _, want := range []string{"Set up Web host?", "2. Traefik: is led by Qatlas Host and stays as it is"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the question lacks %q:\n%s", want, screen)
		}
	}
	send(m, "y")
	if len(f.reqs) == 0 || slices.ContainsFunc(f.reqs[0].Args, func(a string) bool { return strings.HasPrefix(a, "proxy=") }) {
		t.Fatalf("the led proxy is not asked again: %v", f.reqs)
	}
}

func TestCollectionOffersNoInstallWhenEverythingIsLed(t *testing.T) {
	st := recipe.NewState().
		With("docker", &recipe.Entry{Origin: recipe.OriginInstalled}).With("caddy", &recipe.Entry{Origin: recipe.OriginInstalled}).
		With("fail2ban", &recipe.Entry{Origin: recipe.OriginInstalled})
	pkgs := fakePackages{"docker-ce": "1", "docker-ce-cli": "1", "containerd.io": "1", "docker-buildx-plugin": "1", "docker-compose-plugin": "1",
		"fail2ban": "1", "python3-systemd": "1", "nftables": "1"}
	m, _ := collectionModel(t, i18n.English, wideWidth, 30, pkgs, st)
	markRecipe(t, m, collectionPrefix+recipes.WebHostName)
	if h := m.recipeHints(); len(h) != 0 {
		t.Errorf("hints %v", h)
	}
	if _, handled := m.softwareAction(actRecipeInstall); handled {
		t.Error("install must not apply")
	}
}

func TestCollectionRefusesABadSettingInTheForm(t *testing.T) {
	m, f := collectionModel(t, i18n.English, wideWidth, 50, fakePackages{}, recipe.NewState())
	markRecipe(t, m, collectionPrefix+recipes.WebHostName)
	send(m, "I")
	send(m, seq(keys("tab"), typed("not-an-address"), keys("ctrl+s"))...)
	if m.modal != nil || m.set.form == nil || len(f.reqs) != 0 {
		t.Fatalf("the form must stay open with its problem:\n%s", m.render())
	}
	contains(t, m, "e-mail")
}

func TestGoldenSoftwareCollection(t *testing.T) {
	for name, keyList := range map[string][]string{"view": keys("enter"), "form": keys("I")} {
		for lname, lang := range goldenLangs {
			for size, dim := range goldenFormSizes {
				t.Run(name+"."+lname+"."+size, func(t *testing.T) {
					m, _ := collectionModel(t, lang, dim[0], dim[1], fakePackages{"docker.io": "24.0.7"}, recipe.NewState())
					markRecipe(t, m, collectionPrefix+recipes.WebHostName)
					send(m, keyList...)
					screen := m.render()
					checkScreen(t, screen, dim[0], dim[1])
					checkGolden(t, "software.collection."+name+"."+lname+"."+size+".golden", screen+"\n")
				})
			}
		}
	}
}
