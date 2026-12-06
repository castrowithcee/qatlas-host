package notifier

import (
	"encoding/json"
	"path/filepath"

	"github.com/castrowithcee/qatlas-kit/configfile"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	// HostSettingsFile is the file of the channels of the host in the state directory of the host service.
	HostSettingsFile = "notify-channels.json"
	// hostSettingsSchema is the format number of notify-channels.json.
	hostSettingsSchema = 1
)

// OpenHostSettings prepares the file of the channels of the host in stateDir. A channel of the host has the
// settings of a channel of an instance, in a file and format of its own, so neither format holds the other
// back. Nothing is written before the first change.
func OpenHostSettings(stateDir string) (*Settings, error) {
	path := filepath.Join(stateDir, HostSettingsFile)
	st, err := configfile.NewStore(path, configfile.Codec[settingsDoc]{
		Validate: func(d settingsDoc) error {
			if err := formatnum.Check(path, "schema", d.Schema, hostSettingsSchema); err != nil {
				return err
			}
			return validChannels(d.Channels)
		},
		Encode: func(d settingsDoc) ([]byte, error) { return json.MarshalIndent(d, "", "  ") },
		Decode: func(b []byte) (settingsDoc, error) {
			var d settingsDoc
			if err := formatnum.CheckJSON(path, "schema", b, hostSettingsSchema); err != nil {
				return d, err
			}
			return d, strictDecode(b, &d)
		},
	})
	if err != nil {
		return nil, err
	}
	return &Settings{store: st, schema: hostSettingsSchema}, nil
}

// CheckHostFormat reads the file of the channels of the host in stateDir and checks its format number,
// changing nothing. A file that does not exist passes.
func CheckHostFormat(stateDir string) error {
	return formatnum.CheckFile(filepath.Join(stateDir, HostSettingsFile), "schema", hostSettingsSchema)
}
