package notifier

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/configfile"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	settingsFile = "notify.json"
	seenFile     = "notify-updates.json"
	// fileSchema is the format number of notify-updates.json. Number 2 added the keys of patch notices
	// (PatchKey) next to the variables; number 1 is still read, its keys are all variables.
	fileSchema = 2
	// settingsSchema is the format number of notify.json.
	settingsSchema = 10
	maxSeen        = 4096
)

// The failures a caller tells apart.
var (
	ErrExists   = errors.New("a channel of this name exists")
	ErrNotFound = errors.New("no such channel")
)

// fileOlder are the older numbers of notify.json that are still read. Format 1 had no not-ready and ready
// events, format 2 no check-failed, format 3 no send_logs, format 4 no digest settings and no patch-available, format 5 no resource-limit-near, format 6 no recurring-failure, format 7 no own look of an email, format 8 no proposal-submitted, format 9 no stopped-outside and, in releases, no stacks-held; see upgradeDoc. Only the
// newest format is written.
var fileOlder = []int{1, 2, 3, 4, 5, 6, 7, 8, 9}

// seenOlder are the older numbers of notify-updates.json that are still read.
var seenOlder = []int{1}

type settingsDoc struct {
	Schema   int       `json:"schema"`
	Channels []Channel `json:"channels"`
}

// Settings is the file of the non-secret channel settings in the state directory. The file is private to the
// service (mode 0600) and holds no secret.
type Settings struct {
	store *configfile.Store[settingsDoc]
	// schema is the format number a change writes.
	schema int
}

func strictDecode(b []byte, into any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	return dec.Decode(into)
}

// OpenSettings prepares the settings file in stateDir; nothing is written before the first change.
func OpenSettings(stateDir string) (*Settings, error) {
	path := filepath.Join(stateDir, settingsFile)
	st, err := configfile.NewStore(path, configfile.Codec[settingsDoc]{
		Validate: func(d settingsDoc) error {
			if err := formatnum.Check(path, "schema", d.Schema, settingsSchema, fileOlder...); err != nil {
				return err
			}
			return validChannels(d.Channels)
		},
		Encode: func(d settingsDoc) ([]byte, error) { return json.MarshalIndent(d, "", "  ") },
		Decode: func(b []byte) (settingsDoc, error) {
			var d settingsDoc
			if err := formatnum.CheckJSON(path, "schema", b, settingsSchema, fileOlder...); err != nil {
				return d, err
			}
			if err := strictDecode(b, &d); err != nil {
				return d, err
			}
			return upgradeDoc(d), nil
		},
	})
	if err != nil {
		return nil, err
	}
	return &Settings{store: st, schema: settingsSchema}, nil
}

// validChannels checks the channels of a settings document.
func validChannels(list []Channel) error { return validChannelsFor(list, AllEvents) }

// validChannelsFor checks the channels against the events a channel of its kind can select.
func validChannelsFor(list []Channel, all []string) error {
	if len(list) > MaxChannels {
		return errors.New("unsupported settings")
	}
	seen := map[string]bool{}
	for _, c := range list {
		if seen[c.Name] {
			return errors.New("channel named twice")
		}
		seen[c.Name] = true
		c.host = slices.Equal(all, HostEvents)
		if _, err := Validate(c, nil); err != nil {
			return errors.New("invalid channel")
		}
	}
	return nil
}

// List returns the channels in name order; no file means no channels.
func (s *Settings) List() ([]Channel, error) {
	d, _, err := s.store.LoadVersioned()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return d.Channels, nil
}

// Get returns one channel, ErrNotFound when it does not exist.
func (s *Settings) Get(name string) (Channel, error) {
	list, err := s.List()
	if err != nil {
		return Channel{}, err
	}
	for _, c := range list {
		if c.Name == name {
			return c, nil
		}
	}
	return Channel{}, ErrNotFound
}

// Add stores a validated channel; ErrExists when the name is taken.
func (s *Settings) Add(c Channel) error {
	_, err := s.store.Update(func(d settingsDoc) (settingsDoc, error) {
		d.Schema = s.schema
		if slices.ContainsFunc(d.Channels, func(x Channel) bool { return x.Name == c.Name }) {
			return d, ErrExists
		}
		if len(d.Channels) >= MaxChannels {
			return d, invalid("the host has the most channels it may have")
		}
		d.Channels = append(d.Channels, c)
		slices.SortFunc(d.Channels, func(a, b Channel) int { return strings.Compare(a.Name, b.Name) })
		return d, nil
	})
	return err
}

// Replace stores a validated channel in place of the one of the same name; ErrNotFound when there is none.
func (s *Settings) Replace(c Channel) error {
	_, err := s.store.Update(func(d settingsDoc) (settingsDoc, error) {
		i := slices.IndexFunc(d.Channels, func(x Channel) bool { return x.Name == c.Name })
		if i < 0 {
			return d, ErrNotFound
		}
		d.Schema = s.schema
		d.Channels[i] = c
		return d, nil
	})
	return err
}

// Remove deletes a channel; ErrNotFound when it does not exist.
func (s *Settings) Remove(name string) error {
	_, err := s.store.Update(func(d settingsDoc) (settingsDoc, error) {
		i := slices.IndexFunc(d.Channels, func(x Channel) bool { return x.Name == name })
		if i < 0 {
			return d, ErrNotFound
		}
		d.Schema = s.schema
		d.Channels = slices.Delete(d.Channels, i, i+1)
		return d, nil
	})
	return err
}

type seenDoc struct {
	Schema int `json:"schema"`
	// Versions maps stack, then variable or PatchKey, to the version an update or patch notice was last made for.
	Versions map[string]map[string]string `json:"versions"`
}

// Seen records for which version of which variable of which stack an update notice was made, so a restart
// or the next opening of the maintenance window does not repeat it.
type Seen struct {
	store *configfile.Store[seenDoc]
}

// OpenSeen prepares the record in stateDir.
func OpenSeen(stateDir string) (*Seen, error) {
	path := filepath.Join(stateDir, seenFile)
	st, err := configfile.NewStore(path, configfile.Codec[seenDoc]{
		Validate: func(d seenDoc) error { return formatnum.Check(path, "schema", d.Schema, fileSchema, seenOlder...) },
		Encode:   func(d seenDoc) ([]byte, error) { return json.MarshalIndent(d, "", "  ") },
		Decode: func(b []byte) (seenDoc, error) {
			var d seenDoc
			if err := formatnum.CheckJSON(path, "schema", b, fileSchema, seenOlder...); err != nil {
				return d, err
			}
			return d, strictDecode(b, &d)
		},
	})
	if err != nil {
		return nil, err
	}
	return &Seen{store: st}, nil
}

// PatchKey is the key under which the record keeps the patch notice of a service. A variable name has no colon,
// so it never meets a variable.
func PatchKey(service string) string { return "service:" + service }

// Fresh returns the items whose version no notice was made for yet. Variable is the key, a variable or a PatchKey. An unreadable record is an error, so the
// caller does not repeat every notice.
func (s *Seen) Fresh(stack string, items []Item) ([]Item, error) {
	d, _, err := s.store.LoadVersioned()
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read the update notices: %w", err)
	}
	var out []Item
	for _, it := range items {
		if d.Versions[stack][it.Variable] != it.Available {
			out = append(out, it)
		}
	}
	return out, nil
}

// Mark records that notices were made for the items.
func (s *Seen) Mark(stack string, items []Item) error {
	_, err := s.store.Update(func(d seenDoc) (seenDoc, error) {
		d.Schema = fileSchema
		if d.Versions == nil {
			d.Versions = map[string]map[string]string{}
		}
		if d.Versions[stack] == nil {
			if len(d.Versions) >= maxSeen {
				return d, errors.New("too many stacks in the update record")
			}
			d.Versions[stack] = map[string]string{}
		}
		for _, it := range items {
			d.Versions[stack][it.Variable] = it.Available
		}
		return d, nil
	})
	return err
}

// CheckFormat checks the format numbers of the files the notifications keep in stateDir without changing them and
// returns the first refusal.
func CheckFormat(stateDir string) error {
	if errs := CheckFormats(stateDir); len(errs) > 0 {
		return errs[0]
	}
	return nil
}

// upgradeDoc turns an older document into the newest format, one format after the other. From format 1 a channel
// that selected failed also selects not-ready and ready; from format 2 a channel that selected update-available
// also selects check-failed; from format 3 every channel has send_logs off; from format 4 every channel that
// selected update-available also selects patch-available; from format 5 every channel that selected container-failed
// also selects resource-limit-near, from format 6 also recurring-failure and from format 9 also stopped-outside and stacks-held. A channel that selected something else, or nothing,
// is left as it is. The quiet time of format 4 and 5 is dropped when a channel is read, see Channel.UnmarshalJSON. A later format adds its step as one more call below.
func upgradeDoc(d settingsDoc) settingsDoc {
	if d.Schema == 1 {
		d = addEventsFor(d, EventFailed, EventNotReady, EventReady)
		d.Schema = 2
	}
	if d.Schema == 2 {
		d = addEventsFor(d, EventUpdateAvailable, EventCheckFailed)
		d.Schema = 3
	}
	if d.Schema == 3 {
		// Before this format no channel could send log lines: every one has the setting off.
		for i := range d.Channels {
			d.Channels[i].SendLogs = false
		}
		d.Schema = 4
	}
	if d.Schema == 4 {
		d = addEventsFor(d, EventUpdateAvailable, EventPatchAvailable)
		d.Schema = 5
	}
	if d.Schema == 5 {
		d = addEventsFor(d, EventContainerFailed, EventResourceLimitNear)
		d.Schema = 6
	}
	if d.Schema == 6 {
		d = addEventsFor(d, EventContainerFailed, EventRecurringFailure)
		d.Schema = 7
	}
	if d.Schema == 7 {
		d.Schema = 8
	}
	if d.Schema == 8 {
		// Only proposal-submitted is new, and no channel gets it without selecting it.
		d.Schema = 9
	}
	if d.Schema == 9 {
		// Until this format a stop outside qhost was sent as a container failure.
		d = addEventsFor(d, EventContainerFailed, EventStoppedOutside, EventStacksHeld)
		d.Schema = 10
	}
	return d
}

// addEventsFor gives the events add, in canonical order, to every channel that selected has.
func addEventsFor(d settingsDoc, has string, add ...string) settingsDoc {
	for i, c := range d.Channels {
		if !c.Subscribes(has) {
			continue
		}
		if ev, err := NormalizeHostEvents(append(slices.Clone(c.Events), add...)); err == nil {
			d.Channels[i].Events = ev
		}
	}
	return d
}

// CheckFormats is CheckFormat with every refusal, one per file, in the order of the files.
func CheckFormats(stateDir string) []error {
	var errs []error
	if err := formatnum.CheckFile(filepath.Join(stateDir, settingsFile), "schema", settingsSchema, fileOlder...); err != nil {
		errs = append(errs, err)
	}
	if err := formatnum.CheckFile(filepath.Join(stateDir, seenFile), "schema", fileSchema, seenOlder...); err != nil {
		errs = append(errs, err)
	}
	if err := formatnum.CheckFile(filepath.Join(stateDir, FollowFile), "schema", followSchema); err != nil {
		errs = append(errs, err)
	}
	return errs
}
