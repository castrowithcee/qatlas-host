package schedule

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/window"
)

// FilePath is the production path of the schedule file. It lies in the configuration folder of the host service
// (root:qhost, mode 0750), which rootless deploy instances cannot read: they read only the host window that the
// schedule derives, so a secret-free setting for every user stays in /etc/qhost-deploy.
const (
	FilePath   = "/etc/qhost/schedule.json"
	fileMode   = 0o640
	fileSchema = 1
)

// Where a schedule read comes from.
const (
	SourceFile   = "file"
	SourceWindow = "host window"
)

// ErrFile is a schedule file that cannot be used: malformed. It is never changed because of it. A format number
// this version does not read is the format error of package formatnum.
var ErrFile = errors.New("the schedule file cannot be used")

// ErrNoFolder is the missing configuration folder of the host service, in which the file lives.
var ErrNoFolder = errors.New("the folder of the schedule file does not exist")

// Paths are the files the schedule touches: its own, the host window it derives and the service state that kept
// a window before the host window existed.
type Paths struct {
	File, Window, State string
}

type doc struct {
	Schema   int      `json:"schema"`
	Days     []string `json:"days"`
	Anchor   string   `json:"anchor"`
	Gap      string   `json:"gap"`
	Duration string   `json:"duration"`
	Zone     string   `json:"zone"`
}

// Read returns the schedule that applies. The host window is what the deploy services follow, so it wins: a file
// whose deployment place differs from it, or no file, gives the schedule derived from the window (with the gap of
// the file, else the default), until the next write. Nothing is written. The one without a window file starts
// from what HostBase gives (the state of an earlier release, else the default window).
func Read(p Paths) (Schedule, string, error) {
	w, err := window.HostBase(p.Window, p.State)
	if err != nil {
		return Schedule{}, "", err
	}
	s, ok, err := readFile(p.File)
	if err != nil {
		return Schedule{}, "", err
	}
	if ok && s.Deployment() == w {
		return s, SourceFile, nil
	}
	gap := DefaultGap
	if ok {
		gap = s.Gap
	}
	return FromWindow(w, gap), SourceWindow, nil
}

func readFile(path string) (Schedule, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Schedule{}, false, nil
	}
	if err != nil {
		return Schedule{}, false, err
	}
	if err := formatnum.CheckJSON(path, "schema", data, fileSchema); err != nil {
		return Schedule{}, false, err
	}
	bad := fmt.Errorf("%w: %s is malformed", ErrFile, path)
	var d doc
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&d) != nil {
		return Schedule{}, false, bad
	}
	days, err1 := window.ParseDays(d.Days)
	anchor, err2 := window.ParseStart(d.Anchor)
	gap, err3 := ParseGap(d.Gap)
	dur, err4 := window.ParseDuration(d.Duration)
	s := Schedule{Days: days, Anchor: anchor, Gap: gap, Duration: dur, Zone: d.Zone}
	if errors.Join(err1, err2, err3, err4) != nil || s.Check() != nil {
		return Schedule{}, false, bad
	}
	return s, true, nil
}

// Write stores s: the host window of its deployment place and the schedule file. Everything is checked before
// the first write: a schedule file that exists but cannot be used is kept and refused, and so is a folder that
// is not a plain folder of the writing user that others cannot write. A missing folder of the file (a host
// without the host service) is not created: only the window is written and stored is false.
func Write(p Paths, s Schedule) (stored bool, err error) {
	if err := s.Check(); err != nil {
		return false, err
	}
	if _, _, err := readFile(p.File); err != nil {
		return false, err
	}
	dir := filepath.Dir(p.File)
	info, err := os.Lstat(dir)
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		return false, err
	}
	if !missing {
		if err := checkDir(dir, info); err != nil {
			return false, err
		}
	}
	if err := window.WriteHost(p.Window, s.Deployment()); err != nil {
		return false, err
	}
	if missing {
		return false, nil
	}
	data, err := json.MarshalIndent(doc{Schema: fileSchema, Days: s.Days.Names(), Anchor: window.FormatStart(s.Anchor),
		Gap: window.FormatDuration(s.Gap), Duration: window.FormatDuration(s.Duration), Zone: s.Zone}, "", "  ")
	if err != nil {
		return false, err
	}
	return true, writeFile(p.File, append(data, '\n'), info)
}

func checkDir(dir string, info os.FileInfo) error {
	st, ok := info.Sys().(*syscall.Stat_t)
	if info.IsDir() && ok && int(st.Uid) == os.Geteuid() && info.Mode().Perm()&0o022 == 0 {
		return nil
	}
	return fmt.Errorf("%s must be a folder of the user who writes it that no one else can write; nothing was written", dir)
}

// writeFile writes data whole to a temporary file next to path and moves it over, mode 0640 with the group of
// the folder, so the group qhost can read it.
func writeFile(path string, data []byte, dir os.FileInfo) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".schedule-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(fileMode)
	}
	if err == nil {
		err = tmp.Chown(-1, int(dir.Sys().(*syscall.Stat_t).Gid))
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

// SetWindow moves the schedule so that its deployment place takes the window c makes of the current one, keeping
// the gap, and writes it. It returns the window written and whether the schedule file was stored.
func SetWindow(p Paths, c window.Change) (window.Window, bool, error) {
	s, _, err := Read(p)
	if err != nil {
		return window.Window{}, false, err
	}
	w, err := c.Apply(s.Deployment())
	if err != nil {
		return window.Window{}, false, err
	}
	stored, err := Write(p, FromWindow(w, s.Gap))
	return w, stored, err
}

// Set applies c to the current schedule and writes it. Unlike SetWindow it refuses a host without the folder of
// the file, because the gap and the anchor could not be kept there.
func Set(p Paths, c Change) (Schedule, error) {
	if _, err := os.Lstat(filepath.Dir(p.File)); errors.Is(err, fs.ErrNotExist) {
		return Schedule{}, fmt.Errorf("%w: %s", ErrNoFolder, filepath.Dir(p.File))
	}
	s, _, err := Read(p)
	if err != nil {
		return Schedule{}, err
	}
	if s, err = c.Apply(s); err != nil {
		return Schedule{}, err
	}
	_, err = Write(p, s)
	return s, err
}
