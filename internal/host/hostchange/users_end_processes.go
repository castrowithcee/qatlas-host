package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// ActionUserEndProcesses ends all processes of a user so that the user can be deleted. It is never undone and
// never proposed.
const ActionUserEndProcesses = "user.end-processes"

const (
	// OptionKill adds SIGKILL for the processes that outlive SIGTERM.
	OptionKill = "kill"

	stepEndProcesses = "end-processes"
	endTermWait      = 10 * time.Second
	endKillWait      = 5 * time.Second
	endPoll          = 100 * time.Millisecond
	endLoginctlWait  = 30 * time.Second
)

// rootlessEngines are the process names that mark a rootless container engine, as the kernel shortens them to 15
// characters.
var rootlessEngines = []string{"dockerd", "rootlesskit", "containerd"}

func parseEndArgs(args []string) (name string, kill bool, err error) {
	rest := slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == OptionKill })
	kill = len(rest) != len(args)
	if len(rest) != 1 {
		return "", false, Argf("%s needs a user name and optionally %s", ActionUserEndProcesses, OptionKill)
	}
	if err := checkName("user", rest[0]); err != nil {
		return "", false, err
	}
	return rest[0], kill, nil
}

func (u userActions) planEndProcesses(args []string, _ []byte) (Plan, error) {
	name, kill, err := parseEndArgs(args)
	if err != nil {
		return Plan{}, err
	}
	argv, sentence := []string{stepEndProcesses, name}, "End all processes of "+name+": loginctl terminate-user, then SIGTERM"
	if kill {
		argv = append(argv, OptionKill)
		sentence += " and, for those that do not end in time, SIGKILL"
	}
	var uid int
	return Plan{
		Sentence:      sentence + ". This cannot be undone.",
		Commands:      []Command{{Argv: argv, Builtin: true}},
		NotReversible: "ended processes cannot be brought back",
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			usr, procs, err := u.endable(ctx, name)
			if err != nil {
				return nil, err
			}
			uid = usr.UID
			return json.Marshal(map[string]any{"name": name, "uid": uid, "processes": procs})
		},
		Check: func(context.Context) error {
			left, err := listProcesses(u.h.Proc, uid)
			if err != nil {
				return err
			}
			if len(left) > 0 {
				return fmt.Errorf("%d processes of %s still run", len(left), name)
			}
			return nil
		},
	}, nil
}

// endable reads the user and its processes and refuses everyone whose processes carry data or the host.
func (u userActions) endable(ctx context.Context, name string) (hostadmin.User, []Process, error) {
	usr, err := u.target(name, anyUID)
	if err != nil {
		return usr, nil, err
	}
	if actor := ActingUID(ctx); actor != 0 && actor == usr.UID {
		return usr, nil, Refusef("you cannot end your own processes")
	}
	if !hostadmin.Regular(usr.UID) {
		return usr, nil, Refusef("%s is a system or service account; its processes belong to a service and are not ended here", name)
	}
	if err := u.guardRevoke(ctx, usr); err != nil {
		return usr, nil, err
	}
	procs, err := listProcesses(u.h.Proc, usr.UID)
	if err != nil {
		return usr, nil, fmt.Errorf("read the running processes: %w", err)
	}
	if err := u.guardEngine(name, procs); err != nil {
		return usr, nil, err
	}
	if len(procs) == 0 {
		return usr, nil, Refusef("nothing to change: %s has no running processes", name)
	}
	return usr, procs, nil
}

// CheckEndProcesses says whether the processes of a user may be ended with respect to deploy instances, linger
// and rootless engines; the interface asks it before it offers the chain that ends them.
func CheckEndProcesses(h UserHost, name string, procs []Process) error {
	return userActions{h}.guardEngine(name, procs)
}

// guardEngine refuses a user whose processes carry containers and data of a deploy instance or a rootless
// engine: ending them would cut them off.
func (u userActions) guardEngine(name string, procs []Process) error {
	const remedy = "; remove the deploy instance of the user first"
	root := u.h.Root
	if root == "" {
		root = "/"
	}
	exists := func(parts ...string) bool {
		_, err := os.Lstat(filepath.Join(append([]string{root}, parts...)...))
		return err == nil
	}
	switch {
	case exists("var/lib", "qhost-deploy-"+name), exists("run", "qhost-deploy-"+name):
		return Refusef("%s has a deploy instance for a rootless engine%s", name, remedy)
	case exists("var/lib/systemd/linger", name):
		return Refusef("%s has linger enabled, so its user manager and rootless engine keep running%s", name, remedy)
	}
	for _, p := range procs {
		if slices.ContainsFunc(rootlessEngines, func(e string) bool { return strings.HasPrefix(p.Name, e) }) {
			return Refusef("%s runs a container engine (process %s, PID %d)%s", name, p.Name, p.PID, remedy)
		}
	}
	return nil
}

// endOps is what the step does to the host; tests replace it.
type endOps struct {
	proc string
	// terminate asks logind to end the sessions of the user; a failure counts for nothing.
	terminate func(name string) error
	// signal signals one process of the user and treats a process that is gone as done.
	signal                       func(pid int, sig syscall.Signal) error
	termWait, killWait, pollWait time.Duration
}

func systemEndOps(uid int) endOps {
	return endOps{
		proc: "/proc", terminate: loginctlTerminate, signal: pidfdSignal("/proc", uid),
		termWait: endTermWait, killWait: endKillWait, pollWait: endPoll,
	}
}

func loginctlTerminate(name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), endLoginctlWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, "loginctl", "terminate-user", name)
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	return cmd.Run()
}

// pidfdSignal signals through a pidfd, so that a PID reused by another process is never hit: the owner is read
// after the pidfd is open, and the pidfd keeps pointing at that process.
func pidfdSignal(proc string, uid int) func(int, syscall.Signal) error {
	return func(pid int, sig syscall.Signal) error {
		fd, err := unix.PidfdOpen(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("open process %d: %w", pid, err)
		}
		defer unix.Close(fd)
		_, real, effective, ok, err := readProcess(proc, pid)
		if err != nil || !ok || real != uid && effective != uid {
			return err
		}
		if err := unix.PidfdSendSignal(fd, sig, nil, 0); err != nil && !errors.Is(err, syscall.ESRCH) {
			return fmt.Errorf("signal process %d: %w", pid, err)
		}
		return nil
	}
}

func runEndProcesses(c Command, lookup accountLookup, ops func(uid int) endOps) error {
	if len(c.Argv) < 2 || len(c.Argv) > 3 || len(c.Argv) == 3 && c.Argv[2] != OptionKill {
		return fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
	}
	acc, err := lookup(c.Argv[1])
	if err != nil {
		return err
	}
	// The step is the last guard against signalling root or a system account, whatever called it.
	if !hostadmin.Regular(acc.UID) {
		return fmt.Errorf("%s is not a regular user; its processes are not ended", c.Argv[1])
	}
	return endProcesses(ops(acc.UID), c.Argv[1], acc.UID, len(c.Argv) == 3)
}

// endProcesses ends the sessions, signals SIGTERM, waits, and with kill signals SIGKILL for what is left.
// It fails when a process still runs at the end.
func endProcesses(o endOps, name string, uid int, kill bool) error {
	_ = o.terminate(name) // shortcut: a user without a session makes loginctl fail, which is no reason to stop
	if err := signalAll(o, uid, syscall.SIGTERM); err != nil {
		return err
	}
	left, err := waitGone(o, uid, o.termWait)
	if err == nil && len(left) > 0 && kill {
		if err = signalAll(o, uid, syscall.SIGKILL); err == nil {
			left, err = waitGone(o, uid, o.killWait)
		}
	}
	if err != nil {
		return err
	}
	if len(left) > 0 {
		return fmt.Errorf("%d processes of %s still run after the wait, for example %s (PID %d)", len(left), name, left[0].Name, left[0].PID)
	}
	return nil
}

func signalAll(o endOps, uid int, sig syscall.Signal) error {
	procs, err := listProcesses(o.proc, uid)
	if err != nil {
		return err
	}
	for _, p := range procs {
		if err := o.signal(p.PID, sig); err != nil {
			return err
		}
	}
	return nil
}

func waitGone(o endOps, uid int, wait time.Duration) ([]Process, error) {
	deadline := time.Now().Add(wait)
	for {
		left, err := listProcesses(o.proc, uid)
		if err != nil || len(left) == 0 || !time.Now().Before(deadline) {
			return left, err
		}
		time.Sleep(o.pollWait)
	}
}
