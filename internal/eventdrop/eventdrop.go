// Package eventdrop is the drop folder through which a deploy instance hands its notification events to the
// host service: one folder per instance below a root, one file per event. The instance only writes there, the
// host service reads, checks and removes. Path and format live here, so both sides agree on them without
// knowing each other.
package eventdrop

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

const (
	// DefaultRoot holds the drop folder of every deploy instance. It is a spool folder, not a runtime folder, so
	// an event outlives a restart of the host service until it is picked up.
	DefaultRoot = "/var/spool/qhost-events"
	// SystemInstance names the folder of the deploy instance of the system engine; the folder of a rootless
	// instance is named after its user.
	SystemInstance = "system"
	// MaxFileBytes is the size above which the writer refuses an event and the reader a file.
	MaxFileBytes = 256 << 10
	// TempPrefix starts the name of a file that is still being written; the reader leaves such files alone.
	TempPrefix = "."
	// Suffix ends the name of every event file.
	Suffix = ".json"

	fileSchema = 6
	fileMode   = 0o640
)

// schemaOlder are the older numbers that are still read: format 2 only added the healthcheck results of a
// finding, format 3 the resource-limit-near event with its resource and limit, format 4 the recurring-failure event, format 5 the proposal-submitted event, format 6 the stopped-outside and stacks-held events.
var schemaOlder = []int{1, 2, 3, 4, 5}

var (
	// ErrTooLarge is an event above MaxFileBytes.
	ErrTooLarge = errors.New("the event file is too large")

	instancePattern = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)
)

// ValidInstance reports whether name can be the folder of an instance: SystemInstance or a user name.
func ValidInstance(name string) bool { return instancePattern.MatchString(name) }

// Dir is the drop folder of instance below root.
func Dir(root, instance string) string { return filepath.Join(root, instance) }

// record is an event file. Items, patches and findings keep the JSON of the notifier, so a change there is a
// change of this format too.
type record struct {
	Schema       int                     `json:"schema"`
	Type         string                  `json:"type"`
	Stack        string                  `json:"stack,omitempty"`
	Run          string                  `json:"run,omitempty"`
	Commit       string                  `json:"commit,omitempty"`
	Error        string                  `json:"error,omitempty"`
	SkippedInRow int                     `json:"skipped_in_row,omitempty"`
	Items        []notifier.Item         `json:"items,omitempty"`
	Patches      []notifier.PatchItem    `json:"patches,omitempty"`
	Kind         string                  `json:"kind,omitempty"`
	Container    string                  `json:"container,omitempty"`
	Since        time.Time               `json:"since,omitzero"`
	Time         time.Time               `json:"time,omitzero"`
	Restarted    bool                    `json:"restarted,omitempty"`
	Attempts     int                     `json:"attempts,omitempty"`
	Cause        string                  `json:"cause,omitempty"`
	Findings     []notifier.Finding      `json:"findings,omitempty"`
	FindingsMore int                     `json:"findings_more,omitempty"`
	DuringStack  string                  `json:"during_stack,omitempty"`
	DuringRun    string                  `json:"during_run,omitempty"`
	DuringAction string                  `json:"during_action,omitempty"`
	Resource     string                  `json:"resource,omitempty"`
	Limit        *notifier.LimitInfo     `json:"limit,omitempty"`
	Recurring    *notifier.RecurringInfo `json:"recurring,omitempty"`
	Proposal     *notifier.ProposalInfo  `json:"proposal,omitempty"`
	Stopped      []string                `json:"stopped,omitempty"`
	Held         *notifier.HeldNotice    `json:"held,omitempty"`
	WholeStack   bool                    `json:"whole_stack,omitempty"`
}

// Write drops ev into dir, the drop folder of the instance. The file is written under a temporary name, synced
// and renamed, so the reader never sees half of it, and no link is followed. secrets redacts every text of the
// event the way the senders of the instance redact a message. Delivered and SendLogs stay out of the file.
func Write(dir string, ev notifier.Event, secrets *redact.Redactor) error {
	data, err := json.Marshal(newRecord(ev, secrets))
	if err != nil {
		return err
	}
	if len(data) > MaxFileBytes {
		return ErrTooLarge
	}
	d, err := nofollow.Open(dir, "")
	if err != nil {
		return err
	}
	defer d.Close()
	f, err := d.CreateTemp(TempPrefix+"*", fileMode)
	if err != nil {
		return err
	}
	tmp := filepath.Base(f.Name())
	_, err = f.Write(data)
	err = errors.Join(err, f.Chmod(fileMode), f.Sync(), f.Close())
	if err == nil {
		// The time first, so the names sort in the order the events were dropped.
		err = d.Rename(tmp, fmt.Sprintf("%020d-%s%s", time.Now().UnixNano(), strings.TrimPrefix(tmp, TempPrefix), Suffix))
	}
	if err != nil {
		_ = d.Remove(tmp)
		return err
	}
	return d.Sync()
}

func newRecord(ev notifier.Event, secrets *redact.Redactor) record {
	red := func(s string) string { return s }
	if secrets != nil {
		red = secrets.Apply
	}
	r := record{
		Schema: fileSchema, Type: ev.Type, Stack: red(ev.Stack), Run: red(ev.Run), Commit: red(ev.Commit),
		Error: red(ev.Error), SkippedInRow: ev.SkippedInRow, Kind: red(ev.Kind), Container: red(ev.Container),
		Since: ev.Since, Time: ev.Time, Restarted: ev.Restarted, Attempts: ev.Attempts, Cause: red(ev.Cause),
		FindingsMore: ev.FindingsMore, DuringStack: red(ev.DuringStack), DuringRun: red(ev.DuringRun),
		DuringAction: red(ev.DuringAction), Resource: red(ev.Resource),
	}
	if l := ev.Limit; l != nil {
		c := *l
		c.Compose, c.Last = red(c.Compose), red(c.Last)
		r.Limit = &c
	}
	r.Recurring = ev.Recurring // times only, no text of the container
	r.Proposal = ev.Proposal   // forms the notifier checks again when it reads them
	r.WholeStack = ev.WholeStack
	if h := ev.Held; h != nil {
		c := *h
		c.Source = red(c.Source)
		r.Held = &c
	}
	for _, n := range ev.Stopped {
		r.Stopped = append(r.Stopped, red(n))
	}
	for _, it := range ev.Items {
		r.Items = append(r.Items, notifier.Item{Variable: red(it.Variable), Current: red(it.Current),
			Available: red(it.Available), Next: red(it.Next)})
	}
	for _, p := range ev.Patches {
		r.Patches = append(r.Patches, notifier.PatchItem{Service: red(p.Service), Image: red(p.Image),
			Current: red(p.Current), Available: red(p.Available)})
	}
	for _, f := range ev.Findings {
		f.Service, f.State, f.Health = red(f.Service), red(f.State), red(f.Health)
		f.Lines = slices.Clone(f.Lines)
		for i, l := range f.Lines {
			f.Lines[i] = red(l)
		}
		f.Probes = slices.Clone(f.Probes)
		for i, p := range f.Probes {
			f.Probes[i].Output = red(p.Output)
		}
		r.Findings = append(r.Findings, f)
	}
	return r
}

// Decode reads the content of an event file named name. The format number is checked first, so a file of
// another format or without a number is refused with a *formatnum.Error; then the file is decoded strictly: a
// field this version does not know, a second document or an unknown event type refuses it.
func Decode(name string, data []byte) (notifier.Event, error) {
	if len(data) > MaxFileBytes {
		return notifier.Event{}, ErrTooLarge
	}
	if err := formatnum.CheckJSON(name, "schema", data, fileSchema, schemaOlder...); err != nil {
		return notifier.Event{}, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var r record
	if err := dec.Decode(&r); err != nil {
		return notifier.Event{}, fmt.Errorf("the event file is not valid: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return notifier.Event{}, errors.New("the event file holds more than one document")
	}
	if !slices.Contains(notifier.AllEvents, r.Type) {
		return notifier.Event{}, errors.New("the event file names an unknown event type")
	}
	return notifier.Event{
		Type: r.Type, Stack: r.Stack, Run: r.Run, Commit: r.Commit, Error: r.Error, SkippedInRow: r.SkippedInRow,
		Items: r.Items, Patches: r.Patches, Kind: r.Kind, Container: r.Container, Since: r.Since, Time: r.Time,
		Restarted: r.Restarted, Attempts: r.Attempts, Cause: r.Cause, Findings: r.Findings,
		FindingsMore: r.FindingsMore, DuringStack: r.DuringStack, DuringRun: r.DuringRun, DuringAction: r.DuringAction,
		Resource: r.Resource, Limit: r.Limit, Recurring: r.Recurring, Proposal: r.Proposal, Held: r.Held,
		Stopped: r.Stopped, WholeStack: r.WholeStack,
	}, nil
}
