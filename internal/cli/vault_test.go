package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// vaultFake is the vault part of a host service: it answers what a real one would and records what reached it.
type vaultFake struct {
	mu      sync.Mutex
	status  control.VaultStatusResult
	order   []string
	got     []json.RawMessage
	recov   string
	machine string
}

func newVaultFake() *vaultFake {
	// The keys are invented per run, so no fixture holds a key.
	return &vaultFake{status: control.VaultStatusResult{State: control.VaultNone},
		recov: "recovery-" + strings.Repeat("r", 10), machine: "machine-" + strings.Repeat("m", 10)}
}

func (v *vaultFake) note(name string, raw json.RawMessage) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.order = append(v.order, name)
	v.got = append(v.got, raw)
}

func (v *vaultFake) history() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return strings.Join(v.order, ",")
}

func (v *vaultFake) handlers() fakeHandlers {
	return fakeHandlers{
		control.VaultStatusCommand: func(json.RawMessage) any { v.mu.Lock(); defer v.mu.Unlock(); return v.status },
		control.VaultSetupCommand: func(raw json.RawMessage) any {
			v.note("setup", raw)
			var a control.VaultSetupArgs
			_ = json.Unmarshal(raw, &a)
			v.mu.Lock()
			v.status = control.VaultStatusResult{State: control.VaultOpen, Strict: a.Strict}
			v.mu.Unlock()
			if a.Strict {
				return control.VaultKeysResult{RecoveryKey: v.recov}
			}
			return control.VaultKeysResult{RecoveryKey: v.recov, MachineKey: v.machine}
		},
		control.VaultUnlockCommand: func(raw json.RawMessage) any {
			v.note("unlock", raw)
			return control.VaultStatusResult{State: control.VaultOpen, Strict: true}
		},
		control.VaultModeCommand: func(raw json.RawMessage) any {
			v.note("mode", raw)
			var a control.VaultModeArgs
			_ = json.Unmarshal(raw, &a)
			if a.Strict {
				return control.VaultKeysResult{}
			}
			return control.VaultKeysResult{MachineKey: v.machine}
		},
		control.VaultRecoveryCommand: func(raw json.RawMessage) any {
			v.note("recovery", raw)
			return control.VaultKeysResult{RecoveryKey: v.recov}
		},
		control.VaultPassphraseCommand: func(raw json.RawMessage) any { v.note("passphrase", raw); return struct{}{} },
	}
}

// useVaultTerminal makes the vault inputs answer from a person: the secrets in order, and yes to a question.
func useVaultTerminal(t *testing.T, answer bool, secrets ...string) {
	t.Helper()
	oldSecret, oldConfirm, oldTerm, oldEuid := vaultSecret, vaultConfirm, vaultTerminal, vaultEuid
	next := 0
	vaultSecret = func(string) (string, error) { v := secrets[next]; next++; return v, nil }
	vaultConfirm = func(string) (bool, error) { return answer, nil }
	vaultTerminal = func() bool { return true }
	vaultEuid = func() int { return 0 }
	t.Cleanup(func() { vaultSecret, vaultConfirm, vaultTerminal, vaultEuid = oldSecret, oldConfirm, oldTerm, oldEuid })
}

func useMachineKeyPath(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "qhost-host", "vault", "machine-key")
	old := machineKeyPath
	machineKeyPath = path
	t.Cleanup(func() { machineKeyPath = old })
	return path
}

func inventedPassphrase() string { return "pass-" + strings.Repeat("p", 8) + "-demo" }

func TestVaultRefusesWithoutATerminalAndReachesNoService(t *testing.T) {
	fake := newVaultFake()
	startFakeHostService(t, fake.handlers())
	old := vaultSecret
	vaultSecret = func(string) (string, error) { return "", vault.ErrNoTerminal }
	t.Cleanup(func() { vaultSecret = old })
	for _, args := range [][]string{{"vault", "setup"}, {"vault", "unlock"}, {"vault", "unlock", "--recovery-key"}, {"vault", "strict", "on"},
		{"vault", "passphrase"}, {"vault", "recovery"}} {
		code, _, stderr := run(t, args...)
		if code == 0 || !strings.Contains(stderr, "terminal") {
			t.Fatalf("%v: code %d, stderr %q", args, code, stderr)
		}
	}
	if got := fake.history(); got != "" {
		t.Fatalf("the service was asked: %s", got)
	}
}

func TestVaultStdinIsRefusedAtATerminal(t *testing.T) {
	fake := newVaultFake()
	startFakeHostService(t, fake.handlers())
	useTerminalStdin(t, inventedPassphrase()+"\n")
	if code, _, stderr := run(t, "vault", "unlock", "--stdin"); code == 0 || !strings.Contains(stderr, "--stdin") || fake.history() != "" {
		t.Fatalf("code %d, stderr %q, history %q", code, stderr, fake.history())
	}
}

func TestVaultStdinNeedsAPersonAtATerminal(t *testing.T) {
	fake := newVaultFake()
	startFakeHostService(t, fake.handlers())
	useControllingTerminal(t, false)
	if code, _, _ := runWithStdin(t, inventedPassphrase()+"\n", "vault", "unlock", "--stdin"); code == 0 || fake.history() != "" {
		t.Fatalf("code %d, history %q", code, fake.history())
	}
}

func TestVaultUnlockTakesTheSecretFromStdinWithoutShowingIt(t *testing.T) {
	fake := newVaultFake()
	startFakeHostService(t, fake.handlers())
	pass := inventedPassphrase()
	useControllingTerminal(t, true)
	code, stdout, stderr := runWithStdin(t, pass+"\n", "vault", "unlock", "--stdin")
	if code != 0 || !strings.Contains(stdout, control.VaultOpen) {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if !strings.Contains(string(fake.got[0]), pass) || strings.Contains(stdout+stderr, pass) {
		t.Fatalf("passphrase: sent %s, shown %q %q", fake.got[0], stdout, stderr)
	}
}

func TestVaultSetupShowsTheRecoveryKeyOnceAndKeepsTheMachineKeyForRootOnly(t *testing.T) {
	fake := newVaultFake()
	startFakeHostService(t, fake.handlers())
	path := useMachineKeyPath(t)
	pass := inventedPassphrase()
	useVaultTerminal(t, false, pass, pass)

	code, stdout, stderr := run(t, "vault", "setup")
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if n := strings.Count(stdout+stderr, fake.recov); n != 1 {
		t.Fatalf("the recovery key is shown %d times: %q %q", n, stdout, stderr)
	}
	if strings.Contains(stdout+stderr, fake.machine) || strings.Contains(stdout+stderr, pass) {
		t.Fatalf("a key or the passphrase is shown: %q %q", stdout, stderr)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != fake.machine {
		t.Fatalf("machine key file: %q, %v", data, err)
	}
	for p, want := range map[string]os.FileMode{path: 0o600, filepath.Dir(path): 0o700} {
		if info, err := os.Stat(p); err != nil || info.Mode().Perm() != want {
			t.Fatalf("%s: %v, %v", p, info, err)
		}
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*.tmp"))
	if len(left) != 0 {
		t.Fatalf("temporary files are left: %v", left)
	}
}

func TestVaultSetupAsksTheSecondTimeAndRefusesADifferentOne(t *testing.T) {
	fake := newVaultFake()
	startFakeHostService(t, fake.handlers())
	useMachineKeyPath(t)
	useVaultTerminal(t, false, inventedPassphrase(), inventedPassphrase()+"x")
	if code, _, stderr := run(t, "vault", "setup"); code == 0 || !strings.Contains(stderr, "differ") || fake.history() != "" {
		t.Fatalf("code %d, stderr %q, history %q", code, stderr, fake.history())
	}
}

func TestVaultStrictDeletesTheMachineKeyAndOffWritesANewOne(t *testing.T) {
	fake := newVaultFake()
	startFakeHostService(t, fake.handlers())
	path := useMachineKeyPath(t)
	if err := storeMachineKey(path, "old-"+fake.machine); err != nil {
		t.Fatal(err)
	}
	useVaultTerminal(t, false, inventedPassphrase(), inventedPassphrase())
	if code, _, stderr := run(t, "vault", "strict", "on"); code != 0 {
		t.Fatalf("on: code %d, stderr %q", code, stderr)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the machine key is still there: %v", err)
	}
	if code, _, stderr := run(t, "vault", "strict", "off"); code != 0 {
		t.Fatalf("off: code %d, stderr %q", code, stderr)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != fake.machine {
		t.Fatalf("machine key file: %q, %v", data, err)
	}
	if code, _, _ := run(t, "vault", "strict", "maybe"); code == 0 {
		t.Fatal("a third word is accepted")
	}
}

func TestMachineKeyIsNeverWrittenThroughALink(t *testing.T) {
	path := useMachineKeyPath(t)
	if err := storeMachineKey(path, "first"); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if err := storeMachineKey(path, "second"); err == nil {
		t.Fatal("a link at the key file was replaced")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("the link target was written: %v", err)
	}
	// A link in place of the folder is refused too.
	dir := filepath.Dir(path)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), dir); err != nil {
		t.Fatal(err)
	}
	if err := storeMachineKey(path, "third"); err == nil {
		t.Fatal("a link as the folder was followed")
	}
}

func TestVaultStatusNeedsNoSecretAndNamesCredentialsWithoutAVault(t *testing.T) {
	fake := newVaultFake()
	fake.status.Plain = 2
	startFakeHostService(t, fake.handlers())
	code, stdout, stderr := run(t, "vault", "status")
	if code != 0 || !strings.Contains(stdout, "none") || !strings.Contains(stdout, "credentials without a vault") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	fake.mu.Lock()
	fake.status = control.VaultStatusResult{State: control.VaultLocked, Strict: true, Reason: control.VaultReasonStrict}
	fake.mu.Unlock()
	if _, stdout, _ = run(t, "vault", "status"); !strings.Contains(stdout, "locked") || !strings.Contains(stdout, "strict") {
		t.Fatalf("stdout %q", stdout)
	}
}

func TestNotifyAddOffersTheVaultAtATerminalWithoutOne(t *testing.T) {
	fake := newVaultFake()
	h := &hostChannelsFake{}
	handlers := h.handlers()
	for k, v := range fake.handlers() {
		handlers[k] = v
	}
	startFakeHostService(t, handlers)
	useMachineKeyPath(t)
	pass := inventedPassphrase()
	useVaultTerminal(t, true, pass, pass)
	url, _ := inventedWebhookSecrets()

	code, stdout, stderr := runWithStdin(t, url+"\n", "notify", "add", "chat", "--type", "slack")
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if fake.history() != "setup" || len(h.added) != 1 || !strings.Contains(stdout, fake.recov) || strings.Contains(stderr, "without a vault") {
		t.Fatalf("history %q, added %d, stdout %q, stderr %q", fake.history(), len(h.added), stdout, stderr)
	}
}

func TestNotifyAddDeclinedOrWithoutATerminalOnlyNotes(t *testing.T) {
	for name, terminal := range map[string]bool{"declined": true, "no terminal": false} {
		t.Run(name, func(t *testing.T) {
			fake := newVaultFake()
			h := &hostChannelsFake{}
			handlers := h.handlers()
			for k, v := range fake.handlers() {
				handlers[k] = v
			}
			startFakeHostService(t, handlers)
			useVaultTerminal(t, false)
			vaultTerminal = func() bool { return terminal }
			asked := false
			vaultConfirm = func(string) (bool, error) { asked = true; return false, nil }
			url, _ := inventedWebhookSecrets()

			code, _, stderr := runWithStdin(t, url+"\n", "notify", "add", "chat", "--type", "slack")
			if code != 0 || fake.history() != "" || len(h.added) != 1 || !strings.Contains(stderr, "sudo qhost vault setup") || asked != terminal {
				t.Fatalf("code %d, history %q, added %d, asked %v, stderr %q", code, fake.history(), len(h.added), asked, stderr)
			}
		})
	}
}

func TestNotifyAddWithAnEngineAndAnUpdateNeverOfferTheVault(t *testing.T) {
	fake := newVaultFake()
	startService(t, allow)
	startFakeHostService(t, fake.handlers())
	useVaultTerminal(t, true, inventedPassphrase(), inventedPassphrase())
	url, _ := inventedWebhookSecrets()
	runWithStdin(t, url+"\n", "notify", "add", "--engine", "system", "chat", "--type", "slack")
	if got := fake.history(); got != "" {
		t.Fatalf("the vault was set up: %s", got)
	}
}
