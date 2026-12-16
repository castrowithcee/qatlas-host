package backuptarget

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
)

const (
	// KeptKeysPath holds the keys of the targets encrypted for the control stations that keep them: root:qhost, 0640,
	// readable by the host service, which hands each station its own. It does not exist before the first.
	KeptKeysPath = "/etc/qhost/backup-keys.json"
	// KeptKeysFormat is the format number of KeptKeysPath.
	KeptKeysFormat = 1
)

// KeptKeys is the content of KeptKeysPath: for each target the key sealed by keyescrow.Seal, by the recipient.
type KeptKeys struct {
	Format  int                          `json:"format"`
	Targets map[string]map[string]string `json:"targets"`
}

// ParseKeptKeys reads the file. An empty one holds no key; another format number, an unknown field or an entry of
// another form is refused and the file is never read in part.
func ParseKeptKeys(data []byte) (KeptKeys, error) {
	k := KeptKeys{Format: KeptKeysFormat, Targets: map[string]map[string]string{}}
	if len(bytes.TrimSpace(data)) == 0 {
		return k, nil
	}
	if err := formatnum.CheckJSON(KeptKeysPath, "format", data, KeptKeysFormat); err != nil {
		return KeptKeys{}, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&k); err != nil {
		return KeptKeys{}, fmt.Errorf("%s cannot be read: %w", KeptKeysPath, err)
	}
	if k.Targets == nil {
		k.Targets = map[string]map[string]string{}
	}
	for name, byRecipient := range k.Targets {
		for recipient, sealed := range byRecipient {
			if !ValidName(name) || !keyescrow.ValidRecipient(recipient) || sealed == "" || len(sealed) > keyescrow.MaxSealed {
				return KeptKeys{}, fmt.Errorf("%s holds an entry that is not valid", KeptKeysPath)
			}
		}
	}
	return k, nil
}

// ReadKeptKeys reads the file at path; a missing file holds no key.
func ReadKeptKeys(path string) (KeptKeys, error) {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return KeptKeys{}, err
	}
	return ParseKeptKeys(data)
}

// Marshal writes the file in its stable form.
func (k KeptKeys) Marshal() ([]byte, error) {
	k.Format = KeptKeysFormat
	b, err := json.MarshalIndent(k, "", "  ")
	return append(b, '\n'), err
}

// With returns a copy with the keys of target by recipient; an empty map removes the target.
func (k KeptKeys) With(target string, byRecipient map[string]string) KeptKeys {
	out := KeptKeys{Format: KeptKeysFormat, Targets: maps.Clone(k.Targets)}
	if out.Targets == nil {
		out.Targets = map[string]map[string]string{}
	}
	if len(byRecipient) == 0 {
		delete(out.Targets, target)
	} else {
		out.Targets[target] = byRecipient
	}
	return out
}
