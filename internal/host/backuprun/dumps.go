package backuprun

import (
	"encoding/json"
	"fmt"
	"os"
	"os/user"
	"strconv"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	// DumpsPath is the summary of the last run of the dumps of the databases: root:qhost, 0640, readable by the host
	// service, which cannot read the result files of the deploy services. It holds no text of a container.
	DumpsPath = StateDir + "/dumps"
	// DumpsFormat is the format number of the summary.
	DumpsFormat = 1
	// maxDumps bounds the file.
	maxDumps = 256 << 10
)

// The states of an entry of the summary.
const (
	DumpSaved  = "saved"
	DumpFailed = "failed"
	// DumpSkipped is a database whose container did not run, so the backup saves its files as they are.
	DumpSkipped = "skipped"
	// DumpUnreachable is a deploy service that could not be asked; it has no stack or service.
	DumpUnreachable = "unreachable"
)

// DumpEntry is one database, or one stack with backup.database, of the run of the dumps, or a deploy service that
// could not be asked. Engine is the container engine of its deploy service.
type DumpEntry struct {
	Engine  string `json:"engine"`
	Stack   string `json:"stack,omitempty"`
	Service string `json:"service,omitempty"`
	Kind    string `json:"kind,omitempty"`
	State   string `json:"state"`
}

// Dumps is the summary of one run of the dumps; Finished is its end.
type Dumps struct {
	Format   int         `json:"format"`
	Finished time.Time   `json:"finished"`
	Entries  []DumpEntry `json:"entries"`
}

// Failed lists the entries that failed or could not be asked.
func (d Dumps) Failed() []DumpEntry {
	var out []DumpEntry
	for _, e := range d.Entries {
		if e.State == DumpFailed || e.State == DumpUnreachable {
			out = append(out, e)
		}
	}
	return out
}

// ParseDumps reads the summary; another format number or a damaged file is refused.
func ParseDumps(data []byte) (Dumps, error) {
	if err := formatnum.CheckJSON(DumpsPath, "format", data, DumpsFormat); err != nil {
		return Dumps{}, err
	}
	var d Dumps
	if err := json.Unmarshal(data, &d); err != nil {
		return Dumps{}, &formatnum.DamagedError{File: DumpsPath}
	}
	return d, nil
}

// ReadDumps reads the summary at p as foreign data (see readForeign); false when no run has left one.
func ReadDumps(p string) (Dumps, bool, error) {
	data, ok, err := readForeign(p, maxDumps)
	if err != nil || !ok {
		return Dumps{}, false, err
	}
	d, err := ParseDumps(data)
	return d, err == nil, err
}

// WriteDumps writes the summary to p through a new file, so a reader never sees half of it, with the group of the
// host service when the host has it. A missing folder is not made: the backup is not set up then, and nothing reads
// the file.
func WriteDumps(p string, d Dumps) error {
	d.Format = DumpsFormat
	data, err := json.Marshal(d)
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	_ = os.Remove(tmp)
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, 0o640) // not the umask
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if g, err := user.LookupGroup(hostLayout.group); err == nil {
		gid, _ := strconv.Atoi(g.Gid)
		if err := os.Chown(tmp, -1, gid); err != nil {
			_ = os.Remove(tmp)
			return fmt.Errorf("give the summary of the dumps to the group %s: %w", hostLayout.group, err)
		}
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
