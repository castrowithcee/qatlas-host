package recipes

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

func TestDockerRecipeIsRegisteredAndNamesDockerCE(t *testing.T) {
	rec, ok := Default().Get(DockerRecipeName)
	if !ok {
		t.Fatal("the recipe Docker is not registered")
	}
	want := []string{"docker-ce", "docker-ce-cli", "containerd.io", "docker-buildx-plugin", "docker-compose-plugin"}
	if !slices.Equal(rec.Packages(), want) || !slices.Equal(rec.Units(), []string{"docker.service"}) {
		t.Fatalf("%v %v", rec.Packages(), rec.Units())
	}
	if !slices.Equal(rec.Others[0], []string{"docker.io"}) {
		t.Fatalf("the distribution's Docker is not known: %v", rec.Others)
	}
}

func TestDockerSourceUsesTheReleaseOfTheHostAndTheKeyIsPinned(t *testing.T) {
	rec := DockerRecipe()
	for distro, codename := range map[string]string{"debian": "bookworm", "ubuntu": "noble"} {
		files, err := rec.Files("apt", map[string]string{recipe.HostDistro: distro, recipe.HostCodename: codename})
		if err != nil || len(files) != 3 {
			t.Fatalf("%s: %v %v", distro, files, err)
		}
		want := "Types: deb\nURIs: https://download.docker.com/linux/" + distro + "\nSuites: " + codename +
			"\nComponents: stable\nSigned-By: /etc/apt/keyrings/qhost-docker.asc\n"
		if files[0].Path != "/etc/apt/sources.list.d/qhost-docker.sources" || string(files[0].Content) != want {
			t.Errorf("%s: %q", distro, files[0].Content)
		}
	}
	files, _ := rec.Files("apt", map[string]string{recipe.HostDistro: "debian", recipe.HostCodename: "bookworm"})
	sum := sha256.Sum256(files[1].Content)
	// The public release key of Docker, fingerprint 9DC858229FC7DD38854AE2D88D81803C0EBFCD88.
	if got := hex.EncodeToString(sum[:]); got != "1500c1f56fa9e26b9b8f42452a553675796ade0807cdce11975eb98170b3a570" {
		t.Errorf("the key changed: %s", got)
	}
	if _, err := rec.Files("apt", nil); !errors.Is(err, recipe.ErrUnknownRelease) {
		t.Errorf("a host without release facts got a source: %v", err)
	}
	if _, err := rec.Files("dnf", nil); !errors.Is(err, recipe.ErrNoSource) {
		t.Errorf("dnf: %v", err)
	}
}

func TestDockerPatchIsAnObjectWithoutIptablesOff(t *testing.T) {
	files, err := DockerRecipe().Files("apt", map[string]string{recipe.HostDistro: "debian", recipe.HostCodename: "bookworm"})
	if err != nil {
		t.Fatal(err)
	}
	daemon := files[2]
	if daemon.Path != "/etc/docker/daemon.json" || strings.Contains(string(daemon.Content), "iptables") {
		t.Fatalf("%s %q", daemon.Path, daemon.Content)
	}
}
