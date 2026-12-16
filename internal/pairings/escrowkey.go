package pairings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-kit/configfile"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
)

const (
	// EscrowKeyFile holds, in the state folder of the host service, the key this instance reads the backup keys of
	// its coupled hosts with. Only the host service reads or writes it, and a swap of the SSH key leaves it alone.
	EscrowKeyFile = "control-escrow-key.json"
	// escrowKeySchema is the format number of control-escrow-key.json.
	escrowKeySchema = 1
)

type escrowKeyDoc struct {
	Schema     int    `json:"schema"`
	PrivateKey string `json:"private_key"`
}

// LoadOrCreateEscrowKey returns the key for the backup keys of the coupled hosts and makes it on first use, never
// over an existing file or link; a damaged file or one of another format number is refused and kept.
func LoadOrCreateEscrowKey(stateDir string) (keyescrow.Key, error) {
	path := filepath.Join(stateDir, EscrowKeyFile)
	for range 2 {
		key, err := LoadEscrowKey(stateDir)
		if err == nil || !errors.Is(err, fs.ErrNotExist) {
			return key, err
		}
		if key, err = keyescrow.NewKey(); err != nil {
			return keyescrow.Key{}, err
		}
		data, err := json.Marshal(escrowKeyDoc{Schema: escrowKeySchema, PrivateKey: key.Text()})
		if err != nil {
			return keyescrow.Key{}, err
		}
		if err := configfile.WriteNewPrivateFile(path, data); err != nil && !errors.Is(err, fs.ErrExist) {
			return keyescrow.Key{}, err
		}
	}
	return keyescrow.Key{}, fmt.Errorf("%s cannot be created", path)
}

// LoadEscrowKey reads the key of LoadOrCreateEscrowKey; a missing file is fs.ErrNotExist.
func LoadEscrowKey(stateDir string) (keyescrow.Key, error) {
	path := filepath.Join(stateDir, EscrowKeyFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return keyescrow.Key{}, err
	}
	if err := formatnum.CheckJSON(path, "schema", data, escrowKeySchema); err != nil {
		return keyescrow.Key{}, err
	}
	var d escrowKeyDoc
	if strictDecode(data, &d) != nil {
		return keyescrow.Key{}, fmt.Errorf("%s is damaged", path)
	}
	key, err := keyescrow.ParseKey(d.PrivateKey)
	if err != nil {
		return keyescrow.Key{}, fmt.Errorf("%s: %w", path, err)
	}
	return key, nil
}
