package backup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/window"
)

// HostFilePath is the production path of the host-wide backup switch. Like the host window it is owned by
// root, written only by the client running under sudo and read afresh by every deploy service instance.
const HostFilePath = "/etc/qhost-deploy/backup.json"

const hostSchema = 1

// ErrHostFile is a host backup file that cannot be used: its format number is not read by this version or its
// content is malformed. The file is never changed because of it.
var ErrHostFile = errors.New("the host backup file cannot be used")

type hostDoc struct {
	Schema  int   `json:"schema"`
	Backups *bool `json:"backups"`
}

// ReadHostSwitch tells whether the file at path switches automatic backups off for the host. A missing file
// means they are on. ok is false then.
func ReadHostSwitch(path string) (off, ok bool, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	if err := formatnum.CheckJSON(path, "schema", data, hostSchema); err != nil {
		return false, false, err
	}
	var d hostDoc
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&d) != nil || d.Backups == nil {
		return false, false, fmt.Errorf("%w: %s is malformed", ErrHostFile, path)
	}
	return !*d.Backups, true, nil
}

// WriteHostSwitch switches automatic backups off (on false) or on for the host in the file at path. A file that
// exists but cannot be used is refused and kept.
func WriteHostSwitch(path string, on bool) error {
	if _, _, err := ReadHostSwitch(path); err != nil {
		return err
	}
	data, err := json.MarshalIndent(hostDoc{Schema: hostSchema, Backups: &on}, "", "  ")
	if err != nil {
		return err
	}
	return window.WriteHostFile(path, append(data, '\n'))
}

// HostOff reads the switch at path for every call. A file that cannot be used leaves backups on, the safe
// side, and is passed to warn.
func HostOff(path string, warn func(error)) bool {
	off, _, err := ReadHostSwitch(path)
	if err != nil {
		if warn != nil {
			warn(err)
		}
		return false
	}
	return off
}
