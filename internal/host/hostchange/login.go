package hostchange

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// sshPrograms are the programs sshd starts for each connection: sshd itself and, since OpenSSH 9.8, sshd-session.
var sshPrograms = map[string]bool{"sshd": true, "sshd-session": true}

// clockTicks is the unit of the start time in the proc tree, USER_HZ, which Linux fixes at 100 on every common
// architecture.
const clockTicks = 100

// maxLoginDepth bounds the walk up the process tree.
const maxLoginDepth = 64

// ErrNoSSHLogin marks a process that no SSH connection started.
var ErrNoSSHLogin = errors.New("no SSH login started this command")

// LoginStart returns when the SSH login of the process pid began: the start of the nearest sshd process above it,
// which sshd starts for each connection. proc is the proc tree. Sudo and su keep the chain of parents, so they show the
// login they run in. A shell in tmux or screen has their server as parent, which runs on its own, and a console or a
// timer has no sshd above it: for those it returns ErrNoSSHLogin, so that an older login can never stand in for a new
// one. The start is computed from the boot time in whole seconds, so it can only come out earlier than it was.
func LoginStart(proc string, pid int) (time.Time, error) {
	boot, err := bootTime(proc)
	if err != nil {
		return time.Time{}, err
	}
	_, ticks, err := sshLogin(proc, pid)
	if err != nil {
		return time.Time{}, err
	}
	return boot.Add(time.Duration(ticks) * time.Second / clockTicks), nil
}

// LoginPort returns the port of the host that the SSH login of the process pid came in on, as sshd told the
// program it started for the connection in SSH_CONNECTION. It finds the login the same way as LoginStart.
func LoginPort(proc string, pid int) (int, error) {
	f, err := sshConnection(proc, pid)
	if err != nil {
		return 0, err
	}
	port, err := strconv.Atoi(f[3])
	if err != nil {
		return 0, errors.New("the SSH login does not say which port it came in on")
	}
	return port, nil
}

// LoginAddr returns the address the SSH login of the process pid came from, as sshd told the program it started for the
// connection in SSH_CONNECTION.
func LoginAddr(proc string, pid int) (netip.Addr, error) {
	f, err := sshConnection(proc, pid)
	if err != nil {
		return netip.Addr{}, err
	}
	a, err := netip.ParseAddr(f[0])
	if err != nil {
		return netip.Addr{}, errors.New("the SSH login does not say where it came from")
	}
	return a.Unmap(), nil
}

// sshConnection returns client address, client port, server address and server port of the login of pid.
func sshConnection(proc string, pid int) ([]string, error) {
	below, _, err := sshLogin(proc, pid)
	if err != nil {
		return nil, err
	}
	env, err := os.ReadFile(filepath.Join(proc, strconv.Itoa(below), "environ"))
	if err != nil {
		return nil, fmt.Errorf("process %d: %w", below, err)
	}
	for _, v := range strings.Split(string(env), "\x00") {
		if conn, ok := strings.CutPrefix(v, "SSH_CONNECTION="); ok {
			if f := strings.Fields(conn); len(f) == 4 {
				return f, nil
			}
		}
	}
	return nil, errors.New("the SSH login does not say where it came from")
}

// sshLogin walks up from pid to the nearest sshd process and returns the process just below it, which sshd
// started for the login, and the start of the sshd process in clock ticks after boot.
func sshLogin(proc string, pid int) (below int, ticks int64, err error) {
	below = pid
	for range maxLoginDepth {
		if pid <= 1 {
			break
		}
		ppid, start, err := processStart(proc, pid)
		if err != nil {
			return 0, 0, err
		}
		exe, _ := os.Readlink(filepath.Join(proc, strconv.Itoa(pid), "exe"))
		if sshPrograms[filepath.Base(strings.TrimSuffix(exe, " (deleted)"))] {
			return below, start, nil
		}
		below, pid = pid, ppid
	}
	return 0, 0, ErrNoSSHLogin
}

// bootTime reads the boot time of the host from the btime line of stat in the proc tree.
func bootTime(proc string) (time.Time, error) {
	data, err := os.ReadFile(filepath.Join(proc, "stat"))
	if err != nil {
		return time.Time{}, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		if rest, ok := strings.CutPrefix(line, "btime "); ok {
			sec, err := strconv.ParseInt(strings.TrimSpace(rest), 10, 64)
			if err != nil {
				return time.Time{}, fmt.Errorf("boot time: %w", err)
			}
			return time.Unix(sec, 0), nil
		}
	}
	return time.Time{}, errors.New("the boot time of the host is unknown")
}

// processStart reads the parent and the start time in clock ticks after boot of a process. The name of the process
// is set by the process itself and may hold any character, so the fields are counted after its last parenthesis.
func processStart(proc string, pid int) (ppid int, ticks int64, err error) {
	data, err := os.ReadFile(filepath.Join(proc, strconv.Itoa(pid), "stat"))
	if err != nil {
		return 0, 0, fmt.Errorf("process %d: %w", pid, err)
	}
	i := strings.LastIndexByte(string(data), ')')
	fields := strings.Fields(string(data[i+1:]))
	// After the name come the state (field 3), the parent (field 4) and, as field 22, the start time.
	if i < 0 || len(fields) < 20 {
		return 0, 0, fmt.Errorf("process %d: unreadable stat", pid)
	}
	ppid, err = strconv.Atoi(fields[1])
	if err == nil {
		ticks, err = strconv.ParseInt(fields[19], 10, 64)
	}
	if err != nil {
		return 0, 0, fmt.Errorf("process %d: unreadable stat: %w", pid, err)
	}
	return ppid, ticks, nil
}
