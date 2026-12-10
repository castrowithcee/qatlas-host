package backuprun

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// CheckResultFormat is the format number of the result file of the check, its first line format=<number>.
const CheckResultFormat = 1

// CheckResult is the result of one run of the weekly check as the service unit writes it to CheckResultPath: one
// key=value per line.
type CheckResult struct {
	Target string
	// Started is zero when the run ended before its first step.
	Started, Finished time.Time
	// ServiceResult is how systemd saw the run end, ExitStatus the exit code or signal of the command that ended it.
	ServiceResult, ExitStatus string
	// FailedStep is the step that failed: check, select or restore; empty when none did.
	FailedStep string
	// DataPercent is the share of the data the run was set to read, FilesWanted the number of files it was set to
	// restore. FilesChosen and FilesRestored are what it did: both are 0 when the repository holds no snapshot of
	// the regular backup yet.
	DataPercent, FilesWanted, FilesChosen, FilesRestored int
	// Error is the end of the errors of the failed step, as one line of printable characters.
	Error string
}

// OK reports whether the data read was sound and the files restored matched the repository.
func (r CheckResult) OK() bool { return r.ServiceResult == ServiceSuccess && r.FailedStep == "" }

// RestoreSkipped reports whether a run that ended well had no snapshot to restore from: only the data was checked.
func (r CheckResult) RestoreSkipped() bool { return r.OK() && r.FilesChosen == 0 }

// ParseCheckResult reads a result of the check. A missing or other format number, an unknown or repeated key or a
// bad value is refused.
func ParseCheckResult(data []byte) (CheckResult, error) {
	bad := func(format string, a ...any) error {
		return fmt.Errorf("%s cannot be read: %s", CheckResultPath, fmt.Sprintf(format, a...))
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	format, ok := strings.CutPrefix(lines[0], "format=")
	n, _ := strconv.Atoi(format)
	if !ok {
		n = 0
	}
	if err := formatnum.Check(CheckResultPath, "format", n, CheckResultFormat); err != nil {
		return CheckResult{}, err
	}
	values := map[string]string{}
	for _, line := range lines[1:] {
		k, v, ok := strings.Cut(line, "=")
		_, known := checkResultKeys[k]
		if _, twice := values[k]; !ok || !known || twice {
			return CheckResult{}, bad("the line %q is not one known key=value", line)
		}
		values[k] = v
	}
	var r CheckResult
	for k, set := range checkResultKeys {
		if err := set(&r, strings.TrimSpace(values[k])); err != nil {
			return CheckResult{}, bad("%s: %v", k, err)
		}
	}
	if r.Finished.IsZero() {
		return CheckResult{}, bad("the end of the run is missing")
	}
	return r, nil
}

func count(dst *int, v string) error {
	if v == "" {
		return nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return fmt.Errorf("%q is no count", v)
	}
	*dst = n
	return nil
}

// checkResultKeys reads each key of a result of the check into r; an empty value is no value.
var checkResultKeys = map[string]func(r *CheckResult, v string) error{
	"target":         func(r *CheckResult, v string) error { r.Target = v; return nil },
	"started":        func(r *CheckResult, v string) error { return unixTime(&r.Started, v) },
	"finished":       func(r *CheckResult, v string) error { return unixTime(&r.Finished, v) },
	"service_result": func(r *CheckResult, v string) error { r.ServiceResult = v; return nil },
	"exit_status":    func(r *CheckResult, v string) error { r.ExitStatus = v; return nil },
	"failed_step":    func(r *CheckResult, v string) error { r.FailedStep = v; return nil },
	"error":          func(r *CheckResult, v string) error { r.Error = v; return nil },
	"data_percent":   func(r *CheckResult, v string) error { return count(&r.DataPercent, v) },
	"files_wanted":   func(r *CheckResult, v string) error { return count(&r.FilesWanted, v) },
	"files_chosen":   func(r *CheckResult, v string) error { return count(&r.FilesChosen, v) },
	"files_restored": func(r *CheckResult, v string) error { return count(&r.FilesRestored, v) },
}

// ReadCheckResult reads the result of the check at p as foreign data (see readForeign); false when no run has left
// one yet.
func ReadCheckResult(p string) (CheckResult, bool, error) {
	data, ok, err := readForeign(p, maxResult)
	if err != nil || !ok {
		return CheckResult{}, false, err
	}
	r, err := ParseCheckResult(data)
	return r, err == nil, err
}
