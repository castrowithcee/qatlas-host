package hostvault

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/castrowithcee/qatlas-kit/vault"
)

// Setup creates the vault with passphrase, takes every unencrypted credential into it and then removes them
// unencrypted. It answers the recovery key and, unless strict, the machine key. A failure before both exist leaves
// no vault, so the unencrypted credentials stay the ones that count.
func (s *Store) Setup(passphrase string, strict bool) (Keys, error) {
	s.register(passphrase)
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.v.State()
	if err != nil {
		return Keys{}, err
	}
	if state != vault.StateAbsent {
		return Keys{}, vault.ErrExists
	}
	doc, err := s.plainDocument()
	if err != nil {
		return Keys{}, err
	}
	data, err := json.Marshal(doc)
	defer clear(data)
	if err != nil {
		return Keys{}, err
	}
	if err := s.v.Create(passphrase, data); err != nil {
		s.discard()
		return Keys{}, err
	}
	keys, err := s.newKeys(strict)
	if err != nil {
		s.discard()
		return Keys{}, err
	}
	s.reason = ""
	s.dropPlain(doc)
	return keys, nil
}

func (s *Store) plainDocument() (document, error) {
	doc := document{Schema: schema, Values: map[string]string{}}
	entries, err := s.plain.List()
	if err != nil {
		return doc, err
	}
	for _, e := range entries {
		if doc.Values[e.Name], err = s.plain.Value(e.Name); err != nil {
			return doc, err
		}
	}
	return doc, nil
}

func (s *Store) newKeys(strict bool) (Keys, error) {
	var keys Keys
	var err error
	if keys.Recovery, err = s.v.NewRecoveryKey(); err != nil {
		return Keys{}, err
	}
	if !strict {
		if keys.Machine, err = s.v.NewMachineKey(); err != nil {
			return Keys{}, err
		}
	}
	s.register(keys.Recovery, strings.TrimSpace(string(keys.Machine)))
	return keys, nil
}

// discard removes the vault of a failed setup. It holds nothing that is not still unencrypted.
func (s *Store) discard() {
	s.v.Forget()
	_ = os.RemoveAll(s.v.Dir())
}

// Unlock opens the vault with the passphrase or, when it is empty, with the recovery key. An open vault stays open.
func (s *Store) Unlock(passphrase, recoveryKey string) error {
	s.register(passphrase, recoveryKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.unlock(passphrase, recoveryKey)
}

func (s *Store) unlock(passphrase, recoveryKey string) error {
	var err error
	if passphrase != "" {
		_, err = s.v.Unlock(passphrase)
	} else {
		_, err = s.v.UnlockWithRecoveryKey(recoveryKey)
	}
	if err != nil {
		return err
	}
	return s.opened()
}

// prove checks the passphrase of an open vault, or opens a locked one with it. A vault that a machine key opened
// and that has not moved to the hybrid key yet is locked and opened again with the passphrase, because only an
// unlock with it moves the key file and lets the bridge file go with the next new key.
func (s *Store) prove(passphrase string) error {
	state, err := s.v.State()
	if err != nil {
		return err
	}
	if state == vault.StateUnlocked {
		if err := s.v.VerifyPassphrase(passphrase); err != nil {
			return err
		}
		if kit, err := s.v.Status(); err != nil || !kit.Bridge {
			return err
		}
		s.v.Forget()
	}
	return s.unlock(passphrase, "")
}

// SetStrict switches the vault to the strict way, which removes its machine key, or to the standard way, which
// answers a new machine key. It needs the passphrase.
func (s *Store) SetStrict(passphrase string, strict bool) (Keys, error) {
	s.register(passphrase)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.prove(passphrase); err != nil {
		return Keys{}, err
	}
	if strict {
		return Keys{}, s.v.RemoveMachineKey()
	}
	machine, err := s.v.NewMachineKey()
	if err != nil {
		return Keys{}, err
	}
	s.register(strings.TrimSpace(string(machine)))
	return Keys{Machine: machine}, nil
}

// ChangePassphrase sets next as the passphrase after checking the current one or, when it is empty, the recovery
// key. The recovery key and the machine key stay valid.
func (s *Store) ChangePassphrase(passphrase, recoveryKey, next string) error {
	s.register(passphrase, recoveryKey, next)
	s.mu.Lock()
	defer s.mu.Unlock()
	if passphrase != "" {
		return s.v.ChangePassphrase(passphrase, next)
	}
	return s.v.ResetPassphrase(recoveryKey, next)
}

// NewRecoveryKey replaces the recovery key and answers the new one. It needs the passphrase.
func (s *Store) NewRecoveryKey(passphrase string) (Keys, error) {
	s.register(passphrase)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.prove(passphrase); err != nil {
		return Keys{}, err
	}
	recovery, err := s.v.NewRecoveryKey()
	if err != nil {
		return Keys{}, err
	}
	s.register(recovery)
	return Keys{Recovery: recovery}, nil
}
