package recipes

import (
	"errors"
	"io/fs"
	"regexp"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// TestStackRecipeName is the name of the container test recipe.
const TestStackRecipeName = "test-stack"

// safeEnvValue keeps a value of a setting plain in a .env file: no quote, space, $ or # that Compose reads.
var safeEnvValue = regexp.MustCompile(`^[A-Za-z0-9._/:@-]+$`)

func plainValue(v string) error {
	if !safeEnvValue.MatchString(v) {
		return errors.New("the value may have letters, digits and . _ / : @ - only")
	}
	return nil
}

// TestStackRecipe is a container recipe for the end-to-end tests: one small service from image, a setting that
// reaches the stack as a variable of its .env, and a secret that reaches it as secrets.env.
func TestStackRecipe(image string) recipe.Recipe {
	sub, err := fs.Sub(templates, "templates")
	if err != nil {
		panic(err)
	}
	return recipe.Recipe{
		Name:    TestStackRecipeName,
		Title:   recipe.Text{EN: "Test stack", DE: "Teststack"},
		Summary: recipe.Text{EN: "Runs one test container as a stack. Only for tests.", DE: "Betreibt einen Testcontainer als Stack. Nur für Tests."},
		Settings: []recipe.Setting{
			{Key: "image", Kind: tui.FieldText, Default: image, Valid: plainValue,
				Label: recipe.Text{EN: "Image", DE: "Image"}, Help: recipe.Text{EN: "The container image.", DE: "Das Container-Image."}},
			{Key: "greeting", Kind: tui.FieldText, Default: "hello", Valid: plainValue,
				Label: recipe.Text{EN: "Greeting", DE: "Begrüßung"}, Help: recipe.Text{EN: "A word the container gets.", DE: "Ein Wort, das der Container bekommt."}},
			{Key: "token", Kind: tui.FieldMasked,
				Label: recipe.Text{EN: "Token", DE: "Token"}, Help: recipe.Text{EN: "A secret, kept in secrets.env of the stack.", DE: "Ein Geheimnis, in secrets.env des Stacks."}},
		},
		Steps: []recipe.Step{recipe.Stack{Files: []recipe.StackFile{
			{Name: "compose.yaml", Template: "test-stack.compose.yaml.tmpl"},
			{Name: ".env", Template: "test-stack.env.tmpl"},
		}}},
		Templates: sub,
	}
}
