package cli

import (
	"os"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestVaultRenewKeysShowsTheRecoveryKeyOnceAndStoresTheNewMachineKey(t *testing.T) {
	fake := newVaultFake()
	fake.status = control.VaultStatusResult{State: control.VaultOpen, RenewKeys: true}
	startFakeHostService(t, fake.handlers())
	path, dropIn, cmds := useMachineKeyPath(t)
	pass := inventedPassphrase()
	useVaultTerminal(t, false, pass)

	code, stdout, stderr := run(t, "vault", "renew-keys")
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if n := strings.Count(stdout+stderr, fake.recov); n != 1 {
		t.Fatalf("the recovery key is shown %d times: %q %q", n, stdout, stderr)
	}
	if strings.Contains(stdout+stderr, fake.machine) || strings.Contains(stdout+stderr, pass) {
		t.Fatalf("a key or the passphrase is shown: %q %q", stdout, stderr)
	}
	if got := fake.history(); got != "recovery,mode" {
		t.Fatalf("calls %q", got)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != fake.machine {
		t.Fatalf("machine key file: %q, %v", data, err)
	}
	assertDropInReloaded(t, dropIn, *cmds)
}

func TestVaultRenewKeysOfAStrictVaultWritesNoMachineKey(t *testing.T) {
	fake := newVaultFake()
	fake.status = control.VaultStatusResult{State: control.VaultOpen, Strict: true, RenewKeys: true}
	startFakeHostService(t, fake.handlers())
	path, _, _ := useMachineKeyPath(t)
	useVaultTerminal(t, false, inventedPassphrase())

	if code, stdout, stderr := run(t, "vault", "renew-keys"); code != 0 || !strings.Contains(stdout, fake.recov) {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got := fake.history(); got != "recovery" {
		t.Fatalf("calls %q", got)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("a machine key was written: %v", err)
	}
}
