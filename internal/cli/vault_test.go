package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/hostvault"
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

// useMachineKeyPath puts the machine key and its drop-in below a temporary folder and records the systemctl calls
// instead of running them.
func useMachineKeyPath(t *testing.T) (key, dropIn string, cmds *[]string) {
	t.Helper()
	root := t.TempDir()
	key = filepath.Join(root, "qhost-host", "vault", "machine-key")
	dropIn = filepath.Join(root, "etc", "systemd", "system", "qhost.service.d", "20-vault-machine-key.conf")
	cmds = new([]string)
	oldKey, oldDropIn, oldFolders := machineKeyPath, machineKeyDropIn, folders
	machineKeyPath, machineKeyDropIn = key, dropIn
	folders.systemctl = func(_ context.Context, args ...string) error {
		*cmds = append(*cmds, strings.Join(args, " "))
		return nil
	}
	t.Cleanup(func() { machineKeyPath, machineKeyDropIn, folders = oldKey, oldDropIn, oldFolders })
	return key, dropIn, cmds
}

func inventedPassphrase() string { return "pass-" + strings.Repeat("p", 8) + "-demo" }

func TestVaultRefusesWithoutATerminalAndReachesNoService(t *testing.T) {
	fake := newVaultFake()
	startFakeHostService(t, fake.handlers())
	old := vaultSecret
	vaultSecret = func(string) (string, error) { return "", vault.ErrNoTerminal }
	t.Cleanup(func() { vaultSecret = old })
	for _, args := range [][]string{{"vault", "setup"}, {"vault", "unlock"}, {"vault", "unlock", "--recovery-key"}, {"vault", "strict", "on"},
		{"vault", "passphrase"}, {"vault", "recovery"}, {"vault", "renew-keys"}} {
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
	path, dropIn, cmds := useMachineKeyPath(t)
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
	assertDropInReloaded(t, dropIn, *cmds)
}

// assertDropInReloaded checks the drop-in (content, mode 0644) and that systemd read it.
func assertDropInReloaded(t *testing.T, dropIn string, cmds []string) {
	t.Helper()
	if data, err := os.ReadFile(dropIn); err != nil || string(data) != hostvault.DropInContent {
		t.Fatalf("drop-in: %q, %v", data, err)
	}
	if info, err := os.Stat(dropIn); err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("drop-in mode: %v, %v", info, err)
	}
	if strings.Join(cmds, ";") != "daemon-reload" {
		t.Fatalf("systemctl calls: %q", cmds)
	}
}

func TestVaultSetupStrictWritesNoDropIn(t *testing.T) {
	fake := newVaultFake()
	startFakeHostService(t, fake.handlers())
	_, dropIn, cmds := useMachineKeyPath(t)
	useVaultTerminal(t, false, inventedPassphrase(), inventedPassphrase())
	if code, _, stderr := run(t, "vault", "setup", "--strict"); code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if _, err := os.Stat(dropIn); !os.IsNotExist(err) || len(*cmds) != 0 {
		t.Fatalf("drop-in %v, systemctl %q", err, *cmds)
	}
}

func TestVaultSetupAsksTheSecondTimeAndRefusesADifferentOne(t *testing.T) {
	fake := newVaultFake()
	startFakeHostService(t, fake.handlers())
	_, _, _ = useMachineKeyPath(t)
	useVaultTerminal(t, false, inventedPassphrase(), inventedPassphrase()+"x")
	if code, _, stderr := run(t, "vault", "setup"); code == 0 || !strings.Contains(stderr, "differ") || fake.history() != "" {
		t.Fatalf("code %d, stderr %q, history %q", code, stderr, fake.history())
	}
}

func TestVaultStrictDeletesTheMachineKeyAndOffWritesANewOne(t *testing.T) {
	fake := newVaultFake()
	startFakeHostService(t, fake.handlers())
	path, dropIn, cmds := useMachineKeyPath(t)
	if err := storeMachineKey(path, "old-"+fake.machine); err != nil {
		t.Fatal(err)
	}
	if err := storeMachineKeyDropIn(context.Background(), dropIn); err != nil {
		t.Fatal(err)
	}
	*cmds = nil
	useVaultTerminal(t, false, inventedPassphrase(), inventedPassphrase())
	if code, _, stderr := run(t, "vault", "strict", "on"); code != 0 {
		t.Fatalf("on: code %d, stderr %q", code, stderr)
	}
	for _, p := range []string{path, dropIn} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s is still there: %v", p, err)
		}
	}
	if strings.Join(*cmds, ";") != "daemon-reload" {
		t.Fatalf("systemctl calls: %q", *cmds)
	}
	if code, _, stderr := run(t, "vault", "strict", "off"); code != 0 {
		t.Fatalf("off: code %d, stderr %q", code, stderr)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != fake.machine {
		t.Fatalf("machine key file: %q, %v", data, err)
	}
	if data, err := os.ReadFile(dropIn); err != nil || string(data) != hostvault.DropInContent {
		t.Fatalf("drop-in: %q, %v", data, err)
	}
	if code, _, _ := run(t, "vault", "strict", "maybe"); code == 0 {
		t.Fatal("a third word is accepted")
	}
}

func TestMachineKeyDropInIsNeverWrittenThroughALink(t *testing.T) {
	_, dropIn, _ := useMachineKeyPath(t)
	if err := storeMachineKeyDropIn(context.Background(), dropIn); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.Remove(dropIn); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, dropIn); err != nil {
		t.Fatal(err)
	}
	if err := removeMachineKeyDropIn(context.Background(), dropIn); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(dropIn); !os.IsNotExist(err) {
		t.Fatalf("the link stays: %v", err)
	}
	dir := filepath.Dir(dropIn)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), dir); err != nil {
		t.Fatal(err)
	}
	if err := storeMachineKeyDropIn(context.Background(), dropIn); err == nil {
		t.Fatal("a link as the folder was followed")
	}
}

func TestMachineKeyIsNeverWrittenThroughALink(t *testing.T) {
	path, _, _ := useMachineKeyPath(t)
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

func TestVaultStatusNamesTheOpenMoveToTheHybridKeyAndItsNextStep(t *testing.T) {
	fake := newVaultFake()
	fake.status = control.VaultStatusResult{State: control.VaultOpen, RenewKeys: true}
	startFakeHostService(t, fake.handlers())
	code, stdout, stderr := run(t, "vault", "status")
	if code != 0 || !strings.Contains(stdout, "sudo qhost vault renew-keys") || !strings.Contains(stdout, "RENEW_KEYS  true") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	fake.mu.Lock()
	fake.status.RenewKeys = false
	fake.mu.Unlock()
	if _, stdout, _ = run(t, "vault", "status"); strings.Contains(stdout, "renew-keys") {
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
	_, _, _ = useMachineKeyPath(t)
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
