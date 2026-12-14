package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"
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
