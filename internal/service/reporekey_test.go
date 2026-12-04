package service_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/hostkey/hostkeytest"
)

// boundChanged binds the repository, then lets the server present another key. It returns the old key's
// fingerprint and the known_hosts text of the bound state.
func boundChanged(t *testing.T) (h *harness, oldFP, pinned string) {
	t.Helper()
	h = start(t)
	h.withKey()
	oldFP = h.srv.Key().Fingerprint
	if _, err := h.set(oldFP); err != nil {
		t.Fatal(err)
	}
	pinned = h.knownHosts()
	h.srv.Rekey(t)
	return h, oldFP, pinned
}

func (h *harness) backups() []string {
	files, _ := filepath.Glob(filepath.Join(h.state, "known_hosts.bak-*"))
	return files
}

func TestProbeOfAChangedKeyShowsBothFingerprintsOnlyWhenAsked(t *testing.T) {
	h, oldFP, pinned := boundChanged(t)
	var res control.RepoProbeResult
	if err := h.call(control.RepoProbeCommand, control.RepoProbeArgs{URL: h.url, AllowChanged: true}, &res); err != nil {
		t.Fatal(err)
	}
	if !res.Changed || res.Pinned || res.PinnedFingerprint != oldFP || res.Fingerprint != h.srv.Key().Fingerprint {
		t.Fatalf("probe = %+v", res)
	}
	if h.knownHosts() != pinned {
		t.Fatal("the probe changed known_hosts")
	}
	// An older client sends no such argument and still gets the host key error.
	wantCode(t, h.call(control.RepoProbeCommand, map[string]string{"url": h.url}, nil), control.CodeHostKey)
	wantCode(t, h.call(control.RepoProbeCommand, control.RepoProbeArgs{URL: h.url}, nil), control.CodeHostKey)
}

func TestProbeWithAllowChangedKeepsTheAnswerOfAnUnchangedKey(t *testing.T) {
	h := start(t)
	var res control.RepoProbeResult
	if err := h.call(control.RepoProbeCommand, control.RepoProbeArgs{URL: h.url, AllowChanged: true}, &res); err != nil {
		t.Fatal(err)
	}
	if res.Changed || res.PinnedFingerprint != "" || res.Fingerprint != h.srv.Key().Fingerprint {
		t.Fatalf("probe = %+v", res)
	}
}

func TestRekeyRefusesWhatDoesNotMatchTheStateNow(t *testing.T) {
	h, oldFP, pinned := boundChanged(t)
	newFP := h.srv.Key().Fingerprint
	stranger := hostkeytest.NewSigner(t)
	strangerFP := ssh.FingerprintSHA256(stranger.PublicKey())
	other := hostkeytest.Start(t)
	for name, c := range map[string]struct {
		args control.RepoRekeyArgs
		code string
	}{
		"wrong old":       {control.RepoRekeyArgs{URL: h.url, From: strangerFP, To: newFP}, control.CodeHostKey},
		"wrong new":       {control.RepoRekeyArgs{URL: h.url, From: oldFP, To: strangerFP}, control.CodeHostKey},
		"same":            {control.RepoRekeyArgs{URL: h.url, From: oldFP, To: oldFP}, control.CodeInvalid},
		"not a hash":      {control.RepoRekeyArgs{URL: h.url, From: "abc", To: newFP}, control.CodeInvalid},
		"missing old":     {control.RepoRekeyArgs{URL: h.url, To: newFP}, control.CodeInvalid},
		"missing new":     {control.RepoRekeyArgs{URL: h.url, From: oldFP}, control.CodeInvalid},
		"unbound address": {control.RepoRekeyArgs{URL: other.URL(), From: oldFP, To: other.Key().Fingerprint}, control.CodeNoSuchSource},
		"bad address":     {control.RepoRekeyArgs{URL: "https://example.test/x", From: oldFP, To: newFP}, control.CodeInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			wantCode(t, h.call(control.RepoRekeyCommand, c.args, nil), c.code)
			if h.knownHosts() != pinned || len(h.backups()) != 0 {
				t.Fatal("a refused rekey changed known_hosts or left a backup")
			}
		})
	}
}

func TestRekeyReplacesBacksUpConnectsAndUndoes(t *testing.T) {
	h := start(t)
	h.withKey()
	oldSigner := h.srv.Signer()
	oldFP := h.srv.Key().Fingerprint
	if _, err := h.set(oldFP); err != nil {
		t.Fatal(err)
	}
	pinned := h.knownHosts()
	h.srv.Rekey(t)
	newKey := h.srv.Key()
	var res control.RepoRekeyResult
	if err := h.call(control.RepoRekeyCommand, control.RepoRekeyArgs{URL: h.url, From: oldFP, To: newKey.Fingerprint}, &res); err != nil {
		t.Fatal(err)
	}
	if want := h.srv.Pattern() + " " + newKey.Authorized + "\n"; h.knownHosts() != want {
		t.Fatalf("known_hosts = %q, want %q", h.knownHosts(), want)
	}
	if saved, err := os.ReadFile(res.Backup); err != nil || string(saved) != pinned || filepath.Dir(res.Backup) != h.state {
		t.Fatalf("backup %q: %q, %v", res.Backup, saved, err)
	}
	if info, _ := os.Stat(res.Backup); info.Mode().Perm() != 0o600 {
		t.Fatalf("backup mode %v", info.Mode().Perm())
	}
	// The connection works again: the probe is pinned and the binding goes through.
	var probe control.RepoProbeResult
	if err := h.call(control.RepoProbeCommand, control.RepoProbeArgs{URL: h.url}, &probe); err != nil || !probe.Pinned {
		t.Fatalf("probe after rekey: %+v, %v", probe, err)
	}
	if _, err := h.set(newKey.Fingerprint); err != nil {
		t.Fatalf("set after rekey: %v", err)
	}
	// Undo: the server presents the old key again and the call is made with the fingerprints swapped.
	h.srv.Use(oldSigner)
	if err := h.call(control.RepoRekeyCommand, control.RepoRekeyArgs{URL: h.url, From: newKey.Fingerprint, To: oldFP}, &res); err != nil {
		t.Fatal(err)
	}
	if h.knownHosts() != pinned || !strings.Contains(h.knownHosts(), h.srv.Key().Authorized) || len(h.backups()) != 2 {
		t.Fatalf("after undo: %q, backups %v", h.knownHosts(), h.backups())
	}
}
