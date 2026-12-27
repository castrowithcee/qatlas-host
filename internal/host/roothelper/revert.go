package roothelper

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// DefaultUnitDir holds the orders, so that systemd loads them again after a restart.
const DefaultUnitDir = "/etc/systemd/system"

// DefaultStampDir is where systemd keeps the last run of a timer with Persistent=true.
const DefaultStampDir = "/var/lib/systemd/timers"

// orderTimeLayout is the form of the deadline in a timer file.
const orderTimeLayout = "2006-01-02 15:04:05 UTC"

// orderPrefix starts the unit names of an order; the journal id completes them.
const orderPrefix = "qhost-revert-"

// revertCaps are what the undo of a change needs: account tools rewrite the files of the account databases, file steps
// restore files of other users with their owner, mode and set-ID bits, ending processes signals them, and firewall
// tools change the rules of the host through netlink.
var revertCaps = []int{unix.CAP_AUDIT_WRITE, unix.CAP_CHOWN, unix.CAP_DAC_OVERRIDE, unix.CAP_DAC_READ_SEARCH,
	unix.CAP_FOWNER, unix.CAP_FSETID, unix.CAP_KILL, unix.CAP_NET_ADMIN, unix.CAP_NET_RAW}

// revertService is the unit an order starts. Its only input is the validated journal id. It leaves out the sandbox
// options that imply NoNewPrivileges without CAP_SYS_ADMIN, because that would keep the account tools from their
// SELinux domains and the undo would not run as it does under sudo. It stays in the network namespace of the host
// because the firewall tools change the rules of the host, and allows only the sockets they need to do so: no IP
// socket, so the helper opens no connection.
const revertService = `[Unit]
Description=qhost: take back change %[1]s after its deadline
# A change of firewalld is taken back through its daemon, also at the next start.
After=firewalld.service

[Service]
Type=oneshot
ExecStart=/usr/local/bin/qhost root-helper revert %[1]s
TimeoutStartSec=15min
CapabilityBoundingSet=CAP_AUDIT_WRITE CAP_CHOWN CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_FOWNER CAP_FSETID CAP_KILL CAP_NET_ADMIN CAP_NET_RAW CAP_SETPCAP
RestrictAddressFamilies=AF_UNIX AF_NETLINK
`

// revertTimer fires at the deadline as an absolute time. Persistent=true fires it at the next start when the host was down
// at the deadline. OnUnitInactiveSec= fires it again after each run that left the order: one that met the change still
// running or that was killed. It means nothing before the first run.
//
// The comment with the state of the change is for the interface, which runs without root and cannot read the journal.
const revertTimer = `[Unit]
Description=qhost: deadline of change %[1]s
%[3]s

[Timer]
OnCalendar=%[2]s
OnUnitInactiveSec=5min
Persistent=true
AccuracySec=1s

[Install]
WantedBy=timers.target
`

// Orders writes and removes the order that runs the task revert for one change at its deadline: a timer, the
// service it starts and the link that starts the timer again after a restart.
type Orders struct {
	// Dir is the unit directory; empty means DefaultUnitDir.
	Dir string
	// StampDir holds the stamps of the timers; empty means DefaultStampDir.
	StampDir string
	// Exec runs systemctl.
	Exec hostchange.Executor
}

func (o Orders) dir() string {
	if o.Dir == "" {
		return DefaultUnitDir
	}
	return o.Dir
}

func (o Orders) paths(id string) (service, timer, wants string) {
	dir := o.dir()
	name := orderPrefix + id
	return filepath.Join(dir, name+".service"), filepath.Join(dir, name+".timer"),
		filepath.Join(dir, "timers.target.wants", name+".timer")
}

func (o Orders) stamp(id string) string {
	dir := o.StampDir
	if dir == "" {
		dir = DefaultStampDir
	}
	return filepath.Join(dir, "stamp-"+orderPrefix+id+".timer")
}

// OrderFiles are the files of the order of a change on the host, in the order Remove deletes them: the link that
// starts the timer at boot, the timer, the service and the stamp of the timer.
func OrderFiles(id string) []string {
	service, timer, wants := Orders{}.paths(id)
	return []string{wants, timer, service, Orders{}.stamp(id)}
}

// OrderID returns the journal id of the change whose order a unit file or timer stamp named name belongs to.
func OrderID(name string) (string, bool) {
	name = strings.TrimPrefix(name, "stamp-")
	rest, ok := strings.CutPrefix(name, orderPrefix)
	if !ok {
		return "", false
	}
	id := strings.TrimSuffix(strings.TrimSuffix(rest, ".timer"), ".service")
	return id, id != rest && hostchange.ValidID(id)
}

// The states of a change in its timer file. An order of an earlier release has neither line.
const (
	stateStands     = "# qhost: the change stands"
	stateUnfinished = "# qhost: the change does not stand"
)

// Add writes the order of the change with the journal id for the time at and starts its timer, or moves the order that is
// there. stands
// says whether the change stands, so that it can be confirmed. On failure it takes back what it wrote, but never an order that was there: that one still fires, at the earlier
// or the later time.
func (o Orders) Add(ctx context.Context, id string, at time.Time, stands bool) error {
	if !hostchange.ValidID(id) {
		return fmt.Errorf("invalid journal id %q", id)
	}
	service, timer, wants := o.paths(id)
	_, missing := os.Lstat(timer)
	err := writeUnit(service, fmt.Sprintf(revertService, id))
	if err == nil {
		err = writeUnit(timer, timerText(id, at, stands))
	}
	if err == nil {
		err = os.MkdirAll(filepath.Dir(wants), 0o755)
	}
	if err == nil {
		if err = os.Symlink(timer, wants); errors.Is(err, fs.ErrExist) {
			err = nil
		}
	}
	if err == nil {
		err = o.systemctl(ctx, "daemon-reload")
	}
	if err == nil {
		// A timer that fired already reads its new time only when it starts again.
		err = o.systemctl(ctx, "restart", filepath.Base(timer))
	}
	if err != nil && missing != nil {
		return errors.Join(err, o.Remove(ctx, id))
	}
	if err != nil && stands {
		// The caller takes the change back now, so it must not read as one that stands.
		return errors.Join(err, writeUnit(timer, timerText(id, at, false)))
	}
	return err
}

func timerText(id string, at time.Time, stands bool) string {
	state := stateUnfinished
	if stands {
		state = stateStands
	}
	return fmt.Sprintf(revertTimer, id, at.UTC().Format(orderTimeLayout), state)
}

// rewind sets the last run of the timer back, so that Persistent=true fires it again at the next start of the host if this
// one ends before the order is removed.
func (o Orders) rewind(id string) error {
	past := time.Unix(1, 0) // systemd takes 0 for no time
	if err := os.Chtimes(o.stamp(id), past, past); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// StaleServices returns the service files of open orders in the unit directory that differ from revertService, so the
// ones an earlier release wrote. An order without a service file is left out.
func (o Orders) StaleServices() ([]string, error) {
	open, err := ReadOrders(o.dir())
	if err != nil {
		return nil, err
	}
	var stale []string
	for _, ord := range open {
		service, _, _ := o.paths(ord.ID)
		have, err := os.ReadFile(service)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return nil, err
		case string(have) != fmt.Sprintf(revertService, ord.ID):
			stale = append(stale, service)
		}
	}
	return stale, nil
}

// RefreshServices rewrites the service files StaleServices names and leaves the timers as they are. The caller reloads
// systemd.
func (o Orders) RefreshServices() error {
	stale, err := o.StaleServices()
	for _, path := range stale {
		id, _ := OrderID(filepath.Base(path))
		err = errors.Join(err, writeUnit(path, fmt.Sprintf(revertService, id)))
	}
	return err
}

// Remove stops the timer of the order of the change with the journal id and removes its files and the stamp of the
// timer. A missing file is no error.
func (o Orders) Remove(ctx context.Context, id string) error {
	if !hostchange.ValidID(id) {
		return fmt.Errorf("invalid journal id %q", id)
	}
	service, timer, wants := o.paths(id)
	// A timer that is not loaded cannot be stopped, and one that stays loaded only fires a service that is gone.
	_ = o.systemctl(ctx, "stop", filepath.Base(timer))
	var errs []error
	for _, p := range []string{wants, timer, service, o.stamp(id)} {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	errs = append(errs, o.systemctl(ctx, "daemon-reload"))
	return errors.Join(errs...)
}

func (o Orders) systemctl(ctx context.Context, args ...string) error {
	if o.Exec == nil {
		return errors.New("no way to run systemctl")
	}
	c := hostchange.Command{Argv: append([]string{"systemctl"}, args...)}
	if out, err := o.Exec.Run(ctx, c); err != nil {
		return fmt.Errorf("%s: %w: %s", c.Display(), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// writeUnit replaces the unit file at path atomically with mode 0644 and follows no link.
func writeUnit(path, text string) error {
	tmp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".tmp")
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC|unix.O_NOFOLLOW, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	if err == nil {
		err = f.Chmod(0o644)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// Revert is the task revert: it takes back the change of one journal entry whose deadline has passed and that was not
// confirmed, then removes the order. Only the unit of that order starts it, with the journal id as its one argument;
// the socket does not offer it, so the host service cannot take a change back early. It refuses an entry without an
// open deadline. The order stays, and fires again, only when there is nothing to do yet: the deadline moved because the
// change ended after this run began, or the change still runs.
func (h *Helper) Revert(ctx context.Context, id string) error {
	if !hostchange.ValidID(id) {
		h.logf("task %s: %s", TaskRevert, CodeInvalidRequest)
		return errInvalid
	}
	if err := h.lower(TaskRevert); err != nil {
		h.logf("task %s failed: lowering the capabilities: %v", TaskRevert, err)
		return err
	}
	if err := h.Orders.rewind(id); err != nil {
		h.logf("task %s: a restart of the host would end the order of change %s: %v", TaskRevert, id, err)
	}
	err := h.revert(ctx, id)
	if errors.Is(err, hostchange.ErrRevertNotDue) || errors.Is(err, hostchange.ErrBusy) {
		h.logf("task %s: the order of change %s stays: %v", TaskRevert, id, err)
		return nil
	}
	if rerr := h.Orders.Remove(ctx, id); rerr != nil {
		h.logf("task %s: the order of change %s was not removed: %v", TaskRevert, id, rerr)
	}
	if err != nil {
		h.logf("task %s for change %s refused or failed: %v", TaskRevert, id, err)
		return err
	}
	h.logf("task %s: change %s taken back", TaskRevert, id)
	return nil
}

func (h *Helper) revert(ctx context.Context, id string) error {
	if h.Changes == nil {
		return errors.New("no way to open the journal")
	}
	r, err := h.Changes()
	if err != nil {
		return err
	}
	res, err := r.RevertDue(ctx, id)
	if err != nil {
		return err
	}
	if res.Warning != "" {
		h.logf("task %s: change %s: %s", TaskRevert, id, res.Warning)
	}
	if res.Entry.Result != hostchange.ResultApplied {
		return fmt.Errorf("the undo %s did not stand: %s", res.Entry.ID, res.Entry.Error)
	}
	return nil
}
