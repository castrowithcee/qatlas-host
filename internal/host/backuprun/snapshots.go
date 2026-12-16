package backuprun

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

const (
	// SnapshotsFormat is the format number of the list of the snapshots, its first line format=<number>. Like the
	// result it is written by the unit and read here, so both change together.
	SnapshotsFormat = 1
	// maxSnapshots bounds the file, and the output of the tool before the unit saves it.
	maxSnapshots = 2 << 20
	// snapshotFields is the sed command the unit runs over the output of restic to drop the paths and the
	// exclusions of each snapshot, which a reader does not need and which make up most of the file.
	snapshotFields = `s/"paths":[[][^]]*[]],*//g;s/"excludes":[[][^]]*[]],*//g`
	// borgSnapshotFields joins the lines of the list of borg, which prints its JSON over many lines.
	borgSnapshotFields = `H;$!d;x;s/[[:cntrl:]]//g`
)

// Snapshot is one snapshot of the regular backup: its short ID, for borg the name of the archive, which is how borg
// names it, its time, the host that made it and what restic reported about it. Host is empty in a list of borg that an
// earlier release made; Summary is nil for a snapshot of an older restic that does not report it and for an archive of
// borg, whose list has none.
type Snapshot struct {
	ID      string
	Time    time.Time
	Host    string
	Summary *Summary
}

// Snapshots is the list the last run saved, newest first, and the time it was made.
type Snapshots struct {
	Generated time.Time
	List      []Snapshot
}

// ParseSnapshots reads the list. A missing or other format number, an unknown or repeated key or a bad value is
// refused; the fields of a snapshot that are not named here are ignored.
func ParseSnapshots(data []byte) (Snapshots, error) {
	bad := func(format string, a ...any) error {
		return fmt.Errorf("%s cannot be read: %s", SnapshotsPath, fmt.Sprintf(format, a...))
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	format, _ := strconv.Atoi(strings.TrimPrefix(lines[0], "format="))
	if !strings.HasPrefix(lines[0], "format=") {
		format = 0
	}
	if err := formatnum.Check(SnapshotsPath, "format", format, SnapshotsFormat); err != nil {
		return Snapshots{}, err
	}
	values := map[string]string{}
	for _, line := range lines[1:] {
		k, v, ok := strings.Cut(line, "=")
		_, twice := values[k]
		if !ok || (k != "generated" && k != "snapshots") || twice {
			return Snapshots{}, bad("the line is not one known key=value")
		}
		values[k] = v
	}
	var out Snapshots
	if err := unixTime(&out.Generated, values["generated"]); err != nil || out.Generated.IsZero() {
		return Snapshots{}, bad("the time of the list is missing or wrong")
	}
	list, err := snapshotList(values["snapshots"])
	if err != nil {
		return Snapshots{}, bad("%v", err)
	}
	out.List = list
	slices.SortStableFunc(out.List, func(a, b Snapshot) int { return b.Time.Compare(a.Time) })
	return out, nil
}

// ReadSnapshots reads the list at p as foreign data; false when no run has saved one yet.
func ReadSnapshots(p string) (Snapshots, bool, error) {
	data, ok, err := readForeign(p, maxSnapshots)
	if err != nil || !ok {
		return Snapshots{}, false, err
	}
	s, err := ParseSnapshots(data)
	return s, err == nil, err
}

// rawSnapshot is a snapshot as the tool lists it.
type rawSnapshot struct {
	ID      string   `json:"id"`
	Host    string   `json:"hostname"`
	ShortID string   `json:"short_id"`
	Archive string   `json:"archive"`
	Time    toolTime `json:"time"`
	Summary *Summary `json:"summary"`
}

// ParseSnapshotOutput reads what the tool itself printed for backuptarget.Repo.Snapshots, newest first. Lines in front of
// the JSON, such as a note of ssh about a new host key, are left out.
func ParseSnapshotOutput(out string) ([]Snapshot, error) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	start := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "[") || strings.HasPrefix(l, "{") || l == "null" })
	if start < 0 {
		return nil, errors.New("the tool printed no list of snapshots")
	}
	list, err := snapshotList(strings.Join(lines[start:], "\n"))
	slices.SortStableFunc(list, func(a, b Snapshot) int { return b.Time.Compare(a.Time) })
	return list, err
}

// OtherHosts are the hosts besides own that made snapshots of the list, sorted. borg records only the part of the name
// before the first dot.
func OtherHosts(list []Snapshot, own string) []string {
	short, _, _ := strings.Cut(own, ".")
	var out []string
	for _, s := range list {
		if s.Host != "" && s.Host != own && s.Host != short && !slices.Contains(out, s.Host) {
			out = append(out, s.Host)
		}
	}
	slices.Sort(out)
	return out
}

// snapshotList reads the snapshots of the list, the array of restic or the object of borg with its archives: the
// fields of each that are not named here are ignored.
func snapshotList(data string) ([]Snapshot, error) {
	var raw []rawSnapshot
	var err error
	if strings.HasPrefix(data, "{") {
		var borg struct {
			Archives *[]rawSnapshot `json:"archives"`
		}
		if err = json.Unmarshal([]byte(data), &borg); err == nil && borg.Archives == nil {
			err = errors.New("the list of borg has no archives")
		}
		if err == nil {
			raw = *borg.Archives
		}
	} else {
		err = json.Unmarshal([]byte(data), &raw)
	}
	if err != nil {
		return nil, fmt.Errorf("snapshots: %v", err)
	}
	var out []Snapshot
	for _, r := range raw {
		id := r.ShortID
		if id == "" && len(r.ID) >= 8 {
			id = r.ID[:8]
		}
		if r.Archive != "" {
			id = r.Archive
		}
		if !backuptarget.ValidSnapshot(id) || time.Time(r.Time).IsZero() {
			return nil, errors.New("a snapshot has no ID or no time")
		}
		out = append(out, Snapshot{ID: id, Time: time.Time(r.Time).UTC(), Host: r.Host, Summary: r.Summary})
	}
	return out, nil
}

// toolTime reads the time of a snapshot: restic writes it with its zone, borg in the local time of the host without one.
type toolTime time.Time

func (t *toolTime) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	v, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		v, err = time.ParseInLocation("2006-01-02T15:04:05.999999999", s, time.Local)
	}
	*t = toolTime(v)
	return err
}
