// Package pairings keeps what this host holds as a control station: its own SSH keys, its key for the backup keys of
// the coupled hosts and the hosts it is coupled to. All live in the state folder of the host service and hold no
// secret of another host. The host service serializes every change of the files.
package pairings

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-kit/configfile"
	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	// KeyFile holds, in the state folder of the host service, the SSH keys of this instance. Only the host service
	// reads or writes it, and only their public halves ever leave the host.
	KeyFile = "control-key.json"
	// keySchema is the format number of control-key.json. Format 1 holds one key and no older keys.
	keySchema = 2
)

type keyDoc struct {
	Schema int `json:"schema"`
	// PrivateKey is the current ed25519 key in OpenSSH PEM form, OlderKeys those a host may still hold.
	PrivateKey string   `json:"private_key"`
	OlderKeys  []string `json:"older_keys,omitempty"`
}

// Keys are the keys of this instance: Current, which a new pairing and every swap carry, and the older ones a
// coupled host may still hold until it is moved to Current.
type Keys struct {
	Current ssh.Signer
	Older   []ssh.Signer
	// text holds the PEM form of each key by its fingerprint, since a signer cannot be encoded again.
	text map[string]string
}

// Fingerprint is the SHA256 fingerprint of the public half of k.
func Fingerprint(k ssh.Signer) string { return ssh.FingerprintSHA256(k.PublicKey()) }

// Find returns the key with the SHA256 fingerprint fp, or nil.
func (k Keys) Find(fp string) ssh.Signer {
	for _, s := range append([]ssh.Signer{k.Current}, k.Older...) {
		if s != nil && Fingerprint(s) == fp {
			return s
		}
	}
	return nil
}

// LoadOrCreateKey returns the current key of this instance and makes it on first use. The file is created with
// access for the service alone, never over an existing file or link; a file of another format number is refused
// and kept.
func LoadOrCreateKey(stateDir string) (ssh.Signer, error) {
	path := filepath.Join(stateDir, KeyFile)
	for range 2 {
		keys, err := LoadKeys(stateDir)
		if err == nil {
			return keys.Current, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		text, err := newKeyText()
		var data []byte
		if err == nil {
			data, err = json.Marshal(keyDoc{Schema: keySchema, PrivateKey: text})
		}
		if err == nil {
			err = configfile.WriteNewPrivateFile(path, data)
		}
		if err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	return nil, fmt.Errorf("%s cannot be created", path)
}

// LoadKeys reads the keys of this instance; a missing file is fs.ErrNotExist.
func LoadKeys(stateDir string) (Keys, error) {
	path := filepath.Join(stateDir, KeyFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return Keys{}, err
	}
	if err := formatnum.CheckJSON(path, "schema", data, keySchema, 1); err != nil {
		return Keys{}, err
	}
	var d keyDoc
	if err := strictDecode(data, &d); err != nil || (d.Schema == 1 && d.OlderKeys != nil) {
		return Keys{}, fmt.Errorf("%s is damaged", path)
	}
	keys := Keys{text: map[string]string{}}
	for i, text := range append([]string{d.PrivateKey}, d.OlderKeys...) {
		signer, err := ssh.ParsePrivateKey([]byte(text))
		if err != nil || signer.PublicKey().Type() != ssh.KeyAlgoED25519 {
			return Keys{}, fmt.Errorf("%s holds no usable ed25519 key", path)
		}
		if i == 0 {
			keys.Current = signer
		} else {
			keys.Older = append(keys.Older, signer)
		}
		keys.text[Fingerprint(signer)] = text
	}
	return keys, nil
}

// newKeyText makes a new ed25519 key in OpenSSH PEM form.
func newKeyText() (string, error) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		return "", err
	}
	return string(pem.EncodeToMemory(block)), nil
}

// texts returns the PEM form of the keys of list whose fingerprint named holds, in their order.
func (k Keys) texts(list []ssh.Signer, named map[string]bool) []string {
	var out []string
	for _, s := range list {
		if s != nil && named[Fingerprint(s)] {
			out = append(out, k.text[Fingerprint(s)])
		}
	}
	return out
}

// writeKeys replaces the key file with current and older, in PEM form.
func writeKeys(stateDir, current string, older []string) error {
	data, err := json.Marshal(keyDoc{Schema: keySchema, PrivateKey: current, OlderKeys: older})
	if err != nil {
		return err
	}
	return replaceKeys(stateDir, data)
}

// replaceKeys writes data as the key file: a new private file next to it, synced and renamed over it, so the file
// holds either the old or the new keys, never follows a link and leaves no copy of a dropped key behind.
func replaceKeys(stateDir string, data []byte) error {
	path := filepath.Join(stateDir, KeyFile)
	tmp := path + ".new"
	if err := os.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := configfile.WriteNewPrivateFile(tmp, data); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	dir, err := os.Open(stateDir)
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	return dir.Sync()
}
