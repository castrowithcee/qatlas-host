package tui

import (
	"context"
	"os"
	"path/filepath"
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

// unreadFile is the file that only root may read in the tests of a correction that only root can tell.
const unreadFile = "/etc/demo/demo.repo"

// correctionSoftware sets the Software area of m up on a host whose test tool and test stack an older release set up:
// this release corrects both and the demo viewer not. With unread, the file that tells about the test tool cannot be
// read. The host is read from its state file, which release writes as qhost does after the correction of a recipe.
func correctionSoftware(t *testing.T, m *Model, unread bool) (release func(name string)) {
	t.Helper()
	tool, stack := recipes.TestRecipe("demo-tool"), recipes.TestStackRecipe("registry.example/demo:1")
	tool.Steps = append(slices.Clone(tool.Steps), recipe.Service{Unit: "demo-tool.service"})
	tool.Revision, tool.Corrections = 1, []recipe.Correction{{Revision: 1,
		What: recipe.Text{EN: "The tool keeps its log for a week.", DE: "Das Werkzeug behält sein Log eine Woche."}}}
	stack.Revision, stack.Corrections = 1, []recipe.Correction{{Revision: 1,
		What: recipe.Text{EN: "The container stops cleanly.", DE: "Der Container stoppt sauber."}}}
	env := pkgmgr.Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte("ID=debian\nVERSION_CODENAME=bookworm\n")}}}
	if unread {
		tool.Corrections[0].Sign = &recipe.Sign{Path: unreadFile, Text: "old"}
		// A folder in place of the file cannot be read either, whoever runs the tests.
		env.FS.(fstest.MapFS)[strings.TrimPrefix(unreadFile, "/")+"/x"] = &fstest.MapFile{}
	}
	reg, err := recipe.NewRegistry(tool, stack, demoRecipe("demo-viewer", "Demo viewer", "Demo-Betrachter"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	restore, err := hostchange.RedirectRecipeFilesForTest(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(restore)
	st := recipe.NewState().
		With("demo-viewer", &recipe.Entry{Origin: recipe.OriginInstalled, Version: "2.0-1", Packages: []string{"demo-viewer"}}).
		With(recipes.TestRecipeName, &recipe.Entry{Origin: recipe.OriginInstalled, Version: "1.0-1", Packages: []string{"demo-tool"},
			Settings: map[string]string{"greeting": "hi", "mode": "loud"}}).
		With(recipes.TestStackRecipeName, &recipe.Entry{Origin: recipe.OriginInstalled, Settings: map[string]string{"greeting": "hi"}})
	write := func() {
		data, err := st.Marshal()
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, "qhost-etc", "recipes.json"), data, 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	write()
	m.sw.src = func(ctx context.Context) (softwareRead, error) {
		found, err := detectRecipes(ctx, reg, fakePackages{"demo-tool": "1.0-1", "demo-viewer": "2.0-1"}, st, "apt")
		for i, r := range found.rows {
			found.rows[i].pending = r.rec.Pending(r.det, st, env)
		}
		return found, err
	}
	r := hostchange.NewRegistry()
	if err := hostchange.RegisterRecipeActions(r, hostchange.RecipeHost{Env: env, Recipes: reg}); err != nil {
		t.Fatal(err)
	}
	m.hostReg = r
	return func(name string) {
		e := st.Recipes[name]
		e.Revision = 1
		st = st.With(name, &e)
		write()
	}
}

func correctionModel(t *testing.T, lang i18n.Lang, width, height int, unread bool) (*Model, *fakeRoot, func(string)) {
	t.Helper()
	m, f := softwareModel(t, lang, width, height)
	release := correctionSoftware(t, m, unread)
	drain(m, m.readSoftware())
	return m, f, release
}

func TestSoftwareShowsACorrectionOnlyWhereThereIsOne(t *testing.T) {
	for lang, want := range map[i18n.Lang]struct{ list, head, change, tool, stack string }{
		i18n.English: {"correction ready", "Correction of this release", "The tool keeps its log for a week.", "Restarts: demo-tool.service", "Restarts: stack test-stack"},
		i18n.German:  {"Korrektur bereit", "Korrektur dieses Release", "Das Werkzeug behält sein Log eine Woche.", "Startet neu: demo-tool.service", "Startet neu: Stack test-stack"},
	} {
		t.Run(string(lang), func(t *testing.T) {
			m, _, _ := correctionModel(t, lang, wideWidth, 40, false)
			if got := strings.Count(m.render(), want.list); got != 2 {
				t.Fatalf("%d recipes with %q, want 2:\n%s", got, want.list, m.render())
			}
			m.sw.open = recipes.TestRecipeName
			contains(t, m, want.list, want.head, want.change, want.tool)
			m.sw.open = recipes.TestStackRecipeName
			contains(t, m, want.stack)
			m.sw.open = "demo-viewer"
			if screen := m.render(); strings.Contains(screen, want.list) || strings.Contains(screen, want.head) {
				t.Fatalf("a recipe without a correction shows one:\n%s", screen)
			}
			m.sw.open = ""
			markRecipe(t, m, "demo-viewer")
			send(m, "F")
			if m.modal != nil {
				t.Fatalf("a recipe without a correction asks:\n%s", m.render())
			}
		})
	}
}

func TestSoftwareCorrectsAfterTheQuestionAndTheHintGoes(t *testing.T) {
	m, f, release := correctionModel(t, i18n.English, wideWidth, 40, false)
	f.reports = func(argv []string) string {
		if slices.Contains(argv, hostchange.ActionRecipeCorrect) {
			release(recipes.TestRecipeName)
		}
		return appliedReport(hostchange.ActionRecipeCorrect)
	}
	markRecipe(t, m, recipes.TestRecipeName)
	send(m, "F")
	if m.set.form != nil {
		t.Fatal("the correction asks for settings again")
	}
	contains(t, m, "Apply the correction of Test tool?", "stored settings stay as they are.", "The tool keeps its log for a week.",
		"Restarts: demo-tool.service", "/etc/default/qhost-test-tool")
	if len(f.reqs) != 0 {
		t.Fatalf("something ran before the answer: %v", f.reqs)
	}
	send(m, "y")
	requestWith(t, f, "host", "apply", "--confirm", "--output", "json", "--", hostchange.ActionRecipeCorrect, recipes.TestRecipeName)
	send(m, "esc")
	if r, _ := m.recipeNamed(recipes.TestRecipeName); r.pending.State() != "" || strings.Count(m.render(), "correction ready") != 1 {
		t.Fatalf("the hint stayed:\n%s", m.render())
	}
}

func TestSoftwareCorrectionAsksBeforeItReplacesAChangeByHand(t *testing.T) {
	m, f, release := correctionModel(t, i18n.English, wideWidth, 40, false)
	f.reports = func(argv []string) string {
		if !slices.Contains(argv, replaceDemo) {
			return changedReport(false)
		}
		release(recipes.TestRecipeName)
		return appliedReport(hostchange.ActionRecipeCorrect)
	}
	markRecipe(t, m, recipes.TestRecipeName)
	send(m, "F", "y")
	contains(t, m, "Replace the files that were changed by hand?", "-mine = 1", "+theirs = 2", "$ ")
	send(m, "y")
	requestWith(t, f, "host", "apply", "--confirm", "--output", "json", "--", hostchange.ActionRecipeCorrect, recipes.TestRecipeName, replaceDemo)
	if r, _ := m.recipeNamed(recipes.TestRecipeName); r.pending.State() != "" {
		t.Fatalf("the hint stayed: %+v", r.pending)
	}
}

func TestSoftwareSaysWhereOnlyRootCanTellOfACorrection(t *testing.T) {
	for lang, want := range map[i18n.Lang][2]string{
		i18n.English: {"check as root", "Only root can tell whether this release corrects something here"},
		i18n.German:  {"als root prüfen", "Erst root kann prüfen, ob dieses Release hier etwas korrigiert"},
	} {
		t.Run(string(lang), func(t *testing.T) {
			m, _, _ := correctionModel(t, lang, wideWidth, 40, true)
			contains(t, m, want[0])
			m.sw.open = recipes.TestRecipeName
			contains(t, m, want[0], want[1], unreadFile)
			send(m, "F")
			if m.modal == nil {
				t.Fatalf("no question: %s", m.failure)
			}
			contains(t, m, want[1])
		})
	}
}

func TestGoldenSoftwareCorrection(t *testing.T) {
	for name, c := range map[string]struct {
		unread bool
		keys   []string
	}{"list": {}, "view": {keys: keys("enter")}, "ask": {keys: keys("F")}, "asroot": {unread: true, keys: keys("enter")}} {
		for lname, lang := range goldenLangs {
			for size, dim := range goldenFormSizes {
				t.Run(name+"."+lname+"."+size, func(t *testing.T) {
					m, _, _ := correctionModel(t, lang, dim[0], dim[1], c.unread)
					markRecipe(t, m, recipes.TestRecipeName)
					send(m, c.keys...)
					screen := m.render()
					checkScreen(t, screen, dim[0], dim[1])
					checkGolden(t, "software.correction."+name+"."+lname+"."+size+".golden", screen+"\n")
				})
			}
		}
	}
}
