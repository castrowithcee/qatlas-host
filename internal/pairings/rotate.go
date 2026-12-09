package pairings

import (
	"errors"
	"io/fs"

	"golang.org/x/crypto/ssh"
)

// Rotate makes a new current key and keeps it before it is sent anywhere, with every key of this instance a
// pairing may still hold; the pairings of format 1 are first written in the current format, naming the key they
// hold. It returns the keys it kept.
func Rotate(stateDir string) (Keys, error) {
	s, err := Open(stateDir)
	if err != nil {
		return Keys{}, err
	}
	if err := s.upgradeFile(); err != nil {
		return Keys{}, err
	}
	named, err := s.named()
	if err != nil {
		return Keys{}, err
	}
	keys, err := LoadKeys(stateDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Keys{}, err
	}
	text, err := newKeyText()
	if err != nil {
		return Keys{}, err
	}
	if err := writeKeys(stateDir, text, keys.texts(append([]ssh.Signer{keys.Current}, keys.Older...), named)); err != nil {
		return Keys{}, err
	}
	return LoadKeys(stateDir)
}

// Prune drops the older keys that no pairing names any more and leaves the key file as it is when there are none.
func Prune(stateDir string) error {
	s, err := Open(stateDir)
	if err != nil {
		return err
	}
	named, err := s.named()
	if err != nil {
		return err
	}
	keys, err := LoadKeys(stateDir)
	if err != nil {
		return err
	}
	kept := keys.texts(keys.Older, named)
	if len(kept) == len(keys.Older) {
		return nil
	}
	return writeKeys(stateDir, keys.text[Fingerprint(keys.Current)], kept)
}

// named returns the fingerprints of the keys the pairings hold or may hold.
func (s *Store) named() (map[string]bool, error) {
	list, err := s.List()
	named := map[string]bool{}
	for _, p := range list {
		named[p.KeyFingerprint], named[p.TryingKeyFingerprint] = true, true
	}
	delete(named, "")
	return named, err
}

// SwapOpen reports whether p does not hold the current key of keys, so a swap is open for it.
func (k Keys) SwapOpen(p Pairing) bool {
	return k.Current != nil && p.KeyFingerprint != Fingerprint(k.Current)
}
