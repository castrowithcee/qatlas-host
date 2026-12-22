package recipes

import (
	"context"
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
	if !slices.Equal(rec.Others[0], []string{"docker.io"}) || !slices.Equal(rec.Others[1], []string{"docker-ce", "docker-ce-cli", "containerd.io"}) {
		t.Fatalf("the other builds of Docker are not known: %v", rec.Others)
	}
}

type installed map[string]string

func (i installed) Installed(_ context.Context, names []string) (map[string]string, error) {
	out := map[string]string{}
	for _, n := range names {
		if v, ok := i[n]; ok {
			out[n] = v
		}
	}
	return out, nil
}

func TestDockerCEWithoutThePluginsAndDockerIoAreForeign(t *testing.T) {
	rec := DockerRecipe()
	for name, have := range map[string]installed{
		"ce without plugins": {"docker-ce": "1", "docker-ce-cli": "1", "containerd.io": "1"},
		"ce with compose":    {"docker-ce": "1", "docker-ce-cli": "1", "containerd.io": "1", "docker-compose-plugin": "1"},
		"docker.io":          {"docker.io": "1"},
	} {
		if d, err := recipe.Detect(context.Background(), have, rec, recipe.NewState()); err != nil || d.Status != recipe.Foreign {
			t.Errorf("%s: %+v %v", name, d, err)
		}
	}
	if d, _ := recipe.Detect(context.Background(), installed{"docker-ce-cli": "1"}, rec, recipe.NewState()); d.Status != recipe.Partial {
		t.Errorf("the client alone: %+v", d)
	}
}

func TestDockerSourceUsesTheReleaseOfTheHostAndTheKeyIsPinned(t *testing.T) {
	rec := DockerRecipe()
	for distro, codename := range map[string]string{"debian": "bookworm", "ubuntu": "noble"} {
		files, err := rec.Files("apt", map[string]string{recipe.HostDistro: distro, recipe.HostCodename: codename})
		if err != nil || len(files) != 3 {
			t.Fatalf("%s: %v %v", distro, files, err)
		}
		want := recipe.Head + "Types: deb\nURIs: https://download.docker.com/linux/" + distro + "\nSuites: " + codename +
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
}

func TestDockerSourceOnRHELUsesTheRepositoryOfRHELAndItsOwnPinnedKey(t *testing.T) {
	rec := DockerRecipe()
	files, err := rec.Files("dnf", nil)
	if err != nil || len(files) != 3 {
		t.Fatalf("%v %v", files, err)
	}
	want := recipe.Head + "[qhost-docker]\nname=qhost docker\nbaseurl=https://download.docker.com/linux/rhel/$releasever/$basearch/stable\n" +
		"enabled=1\ngpgcheck=1\ngpgkey=file:///etc/pki/rpm-gpg/RPM-GPG-KEY-qhost-docker\n"
	if files[0].Path != "/etc/yum.repos.d/qhost-docker.repo" || string(files[0].Content) != want {
		t.Errorf("%s: %q", files[0].Path, files[0].Content)
	}
	sum := sha256.Sum256(files[1].Content)
	// The public release key of Docker for RPMs, fingerprint 060A61C51B558A7F742B77AAC52FEB6B621E9F35: not the key of
	// the packages of Debian.
	if got := hex.EncodeToString(sum[:]); files[1].Path != "/etc/pki/rpm-gpg/RPM-GPG-KEY-qhost-docker" ||
		got != "e6c650e0700b1bf4868b693b30761b926844befc8a0acb7ac0dd9b1faf1b7423" {
		t.Errorf("the key of the repository is not the pinned RPM key: %s %s", files[1].Path, got)
	}
}

func TestDockerReportsPodmanInBothLanguagesAndKeepsTheStatus(t *testing.T) {
	rec := DockerRecipe()
	for _, pkg := range []string{"podman", "podman-docker"} {
		d, err := recipe.Detect(context.Background(), installed{pkg: "5.0"}, rec, recipe.NewState())
		if err != nil || d.Status != recipe.Missing || len(d.Versions) != 0 || len(d.Notices) != 1 {
			t.Fatalf("%s: %+v %v", pkg, d, err)
		}
		if n := d.Notices[0]; !strings.Contains(n.EN, "Podman") || !strings.Contains(n.DE, "Podman") || n.EN == n.DE {
			t.Errorf("%s: %+v", pkg, n)
		}
	}
	if d, _ := recipe.Detect(context.Background(), installed{}, rec, recipe.NewState()); len(d.Notices) != 0 {
		t.Errorf("a notice without Podman: %+v", d.Notices)
	}
}

func TestDockerPatchChangesNoSetting(t *testing.T) {
	files, err := DockerRecipe().Files("apt", map[string]string{recipe.HostDistro: "debian", recipe.HostCodename: "bookworm"})
	if err != nil {
		t.Fatal(err)
	}
	daemon := files[2]
	if daemon.Path != "/etc/docker/daemon.json" || strings.TrimSpace(string(daemon.Content)) != "{}" {
		t.Fatalf("%s %q", daemon.Path, daemon.Content)
	}
}
