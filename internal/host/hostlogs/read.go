package hostlogs

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Defaults of a reading; the period and the number of entries are the limits a caller may change.
const (
	DefaultWindow = 24 * time.Hour
	DefaultLimit  = 5000
)

// Exec runs one program and returns its standard output and standard error. Tests replace it.
type Exec func(ctx context.Context, argv []string) (stdout, stderr []byte, err error)

// Reader reads the journal; the zero value runs the real journalctl.
type Reader struct{ Exec Exec }

// Query bounds a reading. Zero values mean no bound, except Limit, where zero means DefaultLimit.
type Query struct {
	Since, Until time.Time
	Limit        int // the highest number of entries; the newest ones are kept
	MaxPriority  int // the highest priority number read, 1 to 7; 0 reads every priority
}

// Result is what a reading returns, newest entry first. Truncated is set when more entries matched than Limit.
type Result struct {
	Entries   []Entry `json:"entries"`
	Truncated bool    `json:"truncated"`
}

func systemExec(ctx context.Context, argv []string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	return out.Bytes(), errOut.Bytes(), err
}

func (q Query) args() ([]string, int, error) {
	if q.Limit < 0 || q.MaxPriority < 0 || q.MaxPriority > PriorityDebug {
		return nil, 0, fmt.Errorf("invalid query: limit %d, priority %d", q.Limit, q.MaxPriority)
	}
	limit := q.Limit
	if limit == 0 {
		limit = DefaultLimit
	}
	// One more than the limit shows whether entries were left out.
	argv := []string{"journalctl", "--output=json", "--no-pager", "--reverse", "--lines=" + strconv.Itoa(limit+1)}
	const layout = "2006-01-02 15:04:05"
	if !q.Since.IsZero() {
		argv = append(argv, "--since="+q.Since.UTC().Format(layout)+" UTC")
	}
	if !q.Until.IsZero() {
		argv = append(argv, "--until="+q.Until.UTC().Format(layout)+" UTC")
	}
	if q.MaxPriority > 0 {
		argv = append(argv, "--priority="+strconv.Itoa(q.MaxPriority))
	}
	return argv, limit, nil
}

// Read returns the entries that match the query, newest first.
func (r Reader) Read(ctx context.Context, q Query) (Result, error) {
	argv, limit, err := q.args()
	if err != nil {
		return Result{}, err
	}
	run := r.Exec
	if run == nil {
		run = systemExec
	}
	out, stderr, err := run(ctx, argv)
	if err != nil {
		return Result{}, fmt.Errorf("journalctl: %w: %s", err, strings.TrimSpace(string(stderr)))
	}
	res := Result{Entries: []Entry{}}
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(nil, 4<<20)
	for n := 1; sc.Scan(); n++ {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		e, err := parseEntry(line)
		if err != nil {
			return Result{}, fmt.Errorf("journal line %d: %w", n, err)
		}
		res.Entries = append(res.Entries, e)
	}
	if err := sc.Err(); err != nil {
		return Result{}, fmt.Errorf("journal output: %w", err)
	}
	if len(res.Entries) > limit {
		res.Entries, res.Truncated = res.Entries[:limit], true
	}
	return res, nil
}
