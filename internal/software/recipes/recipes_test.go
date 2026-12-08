package recipes

import (
	"bytes"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

func TestProductionHasNoTestRecipe(t *testing.T) {
	if testPackage != "" {
		t.Fatal("the test package is set in a normal build")
	}
	if _, ok := Default().Get(TestRecipeName); ok {
		t.Fatal("the test recipe is registered without the build setting")
	}
	if _, ok := Default().Get(TestStackRecipeName); ok || testImage != "" {
		t.Fatal("the container test recipe is registered without the build setting")
	}
}

func TestTestStackRecipeRendersItsSettingsIntoTheStack(t *testing.T) {
	reg, err := NewRegistryWith("", "registry.example.test/demo/app:1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	rec, ok := reg.Get(TestStackRecipeName)
	if !ok {
		t.Fatal("the container test recipe is missing")
	}
	values, err := rec.Check(map[string]string{"greeting": "hi"})
	if err != nil {
		t.Fatal(err)
	}
	files, err := rec.Files("apt", values)
	if err != nil || len(files) != 2 || files[1].Path != "/srv/qhost/stacks/test-stack/.env" ||
		string(files[1].Content) != "# Written by qhost.\nIMAGE=registry.example.test/demo/app:1.0.0\nGREETING=hi\n" {
		t.Fatalf("%+v %v", files, err)
	}
	if _, err := rec.Check(map[string]string{"greeting": "hi there\nX=1"}); err == nil {
		t.Fatal("a value that would break the .env file was accepted")
	}
}

func TestTestRecipeIsValidAndUsableWhenAsked(t *testing.T) {
	reg, err := NewRegistry("demo-package")
	if err != nil {
		t.Fatal(err)
	}
	rec, ok := reg.Get(TestRecipeName)
	if !ok || rec.Packages()[0] != "demo-package" {
		t.Fatal("the test recipe is missing")
	}
	files, err := rec.Files("apt", map[string]string{"greeting": "hi", "mode": "loud"})
	if err != nil || len(files) != 1 || string(files[0].Content) != "# Written by qhost.\ngreeting = hi\nmode = loud\n" {
		t.Fatalf("%v %v", files, err)
	}
}

func TestWorkToolRecipes(t *testing.T) {
	reg := Default()
	for _, name := range []string{"fzf", "mc", "micro"} {
		rec, ok := reg.Get(name)
		if !ok {
			t.Fatalf("recipe %s is not registered", name)
		}
		if err := rec.Validate(); err != nil {
			t.Fatal(err)
		}
		if rec.InstallableOn("dnf") || !rec.InstallableOn("apt") {
			t.Fatalf("%s has the wrong backends", name)
		}
		if p := rec.Packages(); len(p) != 1 || p[0] != name {
			t.Fatalf("%s installs %v", name, p)
		}
	}
}

func TestTailscaleRecipe(t *testing.T) {
	rec, ok := Default().Get(TailscaleRecipeName)
	if !ok {
		t.Fatal("the tailscale recipe is not registered")
	}
	if got := rec.Packages(); len(got) != 1 || got[0] != "tailscale" || len(rec.Units()) != 1 || rec.Units()[0] != "tailscaled.service" {
		t.Fatalf("packages %v units %v", got, rec.Units())
	}
	for backend, paths := range map[string][]string{"apt": {recipe.SourcePath("tailscale"), recipe.KeyPath("tailscale")}, "dnf": {recipe.RepoPath("tailscale"), recipe.RPMKeyPath("tailscale")}} {
		files, err := rec.Files(backend, nil)
		if err != nil || len(files) != 2 || files[0].Path != paths[0] || files[1].Path != paths[1] {
			t.Fatalf("%s: %v %v", backend, files, err)
		}
		if !bytes.Contains(files[1].Content, []byte("BEGIN PGP PUBLIC KEY BLOCK")) || !bytes.Contains(files[0].Content, []byte("https://pkgs.tailscale.com/")) {
			t.Fatalf("%s: source or key is wrong: %s", backend, files[0].Content)
		}
	}
}

func TestTailscaleSettings(t *testing.T) {
	rec, _ := Default().Get(TailscaleRecipeName)
	vals, err := rec.Check(map[string]string{"login-server": "https://headscale.example.org"})
	if err != nil || vals["login-server"] != "https://headscale.example.org" {
		t.Fatalf("%v %v", vals, err)
	}
	if vals, err = rec.Check(nil); err != nil || len(vals) != 0 {
		t.Fatalf("the default is no server and no key: %v %v", vals, err)
	}
	for _, bad := range []string{"http://hs.example.org", "https://user@hs.example.org", "hs.example.org", "https://hs.example.org/x"} {
		if _, err := rec.Check(map[string]string{"login-server": bad}); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	plain, secret := rec.SplitSecrets(map[string]string{"auth-key": "tskey-auth-example0123456789", "login-server": "https://hs.example.org"})
	if len(secret) != 1 || len(plain) != 1 {
		t.Fatalf("%v %v", plain, secret)
	}
	if err := rec.CheckSecrets(secret); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"short", "tskey-auth with spaces 0123456789"} {
		err := rec.CheckSecrets(map[string]string{"auth-key": bad})
		if err == nil || strings.Contains(err.Error(), bad) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestBackupToolRecipes(t *testing.T) {
	reg := Default()
	for name, pkg := range map[string]string{"restic": "restic", "borg": "borgbackup"} {
		rec, ok := reg.Get(name)
		if !ok || len(rec.Packages()) != 1 || rec.Packages()[0] != pkg || rec.MinVersions[pkg] == "" || len(rec.Settings) != 0 || rec.InstallableOn("dnf") || !rec.InstallableOn("apt") {
			t.Errorf("recipe %s is wrong: %+v", name, rec)
		}
	}
}
