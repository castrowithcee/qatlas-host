package hostvault

import (
	"errors"

	"github.com/castrowithcee/qatlas-kit/vault"
)

// ErrNoSecret is the refusal to adopt a vault without its passphrase or recovery key.
var ErrNoSecret = errors.New("the vault opens only with its passphrase or its recovery key")

// Adopt opens the vault of the state in stateDir that came from another host, whose machine key no backup holds, and
// answers a new machine key for this host. The key is nil for a state without a vault and for one in the strict way,
// which stays strict. A wrong passphrase or recovery key changes nothing.
func Adopt(stateDir, passphrase, recoveryKey string) ([]byte, error) {
	return adopt(stateDir, passphrase, recoveryKey, 0)
}

func adopt(stateDir, passphrase, recoveryKey string, workFactor int) ([]byte, error) {
	s, err := Open(stateDir, nil, workFactor)
	if err != nil {
		return nil, err
	}
	state, err := s.v.State()
	if err != nil || state == vault.StateAbsent {
		return nil, err
	}
	if passphrase == "" && recoveryKey == "" {
		return nil, ErrNoSecret
	}
	if err := s.Unlock(passphrase, recoveryKey); err != nil {
		return nil, err
	}
	defer s.v.Forget()
	if strict, err := s.strict(); err != nil || strict {
		return nil, err
	}
	return s.v.NewMachineKey()
}
