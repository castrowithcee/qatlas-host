package recipes

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

func traefikRendered(t *testing.T, email string) (compose, static string) {
	t.Helper()
	return traefikWith(t, map[string]string{"acme-email": email})
}

func traefikWith(t *testing.T, given map[string]string) (compose, static string) {
	t.Helper()
	rec, ok := Default().Get(recipe.TraefikRecipeName)
	if !ok {
		t.Fatal("the Traefik recipe is missing")
	}
	values, err := rec.Check(given)
	if err != nil {
		t.Fatal(err)
	}
	files, err := rec.Files("apt", values)
	if err != nil || len(files) != 2 {
		t.Fatalf("%+v %v", files, err)
	}
	return string(files[0].Content), string(files[1].Content)
}

// withoutLabels is what every release wrote before the proxy could read labels, with the image left out.
const withoutLabels = `# Written by qhost.
# If you change this file by hand, qhost shows the difference and asks before it replaces or removes it.
name: traefik
services:
  traefik:
    image: IMAGE
    restart: unless-stopped
    ports:
      - "80:80"
      - "443:443"
    volumes:
      - ./traefik.yml:/etc/traefik/traefik.yml:ro
      - ./dynamic:/etc/traefik/dynamic:ro
      # Certificates of the ACME server: the data folder of the stack, which Git never holds.
      - ./data:/data
# The subnet is fixed so that the firewall rule for services on the host, which lets in only this network, stays right
# when the network is made again. The gateway is the host, as the proxy reaches it.
networks:
  default:
    ipam:
      config:
        - subnet: 10.213.42.0/24
          gateway: 10.213.42.1
---
# Written by qhost. The routes are the files in dynamic/, which qhost writes; there is no Docker provider and no
# Docker socket here.
# If you change this file by hand, qhost shows the difference and asks before it replaces or removes it.
entryPoints:
  web:
    address: ":80"
    http:
      redirections:
        entryPoint:
          to: websecure
          scheme: https
  websecure:
    address: ":443"
providers:
  file:
    directory: /etc/traefik/dynamic
    watch: true
certificatesResolvers:
  letsencrypt:
    acme:
      storage: /data/acme.json
      caServer: https://acme-v02.api.letsencrypt.org/directory
      httpChallenge:
        entryPoint: web
`

// An installation that stored no value keeps its files byte for byte, so that an update shows no change by hand.
func TestTraefikOfAnEarlierReleaseKeepsItsFiles(t *testing.T) {
	rec, _ := Default().Get(recipe.TraefikRecipeName)
	for _, stored := range []map[string]string{nil, {recipe.StackLabels: "off"}} {
		compose, static := traefikWith(t, rec.Stored(stored))
		if got := strings.Replace(compose, traefikImage, "IMAGE", 1) + "---\n" + static; got != withoutLabels {
			t.Errorf("%v changes the files:\n%s", stored, got)
		}
	}
	if values, _ := rec.Check(nil); values[recipe.StackLabels] != "on" {
		t.Error("a new installation does not read labels")
	}
}

func TestTraefikReadsLabelsOverTheFilterOnly(t *testing.T) {
	compose, static := traefikRendered(t, "")
	if !strings.Contains(compose, "      - "+routes.LabelsSocketDir+":"+routes.LabelsSocketDir+":ro\n") || strings.Contains(compose, "docker.sock") {
		t.Errorf("the proxy mounts something else than the folder of the filter:\n%s", compose)
	}
	var doc struct {
		EntryPoints map[string]struct {
			AsDefault bool `yaml:"asDefault"`
			HTTP      struct {
				TLS struct {
					CertResolver string `yaml:"certResolver"`
				}
			}
		} `yaml:"entryPoints"`
		Providers struct {
			Docker map[string]any
			File   map[string]any
		}
	}
	if err := yaml.Unmarshal([]byte(static), &doc); err != nil {
		t.Fatalf("%v\n%s", err, static)
	}
	if d := doc.Providers.Docker; len(d) != 2 || d["endpoint"] != "unix:///run/qhost-traefik/docker.sock" || d["exposedByDefault"] != false || len(doc.Providers.File) != 2 {
		t.Errorf("providers %+v", doc.Providers)
	}
	if e := doc.EntryPoints["websecure"]; !e.AsDefault || e.HTTP.TLS.CertResolver != "letsencrypt" || doc.EntryPoints["web"].AsDefault {
		t.Errorf("a router with a rule alone gets no HTTPS: %+v", doc.EntryPoints)
	}
	dir := t.TempDir()
	for name, content := range map[string]string{"compose.yaml": compose, "traefik.yml": static} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if on, err := routes.LabelsOn(dir); err != nil || !on {
		t.Errorf("the configuration is not recognized: %v %v", on, err)
	}
}

func TestTraefikRecipePinsTheImageAndGivesNoDockerAccess(t *testing.T) {
	compose, static := traefikWith(t, map[string]string{recipe.StackLabels: "off"})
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
	_, static := traefikWith(t, map[string]string{"acme-email": "admin@example.org", recipe.StackLabels: "off"})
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
