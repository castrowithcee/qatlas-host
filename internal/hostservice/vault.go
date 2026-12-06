package hostservice

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-kit/redact"
	"github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/credentials"
	"github.com/castrowithcee/qatlas-host/internal/hostvault"
)

var (
	errVaultOff = control.NewError(control.CodeInternal,
		"the credential store of the host service cannot be used; see the log of the host service")
	errVaultLocked = control.NewError(control.CodeVaultLocked, credentials.ErrLocked.Error())
	errOneSecret   = control.NewError(control.CodeInvalid, "give exactly one of the passphrase and the recovery key")
)

// openVault opens the credential store of the host service and, with the machine key systemd passed in
// cfg.CredentialsDir, its vault. A store that cannot be opened is nil with the reason in the log, and the service
// goes on; a vault that stays locked is logged too.
func openVault(cfg Config, secrets *redact.Redactor, log *slog.Logger) *hostvault.Store {
	store, err := hostvault.Open(cfg.StateDir, secrets.Add, cfg.vaultWorkFactor)
	if err != nil {
		log.Error("the credential store of the host service cannot be used, the service goes on without it", "error", err)
		return nil
	}
	if err := store.Start(readMachineKey(cfg.CredentialsDir, log)); err != nil {
		log.Warn("the vault of the host service stays locked until a person opens it", "error", err)
	}
	return store
}

// readMachineKey reads the machine key systemd passed; without one it is empty.
func readMachineKey(dir string, log *slog.Logger) []byte {
	if dir == "" {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(dir, hostvault.MachineKeyCredential))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Warn("the machine key of the vault cannot be read", "error", err)
	}
	return data
}

func (s *server) vaultStore() (*hostvault.Store, error) {
	if s.vault == nil {
		return nil, errVaultOff
	}
	return s.vault, nil
}

// vaultFailure is the answer to a failed vault command; its text is fixed and never holds a secret.
func (s *server) vaultFailure(err error) error {
	switch {
	case errors.Is(err, credentials.ErrLocked):
		return errVaultLocked
	case errors.Is(err, vault.ErrAbsent):
		return control.NewError(control.CodeNoVault, "the host service has no vault; set it up first")
	case errors.Is(err, vault.ErrExists):
		return control.NewError(control.CodeVaultExists, "the host service has a vault already")
	case errors.Is(err, vault.ErrWrongPassphrase):
		return control.NewError(control.CodeWrongPassphrase, "the passphrase does not open the vault")
	case errors.Is(err, vault.ErrWrongRecoveryKey), errors.Is(err, vault.ErrNoKey):
		return control.NewError(control.CodeWrongRecoveryKey, "the recovery key does not open the vault")
	case errors.Is(err, vault.ErrEmptyPassphrase):
		return control.NewError(control.CodeInvalid, "the passphrase must not be empty")
	}
	s.log.Error("the vault of the host service failed", "error", err)
	return control.NewError(control.CodeInternal, "the vault of the host service failed; see the log of the host service")
}

// oneSecret checks that exactly one of a passphrase and a recovery key is given.
func oneSecret(passphrase, recoveryKey string) error {
	if (passphrase == "") == (recoveryKey == "") {
		return errOneSecret
	}
	return nil
}

func (s *server) vaultStatus(c *call) (any, error) {
	store, err := s.vaultStore()
	if err != nil {
		return nil, err
	}
	if err := decodeArgs(c.args, &struct{}{}); err != nil {
		return nil, err
	}
	res, err := store.Status()
	if err != nil {
		return nil, s.vaultFailure(err)
	}
	return res, nil
}

func (s *server) vaultSetup(c *call) (any, error) {
	store, err := s.vaultStore()
	if err != nil {
		return nil, err
	}
	var a control.VaultSetupArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	keys, err := store.Setup(a.Passphrase, a.Strict)
	if err != nil {
		return nil, s.vaultFailure(err)
	}
	return control.VaultKeysResult{RecoveryKey: keys.Recovery, MachineKey: string(keys.Machine)}, nil
}

func (s *server) vaultUnlock(c *call) (any, error) {
	store, err := s.vaultStore()
	if err != nil {
		return nil, err
	}
	var a control.VaultUnlockArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	if err := oneSecret(a.Passphrase, a.RecoveryKey); err != nil {
		return nil, err
	}
	if err := store.Unlock(a.Passphrase, a.RecoveryKey); err != nil {
		return nil, s.vaultFailure(err)
	}
	return s.vaultStatus(&call{})
}

func (s *server) vaultMode(c *call) (any, error) {
	store, err := s.vaultStore()
	if err != nil {
		return nil, err
	}
	var a control.VaultModeArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	keys, err := store.SetStrict(a.Passphrase, a.Strict)
	if err != nil {
		return nil, s.vaultFailure(err)
	}
	return control.VaultKeysResult{MachineKey: string(keys.Machine)}, nil
}

func (s *server) vaultPassphrase(c *call) (any, error) {
	store, err := s.vaultStore()
	if err != nil {
		return nil, err
	}
	var a control.VaultPassphraseArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	if err := oneSecret(a.Passphrase, a.RecoveryKey); err != nil {
		return nil, err
	}
	if err := store.ChangePassphrase(a.Passphrase, a.RecoveryKey, a.NewPassphrase); err != nil {
		return nil, s.vaultFailure(err)
	}
	return struct{}{}, nil
}

func (s *server) vaultRecovery(c *call) (any, error) {
	store, err := s.vaultStore()
	if err != nil {
		return nil, err
	}
	var a control.VaultRecoveryArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	keys, err := store.NewRecoveryKey(a.Passphrase)
	if err != nil {
		return nil, s.vaultFailure(err)
	}
	return control.VaultKeysResult{RecoveryKey: keys.Recovery}, nil
}
