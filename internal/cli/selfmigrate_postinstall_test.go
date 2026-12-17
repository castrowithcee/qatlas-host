package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"

	"github.com/castrowithcee/qatlas-host/internal/host/sudolink"
)

func TestPostInstallNeedsRoot(t *testing.T) {
	signer := releasetest.NewSigner(t)
	h := useFakeHost(t, newFakeReleases(t, signer, false, "v0.1.0"), signer, "v0.1.0")
	selfUpdate.euid = func() int { return 1000 }
	if code, _, stderr := run(t, "update", "postinstall"); code == 0 || !strings.Contains(stderr, "needs root") || len(h.calls) != 0 {
		t.Fatalf("code %d, calls %v, stderr %q", code, h.calls, stderr)
	}
}

func TestPostInstallRestartsTheHostServiceOnlyAfterAppliedTransitions(t *testing.T) {
	signer := releasetest.NewSigner(t)
	h := useFakeHost(t, newFakeReleases(t, signer, false, "v0.1.0"), signer, "v0.1.0")
	t.Setenv("TMPDIR", t.TempDir())
	useControlHost(t, h.dir)
	if code, _, stderr := run(t, "update", "postinstall"); code != 0 || !slices.Equal(h.restarted(), []string{"qhost"}) {
		t.Fatalf("code %d, restarted %v, stderr %q", code, h.restarted(), stderr)
	}
	h.calls = nil
	if code, _, stderr := run(t, "update", "postinstall"); code != 0 || len(h.restarted()) != 0 {
		t.Fatalf("repeat: code %d, restarted %v, stderr %q", code, h.restarted(), stderr)
	}
}

func TestPostInstallLinksTheProgramForSudoOnlyOnTheRHELFamily(t *testing.T) {
	signer := releasetest.NewSigner(t)
	h := useFakeHost(t, newFakeReleases(t, signer, false, "v0.1.0"), signer, "v0.1.0")
	t.Setenv("TMPDIR", t.TempDir())
	useControlHost(t, h.dir)
	if err := os.MkdirAll(filepath.Join(h.dir, "usr/bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(h.dir, sudolink.Path)
	for _, release := range []string{"ID=debian\n", "ID=rocky\nID_LIKE=\"rhel centos fedora\"\n"} {
		if err := os.WriteFile(filepath.Join(h.dir, "etc/os-release"), []byte(release), 0o644); err != nil {
			t.Fatal(err)
		}
		if code, _, stderr := run(t, "update", "postinstall"); code != 0 {
			t.Fatalf("code %d, stderr %q", code, stderr)
		}
		target, _ := os.Readlink(link)
		if want := map[bool]string{true: sudolink.Target}[strings.Contains(release, "rocky")]; target != want {
			t.Errorf("%q: link to %q, want %q", release, target, want)
		}
	}
	// A foreign file stays and is named.
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(link, []byte("other"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := run(t, "update", "migrate"); code != 0 || !strings.Contains(stderr, "/usr/bin/qhost is not from qhost") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if data, err := os.ReadFile(link); err != nil || string(data) != "other" {
		t.Fatalf("the foreign file is now %q, %v", data, err)
	}
}
