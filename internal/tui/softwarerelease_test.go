package tui

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// argusModel is softwareModel on the recipe of Qatlas Argus alone, with the state st.
func argusModel(t *testing.T, lang i18n.Lang, width, height int, st recipe.State) (*Model, *fakeRoot) {
	t.Helper()
	m, f := softwareModel(t, lang, width, height)
	argus, _ := recipes.Default().Get(recipes.ArgusRecipeName)
	reg, err := recipe.NewRegistry(argus)
	if err != nil {
		t.Fatal(err)
	}
	found, err := detectRecipes(context.Background(), reg, fakePackages{}, st, "apt")
	if err != nil {
		t.Fatal(err)
	}
	m.hostReg = hostchange.NewRegistry()
	host := hostchange.RecipeHost{Env: pkgmgr.Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte("ID=debian\nVERSION_CODENAME=bookworm\n")}}},
		Recipes: reg}
	if err := hostchange.RegisterRecipeActions(m.hostReg, host); err != nil {
		t.Fatal(err)
	}
	softwareMsg{gen: m.sw.gen, found: found}.applyTo(m)
	markRecipe(t, m, recipes.ArgusRecipeName)
	return m, f
}

// ledArgus is the state of an argus that qhost installed for ben.
func ledArgus() recipe.State {
	return recipe.NewState().With(recipes.ArgusRecipeName,
		&recipe.Entry{Origin: recipe.OriginInstalled, Version: "1.0.0", Settings: map[string]string{"user": "ben"}})
}

func TestAReleaseOffersTheUsersOfTheHost(t *testing.T) {
	m, _ := argusModel(t, i18n.English, wideWidth, 40, recipe.NewState())
	send(m, "I")
	contains(t, m, "the administrator who confirms")
	rec, _ := m.recipeNamed(recipes.ArgusRecipeName)
	s := rec.rec.Settings[0]
	if got, want := m.recipeHostUsers(s), []string{"ada", "ben", "cleo"}; !slices.Equal(got, want) {
		t.Fatalf("users %v, want %v", got, want)
	}
	field := m.releaseUserField(rec.rec, s, kittui.FormField{Kind: kittui.FieldText, Value: kittui.FormValue{Text: "ben"}})
	if field.Kind != kittui.FieldChoice || field.Value.Choice != "ben" || field.Choices[0].ID != confirmingUser {
		t.Fatalf("field %+v", field)
	}
	for choice, want := range map[kittui.ChoiceID]string{confirmingUser: "", "ben": "ben"} {
		if got := formSettingValue(s, kittui.FormValue{Choice: choice}); got != want {
			t.Errorf("choice %q: %q, want %q", choice, got, want)
		}
	}
}

func TestAReleaseKeepsATextFieldWithoutReadableUsers(t *testing.T) {
	m, _ := argusModel(t, i18n.English, wideWidth, 40, recipe.NewState())
	accounts := testAccounts(false)
	accounts.PasswdPath += ".gone"
	m.accounts, m.sys.loaded = accounts, false
	rec, _ := m.recipeNamed(recipes.ArgusRecipeName)
	field := m.releaseUserField(rec.rec, rec.rec.Settings[0], kittui.FormField{Kind: kittui.FieldText})
	if field.Kind != kittui.FieldText {
		t.Fatalf("field %+v", field)
	}
}

func TestAReleaseNamesItsSourceAndSpeaksOfTheProgram(t *testing.T) {
	m, f := argusModel(t, i18n.English, wideWidth, 40, ledArgus())
	var actions []kittui.ActionID
	for _, h := range m.recipeHints() {
		actions = append(actions, h.Action)
	}
	if slices.Contains(actions, actEdit) || !slices.Contains(actions, actRemove) {
		t.Fatalf("actions %v", actions)
	}
	send(m, "enter")
	screen := flat(m.render())
	for _, want := range []string{"Repository: castrowithcee/qatlas-argus", "User: ben", "Program: /home/ben/.local/bin/qargus"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the view lacks %q:\n%s", want, screen)
		}
	}
	if strings.Contains(screen, "package") {
		t.Errorf("the view speaks of packages:\n%s", screen)
	}
	send(m, "d")
	screen = flat(m.render())
	if !strings.Contains(screen, "Only the program") || strings.Contains(screen, "package") {
		t.Errorf("the question does not speak of the program:\n%s", screen)
	}
	send(m, "y")
	requestWith(t, f, "host", "apply", "--confirm", "--output", "json", "--", hostchange.ActionRecipeRemove, recipes.ArgusRecipeName)
}

func TestGoldenSoftwareRelease(t *testing.T) {
	for name, c := range map[string]struct {
		st   recipe.State
		keys []string
	}{"view": {ledArgus(), keys("enter")}, "form": {recipe.NewState(), keys("I")}} {
		for lname, lang := range goldenLangs {
			for size, dim := range goldenFormSizes {
				t.Run(name+"."+lname+"."+size, func(t *testing.T) {
					m, _ := argusModel(t, lang, dim[0], dim[1], c.st)
					send(m, c.keys...)
					screen := m.render()
					checkScreen(t, screen, dim[0], dim[1])
					checkGolden(t, "software.release."+name+"."+lname+"."+size+".golden", screen+"\n")
				})
			}
		}
	}
}
