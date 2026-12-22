package recipes

import (
	"bytes"
	"io/fs"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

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
		string(files[1].Content) != recipe.Head+"IMAGE=registry.example.test/demo/app:1.0.0\nGREETING=hi\n" {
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
	if err != nil || len(files) != 1 || string(files[0].Content) != recipe.Head+"greeting = hi\nmode = loud\n" {
		t.Fatalf("%v %v", files, err)
	}
}

func TestWorkToolRecipes(t *testing.T) {
	reg := Default()
	// RHEL, Rocky Linux and AlmaLinux ship mc themselves; fzf and micro are only in EPEL.
	for name, epel := range map[string]bool{"fzf": true, "mc": false, "micro": true} {
		rec, ok := reg.Get(name)
		if !ok {
			t.Fatalf("recipe %s is not registered", name)
		}
		if err := rec.Validate(); err != nil {
			t.Fatal(err)
		}
		if !rec.InstallableOn("dnf") || !rec.InstallableOn("apt") {
			t.Fatalf("%s has the wrong backends", name)
		}
		if files, err := rec.Files("apt", nil); err != nil || len(files) != 0 {
			t.Fatalf("%s writes %v on apt: %v", name, files, err)
		}
		if _, ok := rec.Steps[0].(recipe.EPEL); ok != epel {
			t.Fatalf("%s sets EPEL up: %v, want %v", name, ok, epel)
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
		if backend == "dnf" && !bytes.Contains(files[0].Content, []byte("\nbaseurl=https://pkgs.tailscale.com/stable/rhel/$releasever/$basearch\nenabled=1\ngpgcheck=1\n")) {
			t.Fatalf("the source does not follow the release or check signatures: %s", files[0].Content)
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
		if !ok || len(rec.Packages()) != 1 || rec.Packages()[0] != pkg || rec.MinVersions[pkg] == "" || len(rec.Settings) != 0 || !rec.InstallableOn("dnf") || !rec.InstallableOn("apt") {
			t.Errorf("recipe %s is wrong: %+v", name, rec)
		}
	}
}

func netbirdRendered(t *testing.T) (recipe.Recipe, []recipe.RenderedFile) {
	t.Helper()
	rec, ok := Default().Get(recipe.NetbirdRecipeName)
	if !ok {
		t.Fatal("the NetBird recipe is missing")
	}
	values, err := rec.Check(map[string]string{"management-url": "https://netbird.example.org"})
	if err != nil {
		t.Fatal(err)
	}
	files, err := rec.Files("apt", values)
	if err != nil || len(files) != 2 {
		t.Fatalf("%+v %v", files, err)
	}
	return rec, files
}

func TestNetbirdRecipePinsTheImageAndUsesTheHostNetwork(t *testing.T) {
	_, files := netbirdRendered(t)
	compose, env := string(files[0].Content), string(files[1].Content)
	image := regexp.MustCompile(`(?m)^    image: netbirdio/netbird:[0-9]+\.[0-9]+\.[0-9]+@sha256:[0-9a-f]{64}$`)
	if !image.MatchString(compose) || strings.Contains(compose, "latest") {
		t.Fatalf("the image is not pinned to a version and a digest:\n%s", compose)
	}
	for _, want := range []string{"network_mode: host", "NET_ADMIN", "NB_SETUP_KEY: ${SETUP_KEY:-}", "NB_MANAGEMENT_URL: ${MANAGEMENT_URL}"} {
		if !strings.Contains(compose, want) {
			t.Errorf("the compose file lacks %q", want)
		}
	}
	if !strings.Contains(env, "MANAGEMENT_URL=https://netbird.example.org\n") || strings.Contains(env, "SETUP_KEY=") {
		t.Fatalf("env:\n%s", env)
	}
}

func TestNetbirdSetupKeyIsASecretAndNeverInAStackFile(t *testing.T) {
	rec, files := netbirdRendered(t)
	key := "example-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "-setup"
	if err := rec.CheckSecrets(map[string]string{"setup-key": key}); err != nil {
		t.Fatal(err)
	}
	if _, secret := rec.SplitSecrets(map[string]string{"setup-key": key}); secret["setup-key"] != key {
		t.Fatal("the setup key is not kept apart as a secret")
	}
	for _, f := range files {
		if bytes.Contains(f.Content, []byte(key)) {
			t.Fatal("the setup key is in a file of the stack")
		}
	}
}

func TestNetbirdRecipeRefusesBadValues(t *testing.T) {
	rec, _ := netbirdRendered(t)
	for _, bad := range []string{"has space in it 1234", "short", "key=with;shell-chars-1234"} {
		if rec.CheckSecrets(map[string]string{"setup-key": bad}) == nil {
			t.Errorf("setup key %q was accepted", bad)
		}
	}
	withLogin := url.URL{Scheme: "https", User: url.UserPassword("u", "p"), Host: "netbird.example.org"}
	for _, bad := range []string{"http://netbird.example.org", withLogin.String(), "https://netbird.example.org/a?b=1"} {
		if _, err := rec.Check(map[string]string{"management-url": bad}); err == nil {
			t.Errorf("management server %q was accepted", bad)
		}
	}
}

func TestWireGuardInstallsThePackageOfTheDistributionOnBothFamilies(t *testing.T) {
	rec, ok := Default().Get(WireGuardRecipeName)
	if !ok || len(rec.Packages()) != 1 || rec.Packages()[0] != "wireguard-tools" || len(rec.Steps) != 1 {
		t.Fatalf("%+v", rec)
	}
	for _, backend := range []string{"apt", "dnf"} {
		if files, err := rec.Files(backend, nil); !rec.InstallableOn(backend) || err != nil || len(files) != 0 {
			t.Errorf("%s: %v %v", backend, files, err)
		}
	}
}

func TestEveryFileOfARecipeSaysWhatHappensToAChangeByHand(t *testing.T) {
	entries, err := fs.ReadDir(templates, "templates")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		// JSON has no comment, and the merge into it keeps what others wrote.
		if !strings.HasSuffix(e.Name(), ".tmpl") || e.Name() == "docker-daemon.json.tmpl" {
			continue
		}
		data, err := fs.ReadFile(templates, "templates/"+e.Name())
		if err != nil || !bytes.HasPrefix(data, []byte("# Written by qhost.")) || !bytes.Contains(data, []byte(recipe.ChangeNotice)) {
			t.Errorf("%s has no head: %v", e.Name(), err)
		}
	}
}

func TestNetbirdLoadsWireguardOnRHEL9Only(t *testing.T) {
	rec := netbirdRecipe()
	for major, want := range map[string]bool{"9": true, "10": false} {
		files, err := rec.Files("dnf", map[string]string{"management-url": "https://netbird.example.org", recipe.HostRHELMajor: major})
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.ContainsFunc(files, func(f recipe.RenderedFile) bool { return f.Path == recipe.ModulePath("wireguard") }); got != want {
			t.Errorf("RHEL %s: module file %v, want %v", major, got, want)
		}
	}
}
