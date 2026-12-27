package filecheck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Aide runs AIDE once with the configuration, which names the database it writes. It returns what AIDE complained about.
type Aide func(ctx context.Context, config []byte) (complaints []byte, err error)

// maxComplaints bounds what is kept of the complaints.
const maxComplaints = 64 << 10

// RunAide runs AIDE of the host. It reads the configuration from its input, so there is no copy on the disk, and only makes a
// database: what changed is found here, so nothing has to be read from its report.
func RunAide(ctx context.Context, config []byte) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "aide", "--config=-", "--init")
	var complaints limited
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	cmd.Stdin, cmd.Stderr, cmd.WaitDelay = bytes.NewReader(config), &complaints, 5*time.Second
	err := cmd.Run()
	return complaints.Bytes(), err
}

// limited keeps the beginning of what is written to it.
type limited struct{ bytes.Buffer }

func (l *limited) Write(p []byte) (int, error) {
	if left := maxComplaints - l.Len(); left > 0 {
		l.Buffer.Write(p[:min(left, len(p))])
	}
	return len(p), nil
}

// placed are the lines of the configuration that say where AIDE reads and writes, which this package decides.
var placed = regexp.MustCompile(`(?m)^[ \t]*(?:database(?:_in|_out|_new)?|report_url|gzip_dbout)[ \t]*=.*$`)

func scanConfig(config, out string) []byte {
	return []byte("database_out=file:" + out + "\ngzip_dbout=yes\nreport_url=file:/dev/null\n" + placed.ReplaceAllString(config, ""))
}

// watched are the folders that nobody leaves out this way, or a line in a drop-in would hide a change of a program.
var (
	watched   = regexp.MustCompile(`^/(?:etc|usr|boot|s?bin|lib[a-z0-9]*|root|var/spool)(?:/|$)|^/[^/]*$`)
	plainPath = regexp.MustCompile(`^(?:/[A-Za-z0-9._+-]+)+$`)
)

// leftOut are the lines of the configuration for LeaveOut. A folder that the settings of the recipe name stays.
func (c Check) leftOut(config string) string {
	out := ""
	if c.LeaveOut == nil {
		return out
	}
	for _, dir := range slices.Sorted(slices.Values(c.LeaveOut())) {
		if name := regexp.QuoteMeta(dir); plainPath.MatchString(dir) && !watched.MatchString(dir) && !strings.Contains(config, "\n"+name) {
			out += "\n!" + name + "(/.*)?$"
		}
	}
	return out + "\n"
}

var notRead = regexp.MustCompile(`(?i)permission denied|input/output error|failed (?:to|for)`)

// scan lets AIDE write a database to the file out. It returns how many files AIDE could not read.
func (c Check) scan(ctx context.Context, config, out string) (unread int, err error) {
	if err := os.Remove(out); err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, &stageError{ReasonState, err}
	}
	complaints, err := c.Aide(ctx, scanConfig(config, out))
	first := ""
	for line := range strings.Lines(string(complaints)) {
		if first == "" {
			first = strings.TrimSpace(line)
		}
		if notRead.MatchString(line) {
			unread++
		}
	}
	if err != nil {
		return 0, &stageError{ReasonTool, fmt.Errorf("aide: %w: %.300q", err, first)}
	}
	if err := readDatabase(out, anyFields, anyFile); err != nil {
		return 0, &stageError{ReasonTool, err}
	}
	if first != "" {
		fmt.Fprintf(c.Log, "aide complains: %.300q\n", first)
	}
	return unread, nil
}

// stageError says what a run failed at.
type stageError struct {
	reason Reason
	err    error
}

func (e *stageError) Error() string { return e.err.Error() }
func (e *stageError) Unwrap() error { return e.err }
