package pairings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"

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
// over an existing document; a damaged one or one of another format number is refused and kept.
func LoadOrCreateEscrowKey(files Storage) (keyescrow.Key, error) {
	for range 2 {
		key, err := LoadEscrowKey(files)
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
		if err := create(files, EscrowKeyFile, data); err != nil {
			return keyescrow.Key{}, err
		}
	}
	return keyescrow.Key{}, fmt.Errorf("%s cannot be created", files.Where(EscrowKeyFile))
}

// LoadEscrowKey reads the key of LoadOrCreateEscrowKey; a missing document is fs.ErrNotExist.
func LoadEscrowKey(files Storage) (keyescrow.Key, error) {
	path := files.Where(EscrowKeyFile)
	data, err := files.Read(EscrowKeyFile)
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
