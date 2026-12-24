package recipes

import (
	"io/fs"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// caddyImage is the image of the Caddy recipe: a version and the digest of its multi-platform manifest, never
// latest. It is a variable only so that the end-to-end tests can build with another image; nothing sets it at run time.
var caddyImage = "caddy:2.11.9@sha256:05d7be1eb161002c57802c6e55758fb833decec4de0ad085a91306d42c7dba41"

// caddyACMEServer is the ACME server the certificates come from. It is no setting: a user wants Let's Encrypt, and
// only a test build points it at a test server (-ldflags -X), so that no real server is asked.
var caddyACMEServer = "https://acme-v02.api.letsencrypt.org/directory"

// CaddyRecipe runs Caddy as a stack with certificates from Let's Encrypt. The routes are not part of the recipe:
// qhost writes them into routes/ of the stack from its list of routes and has Caddy reload them.
func CaddyRecipe() recipe.Recipe {
	sub, err := fs.Sub(templates, "templates")
	if err != nil {
		panic(err)
	}
	return recipe.Recipe{
		Name:  recipe.CaddyRecipeName,
		Title: recipe.Text{EN: "Caddy", DE: "Caddy"},
		Summary: recipe.Text{
			EN: "A reverse proxy as a container (Caddy) that sends each domain to one of your apps over HTTPS, with certificates from Let's Encrypt. Qatlas Host writes the routes and has Caddy reload them. The proxy gets no access to Docker. An alternative to Traefik: both serve the same routes.",
			DE: "Ein Reverse-Proxy als Container (Caddy), der jede Domain per HTTPS zu einer Ihrer Apps leitet, mit Zertifikaten von Let's Encrypt. Qatlas Host schreibt die Routen und lässt Caddy sie neu laden, der Proxy bekommt keinen Zugriff auf Docker. Eine Alternative zu Traefik: beide bedienen dieselben Routen.",
		},
		Settings: []recipe.Setting{
			{Key: "acme-email", Kind: tui.FieldText, Valid: checkACMEEmail,
				Label: recipe.Text{EN: "E-mail for Let's Encrypt", DE: "E-Mail für Let's Encrypt"},
				Help: recipe.Text{
					EN: "Let's Encrypt writes to this address when a certificate is about to expire and was not renewed. It is not a secret and stands in the Caddyfile of the stack. Leave it empty to register without an address.",
					DE: "An diese Adresse schreibt Let's Encrypt, wenn ein Zertifikat abläuft und nicht erneuert wurde. Sie ist kein Geheimnis und steht im Caddyfile des Stacks. Leer lassen, um ohne Adresse zu registrieren.",
				}},
		},
		// data holds the certificates, routes/ the files of the routes and the override file the networks of the
		// stacks that routes lead to; none is the recipe's to delete.
		Steps: []recipe.Step{recipe.Stack{Files: []recipe.StackFile{
			{Name: "compose.yaml", Template: "caddy.compose.yaml.tmpl"},
			{Name: "Caddyfile", Template: "Caddyfile.tmpl"},
		}, Keep: []string{"data", "routes", routes.OverrideFile}}},
		Templates: proxyFS{sub, "CADDY_IMAGE", caddyImage, caddyACMEServer},
	}
}
