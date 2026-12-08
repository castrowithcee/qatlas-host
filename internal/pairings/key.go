// Package pairings keeps what this host holds as a control station: its own SSH key and the hosts it is coupled
// to. Both live in the state folder of the host service and hold no secret of another host.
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
	// KeyFile holds, in the state folder of the host service, the permanent SSH key of this instance. Only the
	// host service reads or writes it, and only its public half ever leaves the host.
	KeyFile = "control-key.json"
	// keySchema is the format number of control-key.json.
	keySchema = 1
)

type keyDoc struct {
	Schema int `json:"schema"`
	// PrivateKey is an ed25519 key in OpenSSH PEM form.
	PrivateKey string `json:"private_key"`
}

// LoadOrCreateKey returns the key of this instance and makes it on first use. The file is created with access for
// the service alone, never over an existing file or link; a file of another format number is refused and kept.
func LoadOrCreateKey(stateDir string) (ssh.Signer, error) {
	path := filepath.Join(stateDir, KeyFile)
	for range 2 {
		data, err := os.ReadFile(path)
		if err == nil {
			return parseKey(path, data)
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if err := createKey(path); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	return nil, fmt.Errorf("%s cannot be created", path)
}

func createKey(path string) error {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		return err
	}
	data, err := json.Marshal(keyDoc{Schema: keySchema, PrivateKey: string(pem.EncodeToMemory(block))})
	if err != nil {
		return err
	}
	return configfile.WriteNewPrivateFile(path, data)
}

func parseKey(path string, data []byte) (ssh.Signer, error) {
	if err := formatnum.CheckJSON(path, "schema", data, keySchema); err != nil {
		return nil, err
	}
	var d keyDoc
	if err := strictDecode(data, &d); err != nil {
		return nil, fmt.Errorf("%s is damaged", path)
	}
	signer, err := ssh.ParsePrivateKey([]byte(d.PrivateKey))
	if err != nil || signer.PublicKey().Type() != ssh.KeyAlgoED25519 {
		return nil, fmt.Errorf("%s holds no usable ed25519 key", path)
	}
	return signer, nil
}
