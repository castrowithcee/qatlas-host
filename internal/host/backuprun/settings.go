// Package backuprun describes the regular backup of the host: what it saves and leaves out, how long its snapshots
// are kept, the systemd service and timer that run restic or borg without qhost, and the result each run leaves for the
// host service. It builds texts and reads files only and runs nothing.
package backuprun

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

const (
	// SettingsPath holds the settings of the regular backup: root:qhost, 0640, like the list of the targets. It
	// holds no secret and stays when the backup is switched off, so switching it on again keeps the choices.
	SettingsPath = "/etc/qhost/backup-regular.json"
	// SettingsFormat is the format number of the settings.
	SettingsFormat = 1
)

// Limits of the settings a person chooses.
const (
	maxPaths = 32
	maxKeep  = 1000
)

// Keep is how many snapshots the retention keeps (restic forget, borg prune): the last one of each of so many days, weeks and months.
type Keep struct {
	Daily   int `json:"daily"`
	Weekly  int `json:"weekly"`
	Monthly int `json:"monthly"`
}

// DefaultKeep keeps 7 daily, 4 weekly and 12 monthly snapshots.
func DefaultKeep() Keep { return Keep{Daily: 7, Weekly: 4, Monthly: 12} }

// Settings are the choices of the regular backup. Include and Exclude extend the fixed scope (DefaultInclude,
// FixedExclude); Target is the name of the target in the list of the targets, empty before one was chosen.
type Settings struct {
	Format  int      `json:"format"`
	Target  string   `json:"target,omitempty"`
	Include []string `json:"include,omitempty"`
	Exclude []string `json:"exclude,omitempty"`
	Keep    Keep     `json:"keep"`
	// CheckPercent is the share of the data the weekly check reads, CheckFiles the number of files it restores;
	// zero is the default (CheckData, CheckFileCount).
	CheckPercent int `json:"check_percent,omitempty"`
	CheckFiles   int `json:"check_files,omitempty"`
}

// The defaults and limits of the weekly check.
const (
	DefaultCheckPercent = 5
	DefaultCheckFiles   = 5
	maxCheckFiles       = 100
)

// CheckData is the share of the data, in percent, that the weekly check reads from the target.
func (s Settings) CheckData() int {
	if s.CheckPercent == 0 {
		return DefaultCheckPercent
	}
	return s.CheckPercent
}

// CheckFileCount is how many random files the weekly check restores and verifies.
func (s Settings) CheckFileCount() int {
	if s.CheckFiles == 0 {
		return DefaultCheckFiles
	}
	return s.CheckFiles
}

// NewSettings are the settings before a person changed any: the default retention and no target.
func NewSettings() Settings { return Settings{Format: SettingsFormat, Keep: DefaultKeep()} }

// userPath is a path or pattern a person adds: absolute and clean, of letters, digits and . _ / @ + - and the
// wildcard *. It reaches a unit file and a shell as a single word, so it holds no space, quote, backslash, $ or %
// (a specifier of systemd), and no line break.
var userPath = regexp.MustCompile(`^/[A-Za-z0-9._/@+*-]{1,511}$`)

// CheckPath refuses a path or pattern of Include or Exclude that is not safe to write into the unit.
func CheckPath(p string) error {
	if !userPath.MatchString(p) || path.Clean(p) != p || slices.Contains(strings.Split(p, "/"), "..") {
		return fmt.Errorf("%q is not a clean absolute path of letters, digits, . _ / @ + - and *; spaces, quotes, $ and %% are not allowed", p)
	}
	return nil
}

// Validate checks every part.
func (s Settings) Validate() error {
	if s.Target != "" && !backuptarget.ValidName(s.Target) {
		return fmt.Errorf("the target %q is not a name of a backup target", s.Target)
	}
	for _, list := range [][]string{s.Include, s.Exclude} {
		if len(list) > maxPaths {
			return fmt.Errorf("at most %d paths can be added or left out", maxPaths)
		}
		for _, p := range list {
			if err := CheckPath(p); err != nil {
				return err
			}
		}
	}
	k := s.Keep
	for _, n := range []int{k.Daily, k.Weekly, k.Monthly} {
		if n < 0 || n >= maxKeep {
			return fmt.Errorf("each number of kept snapshots must be from 0 to %d", maxKeep-1)
		}
	}
	if s.CheckPercent < 0 || s.CheckPercent > 100 {
		return errors.New("the share of the data the check reads must be from 1 to 100 percent")
	}
	if s.CheckFiles < 0 || s.CheckFiles > maxCheckFiles {
		return fmt.Errorf("the number of files the check restores must be from 1 to %d", maxCheckFiles)
	}
	if k.Daily+k.Weekly+k.Monthly == 0 {
		return errors.New("keep at least one daily, weekly or monthly snapshot")
	}
	return nil
}

// ParseSettings reads the settings. Another format number, an unknown field or a bad value is refused, and the
// file is never read in part.
func ParseSettings(data []byte) (Settings, error) {
	if err := formatnum.CheckJSON(SettingsPath, "format", data, SettingsFormat); err != nil {
		return Settings{}, err
	}
	var s Settings
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return Settings{}, fmt.Errorf("%s cannot be read: %w", SettingsPath, err)
	}
	if err := s.Validate(); err != nil {
		return Settings{}, fmt.Errorf("%s holds settings that are not valid: %w", SettingsPath, err)
	}
	return s, nil
}

// ReadSettings reads the settings at p; a missing file gives NewSettings and false.
func ReadSettings(p string) (Settings, bool, error) {
	data, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return NewSettings(), false, nil
	}
	if err != nil {
		return Settings{}, false, err
	}
	s, err := ParseSettings(data)
	return s, err == nil, err
}

// Marshal writes the settings in their stable form.
func (s Settings) Marshal() ([]byte, error) {
	s.Format = SettingsFormat
	b, err := json.MarshalIndent(s, "", "  ")
	return append(b, '\n'), err
}

// The keys of the arguments of the settings, as Args writes them.
const (
	argInclude      = "include"
	argExclude      = "exclude"
	argDaily        = "keep-daily"
	argWeekly       = "keep-weekly"
	argMonthly      = "keep-monthly"
	argCheckPercent = "check-percent"
	argCheckFiles   = "check-files"
)

// Args are the choices of the settings as key=value, the target left out: every path added, every path left out
// and the three numbers of kept snapshots. ApplyArgs reads them back.
func (s Settings) Args() []string {
	var out []string
	for _, p := range s.Include {
		out = append(out, argInclude+"="+p)
	}
	for _, p := range s.Exclude {
		out = append(out, argExclude+"="+p)
	}
	if s.CheckPercent != 0 {
		out = append(out, argCheckPercent+"="+strconv.Itoa(s.CheckPercent))
	}
	if s.CheckFiles != 0 {
		out = append(out, argCheckFiles+"="+strconv.Itoa(s.CheckFiles))
	}
	return append(out, argDaily+"="+strconv.Itoa(s.Keep.Daily), argWeekly+"="+strconv.Itoa(s.Keep.Weekly),
		argMonthly+"="+strconv.Itoa(s.Keep.Monthly))
}

// ApplyArgs returns s with the choices of args, as Args writes them, in place of its own: the lists are replaced
// as a whole and the three numbers are required. The target stays, and so do the choices of the check unless args
// name them.
func (s Settings) ApplyArgs(args []string) (Settings, error) {
	out := Settings{Format: SettingsFormat, Target: s.Target, CheckPercent: s.CheckPercent, CheckFiles: s.CheckFiles}
	keep := map[string]*int{argDaily: &out.Keep.Daily, argWeekly: &out.Keep.Weekly, argMonthly: &out.Keep.Monthly}
	seen := map[string]bool{}
	for _, kv := range args {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			return Settings{}, fmt.Errorf("a setting is given as key=value, not %q", kv)
		}
		switch k {
		case argInclude:
			out.Include = append(out.Include, v)
		case argExclude:
			out.Exclude = append(out.Exclude, v)
		case argDaily, argWeekly, argMonthly:
			n, err := strconv.Atoi(v)
			if err != nil || seen[k] {
				return Settings{}, fmt.Errorf("%s takes one number, not %q", k, v)
			}
			seen[k] = true
			*keep[k] = n
		case argCheckPercent, argCheckFiles:
			n, err := strconv.Atoi(v)
			if err != nil {
				return Settings{}, fmt.Errorf("%s takes one number, not %q", k, v)
			}
			if k == argCheckPercent {
				out.CheckPercent = n
			} else {
				out.CheckFiles = n
			}
		default:
			return Settings{}, fmt.Errorf("unknown setting %q; use include, exclude, keep-daily, keep-weekly, keep-monthly, check-percent and check-files", k)
		}
	}
	if len(seen) != 3 {
		return Settings{}, fmt.Errorf("keep-daily, keep-weekly and keep-monthly are all needed")
	}
	return out, out.Validate()
}
