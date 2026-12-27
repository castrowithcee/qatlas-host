package doctor

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/doctor/syscheck"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/hookservice"
)

const (
	hookConfigCheck = "hook-config"
	// hookConfigReadCap bounds what the check reads of an oversized file to list its hooks; a larger one is not read.
	hookConfigReadCap = 16 << 20
)

// hookConfig checks the configuration file of the receiver without following a link and without showing what is in
// it. The receiver refuses a file of the wrong owner, mode or size and one with a hash twice, and then does not start
// or keeps its old table. Every repair restarts the receiver.
func (e Env) hookConfig(base kit.Check) kit.Check {
	base.NeedsRoot = true
	base.Run = e.checkHookConfig
	return e.restartAfter(base, hookService)
}

func (e Env) checkHookConfig(ctx context.Context) ([]kit.Finding, error) {
	file := hookservice.DefaultConfigPath
	full := filepath.Join(e.Root, file)
	bad := func(id, cause, next string, rep *kit.Repair) []kit.Finding {
		return []kit.Finding{{ID: hookConfigCheck + "." + id, Severity: kit.SeverityError, Subject: file, Cause: cause, NextStep: next, Repair: rep}}
	}
	info, err := os.Lstat(full)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return bad("missing", "the file does not exist, so the receiver does not start",
			"Run 'sudo qhost hook-service setup' to write it, or 'sudo qhost doctor "+hookConfigCheck+".missing'.", e.hookConfigSetup()), nil
	case err != nil:
		return bad("read", "the file cannot be examined: "+reason(err), "Fix the access to the file, then run 'qhost doctor' again.", nil), nil
	case !info.Mode().IsRegular():
		return bad("type", "the path is a link or no regular file, and it is not followed",
			"Check where it points, replace it with a regular file or move it away, then run 'qhost doctor' again.", nil), nil
	}
	data, size, err := readNoFollow(full)
	switch {
	case errors.Is(err, syscall.ELOOP) || errors.Is(err, errNotRegular):
		return bad("type", "the path is a link or no regular file, and it is not followed",
			"Check where it points, replace it with a regular file or move it away, then run 'qhost doctor' again.", nil), nil
	case err != nil:
		return bad("read", "the file cannot be read: "+reason(err), "Fix the access to the file, then run 'qhost doctor' again.", nil), nil
	}
	if size > hookservice.MaxConfigBytes {
		return bad("size", "the file is larger than the receiver reads, so it does not start",
			"Set it aside with 'sudo qhost doctor "+hookConfigCheck+".size', which keeps it and sets the receiver up afresh.",
			e.hookConfigAside(data)), nil
	}
	cfg, err := hookservice.ParseConfigShared(full, data)
	if err != nil {
		return bad("valid", "the file does not validate as the configuration of the receiver, so it does not start",
			"Set it aside with 'sudo qhost doctor "+hookConfigCheck+".valid', which keeps it and sets the receiver up afresh.",
			e.hookConfigAside(data)), nil
	}
	out, err := e.hookConfigOwnerMode(ctx)
	if err != nil {
		return nil, err
	}
	if ids := hookservice.SharedHashIDs(cfg); len(ids) > 0 {
		out = append(out, bad("shared", "hooks share a hash with another hook, so the receiver does not start: "+strings.Join(ids, ", "),
			"Remove them with 'sudo qhost doctor "+hookConfigCheck+".shared' and issue them again with 'qhost hook add'.", e.hookConfigDropShared(ids))...)
	}
	return out, nil
}

// reason is the cause of a file error without the path, which the finding names on its own.
func reason(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

var errNotRegular = errors.New("not a regular file")

// readNoFollow opens the file without following a link or waiting for a pipe, and reads at most hookConfigReadCap of
// it. size is the size of the file, whose content is only returned up to the limit of the receiver or the cap.
func readNoFollow(full string) (data []byte, size int64, err error) {
	f, err := os.OpenFile(full, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, 0, err
	}
	if !info.Mode().IsRegular() {
		return nil, 0, errNotRegular
	}
	if info.Size() > hookConfigReadCap {
		return nil, info.Size(), nil
	}
	data, err = io.ReadAll(io.LimitReader(f, hookConfigReadCap+1))
	return data, info.Size(), err
}

// hookConfigOwnerMode is the check of owner, group and mode of the file by the kit, which examines the path without
// following a link. Its finding is the one of this check with the suffix "file".
func (e Env) hookConfigOwnerMode(ctx context.Context) ([]kit.Finding, error) {
	spec := syscheck.PathSpec{ID: "file", Path: hookservice.DefaultConfigPath, Owner: "root", Group: deploysetup.HookService, Mode: 0o644}
	return syscheck.NewPaths(kit.Check{ID: hookConfigCheck}, e.paths(spec)).Run(ctx)
}
