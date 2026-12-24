package recipes

import (
	"bytes"
	"errors"
	"io/fs"
	"regexp"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// traefikImage is the image of the Traefik recipe: a version and the digest of its multi-platform manifest, never
// latest. It is a variable only so that the end-to-end tests can build with another image; nothing sets it at run time.
var traefikImage = "traefik:3.8.1@sha256:e7db1d52872c35deece0a5094549bd49ff8f63f940b88b92b9fc6a48a80c729a"

// traefikACMEServer is the ACME server the certificates come from. It is no setting: a user wants Let's Encrypt, and
// only a test build points it at a test server (-ldflags -X), so that no real server is asked.
var traefikACMEServer = "https://acme-v02.api.letsencrypt.org/directory"

// acmeEmail is an address of ASCII letters, digits and . _ + - around one @; the form that Let's Encrypt takes, and
// no character that YAML reads.
var acmeEmail = regexp.MustCompile(`^[A-Za-z0-9._+-]{1,64}@[A-Za-z0-9.-]{1,190}\.[A-Za-z]{2,24}$`)

func checkACMEEmail(v string) error {
	if !acmeEmail.MatchString(v) {
		return errors.New("the e-mail address looks like name@example.org, with letters, digits and . _ + - only")
	}
	return nil
}

// proxyFS puts the image, the proxy network, the socket of the labels and the ACME server where the templates of a proxy recipe have their
// words.
type proxyFS struct {
	fs.FS
	imageWord, image, acmeServer string
}

func (f proxyFS) ReadFile(name string) ([]byte, error) {
	b, err := fs.ReadFile(f.FS, name)
	b = bytes.ReplaceAll(b, []byte(f.imageWord), []byte(f.image))
	b = bytes.ReplaceAll(b, []byte("PROXY_SUBNET"), []byte(routes.ProxySubnet))
	gateway, _ := routes.ProxyGateway()
	b = bytes.ReplaceAll(b, []byte("PROXY_GATEWAY"), []byte(gateway))
	b = bytes.ReplaceAll(b, []byte("PROXY_SOCKET_ENDPOINT"), []byte(routes.LabelsEndpoint))
	b = bytes.ReplaceAll(b, []byte("PROXY_SOCKET_DIR"), []byte(routes.LabelsSocketDir))
	return bytes.ReplaceAll(b, []byte("ACME_CA_SERVER"), []byte(f.acmeServer)), err
}

// TraefikRecipe runs Traefik as a stack with certificates from Let's Encrypt. The routes are not part of the
// recipe: qhost writes them into dynamic/ of the stack from its list of routes, and the labels of the stacks add theirs
// where the setting has them read.
func TraefikRecipe() recipe.Recipe {
	sub, err := fs.Sub(templates, "templates")
	if err != nil {
		panic(err)
	}
	return recipe.Recipe{
		Name:  recipe.TraefikRecipeName,
		Title: recipe.Text{EN: "Traefik", DE: "Traefik"},
		Summary: recipe.Text{
			EN: "A reverse proxy as a container (Traefik) that sends each domain to one of your apps over HTTPS, with certificates from Let's Encrypt. Qatlas Host writes the routes, and the Traefik labels in your compose files work too. The proxy never gets the Docker socket: Qatlas Host shows it only the containers with traefik.enable=true, without passwords.",
			DE: "Ein Reverse-Proxy als Container (Traefik), der jede Domain per HTTPS zu einer Ihrer Apps leitet, mit Zertifikaten von Let's Encrypt. Qatlas Host schreibt die Routen, und die Traefik-Labels in Ihren Compose-Dateien wirken ebenso. Der Proxy bekommt nie den Socket von Docker: Qatlas Host zeigt ihm nur die Container mit traefik.enable=true, ohne Passwörter.",
		},
		Settings: []recipe.Setting{
			{Key: "acme-email", Kind: tui.FieldText, Valid: checkACMEEmail,
				Label: recipe.Text{EN: "E-mail for Let's Encrypt", DE: "E-Mail für Let's Encrypt"},
				Help: recipe.Text{
					EN: "Let's Encrypt writes to this address when a certificate is about to expire and was not renewed. It is not a secret and stands in traefik.yml of the stack. Leave it empty to register without an address.",
					DE: "An diese Adresse schreibt Let's Encrypt, wenn ein Zertifikat abläuft und nicht erneuert wurde. Sie ist kein Geheimnis und steht in traefik.yml des Stacks. Leer lassen, um ohne Adresse zu registrieren.",
				}},
			{Key: recipe.StackLabels, Kind: tui.FieldChoice, Choices: []string{"on", "off"}, Default: "on", Older: "off",
				Label: recipe.Text{EN: "Read stack labels", DE: "Stack-Labels lesen"},
				Help: recipe.Text{
					EN: "With on, a service with the labels traefik.enable=true and a rule such as Host(`app.example.org`) is reachable over HTTPS as soon as its stack is rolled out, and its rule goes before a route of Qatlas Host for the same domain. Each stack gets a network of its own with the proxy. A stack that runs already takes part, or no longer does, from its next rollout on.",
					DE: "Mit on ist ein Dienst mit den Labels traefik.enable=true und einer Regel wie Host(`app.example.org`) per HTTPS erreichbar, sobald sein Stack ausgerollt ist, und seine Regel geht einer Route von Qatlas Host für dieselbe Domain vor. Jeder Stack bekommt ein eigenes Netz mit dem Proxy. Ein Stack, der schon läuft, macht ab seinem nächsten Ausrollen mit oder nicht mehr mit.",
				}},
		},
		// data holds the certificates, dynamic/ the files of the routes and the override file the networks of the
		// stacks that routes lead to; none is the recipe's to delete.
		Steps: []recipe.Step{recipe.Stack{Files: []recipe.StackFile{
			{Name: "compose.yaml", Template: "traefik.compose.yaml.tmpl"},
			{Name: "traefik.yml", Template: "traefik.yml.tmpl"},
		}, Keep: []string{"data", "dynamic", routes.OverrideFile}}},
		Templates: proxyFS{sub, "TRAEFIK_IMAGE", traefikImage, traefikACMEServer},
	}
}
