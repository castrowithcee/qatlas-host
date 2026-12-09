package backuprun

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	// SnapshotsFormat is the format number of the list of the snapshots, its first line format=<number>. Like the
	// result it is written by the unit and read here, so both change together.
	SnapshotsFormat = 1
	// maxSnapshots bounds the file, and the output of restic before the unit saves it.
	maxSnapshots = 2 << 20
	// snapshotFields is the sed command the unit runs over the output of restic to drop the paths and the
	// exclusions of each snapshot, which a reader does not need and which make up most of the file.
	snapshotFields = `s/"paths":[[][^]]*[]],*//g;s/"excludes":[[][^]]*[]],*//g`
)

// Snapshot is one snapshot of the regular backup: its short ID, its time and what restic reported about it; Summary is
// nil for a snapshot of an older restic that does not report it.
type Snapshot struct {
	ID      string
	Time    time.Time
	Summary *Summary
}

// Snapshots is the list the last run saved, newest first, and the time it was made.
type Snapshots struct {
	Generated time.Time
	List      []Snapshot
}

var snapshotID = regexp.MustCompile(`^[0-9a-f]{4,64}$`)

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

// snapshotList reads the snapshots of the list: the fields of each that are not named here are ignored.
func snapshotList(data string) ([]Snapshot, error) {
	var raw []struct {
		ID      string    `json:"id"`
		ShortID string    `json:"short_id"`
		Time    time.Time `json:"time"`
		Summary *Summary  `json:"summary"`
	}
	if err := json.Unmarshal([]byte(data), &raw); err != nil {
		return nil, fmt.Errorf("snapshots: %v", err)
	}
	var out []Snapshot
	for _, r := range raw {
		id := r.ShortID
		if id == "" && len(r.ID) >= 8 {
			id = r.ID[:8]
		}
		if !snapshotID.MatchString(id) || r.Time.IsZero() {
			return nil, errors.New("a snapshot has no ID or no time")
		}
		out = append(out, Snapshot{ID: id, Time: r.Time.UTC(), Summary: r.Summary})
	}
	return out, nil
}
