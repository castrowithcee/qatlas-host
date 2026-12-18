package hostdescription

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Write writes the description to p, readable by its owner only, through a new file in the folder of p, so the backup
// never saves half of it.
func (d Description) Write(p string) error {
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".description-*") // 0600
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	if err = errors.Join(err, f.Close()); err == nil {
		err = os.Rename(f.Name(), p)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}
