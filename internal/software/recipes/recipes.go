// Package recipes holds the recipes of this build as Go data, each with its templates embedded. A recipe is
// built from the blocks of package recipe only. The test recipe is part of a build only when the build asks for it.
package recipes

import (
	"embed"
	"io/fs"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

//go:embed templates
var templates embed.FS

// testPackage names the package of the test recipe. It is set at build time only (-ldflags -X), so that the
// end-to-end tests can run a real binary with a recipe for a package of the simulated host; empty, as in every
// release, it leaves the recipe out. Nothing at run time sets it.
var testPackage string

// testImage is the image of the container test recipe, set the same way; empty leaves that recipe out too.
var testImage string

// netbirdImage is the client image of the NetBird recipe: a version and the digest of its multi-platform manifest,
// never latest. It stands here, one line, so that the end-to-end tests can build with another image in its place and
// pull no real client; nothing sets it at run time.
var netbirdImage = "netbirdio/netbird:0.84.0@sha256:0095ff483b5a06b0f4e9528032e4dd28a9ec126dc2e246c2336d3a7a4d54fcbe"

// TestRecipeName is the name of the test recipe.
const TestRecipeName = "test-tool"

// Default returns the registry of the recipes of this build.
func Default() *recipe.Registry {
	reg, err := NewRegistryWith(testPackage, testImage)
	if err != nil {
		panic(err)
	}
	return reg
}

// NewRegistry returns the registry of the production recipes and, when testPackage is not empty, the test
// recipe for that package.
func NewRegistry(testPackage string) (*recipe.Registry, error) {
	return NewRegistryWith(testPackage, "")
}

// NewRegistryWith is NewRegistry that also adds the container test recipe for testImage when it is not empty.
func NewRegistryWith(testPackage, testImage string) (*recipe.Registry, error) {
	list := []recipe.Recipe{DockerRecipe(), Fail2ban(), TmuxRecipe(), Restic(), Borg(), tailscaleRecipe(), netbirdRecipe(), wireguardRecipe(), TraefikRecipe(), CaddyRecipe(), crowdsecRecipe(), FZF(), MC(), Micro(), Git(), Make(), argusRecipe(), aideRecipe()}
	if testPackage != "" {
		list = append(list, TestRecipe(testPackage))
	}
	if testImage != "" {
		list = append(list, TestStackRecipe(testImage))
	}
	return recipe.NewRegistry(list...)
}

// TestRecipe installs and removes one package and writes its settings into one file in /etc/default. It
// exists to test the framework: every kind of setting that a recipe may have, and the blocks package, file
// and verify.
func TestRecipe(pkg string) recipe.Recipe {
	sub, err := fs.Sub(templates, "templates")
	if err != nil {
		panic(err)
	}
	return recipe.Recipe{
		Name:    TestRecipeName,
		Title:   recipe.Text{EN: "Test tool", DE: "Testwerkzeug"},
		Summary: recipe.Text{EN: "Installs one test package. Only for tests.", DE: "Installiert ein Testpaket. Nur für Tests."},
		Settings: []recipe.Setting{
			{Key: "greeting", Kind: tui.FieldText, Default: "hello",
				Label: recipe.Text{EN: "Greeting", DE: "Begrüßung"},
				Help:  recipe.Text{EN: "A word the tool shows.", DE: "Ein Wort, das das Werkzeug zeigt."}},
			{Key: "mode", Kind: tui.FieldChoice, Choices: []string{"quiet", "loud"}, Default: "quiet",
				Label: recipe.Text{EN: "Mode", DE: "Modus"},
				Help:  recipe.Text{EN: "How the tool behaves.", DE: "Wie sich das Werkzeug verhält."}},
			{Key: "token", Kind: tui.FieldMasked,
				Label: recipe.Text{EN: "Token", DE: "Token"},
				Help:  recipe.Text{EN: "A secret, kept in the vault.", DE: "Ein Geheimnis, im Tresor gespeichert."}},
		},
		Steps: []recipe.Step{
			recipe.Package{Names: []string{pkg}},
			recipe.File{Path: "/etc/default/qhost-test-tool", Template: "test-tool.conf.tmpl"},
			recipe.Verify{Files: []string{"/etc/default/qhost-test-tool"}},
		},
		Templates: sub,
	}
}
