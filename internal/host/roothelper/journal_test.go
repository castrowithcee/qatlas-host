package roothelper

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeJournalctl puts a script in the place of journalctl that records its arguments and prints three lines.
func fakeJournalctl(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	args := filepath.Join(dir, "args")
	script := filepath.Join(dir, "journalctl")
	body := "#!/bin/sh\nprintf '%s\\n' \"$@\" > '" + args + "'\necho one\necho two\necho three\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	old := journalctlPaths
	journalctlPaths = []string{filepath.Join(dir, "missing"), script}
	t.Cleanup(func() { journalctlPaths = old })
	return args
}

func TestReadJournalRunsFixedArguments(t *testing.T) {
	argsFile := fakeJournalctl(t)
	var got []string
	since := time.Unix(1767225600, 0)
	err := ReadJournal(context.Background(), since, func(line []byte) bool {
		got = append(got, string(line))
		return len(got) < 2
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "one,two" {
		t.Errorf("lines = %v, want the reading to stop after two", got)
	}
	args, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join(journalArgs(since), "\n") + "\n"
	if string(args) != want || !strings.Contains(want, "--since=@1767225600\n") || !strings.Contains(want, "_UID=0\n") {
		t.Errorf("arguments = %q, want %q", args, want)
	}
}

func TestReadJournalWithoutJournalctl(t *testing.T) {
	old := journalctlPaths
	journalctlPaths = []string{filepath.Join(t.TempDir(), "missing")}
	t.Cleanup(func() { journalctlPaths = old })
	if err := ReadJournal(context.Background(), time.Now(), func([]byte) bool { return true }); err == nil {
		t.Error("a missing journalctl must fail")
	}
}
