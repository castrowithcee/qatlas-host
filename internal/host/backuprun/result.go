package backuprun

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	// ResultFormat is the format number of the result file, its first line format=<number>.
	ResultFormat = 1
	// maxError bounds the error text of a result; maxResult the whole file.
	maxError  = 1000
	maxResult = 64 << 10
)

// ServiceSuccess is the result systemd gives a run that ended well (SERVICE_RESULT).
const ServiceSuccess = "success"

// Result is the result of one run as the service unit writes it to ResultPath: one key=value per line.
type Result struct {
	Target string
	// Started is zero when the run ended before its first step.
	Started, Finished time.Time
	// ServiceResult is how systemd saw the run end: success, exit-code, signal, timeout, core-dump and so on;
	// ExitStatus is the exit code or signal of the command that ended it.
	ServiceResult, ExitStatus string
	// FailedStep is the step that failed: packages, metrics, include, backup or forget; empty when none did.
	FailedStep string
	// Summary is what the tool reported about the snapshot; nil when the backup made none.
	Summary *Summary
	// Error is the end of the errors of the failed step, as one line of printable characters.
	Error string
	// SnapshotsError is why the list of the snapshots could not be refreshed, in the form of Error. It does not
	// make the run fail: the backup and the retention are what OK tells.
	SnapshotsError string
}

// Summary is the summary restic backup --json prints. The size of the run is TotalBytesProcessed, the new data
// DataAdded. borg create --json reports no new, changed and unmodified files; parseSummary takes its archive ID,
// duration, original size and deduplicated size.
type Summary struct {
	SnapshotID          string  `json:"snapshot_id"`
	FilesNew            int64   `json:"files_new"`
	FilesChanged        int64   `json:"files_changed"`
	FilesUnmodified     int64   `json:"files_unmodified"`
	DataAdded           int64   `json:"data_added"`
	TotalBytesProcessed int64   `json:"total_bytes_processed"`
	TotalDuration       float64 `json:"total_duration"`
}

// OK reports whether the run saved the scope and kept the retention without an error.
func (r Result) OK() bool { return r.ServiceResult == ServiceSuccess && r.FailedStep == "" }

// Duration is how long the run took; zero when its start is unknown.
func (r Result) Duration() time.Duration {
	if r.Started.IsZero() {
		return 0
	}
	return r.Finished.Sub(r.Started)
}

// ParseResult reads a result. A missing or other format number, an unknown or repeated key or a bad value is
// refused.
func ParseResult(data []byte) (Result, error) {
	bad := func(format string, a ...any) error {
		return fmt.Errorf("%s cannot be read: %s", ResultPath, fmt.Sprintf(format, a...))
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	format, _ := strconv.Atoi(strings.TrimPrefix(lines[0], "format="))
	if !strings.HasPrefix(lines[0], "format=") {
		format = 0
	}
	if err := formatnum.Check(ResultPath, "format", format, ResultFormat); err != nil {
		return Result{}, err
	}
	values := map[string]string{}
	for _, line := range lines[1:] {
		k, v, ok := strings.Cut(line, "=")
		_, known := resultKeys[k]
		if _, twice := values[k]; !ok || !known || twice {
			return Result{}, bad("the line %q is not one known key=value", line)
		}
		values[k] = v
	}
	var r Result
	for k, set := range resultKeys {
		if err := set(&r, values[k]); err != nil {
			return Result{}, bad("%s: %v", k, err)
		}
	}
	if r.Finished.IsZero() {
		return Result{}, bad("the end of the run is missing")
	}
	return r, nil
}

// resultKeys reads each key of a result into r; an empty value is no value.
var resultKeys = map[string]func(r *Result, v string) error{
	"target":          func(r *Result, v string) error { r.Target = v; return nil },
	"started":         func(r *Result, v string) error { return unixTime(&r.Started, v) },
	"finished":        func(r *Result, v string) error { return unixTime(&r.Finished, v) },
	"service_result":  func(r *Result, v string) error { r.ServiceResult = v; return nil },
	"exit_status":     func(r *Result, v string) error { r.ExitStatus = v; return nil },
	"failed_step":     func(r *Result, v string) error { r.FailedStep = v; return nil },
	"error":           func(r *Result, v string) error { r.Error = strings.TrimSpace(v); return nil },
	"snapshots_error": func(r *Result, v string) error { r.SnapshotsError = strings.TrimSpace(v); return nil },
	"summary": func(r *Result, v string) error {
		if v == "" {
			return nil
		}
		var err error
		r.Summary, err = parseSummary(v)
		return err
	},
}

// parseSummary reads the summary of restic or the JSON of borg create, told apart by the field archive of borg.
func parseSummary(v string) (*Summary, error) {
	var s struct {
		Summary
		Archive *struct {
			ID       string  `json:"id"`
			Duration float64 `json:"duration"`
			Stats    struct {
				OriginalSize     int64 `json:"original_size"`
				DeduplicatedSize int64 `json:"deduplicated_size"`
			} `json:"stats"`
		} `json:"archive"`
	}
	if err := json.Unmarshal([]byte(v), &s); err != nil {
		return nil, err
	}
	if a := s.Archive; a != nil {
		return &Summary{SnapshotID: a.ID, DataAdded: a.Stats.DeduplicatedSize, TotalBytesProcessed: a.Stats.OriginalSize,
			TotalDuration: a.Duration}, nil
	}
	return &s.Summary, nil
}

func unixTime(t *time.Time, v string) error {
	if v == "" {
		return nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		return fmt.Errorf("%q is no time", v)
	}
	*t = time.Unix(n, 0).UTC()
	return nil
}

// ReadResult reads the result at p as foreign data (see readForeign); false when no run has left one yet.
func ReadResult(p string) (Result, bool, error) {
	data, ok, err := readForeign(p, maxResult)
	if err != nil || !ok {
		return Result{}, false, err
	}
	r, err := ParseResult(data)
	return r, err == nil, err
}
