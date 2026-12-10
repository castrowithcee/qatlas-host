package firstsetup

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// NewSession reports whether a process of the user with the UID runs in an SSH login that began after since. The
// login counts only once sshd has dropped to the user, so a login that failed or is still asking for a key never
// shows. Use the time just before the wait starts as since. proc is the proc tree.
func NewSession(proc string, uid int, since time.Time) (bool, error) {
	entries, err := os.ReadDir(proc)
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || !e.IsDir() {
			continue
		}
		if got, ok := processUID(proc, pid); !ok || got != uid {
			continue
		}
		start, err := hostchange.LoginStart(proc, pid)
		if err == nil && start.After(since) {
			return true, nil
		}
	}
	return false, nil
}

// processUID is the real UID of a process; a process that is gone or unreadable has none.
func processUID(proc string, pid int) (int, bool) {
	f, err := os.Open(filepath.Join(proc, strconv.Itoa(pid), "status"))
	if err != nil {
		return 0, false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if rest, ok := strings.CutPrefix(sc.Text(), "Uid:"); ok {
			if fields := strings.Fields(rest); len(fields) > 0 {
				uid, err := strconv.Atoi(fields[0])
				return uid, err == nil
			}
		}
	}
	return 0, false
}
