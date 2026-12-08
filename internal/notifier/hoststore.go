package notifier

import (
	"encoding/json"
	"path/filepath"
	"slices"

	"github.com/castrowithcee/qatlas-kit/configfile"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	// HostSettingsFile is the file of the channels of the host in the state directory of the host service.
	HostSettingsFile = "notify-channels.json"
	// hostSettingsSchema is the format number of notify-channels.json. Number 1 had no reboot-required event and
	// number 2 no oom-killed, service-failed and service-recovered; both are still read, see upgradeHostDoc, and
	// only the newest is written.
	hostSettingsSchema = 3
)

var hostFileOlder = []int{1, 2}

// alertEvents are the events format 3 added to the channels of the host.
var alertEvents = []string{EventOOMKilled, EventServiceFailed, EventServiceRecovered}

// OpenHostSettings prepares the file of the channels of the host in stateDir. A channel of the host has the
// settings of a channel of an instance, in a file and format of its own, so neither format holds the other
// back. Nothing is written before the first change.
func OpenHostSettings(stateDir string) (*Settings, error) {
	path := filepath.Join(stateDir, HostSettingsFile)
	st, err := configfile.NewStore(path, configfile.Codec[settingsDoc]{
		Validate: func(d settingsDoc) error {
			if err := formatnum.Check(path, "schema", d.Schema, hostSettingsSchema, hostFileOlder...); err != nil {
				return err
			}
			return validChannelsFor(d.Channels, HostEvents)
		},
		Encode: func(d settingsDoc) ([]byte, error) { return json.MarshalIndent(d, "", "  ") },
		Decode: func(b []byte) (settingsDoc, error) {
			var d settingsDoc
			if err := formatnum.CheckJSON(path, "schema", b, hostSettingsSchema, hostFileOlder...); err != nil {
				return d, err
			}
			if err := strictDecode(b, &d); err != nil {
				return d, err
			}
			return upgradeHostDoc(d), nil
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
	return formatnum.CheckFile(filepath.Join(stateDir, HostSettingsFile), "schema", hostSettingsSchema, hostFileOlder...)
}

// upgradeHostDoc turns format 1 and 2 into the newest, see withHostEvents.
func upgradeHostDoc(d settingsDoc) settingsDoc {
	if d.Schema == 1 {
		d.Channels, d.Schema = withHostEvents(d.Channels, AllEvents, EventRebootRequired), 2
	}
	if d.Schema == 2 {
		d.Channels, d.Schema = withHostEvents(d.Channels, append(slices.Clone(AllEvents), EventRebootRequired), alertEvents...), 3
	}
	return d
}

// withHostEvents gives the events in add to every channel that selected every event of had, which is what a channel
// added without events holds. A channel with a chosen subset is left as it is.
func withHostEvents(list []Channel, had []string, add ...string) []Channel {
	list = slices.Clone(list)
	for i, c := range list {
		if slices.ContainsFunc(had, func(e string) bool { return !c.Subscribes(e) }) {
			continue
		}
		if ev, err := NormalizeHostEvents(append(slices.Clone(c.Events), add...)); err == nil {
			list[i].Events = ev
		}
	}
	return list
}
