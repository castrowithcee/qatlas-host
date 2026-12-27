package tui

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// demoRecipe is an invented recipe of one package and no settings.
func demoRecipe(name, title, titleDE string) recipe.Recipe {
	return recipe.Recipe{Name: name, Title: recipe.Text{EN: title, DE: titleDE},
		Summary: recipe.Text{EN: "An invented tool for the tests.", DE: "Ein erfundenes Werkzeug für die Tests."},
		Steps:   []recipe.Step{recipe.Package{Names: []string{name}}}}
}

// softwareRegistry is an invented build: the test recipe for the package demo-tool, the container test recipe and two
// recipes without settings. A fixed set keeps the screens the same whatever recipes a release brings.
func softwareRegistry(t *testing.T) *recipe.Registry {
	t.Helper()
	reg, err := recipe.NewRegistry(recipes.TestRecipe("demo-tool"), recipes.TestStackRecipe("registry.example/demo:1"),
		demoRecipe("demo-editor", "Demo editor", "Demo-Editor"), demoRecipe("demo-viewer", "Demo viewer", "Demo-Betrachter"))
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// fakePackages answers the installed versions of the packages it holds.
type fakePackages map[string]string

func (f fakePackages) Installed(_ context.Context, names []string) (map[string]string, error) {
	out := map[string]string{}
	for _, n := range names {
		if v, ok := f[n]; ok {
			out[n] = v
		}
	}
	return out, nil
}

// demoSoftware is the host of the tests: the test tool is missing, the editor is there without qhost, the viewer and
// the stack are installed by qhost.
func demoSoftware(t *testing.T) func(context.Context) (softwareRead, error) {
	reg := softwareRegistry(t)
	st := recipe.NewState().
		With("demo-viewer", &recipe.Entry{Origin: recipe.OriginInstalled, Version: "2.0-1", Packages: []string{"demo-viewer"}}).
		With(recipes.TestStackRecipeName, &recipe.Entry{Origin: recipe.OriginInstalled, Settings: map[string]string{"greeting": "hi"}})
	pkgs := fakePackages{"demo-editor": "3.1-2", "demo-viewer": "2.0-1"}
	return func(ctx context.Context) (softwareRead, error) { return detectRecipes(ctx, reg, pkgs, st, "apt") }
}

// softwareModel is the interface on Software as the user ada without root, with the recipe actions planned on an
// invented Debian host.
func softwareModel(t *testing.T, lang i18n.Lang, width, height int) (*Model, *fakeRoot) {
	t.Helper()
	m := newTestModel(t, lang, demoBackend(), width, height)
	m.euid = func() int { return 1000 }
	f := &fakeRoot{report: appliedReport(hostchange.ActionRecipeInstall)}
	m.root = f.hook()
	m.sw.src = demoSoftware(t)
	r := hostchange.NewRegistry()
	host := hostchange.RecipeHost{Env: pkgmgr.Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte("ID=debian\nVERSION_CODENAME=bookworm\n")}}},
		Recipes: softwareRegistry(t)}
	if err := hostchange.RegisterRecipeActions(r, host); err != nil {
		t.Fatal(err)
	}
	m.hostReg = r
	send(m, "go:software")
	return m, f
}

// markRecipe moves the cursor of the list to the recipe with the title.
func markRecipe(t *testing.T, m *Model, name string) {
	t.Helper()
	if !m.sw.list.Select(kittui.ItemID(name)) {
		t.Fatalf("no recipe %s in the list", name)
	}
}

func TestSoftwareStandsBetweenMonitoringAndNetwork(t *testing.T) {
	m, _ := softwareModel(t, i18n.English, wideWidth, 30)
	tailscaleMsg{st: recipe.TailscaleStatus{State: recipe.TailscaleConnected}}.applyTo(m)
	ids := areaIDs(m)
	i := slices.Index(ids, areaSoftware)
	if i < 1 || i+1 >= len(ids) || ids[i-1] != areaMonitoring || ids[i+1] != areaNetwork {
		t.Fatalf("areas %v", ids)
	}
}

func TestSoftwareListsEveryRecipeWithItsState(t *testing.T) {
	for lang, want := range map[i18n.Lang][]string{
		i18n.English: {"RECIPE", "STATE", "VERSION", "Test tool", "missing", "Demo editor", "present", "3.1-2", "Demo viewer", "installed", "2.0-1", "Test stack"},
		i18n.German:  {"REZEPT", "STAND", "Testwerkzeug", "fehlt", "Demo-Editor", "vorhanden", "Demo-Betrachter", "installiert", "Teststack"},
	} {
		m, _ := softwareModel(t, lang, wideWidth, 30)
		contains(t, m, want...)
	}
}

func TestSoftwareStateWords(t *testing.T) {
	m, _ := softwareModel(t, i18n.German, wideWidth, 30)
	for _, c := range []struct {
		d    recipe.Detection
		want string
	}{
		{recipe.Detection{Status: recipe.Missing}, "fehlt"}, {recipe.Detection{Status: recipe.Foreign}, "vorhanden"},
		{recipe.Detection{Status: recipe.Partial}, "teilweise vorhanden"}, {recipe.Detection{Status: recipe.Installed}, "installiert"},
		{recipe.Detection{Status: recipe.TakenOver}, "übernommen"}, {recipe.Detection{Status: recipe.Missing, Stale: true}, "weg, noch geführt"},
	} {
		if got := m.recipeStatus(c.d); got != c.want {
			t.Errorf("%+v: %q, want %q", c.d, got, c.want)
		}
	}
}

func TestSoftwareViewShowsWhatTheRecipeTouchesAndNoSecret(t *testing.T) {
	m, _ := softwareModel(t, i18n.English, wideWidth, 40)
	markRecipe(t, m, recipes.TestStackRecipeName)
	send(m, "enter")
	screen := flat(m.render())
	for _, want := range []string{"Files: /srv/qhost/stacks/test-stack/compose.yaml", "Greeting (greeting): hi",
		"Image (image): registry.example/demo:1 (default)", "Token (token): secret, kept in the vault and never shown", "settings", "remove"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the view lacks %q:\n%s", want, screen)
		}
	}
	send(m, "esc")
	contains(t, m, "Demo editor")
}

func TestSoftwareOffersOnlyTheActionsThatApply(t *testing.T) {
	m, _ := softwareModel(t, i18n.English, footerWidth, 30)
	for name, want := range map[string][]kittui.ActionID{
		recipes.TestRecipeName:      {actRecipeInstall},
		"demo-editor":               {actRecipeTakeOver},
		"demo-viewer":               {actRemove},
		recipes.TestStackRecipeName: {actEdit, actRemove},
	} {
		markRecipe(t, m, name)
		var got []kittui.ActionID
		for _, h := range m.recipeHints() {
			got = append(got, h.Action)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: actions %v, want %v", name, got, want)
		}
	}
}

// requestWith is the request among f.reqs that has the arguments.
func requestWith(t *testing.T, f *fakeRoot, want ...string) HostRequest {
	t.Helper()
	i := slices.IndexFunc(f.reqs, func(r HostRequest) bool { return slices.Equal(r.Args, want) })
	if i < 0 {
		t.Fatalf("requests %v, want one with %q", f.reqs, want)
	}
	return f.reqs[i]
}

func TestSoftwareInstallsThroughTheFormAndHostApply(t *testing.T) {
	m, f := softwareModel(t, i18n.English, wideWidth, 40)
	markRecipe(t, m, recipes.TestRecipeName)
	send(m, "I")
	contains(t, m, "Settings of Test tool", "Greeting", "Mode", "Token")
	send(m, "ctrl+s")
	screen := flat(m.render())
	for _, want := range []string{"Install Test tool?", "greeting=hello", "mode=quiet", "/etc/default/qhost-test-tool"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the question lacks %q:\n%s", want, screen)
		}
	}
	send(m, "y")
	requestWith(t, f, "host", "apply", "--confirm", "--output", "json", "--", hostchange.ActionRecipeInstall, recipes.TestRecipeName,
		"greeting=hello", "mode=quiet")
}

func TestSoftwareHandsASecretToTheVaultOnStandardInputOnly(t *testing.T) {
	m, f := softwareModel(t, i18n.English, wideWidth, 40)
	m.sw.open = recipes.TestStackRecipeName
	secret := rand.Text() // made at run time, so no test holds a value that looks like a real token
	send(m, seq(keys("e", "tab", "tab"), typed(secret), keys("ctrl+s"))...)
	screen := flat(m.render())
	for _, want := range []string{"Apply the new settings of Test stack?", "The secret settings token go to the vault"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the question lacks %q:\n%s", want, screen)
		}
	}
	if strings.Contains(screen, secret) {
		t.Fatalf("the question shows the secret:\n%s", screen)
	}
	send(m, "y")
	requestWith(t, f, "software", "configure", recipes.TestStackRecipeName, "image=registry.example/demo:1", "greeting=hi",
		"--secrets-stdin", "--confirm", "--output", "json")
	if !slices.ContainsFunc(f.stdins, func(b []byte) bool { return string(b) == `{"token":"`+secret+`"}` }) {
		t.Fatalf("the secret is not on standard input: %q", f.stdins)
	}
	for _, q := range f.reqs {
		if slices.ContainsFunc(q.Args, func(a string) bool { return strings.Contains(a, secret) }) {
			t.Fatalf("the secret is an argument: %v", q.Args)
		}
	}
}

func TestSoftwareTakesOverAndRemovesWithoutAForm(t *testing.T) {
	m, f := softwareModel(t, i18n.German, wideWidth, 40)
	markRecipe(t, m, "demo-editor")
	send(m, "o")
	contains(t, m, "Demo-Editor an Qatlas Host übergeben?")
	send(m, "y")
	requestWith(t, f, "host", "apply", "--confirm", "--output", "json", "--", hostchange.ActionRecipeTakeOver, "demo-editor")
	send(m, "esc")
	markRecipe(t, m, "demo-viewer")
	send(m, "d")
	contains(t, m, "Demo-Betrachter entfernen?", "Entfernt wird nur, was Qatlas Host installiert hat")
	send(m, "y")
	requestWith(t, f, "host", "apply", "--confirm", "--output", "json", "--", hostchange.ActionRecipeRemove, "demo-viewer")
}

func TestSoftwareRefusesABadValueInTheForm(t *testing.T) {
	m, f := softwareModel(t, i18n.English, wideWidth, 40)
	m.sw.open = recipes.TestStackRecipeName
	send(m, seq(keys("e", "tab"), typed(" words"), keys("ctrl+s"))...)
	if m.modal != nil || m.set.form == nil {
		t.Fatalf("the form did not stay open with its problem:\n%s", m.render())
	}
	contains(t, m, "the setting greeting")
	if len(f.reqs) != 0 {
		t.Fatalf("a refused form ran %v", f.reqs)
	}
}

func TestSoftwareKeepsTheListWhenARereadFails(t *testing.T) {
	m, _ := softwareModel(t, i18n.English, wideWidth, 30)
	softwareMsg{gen: m.sw.gen, err: errors.New("boom")}.applyTo(m)
	contains(t, m, "Demo editor", "could not be read again")
	m2 := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	m2.sw.src = func(context.Context) (softwareRead, error) { return softwareRead{}, errors.New("boom") }
	send(m2, "go:software")
	contains(t, m2, "The recipes could not be read: boom")
}

func TestGoldenSoftware(t *testing.T) {
	for name, c := range map[string]struct {
		mark string
		keys []string
	}{"list": {recipes.TestRecipeName, nil}, "view": {recipes.TestStackRecipeName, keys("enter")}, "form": {recipes.TestRecipeName, keys("I")}} {
		for lname, lang := range goldenLangs {
			for size, dim := range goldenFormSizes {
				t.Run(name+"."+lname+"."+size, func(t *testing.T) {
					m, _ := softwareModel(t, lang, dim[0], dim[1])
					markRecipe(t, m, c.mark)
					send(m, c.keys...)
					screen := m.render()
					checkScreen(t, screen, dim[0], dim[1])
					checkGolden(t, "software."+name+"."+lname+"."+size+".golden", screen+"\n")
				})
			}
		}
	}
}

// The view of a recipe or a collection that is longer than the terminal is reachable to its last line.
func TestALongSoftwareViewScrollsToItsEnd(t *testing.T) {
	open := func(t *testing.T, height int) *Model {
		m, _ := softwareModel(t, i18n.English, 80, height)
		row := slices.IndexFunc(m.sw.found.rows, func(r recipeRow) bool { return r.rec.Name == recipes.TestStackRecipeName })
		rec := &m.sw.found.rows[row].rec
		for i := range 12 {
			rec.Settings = append(rec.Settings, recipe.Setting{Key: fmt.Sprintf("extra-%d", i),
				Label: recipe.Text{EN: fmt.Sprintf("Extra setting %d", i), DE: "Weitere Einstellung"}})
		}
		markRecipe(t, m, recipes.TestStackRecipeName)
		send(m, "enter")
		return m
	}
	const last = "Extra setting 11"
	top := func(m *Model) string { return strings.Split(m.softwareView(80, 10), "\n")[0] }

	m := open(t, 24)
	screen := m.render()
	if strings.Contains(screen, last) || m.scrollNote == "" || !strings.Contains(screen, m.scrollNote) {
		t.Fatalf("the screen does not say that more follows (note %q):\n%s", m.scrollNote, screen)
	}
	start := top(m)
	send(m, "end")
	contains(t, m, last)
	send(m, "home")
	for range m.sw.view.total {
		send(m, "down")
	}
	contains(t, m, last)
	if m.focus() != kittui.ZoneRows {
		t.Fatalf("scrolling moved the focus to %v", m.focus())
	}
	send(m, "home", "up")
	if m.focus() == kittui.ZoneRows || top(m) != start {
		t.Errorf("up on the first line does not lead out of the view: focus %v", m.focus())
	}

	m = open(t, 24)
	m.mouseOn = true
	m.render()
	for range m.sw.view.total {
		wheelAt(m, 10, 10, tea.MouseWheelDown)
	}
	contains(t, m, last)
	wheelAt(m, 10, 10, tea.MouseWheelUp)
	if m.sw.view.top == m.sw.view.total-m.sw.view.rows {
		t.Error("the wheel does not scroll up")
	}

	m = open(t, 60)
	contains(t, m, last)
	if m.scrollNote != "" {
		t.Errorf("a view that fits shows the position %q", m.scrollNote)
	}
}

func TestALongCollectionViewScrollsToItsEnd(t *testing.T) {
	m, _ := collectionModel(t, i18n.German, 60, 14, fakePackages{}, recipe.NewState())
	markRecipe(t, m, collectionPrefix+recipes.WebHostName)
	send(m, "enter")
	before := m.render()
	if m.scrollNote == "" {
		t.Fatalf("the screen does not say that more follows:\n%s", before)
	}
	send(m, "end")
	if after := m.render(); after == before || m.sw.view.top != m.sw.view.total-m.sw.view.rows {
		t.Fatalf("the collection does not scroll: %+v\n%s", m.sw.view, after)
	}
}
