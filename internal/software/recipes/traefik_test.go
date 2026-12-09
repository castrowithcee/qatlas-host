package recipes

import (
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

func traefikRendered(t *testing.T, email string) (compose, static string) {
	t.Helper()
	rec, ok := Default().Get(recipe.TraefikRecipeName)
	if !ok {
		t.Fatal("the Traefik recipe is missing")
	}
	values, err := rec.Check(map[string]string{"acme-email": email})
	if err != nil {
		t.Fatal(err)
	}
	files, err := rec.Files("apt", values)
	if err != nil || len(files) != 2 {
		t.Fatalf("%+v %v", files, err)
	}
	return string(files[0].Content), string(files[1].Content)
}

func TestTraefikRecipePinsTheImageAndGivesNoDockerAccess(t *testing.T) {
	compose, static := traefikRendered(t, "admin@example.org")
	image := regexp.MustCompile(`(?m)^    image: traefik:[0-9]+\.[0-9]+\.[0-9]+@sha256:[0-9a-f]{64}$`)
	if !image.MatchString(compose) || strings.Contains(compose, "latest") {
		t.Fatalf("the image is not pinned to a version and a digest:\n%s", compose)
	}
	for _, text := range []string{compose, static} {
		if strings.Contains(text, "docker.sock") || strings.Contains(text, "docker:") {
			t.Errorf("the proxy has access to Docker:\n%s", text)
		}
	}
	for _, want := range []string{`"80:80"`, `"443:443"`, "./dynamic:/etc/traefik/dynamic:ro", "./data:/data"} {
		if !strings.Contains(compose, want) {
			t.Errorf("the compose file lacks %q", want)
		}
	}
	var doc struct {
		Networks struct {
			Default struct {
				IPAM struct {
					Config []struct{ Subnet, Gateway string }
				}
			}
		}
	}
	if err := yaml.Unmarshal([]byte(compose), &doc); err != nil {
		t.Fatalf("compose: %v", err)
	}
	gw, _ := routes.ProxyGateway()
	if c := doc.Networks.Default.IPAM.Config; len(c) != 1 || c[0].Subnet != routes.ProxySubnet || c[0].Gateway != gw {
		t.Errorf("the network of the proxy is not fixed to %s via %s:\n%s", routes.ProxySubnet, gw, compose)
	}
}

func TestTraefikStaticConfigurationHasTheFileProviderAndACME(t *testing.T) {
	_, static := traefikRendered(t, "admin@example.org")
	var doc struct {
		EntryPoints map[string]struct {
			Address string
			HTTP    struct {
				Redirections struct {
					EntryPoint struct{ To, Scheme string } `yaml:"entryPoint"`
				}
			}
		} `yaml:"entryPoints"`
		Providers map[string]struct {
			Directory string
			Watch     bool
		}
		CertificatesResolvers map[string]struct {
			ACME struct {
				Email, Storage string
				CAServer       string `yaml:"caServer"`
			}
		} `yaml:"certificatesResolvers"`
	}
	if err := yaml.Unmarshal([]byte(static), &doc); err != nil {
		t.Fatalf("%v\n%s", err, static)
	}
	if len(doc.Providers) != 1 || doc.Providers["file"].Directory != "/etc/traefik/dynamic" || !doc.Providers["file"].Watch {
		t.Errorf("providers: %+v", doc.Providers)
	}
	if doc.EntryPoints["web"].Address != ":80" || doc.EntryPoints["websecure"].Address != ":443" {
		t.Errorf("entry points: %+v", doc.EntryPoints)
	}
	if r := doc.EntryPoints["web"].HTTP.Redirections.EntryPoint; r.To != "websecure" || r.Scheme != "https" {
		t.Errorf("redirect: %+v", r)
	}
	acme := doc.CertificatesResolvers["letsencrypt"].ACME
	if acme.Email != "admin@example.org" || acme.Storage != "/data/acme.json" || acme.CAServer != traefikACMEServer {
		t.Errorf("acme: %+v", acme)
	}
}

func TestTraefikWithoutEmailRendersValidYAMLAndTestServerReplacesTheDefault(t *testing.T) {
	old := traefikACMEServer
	traefikACMEServer = "https://acme.test:14000/dir"
	t.Cleanup(func() { traefikACMEServer = old })
	_, static := traefikRendered(t, "")
	if strings.Contains(static, "email") || !strings.Contains(static, "caServer: https://acme.test:14000/dir") {
		t.Errorf("%s", static)
	}
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(static), &doc); err != nil {
		t.Fatal(err)
	}
}

func TestTraefikRecipeRefusesBadEmail(t *testing.T) {
	rec, _ := Default().Get(recipe.TraefikRecipeName)
	for _, bad := range []string{"no-at-sign", "a b@example.org", "a@example.org\nx: y", `a"@example.org`, "a@b", "a@example.org#"} {
		if _, err := rec.Check(map[string]string{"acme-email": bad}); err == nil {
			t.Errorf("e-mail %q was accepted", bad)
		}
	}
}
