package roothelper

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Journal streams the entries of one fixed source of the system journal since a point in time, one JSON object per line, to each until each
// returns false.
type Journal func(ctx context.Context, since time.Time, each func(line []byte) bool) error

// journalctlPaths are the fixed places of journalctl, with and without a merged /usr.
var journalctlPaths = []string{"/usr/bin/journalctl", "/bin/journalctl"}

const maxJournalLine = 64 << 10

// journalArgs are the fixed arguments; only the time comes from the request, as a number.
func journalArgs(since time.Time) []string {
	return append(baseJournalArgs(since, "_PID"),
		// journald sets _UID itself, so a local user who logs under the name sshd is not read.
		"_UID=0", "SYSLOG_IDENTIFIER=sshd", "SYSLOG_IDENTIFIER=sshd-session", "SYSLOG_IDENTIFIER=sshd-auth")
}

// kernelJournalArgs select the messages of the kernel; journald sets _TRANSPORT itself, so no user can write them.
func kernelJournalArgs(since time.Time) []string {
	return append(baseJournalArgs(since), "_TRANSPORT=kernel")
}

// baseJournalArgs read the message and the fields more.
func baseJournalArgs(since time.Time, more ...string) []string {
	return []string{"--no-pager", "--quiet", "--output=json", "--output-fields=" + strings.Join(append([]string{"MESSAGE"}, more...), ","),
		"--since=@" + strconv.FormatInt(since.Unix(), 10)}
}

// ReadJournal is the Journal of sshd on the host, read with journalctl without a shell.
func ReadJournal(ctx context.Context, since time.Time, each func(line []byte) bool) error {
	return readJournal(ctx, journalArgs(since), each)
}

// ReadKernelJournal is the Journal of the kernel log on the host.
func ReadKernelJournal(ctx context.Context, since time.Time, each func(line []byte) bool) error {
	return readJournal(ctx, kernelJournalArgs(since), each)
}

func readJournal(ctx context.Context, args []string, each func(line []byte) bool) error {
	path, err := journalctl()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = []string{"LC_ALL=C"}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 0, 4096), maxJournalLine)
	stopped := false
	for sc.Scan() {
		if !each(sc.Bytes()) {
			stopped = true
			break
		}
	}
	scanErr := sc.Err()
	if stopped || scanErr != nil {
		_ = cmd.Process.Kill()
	}
	waitErr := cmd.Wait()
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case stopped:
		return nil
	case scanErr != nil:
		return fmt.Errorf("reading the journal: %w", scanErr)
	case waitErr != nil:
		return fmt.Errorf("journalctl: %w", waitErr)
	}
	return nil
}

func journalctl() (string, error) {
	for _, p := range journalctlPaths {
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
			return p, nil
		}
	}
	return "", errors.New("journalctl not found")
}
