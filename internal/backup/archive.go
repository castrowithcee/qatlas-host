package backup

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/compose"
)

// archive streams the tar of the target out of the helper container into a file this process creates, so the
// store never holds a file written by the container and no container gets the backup directory mounted
// writable.
func (m *Manager) archive(ctx context.Context, log Logger, stackAbs, dir string, t target) error {
	path := filepath.Join(dir, t.File)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
	if err != nil {
		return err
	}
	err = m.archiveTo(ctx, log, stackAbs, f, t)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}

// archiveTo streams the tar of the target out of the helper container into w.
func (m *Manager) archiveTo(ctx context.Context, log Logger, stackAbs string, w io.Writer, t target) error {
	src, err := dataMount(t, true)
	if err != nil {
		return err
	}
	args, err := m.helper([]string{src}, "tar", "--numeric-owner", "-C", "/data", "-cf", "-", ".")
	if err != nil {
		return err
	}
	c := compose.Command{Name: "docker", Args: args, Dir: stackAbs, Env: m.Exec.Env, Stdout: w}
	res, err := m.Exec.Do(ctx, log, c, m.timeout(), "backup archive")
	if err != nil {
		if text := strings.TrimSpace(string(res.Output)); text != "" {
			log.Printf("output:\n%s", text)
		}
	}
	return err
}

// checkProgram accepts a program name resolved in the fixed search path or an absolute path, never a path
// relative to the stack folder, which would run a file of the working copy.
func checkProgram(p string) error {
	switch {
	case p == "" || strings.ContainsAny(p, "\x00\n") || strings.HasPrefix(p, "-"):
		return errors.New("backup.command: unusable program")
	case strings.Contains(p, "/") && !filepath.IsAbs(p):
		return errors.New("backup.command: the program must be a name in the search path or an absolute path")
	}
	return nil
}

// runCommand runs the backup command on the host with the stack folder as working directory and the fixed
// environment of docker calls. Its standard output is the file command.out of the backup, its standard error
// is not kept.
func (m *Manager) runCommand(ctx context.Context, log Logger, stackAbs, dir string, argv []string) error {
	if err := checkProgram(argv[0]); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, commandFile), os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
	if err != nil {
		return err
	}
	err = m.runCommandTo(ctx, log, stackAbs, f, argv)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// runCommandTo runs the backup command with its standard output going to w.
func (m *Manager) runCommandTo(ctx context.Context, log Logger, stackAbs string, w io.Writer, argv []string) error {
	if err := checkProgram(argv[0]); err != nil {
		return err
	}
	c := compose.Command{Name: argv[0], Args: argv[1:], Dir: stackAbs, Env: m.Exec.Env, Stdout: w}
	_, err := m.Exec.Do(ctx, log, c, m.timeout(), "backup command")
	return err
}
