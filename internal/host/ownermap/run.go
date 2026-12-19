package ownermap

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"github.com/castrowithcee/qatlas-host/internal/idmap"
)

// The jobs of the process inside the user namespace, each with the folders it works on.
const (
	// JobPlace empties one folder and fills it from standard input (Place).
	JobPlace = "place"
	// JobClear removes the folders (Clear).
	JobClear = "clear"
	// JobCheck only checks that JobPlace could work on the folders (Writable).
	JobCheck = "check"
	// JobStrip empties the folders but for the repository of a source and its settings (Strip).
	JobStrip = "strip"
	// JobWithdraw renames the folders, so that nothing finds them under their name (Withdraw).
	JobWithdraw = "withdraw"
	// JobPrune removes the folders that are empty, in their order, and leaves the others (Prune).
	JobPrune = "prune"
)

// folderJobs are the jobs that do the same with each of their folders.
var folderJobs = map[string]func(string) error{JobClear: Clear, JobCheck: Writable, JobStrip: Strip, JobWithdraw: Withdraw, JobPrune: Prune}

// HelperCommand is the hidden command of qhost that Run starts and that calls Serve.
var HelperCommand = []string{"backup", "in-engine"}

// Run starts qhost again for a job on the folders, as root of the user namespace n and with nothing but the rights of
// its range, and hands it what feed writes; a nil feed writes nothing. The caller is root. Neither the process nor the
// folders can give it more: an ID outside the range does not exist for it, and files of other accounts are as closed to
// it as to the user of the engine.
func Run(ctx context.Context, n Namespace, job string, folders []string, feed func(io.Writer) error) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, append(append(append([]string{}, HelperCommand...), job, "--"), folders...)...)
	cmd.Dir, cmd.Env = "/", []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags: syscall.CLONE_NEWUSER, UidMappings: sysMap(n.UID), GidMappings: sysMap(n.GID),
		// The process drops the groups of root, which it may only do with setgroups allowed.
		GidMappingsEnableSetgroups: true,
		Credential:                 &syscall.Credential{Uid: 0, Gid: 0},
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start a process in the user namespace of the engine: %w", err)
	}
	var ferr error
	if feed != nil {
		if ferr = feed(in); ferr != nil && !errors.Is(ferr, syscall.EPIPE) {
			cancel() // what it got is not whole, so it must not end well
		}
	}
	_ = in.Close()
	err = cmd.Wait()
	switch {
	case ferr != nil && !errors.Is(ferr, syscall.EPIPE):
		return ferr
	case err != nil:
		return fmt.Errorf("%s: %w", strings.TrimSpace(tail(out.String())), err)
	}
	return ferr
}

// tail keeps the end of a long output, which says why a process failed.
func tail(s string) string {
	if len(s) > 2000 {
		return s[len(s)-2000:]
	}
	return s
}

func sysMap(m idmap.Map) []syscall.SysProcIDMap {
	out := make([]syscall.SysProcIDMap, len(m))
	for i, r := range m {
		out[i] = syscall.SysProcIDMap{ContainerID: int(r.Inside), HostID: int(r.Outside), Size: int(r.Count)}
	}
	return out
}

// ownMap is the user mapping of this process; tests replace it.
var ownMap = "/proc/self/uid_map"

// Serve does the job of Run inside the namespace. Outside of one it refuses, since it empties folders.
func Serve(job string, folders []string, in io.Reader) error {
	data, err := os.ReadFile(ownMap)
	if err != nil {
		return err
	}
	if m, err := idmap.Parse(string(data)); err != nil || m.Equal(idmap.Default()) {
		return errors.New("this step runs only in the user namespace of a rootless engine, where qhost starts it itself")
	}
	if len(folders) == 0 || job == JobPlace && len(folders) != 1 {
		return errors.New("the step takes the folders it works on, one to fill")
	}
	if job == JobPlace {
		return Place(folders[0], in)
	}
	do := folderJobs[job]
	if do == nil {
		return fmt.Errorf("unknown step %q", job)
	}
	for _, f := range folders {
		if err := do(f); err != nil {
			return err
		}
	}
	return nil
}
