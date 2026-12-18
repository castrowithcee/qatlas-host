// Package hostvault is the credential store of the host service. Without a vault it is the unencrypted store of
// package credentials. Once an administrator set up the vault, every credential lies in a vault of the kit,
// which the service opens at its start with the machine key systemd passes, or which a person opens with the
// passphrase or the recovery key. While it is locked, every credential fails with credentials.ErrLocked.
package hostvault

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/credentials"
)

const (
	// Dir is the folder of the vault inside the state directory.
	Dir = "vault"
	// MachineKeyCredential names the systemd credential that carries the machine key to the service.
	MachineKeyCredential = "vault-machine-key"
	// MachineKeyPath is where root keeps the machine key: below the folder of root that neither service reaches,
	// apart from the state and the configuration of the host service, which backups and copies take along.
	MachineKeyPath = "/var/lib/qhost-host/vault/machine-key"

	// DropInPath is the systemd drop-in that hands the machine key to the service. It exists only while the machine
	// key does: LoadCredential= on a missing file stops the start of the unit.
	DropInPath = "/etc/systemd/system/qhost.service.d/20-vault-machine-key.conf"
	// DropInContent is the content of the drop-in.
	DropInContent = "[Service]\nLoadCredential=" + MachineKeyCredential + ":" + MachineKeyPath + "\n"

	schema         = 1
	machineKeyFile = "key.machine"
)

// document is what the vault holds.
type document struct {
	Schema int               `json:"schema"`
	Values map[string]string `json:"values"`
}

// Keys are the keys a setup or a change creates, handed out once.
type Keys struct {
	Recovery string
	Machine  []byte
}

// Store holds the credentials of the host service. It is safe for concurrent use.
type Store struct {
	mu       sync.Mutex
	plain    *credentials.Store
	v        *vault.Vault
	onSecret func(...string)
	// reason tells why the vault stayed locked at the start.
	reason string
}

// Open opens the store in stateDir as credentials.Open does; it creates no vault. onSecret receives every secret
// the store reads or is given, the passphrase and the keys included. workFactor is the scrypt work factor of a new
// passphrase, 0 for the default of the kit.
func Open(stateDir string, onSecret func(...string), workFactor int) (*Store, error) {
	plain, err := credentials.Open(stateDir, onSecret)
	if err != nil {
		return nil, err
	}
	v, err := vault.New(vault.Options{
		Dir: filepath.Join(stateDir, Dir),
		Files: vault.Files{Key: "key.passphrase", RecoveryKey: "key.recovery", MachineKey: machineKeyFile,
			Bridge: "key.bridge", PreviousKey: "key.previous", Recipient: "recipient", Document: "document",
			Pending: "pending"},
		Schemas:    []int{schema},
		WorkFactor: workFactor,
	})
	if err != nil {
		return nil, err
	}
	return &Store{plain: plain, v: v, onSecret: onSecret}, nil
}

func (s *Store) register(secrets ...string) {
	if s.onSecret != nil {
		s.onSecret(secrets...)
	}
}

// Start opens a locked vault with machineKey, the content of the systemd credential, and clears it. A vault in the
// strict way, an empty machineKey and a wrong one leave it locked with the reason in the status; the error tells
// what to log, nil when there is nothing to tell.
func (s *Store) Start(machineKey []byte) error {
	defer clear(machineKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.v.State()
	if err != nil {
		s.reason = control.VaultReasonFailed
		return err
	}
	if state != vault.StateLocked {
		return nil
	}
	strict, err := s.strict()
	switch {
	case err != nil:
		s.reason = control.VaultReasonFailed
		return err
	case strict:
		s.reason = control.VaultReasonStrict
		return nil
	case len(machineKey) == 0:
		s.reason = control.VaultReasonNoMachineKey
		return errors.New("systemd passed no machine key")
	}
	if _, err := s.v.UnlockWithMachineKey(machineKey); err != nil {
		s.reason = control.VaultReasonFailed
		if errors.Is(err, vault.ErrWrongMachineKey) || errors.Is(err, vault.ErrNoKey) {
			s.reason = control.VaultReasonWrongMachineKey
		}
		return err
	}
	return s.opened()
}

// strict reports whether the vault has no machine key.
func (s *Store) strict() (bool, error) {
	_, err := os.Lstat(filepath.Join(s.v.Dir(), machineKeyFile))
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	return false, err
}

// opened registers the secrets of the vault just opened and removes what an interrupted setup left unencrypted.
func (s *Store) opened() error {
	doc, err := s.read()
	if err != nil {
		s.v.Forget()
		s.reason = control.VaultReasonFailed
		return err
	}
	s.reason = ""
	s.register(slices.Collect(maps.Values(doc.Values))...)
	s.dropPlain(doc)
	return nil
}

// dropPlain removes every unencrypted credential the vault holds with the same value. A failure leaves it, and
// the status counts it.
func (s *Store) dropPlain(doc document) {
	entries, err := s.plain.List()
	if err != nil {
		return
	}
	for _, e := range entries {
		if v, ok := doc.Values[e.Name]; ok {
			if pv, err := s.plain.Value(e.Name); err == nil && pv == v {
				_ = s.plain.Delete(e.Name)
			}
		}
	}
}

func (s *Store) read() (document, error) {
	data, err := s.v.Document()
	defer clear(data)
	doc := document{Schema: schema}
	if err != nil || data == nil {
		doc.Values = map[string]string{}
		return doc, err
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return doc, vault.ErrDamaged
	}
	if doc.Values == nil {
		doc.Values = map[string]string{}
	}
	return doc, nil
}

func (s *Store) write(doc document) error {
	data, err := json.Marshal(doc)
	defer clear(data)
	if err != nil {
		return err
	}
	return s.v.Write(data)
}

// state is the state of the vault; an error counts as locked, since nothing can be read then.
func (s *Store) state() (vault.State, error) {
	state, err := s.v.State()
	if err != nil {
		return vault.StateLocked, err
	}
	return state, nil
}

// Set stores a credential; the checks and errors are those of credentials.Store.Set.
func (s *Store) Set(name, value string) error {
	if !credentials.ValidName(name) {
		return credentials.ErrInvalidName
	}
	if err := credentials.ValidateValue(value); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch state, err := s.state(); {
	case err != nil:
		return err
	case state == vault.StateAbsent:
		return s.plain.Set(name, value)
	case state != vault.StateUnlocked:
		return credentials.ErrLocked
	}
	s.register(value)
	doc, err := s.read()
	if err != nil {
		return err
	}
	doc.Values[name] = value
	return s.write(doc)
}

// Value returns a credential. The caller must keep it out of errors, logs and results.
func (s *Store) Value(name string) (string, error) {
	if !credentials.ValidName(name) {
		return "", credentials.ErrInvalidName
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch state, err := s.state(); {
	case err != nil:
		return "", err
	case state == vault.StateAbsent:
		return s.plain.Value(name)
	case state != vault.StateUnlocked:
		return "", credentials.ErrLocked
	}
	doc, err := s.read()
	if err != nil {
		return "", err
	}
	v, ok := doc.Values[name]
	if !ok {
		return "", credentials.ErrNotFound
	}
	return v, nil
}

// Delete removes a credential; a missing one is credentials.ErrNotFound.
func (s *Store) Delete(name string) error {
	if !credentials.ValidName(name) {
		return credentials.ErrInvalidName
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch state, err := s.state(); {
	case err != nil:
		return err
	case state == vault.StateAbsent:
		return s.plain.Delete(name)
	case state != vault.StateUnlocked:
		return credentials.ErrLocked
	}
	doc, err := s.read()
	if err != nil {
		return err
	}
	if _, ok := doc.Values[name]; !ok {
		return credentials.ErrNotFound
	}
	delete(doc.Values, name)
	return s.write(doc)
}

// Status describes the vault without any secret.
func (s *Store) Status() (control.VaultStatusResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := s.plain.List()
	if err != nil {
		return control.VaultStatusResult{}, err
	}
	res := control.VaultStatusResult{State: control.VaultNone, Plain: len(entries)}
	state, err := s.v.State()
	if err != nil {
		return control.VaultStatusResult{}, err
	}
	switch state {
	case vault.StateAbsent:
		return res, nil
	case vault.StateUnlocked:
		res.State = control.VaultOpen
	default:
		res.State, res.Reason = control.VaultLocked, s.reason
	}
	kit, err := s.v.Status()
	if err != nil {
		return control.VaultStatusResult{}, err
	}
	res.RenewKeys = kit.Bridge
	res.Strict, err = s.strict()
	return res, err
}
