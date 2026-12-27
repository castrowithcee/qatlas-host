package routes

import (
	"os"
	"path/filepath"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestARouteTakesSecondPlaceBehindTheSameRuleInLabels(t *testing.T) {
	r := Route{Domain: "app.example.org", Cert: CertACME, Target: Target{Kind: KindStack, Stack: "shop", Service: "web", Port: 8080}}
	content, err := TraefikBesideLabels.Render(r, NoGateway)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		HTTP struct {
			Routers map[string]struct {
				Rule     string
				Priority int
			}
		}
	}
	if err := yaml.Unmarshal(content, &doc); err != nil {
		t.Fatal(err)
	}
	got := doc.HTTP.Routers["qhost-app.example.org"]
	// Traefik gives a rule without a priority its length.
	if got.Rule != "Host(`app.example.org`)" || got.Priority != len(got.Rule)-1 {
		t.Errorf("%+v", got)
	}
	if general := len("PathPrefix(`/`)"); got.Priority <= general {
		t.Error("a general rule in labels takes the domain over")
	}
}

func TestLabelsOnReadsWhatTraefikGets(t *testing.T) {
	const on = "providers:\n  docker:\n    endpoint: \"" + LabelsEndpoint + "\"\n"
	for name, c := range map[string]struct {
		files map[string]string
		want  bool
		bad   bool
	}{
		"no stack":          {nil, false, false},
		"on":                {map[string]string{"compose.yaml": "{}", "traefik.yml": on}, true, false},
		"file provider":     {map[string]string{"compose.yaml": "{}", "traefik.yml": "providers:\n  file: {}\n"}, false, false},
		"another socket":    {map[string]string{"compose.yaml": "{}", "traefik.yml": "providers:\n  docker: {}\n"}, false, false},
		"stack was removed": {map[string]string{"traefik.yml": on}, false, false},
		"damaged":           {map[string]string{"compose.yaml": "{}", "traefik.yml": "\t:"}, false, true},
	} {
		dir := t.TempDir()
		for f, content := range c.files {
			if err := os.WriteFile(filepath.Join(dir, f), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if got, err := LabelsOn(dir); got != c.want || (err != nil) != c.bad {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
}
