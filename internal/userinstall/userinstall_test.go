package userinstall

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"

	"github.com/castrowithcee/qatlas-host/internal/release"
)

const apiRepo = "/repos/castrowithcee/qatlas-host"

const newProgram = "#!/bin/sh\necho \"$@\" >> \"$0.steps\"\n"

// fakeReleases serves the GitHub API subset that selfupdate reads, with one release for this system.
func fakeReleases(t *testing.T, signer ssh.Signer, tag string, tamper bool) string {
	t.Helper()
	name := "qhost_" + tag + "_" + runtime.GOOS + "_" + runtime.GOARCH + ".tar.gz"
	archive := releasetest.Archive(t, name,
		releasetest.File{Name: "bin/qhost", Body: []byte(newProgram)},
		releasetest.File{Name: "share/man/man1/qhost.1", Body: []byte("new page")},
		releasetest.File{Name: "share/man/man1/qhost-update.1", Body: []byte("new update page")},
		releasetest.File{Name: "share/man/man1/other.1", Body: []byte("not ours")},
		releasetest.File{Name: "share/doc/qhost/LICENSE", Body: []byte("new license")},
		releasetest.File{Name: "lib/systemd/system/qhost.service", Body: []byte("unit")})
	assets := releasetest.Release(t, signer, release.Namespace, release.SignatureAsset, map[string][]byte{name: archive})
	if tamper {
		assets["checksums.txt"] = append(assets["checksums.txt"], '\n')
	}
	names := []string{name, "checksums.txt", release.SignatureAsset}
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id, err := strconv.Atoi(filepath.Base(r.URL.Path)); err == nil && strings.HasPrefix(r.URL.Path, apiRepo+"/releases/assets/") {
			_, _ = w.Write(assets[names[id]])
			return
		}
		var list []any
		for i, n := range names {
			list = append(list, map[string]string{"name": n, "url": server.URL + apiRepo + "/releases/assets/" + strconv.Itoa(i)})
		}
		rel := map[string]any{"tag_name": tag, "assets": list}
		switch {
		case r.URL.Path == apiRepo+"/releases/tags/"+tag:
			_ = json.NewEncoder(w).Encode(rel)
		case r.URL.Path == apiRepo+"/releases" && r.URL.Query().Get("page") == "1":
			_ = json.NewEncoder(w).Encode([]any{rel})
		default:
			_ = json.NewEncoder(w).Encode([]any{})
		}
	}))
	t.Cleanup(server.Close)
	return server.URL + apiRepo
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// installed lays out a user installation below a fresh home, which HOME names.
func installed(t *testing.T) (home string, i Install) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	i = Install{Prefix: filepath.Join(home, ".local")}
	write(t, i.Program(), "old program")
	write(t, filepath.Join(i.manDir(), "qhost.1"), "old page")
	write(t, filepath.Join(i.manDir(), "other.1"), "other")
	write(t, filepath.Join(i.docDir(), "LICENSE"), "old license")
	return home, i
}

func run(t *testing.T, env Env, args ...string) (int, string, string) {
	t.Helper()
	root := &cobra.Command{Use: "qhost"}
	program, err := cobracli.New(root, cobracli.Options{Version: env.Version})
	if err != nil {
		t.Fatal(err)
	}
	root.AddCommand(Commands(program, env)...)
	var out, errOut bytes.Buffer
	code := program.Execute(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func envFor(i Install, url string, signer ssh.Signer) Env {
	return Env{Version: "v1.0.0", APIURL: url, Keys: func() []ssh.PublicKey { return []ssh.PublicKey{signer.PublicKey()} },
		Executable: func() (string, error) { return i.Program(), nil }}
}

func TestAtNeedsTheLayoutOfTheInstaller(t *testing.T) {
	_, i := installed(t)
	if got, ok := At(i.Program()); !ok || got != i {
		t.Fatalf("At = %v, %v", got, ok)
	}
	copied := filepath.Join(t.TempDir(), "bin", "qhost")
	write(t, copied, "x")
	if _, ok := At(copied); ok {
		t.Fatal("a program without its documents folder is not an installation")
	}
}

func TestUpdateReplacesProgramAndDocuments(t *testing.T) {
	_, i := installed(t)
	signer := releasetest.NewSigner(t)
	env := envFor(i, fakeReleases(t, signer, "v1.1.0", false), signer)

	if code, _, stderr := run(t, env, "update"); code != 2 || !strings.Contains(stderr, i.Program()) || read(t, i.Program()) != "old program" {
		t.Fatalf("without --confirm: %d %s", code, stderr)
	}
	code, stdout, stderr := run(t, env, "update", "--confirm", "--yes", "--output", "json")
	if code != 0 || !strings.Contains(stdout, `"updated":true`) || stderr != "" {
		t.Fatalf("update: %d %s %s", code, stdout, stderr)
	}
	for path, want := range map[string]string{
		i.Program(): newProgram, i.Program() + ".steps": "update migrate v1.0.0\n",
		filepath.Join(i.manDir(), "qhost.1"): "new page", filepath.Join(i.manDir(), "qhost-update.1"): "new update page",
		filepath.Join(i.manDir(), "other.1"): "other", filepath.Join(i.docDir(), "LICENSE"): "new license",
	} {
		if got := read(t, path); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	if code, stdout, _ := run(t, env, "update", "status", "--output", "json"); code != 0 || !strings.Contains(stdout, `"latest":"v1.1.0"`) {
		t.Fatalf("status: %d %s", code, stdout)
	}
	if code, _, stderr := run(t, env, "update", "migrate", "v1.0.0"); code != 0 {
		t.Fatalf("migrate: %d %s", code, stderr)
	}
}

func TestUpdateKeepsTheInstallationOnABadSignature(t *testing.T) {
	_, i := installed(t)
	signer := releasetest.NewSigner(t)
	code, _, _ := run(t, envFor(i, fakeReleases(t, signer, "v1.1.0", true), signer), "update", "--confirm", "--yes")
	if code == 0 || read(t, i.Program()) != "old program" || read(t, filepath.Join(i.manDir(), "qhost.1")) != "old page" {
		t.Fatalf("code %d", code)
	}
}

const otherLine = "\n" + pathMarker + "\nexport PATH=\"/opt/other/bin:$PATH\"\n"

func TestUninstallKeepsTheVaultUnlessAskedFor(t *testing.T) {
	for _, deleteVault := range []bool{false, true} {
		home, i := installed(t)
		vault := filepath.Join(home, ".qatlas", "qhost", "control")
		write(t, filepath.Join(vault, "document"), "kept")
		profile := filepath.Join(home, ".profile")
		write(t, profile, "a=1\n\n"+pathMarker+"\nexport PATH=\"$HOME/.local/bin:$PATH\"\nb=2\n"+otherLine)
		env := envFor(i, "", releasetest.NewSigner(t))
		args := []string{"uninstall", "--output", "json"}
		if deleteVault {
			args = append(args, "--delete-vault")
		}

		if code, _, stderr := run(t, env, args...); code != 2 || !strings.Contains(stderr, vault) || read(t, i.Program()) == "" {
			t.Fatalf("without --confirm: %d %s", code, stderr)
		}
		// Without a terminal and without --yes nothing is removed.
		if code, _, _ := run(t, env, append(args, "--confirm")...); code == 0 || read(t, filepath.Join(vault, "document")) != "kept" {
			t.Fatalf("without --yes: %d", code)
		}
		code, stdout, stderr := run(t, env, append(args, "--confirm", "--yes")...)
		if code != 0 || !strings.Contains(stdout, `"vault":`+strconv.Quote(vault)) {
			t.Fatalf("uninstall: %d %s %s", code, stdout, stderr)
		}
		for _, gone := range []string{i.Program(), filepath.Join(i.manDir(), "qhost.1"), i.docDir()} {
			if _, err := os.Lstat(gone); !os.IsNotExist(err) {
				t.Errorf("%s is still there: %v", gone, err)
			}
		}
		if got := read(t, filepath.Join(i.manDir(), "other.1")); got != "other" {
			t.Errorf("another page: %q", got)
		}
		if got, want := read(t, profile), "a=1\nb=2\n"+otherLine; got != want {
			t.Errorf("profile = %q, want %q", got, want)
		}
		if _, err := os.Stat(vault); os.IsNotExist(err) != deleteVault {
			t.Errorf("delete vault %v, vault: %v", deleteVault, err)
		}
	}
}

func TestCommandsRefuseAProgramThatIsNotInstalledForAUser(t *testing.T) {
	_, i := installed(t)
	if err := os.RemoveAll(i.docDir()); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"update", "uninstall"} {
		code, _, stderr := run(t, envFor(i, "", releasetest.NewSigner(t)), command, "--confirm", "--yes")
		if code == 0 || !strings.Contains(stderr, "not installed for a user") || read(t, i.Program()) != "old program" {
			t.Fatalf("%s: %d %s", command, code, stderr)
		}
	}
}
