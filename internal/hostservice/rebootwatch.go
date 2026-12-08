package hostservice

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

const (
	// rebootInterval is the time between two looks at whether the host needs a restart. The marker is a file
	// the package manager leaves, so a look costs a stat; a quarter of an hour tells a rarely tended host soon
	// enough.
	rebootInterval = 15 * time.Minute
	// rebootSeenFile holds the boot the host service last reported a needed restart for.
	rebootSeenFile = "reboot-notified"
	bootIDPath     = "/proc/sys/kernel/random/boot_id"
)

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
	warned bool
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
		data, err := os.ReadFile(filepath.Join(w.state, rebootSeenFile))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			w.warn("the record of the reported restart cannot be read", err)
		}
		w.seen, w.loaded = strings.TrimSpace(string(data)), true
	}
	if boot == w.seen {
		return
	}
	// The record goes first: a restart of the service between the two steps loses a report rather than sending it twice.
	w.seen = boot
	if err := os.WriteFile(filepath.Join(w.state, rebootSeenFile), []byte(boot+"\n"), 0o600); err != nil {
		w.warn("the record of the reported restart cannot be written", err)
	}
	ev := notifier.Event{Type: notifier.EventRebootRequired, Packages: r.Packages}
	if r.Reason == "kernel" {
		ev.Cause = notifier.CauseKernel
	}
	w.submit(ev)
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
