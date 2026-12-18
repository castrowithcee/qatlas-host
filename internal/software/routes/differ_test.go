package routes

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDifferingNamesOnlyMarkedFilesThatDoNotMatchTheList(t *testing.T) {
	dir := t.TempDir()
	l := List{Routes: []Route{
		{Domain: "a.example.org", Cert: CertInternal, Target: Target{Kind: KindStack, Stack: "shop", Service: "web", Port: 8080}},
		{Domain: "b.example.org", Cert: CertInternal, Target: Target{Kind: KindStack, Stack: "shop", Service: "web", Port: 8081}},
		{Domain: "h.example.org", Cert: CertInternal, Target: Target{Kind: KindHost, Port: 3000}},
	}}
	if got := Traefik.Differing(filepath.Join(dir, "none"), l, NoGateway); got != nil {
		t.Errorf("without a folder: %v", got)
	}
	if _, err := Traefik.Sync(dir, l, func() (string, error) { return "10.0.0.1", nil }); err != nil {
		t.Fatal(err)
	}
	if got := Traefik.Differing(dir, l, NoGateway); got != nil {
		t.Errorf("after a sync: %v, the file that cannot be rendered does not count", got)
	}
	for name, text := range map[string]string{
		"qhost-b.example.org.yml":   fileMarker + "\nchanged\n",
		"qhost-old.example.org.yml": fileMarker + "\n",
		"qhost-own.example.org.yml": "mine\n",
		"own.yml":                   "mine\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := Traefik.Differing(dir, l, NoGateway); !slices.Equal(got, []string{"qhost-b.example.org.yml", "qhost-old.example.org.yml"}) {
		t.Errorf("differing %v", got)
	}
}

func TestOverrideDiffers(t *testing.T) {
	dir := t.TempDir()
	l := List{Routes: []Route{{Domain: "a.example.org", Cert: CertInternal, Target: Target{Kind: KindStack, Stack: "shop", Service: "web", Port: 8080}}}}
	if OverrideDiffers(dir, "traefik", l) {
		t.Error("a missing file differs")
	}
	if _, err := SyncOverride(dir, "traefik", l); err != nil {
		t.Fatal(err)
	}
	if OverrideDiffers(dir, "traefik", l) || !OverrideDiffers(dir, "traefik", List{}) {
		t.Error("the file of the list differs, or one without a route does not")
	}
	if err := os.WriteFile(filepath.Join(dir, OverrideFile), []byte("services: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if OverrideDiffers(dir, "traefik", l) {
		t.Error("a file without the mark is named")
	}
}
