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
	// hostSettingsSchema is the format number of notify-channels.json. Number 1 had no reboot-required event,
	// number 2 no change-taken-back, number 3 no oom-killed, service-failed and service-recovered, number 4 none of
	// the security events, number 5 no backup events, number 6 no resource events and number 7 no security-alert,
	// security-finding and report setting, number 8 no backup-check-failed, number 9 no resource-limit-near and number 10 no recurring-failure and number 11 no own look of an email and number 12 no proposal-submitted and number 13 no station-action and number 14 no stopped-outside, number 15 no break-in-suspicion, number 16 no autostart-added and root-access-added, number 17 no program-changed, number 18 no system-files-changed and number 19 no break-in-reaction; all are still read, see upgradeHostDoc, and only the newest is written.
	hostSettingsSchema = 20
)

var hostFileOlder = []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19}

// The events each format added to the channels of the host.
var (
	format3Events  = []string{EventChangeTakenBack}
	format4Events  = []string{EventOOMKilled, EventServiceFailed, EventServiceRecovered}
	format5Events  = []string{EventLoginNewOrigin, EventLoginRoot, EventLoginFailures, EventAdminAdded, EventSSHKeyAdded, EventPortOpened}
	format6Events  = []string{EventBackupFailed, EventBackupDone}
	format7Events  = []string{EventResourceWarning, EventResourceCritical, EventResourceResolved}
	format8Events  = []string{EventSecurityAlert, EventSecurityFinding}
	format9Events  = []string{EventBackupCheckFailed}
	format10Events = []string{EventResourceLimitNear}
	format14Events = []string{EventStationAction}
	format16Events = []string{EventBreakInSuspicion}
	format17Events = []string{EventAutostartAdded, EventRootAccessAdded}
	format18Events = []string{EventProgramChanged}
	format19Events = []string{EventSystemFilesChanged}
	format20Events = []string{EventBreakInReaction}
)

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

// upgradeHostDoc turns the older formats into the newest, see withHostEvents.
func upgradeHostDoc(d settingsDoc) settingsDoc {
	had := eventsBeforeFormat10()
	if d.Schema == 1 {
		d.Channels, d.Schema = withHostEvents(d.Channels, had, EventRebootRequired), 2
	}
	had = append(had, EventRebootRequired)
	if d.Schema == 2 {
		d.Channels, d.Schema = withHostEvents(d.Channels, had, format3Events...), 3
	}
	had = append(had, format3Events...)
	if d.Schema == 3 {
		d.Channels, d.Schema = withHostEvents(d.Channels, had, format4Events...), 4
	}
	had = append(had, format4Events...)
	if d.Schema == 4 {
		d.Channels, d.Schema = withHostEvents(d.Channels, had, format5Events...), 5
	}
	had = append(had, format5Events...)
	if d.Schema == 5 {
		d.Channels, d.Schema = withHostEvents(d.Channels, had, format6Events...), 6
	}
	had = append(had, format6Events...)
	if d.Schema == 6 {
		d.Channels, d.Schema = withHostEvents(d.Channels, had, format7Events...), 7
	}
	had = append(had, format7Events...)
	if d.Schema == 7 {
		d.Channels, d.Schema = withHostEvents(d.Channels, had, format8Events...), 8
	}
	had = append(had, format8Events...)
	if d.Schema == 8 {
		d.Channels, d.Schema = withHostEvents(d.Channels, had, format9Events...), 9
	}
	had = append(had, format9Events...)
	if d.Schema == 9 {
		d.Channels, d.Schema = withHostEvents(d.Channels, had, format10Events...), 10
	}
	d = upgradeHostDocFrom10(d, append(had, format10Events...))
	// A channel without the setting, which is every one of an older format, gets the default.
	for i := range d.Channels {
		if d.Channels[i].Report == "" {
			d.Channels[i].Report = ReportWeekly
		}
	}
	return d
}

// upgradeHostDocFrom10 takes the steps after format 10; had are the events that format knew.
func upgradeHostDocFrom10(d settingsDoc, had []string) settingsDoc {
	if d.Schema == 10 {
		// Not only for a channel with every event: the single failures it selected are no longer sent one by one.
		d = addEventsFor(d, EventContainerFailed, EventRecurringFailure)
		d.Schema = 11
	}
	if d.Schema == 11 || d.Schema == 12 {
		// Format 13 only knows proposal-submitted, which no channel of an older format selected and none gets.
		d.Schema = 13
	}
	if d.Schema == 13 {
		d.Channels, d.Schema = withHostEvents(d.Channels, append(had, EventRecurringFailure), format14Events...), 14
	}
	if d.Schema == 14 {
		// Not only for a channel with every event: until now a stop outside qhost came as a container failure.
		d = addEventsFor(d, EventContainerFailed, EventStoppedOutside, EventStacksHeld)
		d.Schema = 15
	}
	if d.Schema == 15 {
		d.Channels, d.Schema = withHostEvents(d.Channels, hostEventsWithout(slices.Concat(format16Events, format17Events, format18Events, format19Events, format20Events)), format16Events...), 16
	}
	if d.Schema == 16 {
		d.Channels, d.Schema = withHostEvents(d.Channels, hostEventsWithout(slices.Concat(format17Events, format18Events, format19Events, format20Events)), format17Events...), 17
	}
	if d.Schema == 17 {
		d.Channels, d.Schema = withHostEvents(d.Channels, hostEventsWithout(slices.Concat(format18Events, format19Events, format20Events)), format18Events...), 18
	}
	if d.Schema == 18 {
		d.Channels, d.Schema = withHostEvents(d.Channels, hostEventsWithout(slices.Concat(format19Events, format20Events)), format19Events...), 19
	}
	if d.Schema == 19 {
		// Not only for a channel with every event: who wants to know of a suspicion must know what was done about it.
		d = addEventsFor(d, EventBreakInSuspicion, format20Events...)
		d.Schema = 20
	}
	return d
}

// hostEventsWithout are the events a channel of the host with every event held before those in later came.
func hostEventsWithout(later []string) []string {
	return slices.DeleteFunc(defaultEvents(HostEvents), func(e string) bool { return slices.Contains(later, e) })
}

// eventsBeforeFormat10 are the events of the instances before format 10, the ones a channel with every event selected;
// formats 10 and 11 added one each, format 11 recurring-failure, and format 15 added stopped-outside and stacks-held. An opt-in event
// is never one of them.
func eventsBeforeFormat10() []string {
	return slices.DeleteFunc(defaultEvents(AllEvents), func(e string) bool {
		return slices.Contains(format10Events, e) || e == EventRecurringFailure || e == EventStoppedOutside || e == EventStacksHeld
	})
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
