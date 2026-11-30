package window

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	osuser "os/user"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// The file of the host window. It is owned by root and readable by every service; only the client running
// under sudo writes it, and every deploy service instance reads it afresh, so a change applies without a restart.
// It lies in the configuration folder of the deploy services, which every local user can read: the instances
// for rootless engines run as different users, and the folder of the host service is closed to them.
const (
	// HostFilePath is the production path of the host window.
	HostFilePath = "/etc/qhost-deploy/window.json"
	hostFileMode = 0o644
	hostDirMode  = 0o755
	hostSchema   = 1
)

// ErrHostFile is a host window file that cannot be used: its format number is not read by this version or its
// content is malformed. The file is never changed because of it.
var ErrHostFile = errors.New("the host window file cannot be used")

type hostDoc struct {
	Schema   int      `json:"schema"`
	Days     []string `json:"days"`
	Start    string   `json:"start"`
	Duration string   `json:"duration"`
	Zone     string   `json:"zone"`
}

// ReadHost returns the window in the file at path; ok is false when the file does not exist. A file that cannot
// be used is an error that matches ErrHostFile, or the format number error when its number is unknown.
func ReadHost(path string) (w Window, ok bool, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Window{}, false, nil
	}
	if err != nil {
		return Window{}, false, err
	}
	if err := formatnum.CheckJSON(path, "schema", data, hostSchema); err != nil {
		return Window{}, false, err
	}
	bad := fmt.Errorf("%w: %s is malformed", ErrHostFile, path)
	var d hostDoc
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&d) != nil {
		return Window{}, false, bad
	}
	days, err1 := ParseDays(d.Days)
	start, err2 := ParseStart(d.Start)
	dur, err3 := ParseDuration(d.Duration)
	if err := errors.Join(err1, err2, err3); err != nil || !validZoneName(d.Zone) {
		return Window{}, false, bad
	}
	w = Window{Days: days, Start: start, Duration: dur, Zone: d.Zone}
	if w.check() != nil {
		return Window{}, false, bad
	}
	return w, true, nil
}

// WriteHost replaces the file at path with w. A file that exists but cannot be used is refused and kept, and so
// is a folder the deploy services cannot read (see hostDir). The file is written whole to a temporary file next
// to it and moved over, mode 0644; a missing folder is created with mode 0755.
func WriteHost(path string, w Window) error {
	if err := w.check(); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := hostDir(dir); err != nil {
		return err
	}
	if _, _, err := ReadHost(path); err != nil {
		return err
	}
	data, err := json.MarshalIndent(hostDoc{Schema: hostSchema, Days: w.Days.Names(), Start: FormatStart(w.Start),
		Duration: FormatDuration(w.Duration), Zone: w.Zone}, "", "  ")
	if err != nil {
		return err
	}
	return WriteHostFile(path, append(data, '\n'))
}

// WriteHostFile writes data to path as the host files of the deploy services are written: the folder is
// checked as WriteHost does, and the file is written whole to a temporary file next to it and moved over, mode
// 0644. The caller has checked that the file it replaces, if any, can be replaced.
func WriteHostFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := hostDir(dir); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".host-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(hostFileMode)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// HostDirError says the folder of the host file is not one the deploy services can rely on. Orphan is set when
// its owner or group is a number without an account, which a removed service account leaves behind.
type HostDirError struct {
	Dir    string
	Orphan bool
	text   string
}

func (e *HostDirError) Error() string { return e.text }

// accountExists tells whether the user and the group have an entry in the user and group database; tests replace it.
var accountExists = func(uid, gid int) (user, group bool) {
	_, uerr := osuser.LookupId(strconv.Itoa(uid))
	_, gerr := osuser.LookupGroupId(strconv.Itoa(gid))
	var u osuser.UnknownUserIdError
	var g osuser.UnknownGroupIdError
	return !errors.As(uerr, &u), !errors.As(gerr, &g)
}

// hostDir creates the folder of the host file when it is missing and refuses one that is not a plain folder of
// the writing user and its group (root and the group of root in production, since only root writes the host
// window), that others can write, or that others cannot enter and read: every deploy service runs as a user of
// its own and must read the file.
func hostDir(dir string) error {
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(dir, hostDirMode); err != nil {
			return err
		}
		// MkdirAll is subject to the umask, which can be 027 under sudo.
		if err := os.Chmod(dir, hostDirMode); err != nil {
			return err
		}
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	return checkHostDir(dir, info, os.Geteuid(), os.Getegid())
}

// checkHostDir judges info, the Lstat of dir, for the writing user euid with the group egid.
func checkHostDir(dir string, info os.FileInfo, euid, egid int) error {
	st, ok := info.Sys().(*syscall.Stat_t)
	perm := info.Mode().Perm()
	if info.IsDir() && ok && int(st.Uid) == euid && int(st.Gid) == egid && perm&0o022 == 0 && perm&0o005 == 0o005 {
		return nil
	}
	e := &HostDirError{Dir: dir, text: dir + " must be a folder owned by root and the group of root that only root can write and every user can read and enter " +
		"(like mode 0755), because every deploy service reads the host window there"}
	if ok && info.IsDir() {
		hasUser, hasGroup := accountExists(int(st.Uid), int(st.Gid))
		switch {
		case !hasUser:
			e.Orphan, e.text = true, e.text+"; its owner "+strconv.Itoa(int(st.Uid))+" has no account"
		case !hasGroup:
			e.Orphan, e.text = true, e.text+"; its group "+strconv.Itoa(int(st.Gid))+" has no account"
		}
	}
	e.text += "; nothing was written"
	return e
}

// Apply returns w with the named parts replaced and checks the result. A zone is checked against the zone database.
func (c Change) Apply(w Window) (Window, error) {
	if c.Days == nil && c.Start == nil && c.Duration == nil && c.Zone == nil {
		return Window{}, invalid("name at least one part of the window to change")
	}
	if c.Zone != nil {
		if _, err := ParseZone(*c.Zone); err != nil {
			return Window{}, err
		}
		w.Zone = *c.Zone
	}
	if c.Days != nil {
		w.Days = *c.Days
	}
	if c.Start != nil {
		w.Start = *c.Start
	}
	if c.Duration != nil {
		w.Duration = *c.Duration
	}
	if err := w.check(); err != nil {
		return Window{}, err
	}
	return w, nil
}

// HostBase is the window a change of the host window starts from: the one in the file at path; without a
// file, the window the service state in stateDir kept before the host window existed (see AdoptState); else the
// default.
func HostBase(path, stateDir string) (Window, error) {
	w, ok, err := ReadHost(path)
	if err != nil || ok {
		return w, err
	}
	if stateDir != "" {
		if adopted, found := stateWindow(stateDir); found {
			return adopted, nil
		}
	}
	return Default(), nil
}

// SetHost applies c to HostBase and writes the result to the file at path. It returns the window written.
func SetHost(path, stateDir string, c Change) (Window, error) {
	w, err := HostBase(path, stateDir)
	if err != nil {
		return Window{}, err
	}
	w, err = c.Apply(w)
	if err != nil {
		return Window{}, err
	}
	return w, WriteHost(path, w)
}

// AdoptState makes the window a service kept before the host window existed the host window: when there is no
// file at path and the service state in stateDir holds a window that is not the default, that window is written
// to the file. It reports whether it wrote the file.
func AdoptState(path, stateDir string) (bool, error) {
	if _, ok, err := ReadHost(path); err != nil || ok {
		return false, err
	}
	w, found := stateWindow(stateDir)
	if !found {
		return false, nil
	}
	return true, WriteHost(path, w)
}

// stateWindow returns the window of a service state that is not an own one and not the default. An unreadable
// state counts as none.
func stateWindow(stateDir string) (Window, bool) {
	path := filepath.Join(stateDir, fileName)
	data, err := os.ReadFile(path)
	if err != nil {
		return Window{}, false
	}
	r, err := decodeFile(path, data)
	if err != nil || r.Own || r.Window == Default() {
		return Window{}, false
	}
	return r.Window, true
}

// ParseChange parses the parts of a request, each as its own parser does. Days present but empty is refused,
// not read as unset; an empty start, duration or zone is unset.
func ParseChange(days []string, start, duration, zone string) (Change, error) {
	var c Change
	if days != nil {
		d, err := ParseDays(days)
		if err != nil {
			return c, err
		}
		c.Days = &d
	}
	if start != "" {
		m, err := ParseStart(start)
		if err != nil {
			return c, err
		}
		c.Start = &m
	}
	if duration != "" {
		d, err := ParseDuration(duration)
		if err != nil {
			return c, err
		}
		c.Duration = &d
	}
	if zone != "" {
		z, err := ParseZone(zone)
		if err != nil {
			return c, err
		}
		c.Zone = &z
	}
	return c, nil
}
