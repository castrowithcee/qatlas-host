package hostchange

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"
)

// Process is a running process of a user. Command is for display only and never recorded.
type Process struct {
	PID  int    `json:"pid"`
	Name string `json:"name"`
	// Command is the command line, shortened; the name in brackets where the process has none.
	Command string `json:"-"`
}

const maxCommandRunes = 100

// readProcess reads one entry of the process table. ok is false for a process that ended meanwhile.
func readProcess(proc string, pid int) (p Process, real, effective int, ok bool, err error) {
	dir := filepath.Join(proc, strconv.Itoa(pid))
	data, err := os.ReadFile(filepath.Join(dir, "status"))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
		return Process{}, 0, 0, false, nil
	}
	if err != nil {
		return Process{}, 0, 0, false, err
	}
	p.PID, real, effective = pid, -1, -1
	for _, line := range strings.Split(string(data), "\n") {
		if rest, found := strings.CutPrefix(line, "Name:"); found {
			p.Name = strings.TrimSpace(rest)
		} else if rest, found := strings.CutPrefix(line, "Uid:"); found {
			if ids := strings.Fields(rest); len(ids) >= 2 {
				real, _ = strconv.Atoi(ids[0])
				effective, _ = strconv.Atoi(ids[1])
			}
		}
	}
	cmd, _ := os.ReadFile(filepath.Join(dir, "cmdline"))
	p.Command = commandText(cmd, p.Name)
	return p, real, effective, true, nil
}

func commandText(cmdline []byte, name string) string {
	text := strings.TrimSpace(strings.ReplaceAll(string(cmdline), "\x00", " "))
	if text == "" || !utf8.ValidString(text) {
		return "[" + name + "]"
	}
	if r := []rune(text); len(r) > maxCommandRunes {
		text = string(r[:maxCommandRunes]) + "..."
	}
	return text
}

// listProcesses returns the processes with the UID as real or effective UID, by PID. A process that ends while
// the table is read is skipped.
func listProcesses(proc string, uid int) ([]Process, error) {
	if proc == "" {
		return nil, errors.New("the processes of the host cannot be read")
	}
	entries, err := os.ReadDir(proc)
	if err != nil {
		return nil, err
	}
	var found []Process
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		p, real, effective, ok, err := readProcess(proc, pid)
		if err != nil {
			return nil, err
		}
		if ok && (real == uid || effective == uid) {
			found = append(found, p)
		}
	}
	return found, nil
}

// ProcessesOf lists the processes of the process table proc with the UID as real or effective UID.
func ProcessesOf(proc string, uid int) ([]Process, error) {
	return listProcesses(proc, uid)
}

// UserProcesses lists the running processes of a local user for the preview of user.end-processes.
func UserProcesses(h UserHost, name string) ([]Process, error) {
	usr, err := userActions{h}.target(name, anyUID)
	if err != nil {
		return nil, err
	}
	return listProcesses(h.Proc, usr.UID)
}
