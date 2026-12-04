package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/hostkey"
)

func probeJSON(t *testing.T, url string) map[string]any {
	t.Helper()
	code, stdout, stderr := run(t, "repo", "probe", url, "--output", "json")
	if code != 0 {
		t.Fatalf("probe: code %d, stderr %q", code, stderr)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("invalid JSON %q: %v", stdout, err)
	}
	return got
}

// rekeyEnv is a service whose git server presented another host key than the pinned one.
type rekeyEnv struct {
	e              *repoEnv
	oldKey, newKey hostkey.Key
	oldSigner      ssh.Signer
	pinned         string
}

func startRekeyed(t *testing.T) rekeyEnv {
	t.Helper()
	e := startRepoService(t)
	r := rekeyEnv{e: e, oldKey: e.srv.Key(), oldSigner: e.srv.Signer()}
	if code, _, stderr := run(t, "repo", "set", e.srv.URL(), "--dir", e.dir, "--fingerprint", r.oldKey.Fingerprint); code != 0 {
		t.Fatalf("set: %d %s", code, stderr)
	}
	r.pinned = e.knownHosts()
	e.srv.Rekey(t)
	r.newKey = e.srv.Key()
	return r
}

func TestRepoProbeReportsAChangedKey(t *testing.T) {
	r := startRekeyed(t)
	got := probeJSON(t, r.e.srv.URL())
	if got["changed"] != true || got["pinned"] != false || got["pinned_fingerprint"] != r.oldKey.Fingerprint || got["fingerprint"] != r.newKey.Fingerprint {
		t.Fatalf("probe = %v", got)
	}
	if r.e.knownHosts() != r.pinned {
		t.Fatal("the probe stored something")
	}
}

func TestRepoRekeyRefusesWithoutBothCurrentFingerprints(t *testing.T) {
	r := startRekeyed(t)
	url, oldFP, newFP := r.e.srv.URL(), r.oldKey.Fingerprint, r.newKey.Fingerprint
	// Both fingerprints are required, --yes is no replacement, and a wrong one changes nothing.
	for _, args := range [][]string{
		{"--yes"}, {"--from", oldFP}, {"--to", newFP}, {"--yes", "--to", newFP},
		{"--from", "x", "--to", newFP}, {"--from", oldFP, "--to", oldFP},
	} {
		if code, _, _ := run(t, append([]string{"repo", "rekey", url}, args...)...); code == 0 {
			t.Errorf("rekey %v succeeded", args)
		}
	}
	if code, _, stderr := run(t, "repo", "rekey", url, "--from", newFP, "--to", newFP+"x"); code == 0 || !strings.Contains(stderr, "host key") {
		t.Fatalf("rekey with a wrong new fingerprint: %d %q", code, stderr)
	}
	if r.e.knownHosts() != r.pinned {
		t.Fatal("a refused rekey changed known_hosts")
	}
}

func TestRepoRekeyReplacesTheKeyAndUndoes(t *testing.T) {
	r := startRekeyed(t)
	e, url := r.e, r.e.srv.URL()
	code, stdout, stderr := run(t, "repo", "rekey", url, "--from", r.oldKey.Fingerprint, "--to", r.newKey.Fingerprint, "--output", "json")
	if code != 0 || !strings.Contains(stdout, `"backup"`) {
		t.Fatalf("rekey: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if e.knownHosts() != e.srv.Pattern()+" "+r.newKey.Authorized+"\n" {
		t.Fatalf("known_hosts = %q", e.knownHosts())
	}
	if got := probeJSON(t, url); got["pinned"] != true || got["changed"] != nil {
		t.Fatalf("probe after rekey = %v", got)
	}
	if code, _, stderr := run(t, "repo", "fetch"); code != 0 {
		t.Fatalf("fetch after rekey: %d %s", code, stderr)
	}

	e.srv.Use(r.oldSigner)
	if code, _, stderr := run(t, "repo", "rekey", url, "--from", r.newKey.Fingerprint, "--to", r.oldKey.Fingerprint); code != 0 {
		t.Fatalf("undo: %d %s", code, stderr)
	}
	if e.knownHosts() != r.pinned {
		t.Fatalf("after undo known_hosts = %q, want %q", e.knownHosts(), r.pinned)
	}
}
