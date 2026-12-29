package tui

import (
	"context"
	"testing"
	"testing/fstest"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// setupOpen starts the first setup on the invented host h behind the sudo of acting, as root, and runs steps. The
// root hook only records: nothing runs.
func setupOpen(acting int, h *fakeSetup, steps func(*testing.T, *Model)) func(*testing.T, *Model) {
	return func(t *testing.T, m *Model) {
		rootHost(m)
		f := &fakeRoot{root: true, reports: func(argv []string) string { return `{"journal_id":"demo-trial"}` }}
		m.root = f.hook()
		m.startFirstSetup(h.source(acting))
		drain(m, m.showSecurity())
		steps(t, m)
	}
}

// collectionOpen opens the Software area on invented packages, with the install recipes of a web host.
func collectionOpen(t *testing.T, m *Model) {
	reg, err := recipe.NewRegistry(recipes.DockerRecipe(), recipes.TraefikRecipe(), recipes.CaddyRecipe(), recipes.Fail2ban())
	if err != nil {
		t.Fatal(err)
	}
	cols, err := recipe.NewCollections(reg, recipes.WebHost())
	if err != nil {
		t.Fatal(err)
	}
	personHost(m)
	st := recipe.NewState()
	m.sw.src = func(ctx context.Context) (softwareRead, error) {
		found, err := detectRecipes(ctx, reg, fakePackages{}, st, "apt")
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
	markRecipe(t, m, collectionPrefix+recipes.WebHostName)
	send(m, "I")
}

// securedBasics is a secured host whose firewall, bans and updates are on, so only the parts of qhost are left.
func securedBasics() firstsetup.State {
	st := openBasics(securedHost(24680))
	st.UFW, st.BanTool, st.Auto.Active = true, "fail2ban", true
	return st
}

// setupDialogCases are the forms and questions of the first setup, of the file and the profile, and of the collections.
func setupDialogCases() []screenCase {
	pasted := func(data func(*testing.T) []byte) func(*testing.T, *Model) {
		return func(t *testing.T, m *Model) {
			send(m, "p")
			m.submitFsFile(m.set.form, map[kittui.FieldID]kittui.FormValue{fieldFsFile: {Text: string(data(t))}})
		}
	}
	return []screenCase{
		{id: "title:title.firstsetupadmin", window: true, open: setupOpen(0, &fakeSetup{st: freshHost()}, func(_ *testing.T, m *Model) {
			send(m, "enter")
		})},
		{id: "title:title.fsareas", window: true, open: setupOpen(1001, &fakeSetup{st: securedBasics()}, func(_ *testing.T, m *Model) {
			send(m, "enter")
		})},
		{id: "title:title.fsfile", window: true, open: setupOpen(0, &fakeSetup{st: freshHost()}, func(_ *testing.T, m *Model) {
			send(m, "p")
		})},
		{id: "title:title.fsfilepassword", window: true, open: setupOpen(0, &fakeSetup{st: freshHost()},
			pasted(func(t *testing.T) []byte { return setupFile(t, fileAdminNo, fileSSH) }))},
		{id: "title:title.fsprofile", window: true, open: setupOpen(1001, &fakeSetup{st: openBasics(securedHost(22)), login: 22},
			func(_ *testing.T, m *Model) { send(m, "P") })},
		{id: "title:setup.title", window: true, open: func(_ *testing.T, m *Model) {
			rootHost(m)
			m.deploy, m.notSetUp = newFakeDeploy(), true
			send(m, "go:stacks", "O")
		}},
		{id: "title:title.areas", window: true, open: func(_ *testing.T, m *Model) {
			rootHost(m)
			m.deploy = instanceDeploy()
			m.readChoice()
			send(m, "tab:platform/areas", "pick:next", "ctrl+s")
		}},
		{id: "title:title.collection", window: true, open: collectionOpen},
	}
}
