package hostservice

import (
	"bytes"
	"crypto/rand"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	kitnotify "github.com/castrowithcee/qatlas-kit/notify"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/credentials"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/hostvault"
)

// vaultHost is a host service whose state outlives a start, as across a restart, and whose credentials folder
// stands in for the one systemd fills.
type vaultHost struct {
	t      *testing.T
	state  string
	creds  string
	peer   atomic.Uint32
	sender *fakeSender
	logs   []*lockedBuffer
}

func newVaultHost(t *testing.T) *vaultHost {
	return &vaultHost{t: t, state: filepath.Join(t.TempDir(), "state"), creds: t.TempDir(), sender: &fakeSender{}}
}

func (h *vaultHost) start() env {
	h.t.Helper()
	e := startCfg(h.t, func(net.Conn) (uint32, error) { return h.peer.Load(), nil }, func(_ string, c *Config) {
		c.StateDir, c.CredentialsDir, c.vaultWorkFactor, c.notifySender = h.state, h.creds, 10, h.sender
	})
	e.stateDir = h.state
	h.logs = append(h.logs, e.logs)
	return e
}

// restart stops e and starts the service again with the machine key systemd would pass; empty is the empty
// default of the unit when root stored none.
func (h *vaultHost) restart(e env, machineKey string) env {
	h.t.Helper()
	e.stop()
	if err := os.WriteFile(filepath.Join(h.creds, hostvault.MachineKeyCredential), []byte(machineKey), 0o600); err != nil {
		h.t.Fatal(err)
	}
	return h.start()
}

// noSecretAnywhere fails when a secret is in the log of a start or in a file of the state, the action log included.
func (h *vaultHost) noSecretAnywhere(secrets ...string) {
	h.t.Helper()
	for _, l := range h.logs {
		noSecret(h.t, "the service log", l.String(), secrets...)
	}
	err := filepath.WalkDir(h.state, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		for _, s := range secrets {
			if bytes.Contains(data, []byte(s)) {
				h.t.Errorf("%s holds a secret in the clear", path)
			}
		}
		return err
	})
	if err != nil {
		h.t.Fatal(err)
	}
}

func (h *vaultHost) wantStatus(e env, state, reason string) control.VaultStatusResult {
	h.t.Helper()
	var st control.VaultStatusResult
	if err := e.do(control.VaultStatusCommand, nil, &st); err != nil {
		h.t.Fatal(err)
	}
	if st.State != state || st.Reason != reason {
		h.t.Fatalf("status = %+v, want %s %q", st, state, reason)
	}
	return st
}

// wantTestUses sends a test message over the channel and checks that it used the stored URL.
func (h *vaultHost) wantTestUses(e env, a control.NotifyAddArgs) {
	h.t.Helper()
	if err := e.do(control.NotifyTestCommand, control.NotifyNameArgs{Name: a.Name}, nil); err != nil {
		h.t.Fatal(err)
	}
	got := h.sender.messages()
	if w, _ := got[len(got)-1].ch.(kitnotify.Webhook); w.URL != a.Secret || w.Key != a.Key {
		h.t.Fatal("the test message did not use the stored credentials")
	}
}

func TestOnlyRootChangesTheVault(t *testing.T) {
	h := newVaultHost(t)
	e := h.start()
	h.peer.Store(4100)
	h.wantStatus(e, control.VaultNone, "")
	pass := rand.Text()
	for command, args := range map[string]any{
		control.VaultSetupCommand:      control.VaultSetupArgs{Passphrase: pass},
		control.VaultUnlockCommand:     control.VaultUnlockArgs{Passphrase: pass},
		control.VaultModeCommand:       control.VaultModeArgs{Passphrase: pass},
		control.VaultPassphraseCommand: control.VaultPassphraseArgs{Passphrase: pass, NewPassphrase: rand.Text()},
		control.VaultRecoveryCommand:   control.VaultRecoveryArgs{Passphrase: pass},
	} {
		wantCode(t, e.do(command, args, nil), control.CodeNotRoot)
	}
	if _, err := os.Stat(filepath.Join(h.state, hostvault.Dir)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a refused setup left a vault: %v", err)
	}
	h.noSecretAnywhere(pass)
}

func TestTheSetupTakesTheChannelCredentialsAndTheMachineKeyOpensTheVaultAfterARestart(t *testing.T) {
	h := newVaultHost(t)
	e := h.start()
	add := inventedWebhook("ops")
	if err := e.do(control.NotifyAddCommand, add, nil); err != nil {
		t.Fatal(err)
	}
	if st := h.wantStatus(e, control.VaultNone, ""); st.Plain != 2 {
		t.Fatalf("status = %+v, want 2 credentials without vault", st)
	}
	pass := rand.Text()
	var keys control.VaultKeysResult
	if err := e.do(control.VaultSetupCommand, control.VaultSetupArgs{Passphrase: pass}, &keys); err != nil {
		t.Fatal(err)
	}
	if keys.RecoveryKey == "" || keys.MachineKey == "" {
		t.Fatalf("the setup answered no recovery key or no machine key")
	}
	if st := h.wantStatus(e, control.VaultOpen, ""); st.Plain != 0 || st.Strict {
		t.Fatalf("status after the setup = %+v", st)
	}
	if names := dirNames(t, filepath.Join(h.state, credentials.ValuesDir)); len(names) != 0 {
		t.Fatalf("credentials left unencrypted: %v", names)
	}
	var again control.VaultKeysResult
	wantCode(t, e.do(control.VaultSetupCommand, control.VaultSetupArgs{Passphrase: rand.Text()}, &again), control.CodeVaultExists)
	if again != (control.VaultKeysResult{}) {
		t.Fatal("a second setup answered keys")
	}
	h.wantTestUses(e, add)
	e = h.restart(e, keys.MachineKey)
	h.wantStatus(e, control.VaultOpen, "")
	h.wantTestUses(e, add)
	h.noSecretAnywhere(add.Secret, add.Key, pass, keys.RecoveryKey, strings.TrimSpace(keys.MachineKey))
	wantActions(t, e, auditlog.OperationVaultRead)
}

func TestALockedVaultStopsTheChannelsWithTheReasonUntilAPersonOpensIt(t *testing.T) {
	h := newVaultHost(t)
	e := h.start()
	add := inventedWebhook("ops")
	if err := e.do(control.NotifyAddCommand, add, nil); err != nil {
		t.Fatal(err)
	}
	pass := rand.Text()
	var keys control.VaultKeysResult
	if err := e.do(control.VaultSetupCommand, control.VaultSetupArgs{Passphrase: pass, Strict: true}, &keys); err != nil {
		t.Fatal(err)
	}
	if keys.MachineKey != "" {
		t.Fatal("the strict setup answered a machine key")
	}
	e = h.restart(e, "")
	if st := h.wantStatus(e, control.VaultLocked, control.VaultReasonStrict); !st.Strict {
		t.Fatalf("status = %+v", st)
	}
	wantCode(t, e.do(control.NotifyTestCommand, control.NotifyNameArgs{Name: "ops"}, nil), control.CodeVaultLocked)
	wantCode(t, e.do(control.NotifyAddCommand, inventedWebhook("mail"), nil), control.CodeVaultLocked)
	if err := e.status(); err != nil {
		t.Fatalf("the service does not go on: %v", err)
	}
	wrong := rand.Text()
	err := e.do(control.VaultUnlockCommand, control.VaultUnlockArgs{Passphrase: wrong}, nil)
	wantCode(t, err, control.CodeWrongPassphrase)
	noSecret(t, "the answer", err.Error(), wrong)
	wantCode(t, e.do(control.VaultUnlockCommand, control.VaultUnlockArgs{Passphrase: pass, RecoveryKey: keys.RecoveryKey}, nil), control.CodeInvalid)
	var st control.VaultStatusResult
	if err := e.do(control.VaultUnlockCommand, control.VaultUnlockArgs{RecoveryKey: keys.RecoveryKey}, &st); err != nil || st.State != control.VaultOpen {
		t.Fatalf("unlock with the recovery key = %+v, %v", st, err)
	}
	h.wantTestUses(e, add)
	e = h.restart(e, "")
	if err := e.do(control.VaultUnlockCommand, control.VaultUnlockArgs{Passphrase: pass}, nil); err != nil {
		t.Fatal(err)
	}
	h.wantTestUses(e, add)
	wantActions(t, e, auditlog.OperationVaultUnlock)
	h.noSecretAnywhere(add.Secret, add.Key, pass, wrong, keys.RecoveryKey)
}

func TestTheWayThePassphraseAndTheRecoveryKeyChangeWithRoot(t *testing.T) {
	h := newVaultHost(t)
	e := h.start()
	pass := rand.Text()
	var keys control.VaultKeysResult
	if err := e.do(control.VaultSetupCommand, control.VaultSetupArgs{Passphrase: pass, Strict: true}, &keys); err != nil {
		t.Fatal(err)
	}
	var standard control.VaultKeysResult
	if err := e.do(control.VaultModeCommand, control.VaultModeArgs{Passphrase: pass}, &standard); err != nil || standard.MachineKey == "" || standard.RecoveryKey != "" {
		t.Fatalf("switch to standard = %v", err)
	}
	e = h.restart(e, standard.MachineKey)
	h.wantStatus(e, control.VaultOpen, "")
	next := rand.Text()
	wantCode(t, e.do(control.VaultPassphraseCommand, control.VaultPassphraseArgs{Passphrase: rand.Text(), NewPassphrase: next}, nil), control.CodeWrongPassphrase)
	if err := e.do(control.VaultPassphraseCommand, control.VaultPassphraseArgs{RecoveryKey: keys.RecoveryKey, NewPassphrase: next}, nil); err != nil {
		t.Fatal(err)
	}
	var recovery control.VaultKeysResult
	if err := e.do(control.VaultRecoveryCommand, control.VaultRecoveryArgs{Passphrase: next}, &recovery); err != nil || recovery.RecoveryKey == "" || recovery.MachineKey != "" {
		t.Fatalf("new recovery key = %v", err)
	}
	if err := e.do(control.VaultModeCommand, control.VaultModeArgs{Passphrase: next, Strict: true}, nil); err != nil {
		t.Fatal(err)
	}
	e = h.restart(e, standard.MachineKey)
	h.wantStatus(e, control.VaultLocked, control.VaultReasonStrict)
	wantCode(t, e.do(control.VaultUnlockCommand, control.VaultUnlockArgs{RecoveryKey: keys.RecoveryKey}, nil), control.CodeWrongRecoveryKey)
	if err := e.do(control.VaultUnlockCommand, control.VaultUnlockArgs{RecoveryKey: recovery.RecoveryKey}, nil); err != nil {
		t.Fatal(err)
	}
	wantActions(t, e, auditlog.OperationVaultChange)
	h.noSecretAnywhere(pass, next, keys.RecoveryKey, recovery.RecoveryKey, strings.TrimSpace(standard.MachineKey))
}

// An update starts the new program on the state as it is: the credentials stay unencrypted and the status says so.
func TestARestartSetsUpNoVault(t *testing.T) {
	h := newVaultHost(t)
	e := h.start()
	add := inventedWebhook("ops")
	if err := e.do(control.NotifyAddCommand, add, nil); err != nil {
		t.Fatal(err)
	}
	e = h.restart(e, "")
	if st := h.wantStatus(e, control.VaultNone, ""); st.Plain != 2 {
		t.Fatalf("status = %+v", st)
	}
	if _, err := os.Stat(filepath.Join(h.state, hostvault.Dir)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a restart set up a vault: %v", err)
	}
	h.wantTestUses(e, add)
	wantCode(t, e.do(control.VaultUnlockCommand, control.VaultUnlockArgs{Passphrase: rand.Text()}, nil), control.CodeNoVault)
}
