package hostservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

const (
	// rebootInterval is the time between two looks at whether the host needs a restart. The marker is a file
	// the package manager leaves, so a look costs a stat; a quarter of an hour tells a rarely tended host soon
	// enough.
	rebootInterval = 15 * time.Minute
	// rebootSeenFile holds the boot the host service last reported a needed restart for.
	rebootSeenFile   = "reboot-notified"
	rebootSeenSchema = 1
	bootIDPath       = "/proc/sys/kernel/random/boot_id"
)

// rebootSeenDoc is the content of the record file.
type rebootSeenDoc struct {
	Schema int    `json:"schema"`
	Boot   string `json:"boot"`
}

// RebootState is whether the host needs a restart. Reason is "kernel" for a newer installed kernel than the
// running one and "file" for a request of the package manager, which may name Packages.
type RebootState struct {
	Required bool
	Reason   string
	Packages []string
}

// rebootWatch reports a needed restart to the channels of the host once for each boot: the cause lasts until the
// host restarts, and a second package asking for the same restart adds nothing to act on. The boot is recorded in
// the state directory, so a restart of the host service does not report the same restart again. One goroutine
// drives it.
type rebootWatch struct {
	check  func() (RebootState, error)
	bootID func() string
	state  string
	submit func(notifier.Event) bool
	log    *slog.Logger
	// seen is the boot already reported, loaded on the first look.
	seen   string
	loaded bool
	// refused is true when the record file has a format this version does not read.
	refused bool
	warned  bool
}

// run looks at once and then every rebootInterval until ctx ends.
func (w *rebootWatch) run(ctx context.Context) {
	t := time.NewTicker(rebootInterval)
	defer t.Stop()
	for {
		w.look(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// look reports the restart the host needs, if this boot has not been reported yet.
func (w *rebootWatch) look(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	r, err := w.check()
	if err != nil {
		w.warn("whether the host needs a restart cannot be read", err)
		return
	}
	if !r.Required {
		return
	}
	// Without a boot ID the record cannot tell two boots apart, so it never reports twice per start of the service.
	boot := w.bootID()
	if !w.loaded {
		w.seen, w.loaded = w.readSeen(), true
	}
	if boot == w.seen {
		return
	}
	// The record goes first: a restart of the service between the two steps loses a report rather than sending it twice.
	// A record this version does not read is never overwritten, and the report then repeats at each start of the service.
	w.seen = boot
	if !w.refused {
		data, _ := json.Marshal(rebootSeenDoc{Schema: rebootSeenSchema, Boot: boot})
		if err := os.WriteFile(filepath.Join(w.state, rebootSeenFile), append(data, '\n'), 0o600); err != nil {
			w.warn("the record of the reported restart cannot be written", err)
		}
	}
	ev := notifier.Event{Type: notifier.EventRebootRequired, Packages: r.Packages}
	if r.Reason == "kernel" {
		ev.Cause = notifier.CauseKernel
	}
	w.submit(ev)
}

// readSeen returns the boot in the record file, or "" when there is none or it cannot be used.
func (w *rebootWatch) readSeen() string {
	path := filepath.Join(w.state, rebootSeenFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	if err != nil {
		w.warn("the record of the reported restart cannot be read", err)
		return ""
	}
	var d rebootSeenDoc
	err = formatnum.CheckJSON(path, "schema", data, rebootSeenSchema)
	if err == nil && json.NewDecoder(bytes.NewReader(data)).Decode(&d) != nil {
		err = &formatnum.DamagedError{File: path}
	}
	if err != nil {
		w.refused = true
		w.warn("the record of the reported restart is not used", err)
		return ""
	}
	return d.Boot
}

func (w *rebootWatch) warn(msg string, err error) {
	if !w.warned {
		w.warned = true
		w.log.Warn(msg, "error", err)
	}
}

// systemBootID is the ID the kernel gives each boot, or "unknown" when it cannot be read.
func systemBootID() string {
	data, err := os.ReadFile(bootIDPath)
	if err != nil || strings.TrimSpace(string(data)) == "" {
		return "unknown"
	}
	return strings.TrimSpace(string(data))
}
