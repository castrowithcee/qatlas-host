package recipes

import (
	"errors"
	"regexp"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// ArgusRecipeName is the name of the recipe of Qatlas Argus.
const ArgusRecipeName = "argus"

// argusKeys may sign a release of Qatlas Argus. A successor key is added before a rotation.
var argusKeys = []string{"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAID7C35kD1CJs5ca479uxjsVCm8apV1nbQ8HxXrs8UL6t"}

// extraArgusKey is a further key, one authorized_keys line. It is set at build time only, so that the end-to-end tests
// can run a real binary against test releases; empty, as in every release, it adds none.
var extraArgusKey string

var userName = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)

// argusRecipe installs Qatlas Argus for one user, the only way its service supports. It sets up neither that service nor
// lingering: qargus does the first itself and names the second.
func argusRecipe() recipe.Recipe {
	keys := argusKeys
	if extraArgusKey != "" {
		keys = append(keys[:len(keys):len(keys)], extraArgusKey)
	}
	return recipe.Recipe{
		Name:  ArgusRecipeName,
		Title: recipe.Text{EN: "Qatlas Argus", DE: "Qatlas Argus"},
		Summary: recipe.Text{
			EN: "Installs Qatlas Argus (qargus) for one user, which makes a codebase and its tests visible and runs the tests on this host. Qatlas Host checks the signature of the release. qargus updates itself and sets up its service itself.",
			DE: "Installiert Qatlas Argus (qargus) für einen Benutzer. Es macht eine Codebasis und ihre Tests sichtbar und führt die Tests auf diesem Host aus. Qatlas Host prüft die Signatur des Releases. qargus aktualisiert sich selbst und richtet seinen Dienst selbst ein.",
		},
		Settings: []recipe.Setting{{
			Key: "user", Kind: tui.FieldText,
			Label: recipe.Text{EN: "User", DE: "Benutzer"},
			Help: recipe.Text{
				EN: "The user who runs the tests. The program goes to ~/.local/bin of this user, never to root. Empty means the administrator who confirms the change.",
				DE: "Der Benutzer, der die Tests ausführt. Das Programm kommt nach ~/.local/bin dieses Benutzers, nie zu root. Leer heißt der Administrator, der die Änderung bestätigt.",
			},
			Valid: func(v string) error {
				if !userName.MatchString(v) || v == "root" {
					return errors.New("the value is not the name of a user other than root")
				}
				return nil
			},
		}},
		Steps: []recipe.Step{recipe.Release{
			Repository: "castrowithcee/qatlas-argus", Program: "qargus",
			Namespace: "qargus-release", Keys: keys,
			Man: []string{"qargus.1"}, UserSetting: "user",
			Unit: "qargus.service", UnitRemove: "qargus service remove",
		}},
	}
}
