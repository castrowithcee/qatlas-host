package recipes

import (
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// testEmail is built at run time, so that no address stands as text in the source.
func testEmail() string { return strings.Join([]string{"admin", "example.org"}, "@") }

func caddyRendered(t *testing.T, email string) (compose, caddyfile string) {
	t.Helper()
	rec, ok := Default().Get(recipe.CaddyRecipeName)
	if !ok {
		t.Fatal("the Caddy recipe is missing")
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

func TestCaddyRecipePinsTheImageAndFixesTheProxyNetwork(t *testing.T) {
	compose, _ := caddyRendered(t, testEmail())
	image := regexp.MustCompile(`(?m)^    image: caddy:[0-9]+\.[0-9]+\.[0-9]+@sha256:[0-9a-f]{64}$`)
	if !image.MatchString(compose) || strings.Contains(compose, "latest") {
		t.Fatalf("the image is not pinned to a version and a digest:\n%s", compose)
	}
	if strings.Contains(compose, "docker.sock") {
		t.Errorf("the proxy has access to Docker:\n%s", compose)
	}
	for _, want := range []string{`"80:80"`, `"443:443"`, "./Caddyfile:/etc/caddy/Caddyfile:ro", "./routes:/etc/caddy/routes:ro", "./data:/data"} {
		if !strings.Contains(compose, want) {
			t.Errorf("the compose file lacks %q", want)
		}
	}
	var doc struct {
		Name     string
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
	if doc.Name != recipe.CaddyRecipeName {
		t.Errorf("project name %q", doc.Name)
	}
}

func TestCaddyfileImportsTheRoutesAndSetsTheACMEServerAndEmail(t *testing.T) {
	_, f := caddyRendered(t, testEmail())
	for _, want := range []string{"import routes/*.caddy", "acme_ca " + caddyACMEServer, `email "` + testEmail() + `"`} {
		if !strings.Contains(f, want) {
			t.Errorf("the Caddyfile lacks %q:\n%s", want, f)
		}
	}
	if strings.Index(f, "import") < strings.Index(f, "}") {
		t.Errorf("the global options must come before the routes:\n%s", f)
	}
}

func TestCaddyWithoutEmailHasNoEmailLineAndTestServerReplacesTheDefault(t *testing.T) {
	old := caddyACMEServer
	caddyACMEServer = "https://acme.test:14000/dir"
	t.Cleanup(func() { caddyACMEServer = old })
	_, f := caddyRendered(t, "")
	if strings.Contains(f, "email") || !strings.Contains(f, "acme_ca https://acme.test:14000/dir") {
		t.Errorf("%s", f)
	}
}

func TestCaddyRecipeRefusesBadEmailAndKeepsRouteFiles(t *testing.T) {
	rec, _ := Default().Get(recipe.CaddyRecipeName)
	for _, bad := range []string{"no-at-sign", "a b@example.org", "a@example.org\nimport x", `a"@example.org`} {
		if _, err := rec.Check(map[string]string{"acme-email": bad}); err == nil {
			t.Errorf("e-mail %q was accepted", bad)
		}
	}
	for _, s := range rec.Steps {
		if st, ok := s.(recipe.Stack); ok {
			if strings.Join(st.Keep, " ") != "data routes "+routes.OverrideFile {
				t.Errorf("keep: %v", st.Keep)
			}
		}
	}
}
