package hostservice

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/admins"
	"github.com/castrowithcee/qatlas-host/internal/eventdrop"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

const (
	// eventInterval is the time between two looks into the drop folders of the deploy instances.
	eventInterval = 5 * time.Second
	// eventsPerWindow bounds the files one instance gets handled in floodWindow; the further ones are removed
	// unread, and one log line says so.
	eventsPerWindow = 120
	floodWindow     = 10 * time.Minute
	// maxReasonRunes bounds the reason of a discarded file in the log, since it may quote the file.
	maxReasonRunes = 200
)

// eventPickup hands the events the deploy instances drop on to the channels of the host. Every file is foreign
// data: its instance is the name of its folder, and only a regular file of the user of that instance, not
// linked elsewhere and within the size limit, is read. Nothing in a file is ever run. One goroutine drives it.
type eventPickup struct {
	root   string
	db     admins.Database
	submit func(notifier.Event) bool
	// follow is the list of the rootless instances whose folder is read; the folder of any other is emptied unread.
	follow *notifier.FollowAllow
	now    func() time.Time
	log    *slog.Logger
	quota  map[string]eventQuota
	// stuck holds, per instance, the files whose removal failed in the last look; they are never sent.
	stuck map[string]map[string]bool
	// warned holds the conditions already reported, until they clear.
	warned map[string]bool
}

// eventQuota counts the files of one instance since start.
type eventQuota struct {
	start    time.Time
	count    int
	reported bool
}

// startNotify opens the channels of the host and the pickup of the events of the deploy instances below
// cfg.InstanceEvents, if set. The returned function waits for the pickup to end with ctx and then sends the
// open digests, and the station runner learns which outcomes they carried.
func (s *server) startNotify(ctx context.Context, cfg Config, secrets *redact.Redactor, now func() time.Time) func() {
	if s.notify = openNotify(cfg, s.vault, secrets, s.log); s.notify == nil {
		return s.orders.finish
	}
	var wg sync.WaitGroup
	if cfg.RebootCheck != nil {
		w := &rebootWatch{check: cfg.RebootCheck, bootID: systemBootID, state: cfg.StateDir, submit: s.notify.submit, log: s.log}
		wg.Go(func() { w.run(ctx) })
	}
	if cfg.FailedServices != nil {
		oom := cfg.oomEvents
		if oom == nil {
			oom = s.helper.OOMEvents
		}
		w := &alertWatch{failed: cfg.FailedServices, oom: oom, now: now, state: cfg.StateDir, submit: s.notify.submit, log: s.log}
		s.alerts = w
		wg.Go(func() { w.run(ctx) })
	}
	if s.backup != nil {
		s.backup.submit = s.notify.submit
		wg.Go(func() { s.backup.run(ctx) })
		if s.backupCheck != nil {
			s.backupCheck.submit = s.notify.submit
			wg.Go(func() { s.backupCheck.run(ctx) })
		}
	}
	wg.Go(func() {
		if cfg.InstanceEvents != "" {
			follow, err := notifier.OpenFollowAllow(cfg.StateDir)
			if err != nil {
				s.log.Error("the list of the instances that may follow the host cannot be opened, the events of rootless instances are not read", "error", err)
			}
			p := &eventPickup{root: cfg.InstanceEvents, db: s.db, submit: s.notify.submit, follow: follow, now: now, log: s.log,
				quota: map[string]eventQuota{}, stuck: map[string]map[string]bool{}, warned: map[string]bool{}}
			p.run(ctx)
		}
	})
	return func() { wg.Wait(); s.notify.close(); s.orders.finish() }
}

// run looks into the drop folders at once, so what waited through a restart goes out first, and then on every
// tick until ctx ends.
func (p *eventPickup) run(ctx context.Context) {
	t := time.NewTicker(eventInterval)
	defer t.Stop()
	for {
		p.pickup()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// pickup handles the drop folder of every instance once. A missing root is a host without deploy instances.
func (p *eventPickup) pickup() {
	root, err := nofollow.Open(p.root, "")
	if errors.Is(err, fs.ErrNotExist) {
		p.clearWarning("root")
		return
	}
	if err != nil {
		p.warnOnce("root", "the drop folders of the deploy instances cannot be read", "error", err)
		return
	}
	defer root.Close()
	names, err := root.Names()
	if err != nil {
		p.warnOnce("root", "the drop folders of the deploy instances cannot be read", "error", err)
		return
	}
	p.clearWarning("root")
	slices.Sort(names)
	for _, inst := range names {
		// Only root creates folders here; a name that is no instance is none of the pickup's business.
		if eventdrop.ValidInstance(inst) {
			p.instance(root, inst)
		}
	}
}

// instance handles the files of one instance in the order they were dropped.
func (p *eventPickup) instance(root *nofollow.Dir, inst string) {
	key := "instance " + inst
	dir, err := root.Sub(inst)
	if err != nil {
		p.warnOnce(key, "the drop folder of a deploy instance cannot be read", "instance", inst, "error", err)
		return
	}
	defer dir.Close()
	names, err := dir.Names()
	if err != nil {
		p.warnOnce(key, "the drop folder of a deploy instance cannot be read", "instance", inst, "error", err)
		return
	}
	if inst != eventdrop.SystemInstance && !p.listed(dir, inst, names) {
		return
	}
	owner, known, err := p.owner(inst)
	if err != nil {
		p.warnOnce(key, "the user of a deploy instance cannot be looked up, its events wait", "instance", inst, "error", err)
		return
	}
	p.clearWarning(key)
	slices.Sort(names)
	prev, cur := p.stuck[inst], map[string]bool{}
	for _, name := range names {
		switch {
		case strings.HasPrefix(name, eventdrop.TempPrefix):
		case prev[name]:
			if dir.Remove(name) != nil {
				cur[name] = true
			}
		case !p.admit(inst):
			if dir.Remove(name) != nil {
				cur[name] = true
			}
		default:
			if !p.take(dir, inst, name, owner, known) {
				cur[name] = true
			}
		}
	}
	p.stuck[inst] = cur
}

// listed reports whether the folder of a rootless instance is read. Only the system instance, whose folder only
// root writes, is read without an entry. For any other the files are removed unread, with one log line for the
// instance until it is listed; when the list cannot be read they stay and wait.
func (p *eventPickup) listed(dir *nofollow.Dir, inst string, names []string) bool {
	var ok bool
	var err error
	if p.follow != nil {
		ok, err = p.follow.Allows(inst)
	}
	key := "unlisted " + inst
	switch {
	case err != nil || p.follow == nil:
		p.warnOnce("list", "the list of the instances that may follow the host cannot be read, the events of rootless instances wait", "error", err)
		return false
	case ok:
		p.clearWarning(key)
		p.clearWarning("list")
		return true
	}
	p.clearWarning("list")
	removed := false
	for _, name := range names {
		if !strings.HasPrefix(name, eventdrop.TempPrefix) && dir.Remove(name) == nil {
			removed = true
		}
	}
	if removed {
		p.warnOnce(key, "a rootless instance that is not allowed to follow the host dropped events, they are discarded unread", "instance", inst)
	}
	return false
}

// owner returns the user an instance's files must belong to: root for the system instance, else the user the
// folder is named after; known is false for a user the passwd file does not have.
func (p *eventPickup) owner(inst string) (uid uint32, known bool, err error) {
	if inst == eventdrop.SystemInstance {
		return 0, true, nil
	}
	return p.db.UID(inst)
}

// admit counts a file of inst and reports whether it is within the limit. The first file above it in a window
// gives the one log line of the flood.
func (p *eventPickup) admit(inst string) bool {
	now := p.now()
	q := p.quota[inst]
	if q.start.IsZero() || now.Sub(q.start) >= floodWindow {
		q = eventQuota{start: now}
	}
	q.count++
	ok := q.count <= eventsPerWindow
	if !ok && !q.reported {
		q.reported = true
		p.log.Warn("a deploy instance dropped more events than the host service takes, the further ones are discarded unread",
			"instance", inst, "limit", eventsPerWindow, "window", floodWindow)
	}
	p.quota[inst] = q
	return ok
}

// take reads one file, removes it and hands its event on; a file that fails a check is discarded with a log
// line. The file goes before the event is handed on, so a file the service cannot remove is never sent twice.
// It reports whether the file is gone.
func (p *eventPickup) take(dir *nofollow.Dir, inst, name string, owner uint32, known bool) bool {
	ev, readErr := readDropped(dir, name, owner, known)
	if err := dir.Remove(name); err != nil {
		p.log.Warn("an event file of a deploy instance cannot be removed and is not sent", "instance", inst, "file", name, "error", err)
		return false
	}
	if readErr != nil {
		p.log.Warn("an event file of a deploy instance is discarded", "instance", inst, "file", name, "reason", discardReason(readErr))
		return true
	}
	if inst != eventdrop.SystemInstance {
		ev.Instance = inst
	}
	p.submit(ev)
	return true
}

var (
	errUnknownUser  = errors.New("the user the folder is named after does not exist")
	errNotRegular   = errors.New("is not a regular file")
	errLinkedFile   = errors.New("has more than one name")
	errForeignOwner = errors.New("does not belong to the user of the instance")
)

// readDropped reads the event file name without following a link and checks it before a byte is read.
func readDropped(dir *nofollow.Dir, name string, owner uint32, known bool) (notifier.Event, error) {
	if !known {
		return notifier.Event{}, errUnknownUser
	}
	// O_NONBLOCK keeps a pipe in place of a file from holding the pickup.
	f, err := dir.OpenFile(name, syscall.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return notifier.Event{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return notifier.Event{}, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	switch {
	case !ok || !info.Mode().IsRegular():
		return notifier.Event{}, errNotRegular
	case st.Uid != owner:
		return notifier.Event{}, errForeignOwner
	case st.Nlink != 1:
		// A hard link could pass off another file of the user as an event.
		return notifier.Event{}, errLinkedFile
	case info.Size() > eventdrop.MaxFileBytes:
		return notifier.Event{}, eventdrop.ErrTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(f, eventdrop.MaxFileBytes+1))
	if err != nil {
		return notifier.Event{}, err
	}
	return eventdrop.Decode(name, data)
}

// discardReason describes why a file was discarded, short and with every character a terminal acts on masked.
// The text of the format refusal is replaced, since it promises to leave the file unchanged.
func discardReason(err error) string {
	text := err.Error()
	var fe *formatnum.Error
	switch {
	case errors.As(err, &fe) && !fe.Present:
		text = "no format number"
	case errors.As(err, &fe):
		text = fmt.Sprintf("format number %d, this version reads %d", fe.Found, fe.Expected)
	}
	text = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return '?'
	}, text)
	if r := []rune(text); len(r) > maxReasonRunes {
		text = string(r[:maxReasonRunes]) + "..."
	}
	return text
}

// warnOnce logs msg the first time the condition key is seen since it last cleared.
func (p *eventPickup) warnOnce(key, msg string, args ...any) {
	if !p.warned[key] {
		p.warned[key] = true
		p.log.Warn(msg, args...)
	}
}

func (p *eventPickup) clearWarning(key string) { delete(p.warned, key) }
