// Package controlsetup sets up the account of the control stations on the host: the user and group
// control.StationUser, its home with an empty key file, its login shell and the rule and directory of the channel
// of the host service. It runs as root, starts programs without a shell and with fixed arguments, and changes
// only the fixed paths of the control package. An account or group of that name that does not look as this setup
// makes it is never taken over or changed: the setup stops and says what differs. The password entry of an
// account that exists stays as it is, so an administrator who locked it keeps it locked.
package controlsetup

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const (
	dirMode  = 0o755
	fileMode = 0o644
	// maxSystemID is the first user number that is not a system account.
	maxSystemID = 1000
)

// tmpfilesRule makes the directory of the channel at every boot: the service qhost owns it, the account reaches
// it through the group, and the setgid bit gives the socket the group.
var tmpfilesRule = []byte("d " + control.StationEndpoint().Dir + " 2750 " + control.StationEndpoint().ServiceUser + " " + control.StationGroup + " -\n")

// Host is the host the setup works on. The zero value is the real one; tests set Root, Run, Owner and Group so that
// no real path, account tool or owner is involved.
type Host struct {
	// Root is prepended to every host path; empty in production.
	Root string
	// Run starts a program with an argument list and no shell; nil starts the real one.
	Run func(ctx context.Context, name string, args ...string) error
	// Owner and Group own the files of the setup: root and its group, which is the zero value.
	Owner, Group int
	// OnUndo, if set, takes a function that puts back a change outside the files of the setup, called in the order
	// the changes were made.
	OnUndo func(fn func(ctx context.Context) error)
}

func (h Host) path(p string) string {
	if h.Root == "" {
		return p
	}
	return filepath.Join(h.Root, filepath.FromSlash(p))
}

func (h Host) run(ctx context.Context, name string, args ...string) error {
	if h.Run != nil {
		return h.Run(ctx, name, args...)
	}
	return exec.CommandContext(ctx, name, args...).Run()
}

func (h Host) undo(fn func(ctx context.Context) error) {
	if h.OnUndo != nil {
		h.OnUndo(fn)
	}
}

// step is one part of the setup: missing reports whether it is still to do, and an error means the host is not
// as the setup can go on from.
type step struct {
	name    string
	missing func() (bool, error)
	do      func(ctx context.Context) error
}

func (h Host) steps() []step {
	conf := control.StationTmpfilesConf
	runDir := control.StationEndpoint().Dir
	ssh := filepath.Dir(control.StationKeysFile)
	return []step{
		{"group " + control.StationGroup, h.groupMissing, func(ctx context.Context) error {
			if err := h.run(ctx, "groupadd", "--system", control.StationGroup); err != nil {
				return err
			}
			h.undo(func(ctx context.Context) error { return h.run(ctx, "groupdel", control.StationGroup) })
			return nil
		}},
		{"user " + control.StationUser, h.userMissing, func(ctx context.Context) error {
			// The password '*' matches no password and, unlike '!', does not lock the account against a key login.
			if err := h.run(ctx, "useradd", "--system", "--gid", control.StationGroup, "--home-dir", control.StationHome,
				"--no-create-home", "--shell", control.StationShell, "--password", "*", control.StationUser); err != nil {
				return err
			}
			h.undo(func(ctx context.Context) error { return h.run(ctx, "userdel", control.StationUser) })
			return nil
		}},
		{"folder " + control.StationHome, func() (bool, error) { return h.dirMissing(control.StationHome) }, func(context.Context) error { return h.makeDir(control.StationHome) }},
		{"folder " + ssh, func() (bool, error) { return h.dirMissing(ssh) }, func(context.Context) error { return h.makeDir(ssh) }},
		{"file " + control.StationKeysFile, h.keysMissing, func(context.Context) error { return h.makeKeys() }},
		{"link " + control.StationShell, h.shellMissing, func(context.Context) error {
			return os.Symlink(control.StationProgram, h.path(control.StationShell))
		}},
		{"file " + conf, func() (bool, error) { return h.confMissing(conf) }, func(context.Context) error { return h.writeConf(conf) }},
		{"folder " + runDir, func() (bool, error) { return h.dirMissing(runDir) }, func(ctx context.Context) error {
			h.undo(func(context.Context) error { return os.RemoveAll(h.path(runDir)) })
			return h.run(ctx, "systemd-tmpfiles", "--create", conf)
		}},
	}
}

// pending returns the steps still to do. An error means the host is in a state the setup does not take over;
// every step is checked before the first change, so nothing changes then.
func (h Host) pending() ([]step, error) {
	var out []step
	for _, s := range h.steps() {
		m, err := s.missing()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.name, err)
		}
		if m {
			out = append(out, s)
		}
	}
	return out, nil
}

// Missing returns what the setup still has to make, as short names; nothing means the host is set up.
func (h Host) Missing() ([]string, error) {
	list, err := h.pending()
	names := make([]string, len(list))
	for i, s := range list {
		names[i] = s.name
	}
	return names, err
}

// Apply makes what is missing, in order, and stops at the first failure; a repeated run continues from there. The
// directory of the channel only exists once the host service starts again, so the caller restarts it.
func (h Host) Apply(ctx context.Context) ([]string, error) {
	list, err := h.pending()
	if err != nil {
		return nil, err
	}
	var made []string
	for _, s := range list {
		if err := s.do(ctx); err != nil {
			return made, fmt.Errorf("%s: %w", s.name, err)
		}
		made = append(made, s.name)
	}
	return made, nil
}

// entries returns the colon-separated lines of an account file below the root, split into fields.
func (h Host) entries(p string) ([][]string, error) {
	data, err := os.ReadFile(h.path(p))
	if err != nil {
		return nil, err
	}
	var out [][]string
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		if line := sc.Text(); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, strings.Split(line, ":"))
		}
	}
	return out, sc.Err()
}

// group returns the group number of the group of the stations and whether the group exists. A member in it, or a
// line that is not complete, is an error: nobody else may belong to the group.
func (h Host) group() (gid int, ok bool, err error) {
	lines, err := h.entries("/etc/group")
	if err != nil {
		return 0, false, err
	}
	for _, f := range lines {
		if len(f) < 4 || f[0] != control.StationGroup {
			continue
		}
		if f[3] != "" {
			return 0, false, errors.New("the group has members; nobody else may belong to it")
		}
		gid, err = strconv.Atoi(f[2])
		return gid, err == nil, err
	}
	return 0, false, nil
}

func (h Host) groupMissing() (bool, error) {
	_, ok, err := h.group()
	return !ok, err
}

// userMissing reports whether the account is missing. An account that exists must be a system account of the
// group of the stations, with the home and the shell of this setup, and in no other group.
func (h Host) userMissing() (bool, error) {
	lines, err := h.entries("/etc/passwd")
	if err != nil {
		return false, err
	}
	for _, f := range lines {
		if len(f) >= 7 && f[0] == control.StationUser {
			return false, h.checkAccount(f)
		}
	}
	return true, nil
}

// checkAccount refuses the passwd entry f of an account that is not as this setup makes it.
func (h Host) checkAccount(f []string) error {
	uid, uerr := strconv.Atoi(f[2])
	gid, gerr := strconv.Atoi(f[3])
	want, ok, err := h.group()
	switch {
	case err != nil:
		return err
	case uerr != nil || uid <= 0 || uid >= maxSystemID:
		return errors.New("the account exists and is not a system account")
	case !ok || gerr != nil || gid != want:
		return errors.New("the account exists and its group is not " + control.StationGroup)
	case f[5] != control.StationHome || f[6] != control.StationShell:
		return errors.New("the account exists with another home or shell than " + control.StationHome + " and " + control.StationShell)
	}
	groups, err := h.entries("/etc/group")
	if err != nil {
		return err
	}
	for _, g := range groups {
		if len(g) >= 4 && g[0] != control.StationGroup && slices.Contains(strings.Split(g[3], ","), control.StationUser) {
			return errors.New("the account exists and belongs to the group " + g[0])
		}
	}
	return nil
}

// lstat returns the information of p below the root; a missing path is reported as not existing, a path whose
// parent is a link is an error.
func (h Host) lstat(p string) (fs.FileInfo, bool, error) {
	if info, err := os.Lstat(filepath.Dir(h.path(p))); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		return nil, false, errors.New(filepath.Dir(p) + " is a link")
	}
	info, err := os.Lstat(h.path(p))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	return info, err == nil, err
}

func (h Host) ownedByRoot(info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == h.Owner && int(st.Gid) == h.Group
}

// dirMissing reports whether the folder p is missing; one that exists must be a folder, no link.
func (h Host) dirMissing(p string) (bool, error) {
	info, ok, err := h.lstat(p)
	switch {
	case err != nil:
		return false, err
	case ok && !info.IsDir():
		return false, errors.New("it is not a folder")
	}
	return !ok, nil
}

// makeDir makes the folder p, owned by root and open to read, as sshd with StrictModes wants the home of the account.
func (h Host) makeDir(p string) error {
	if err := os.Mkdir(h.path(p), dirMode); err != nil {
		return err
	}
	if err := os.Chmod(h.path(p), dirMode); err != nil {
		return err
	}
	return os.Lchown(h.path(p), h.Owner, h.Group)
}

// keysMissing reports whether the key file has to be made or its owner or mode put right. The content is never
// changed: it is the list of the stations.
func (h Host) keysMissing() (bool, error) {
	info, ok, err := h.lstat(control.StationKeysFile)
	switch {
	case err != nil:
		return false, err
	case !ok:
		return true, nil
	case !info.Mode().IsRegular():
		return false, errors.New("it is not a regular file")
	}
	return info.Mode().Perm() != fileMode || !h.ownedByRoot(info), nil
}

func (h Host) makeKeys() error {
	p := h.path(control.StationKeysFile)
	if _, ok, _ := h.lstat(control.StationKeysFile); !ok {
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
		if err != nil {
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
	}
	if err := os.Chmod(p, fileMode); err != nil {
		return err
	}
	return os.Lchown(p, h.Owner, h.Group)
}

// shellMissing reports whether the link of the login shell is missing; one that exists must point to the program.
func (h Host) shellMissing() (bool, error) {
	info, ok, err := h.lstat(control.StationShell)
	switch {
	case err != nil:
		return false, err
	case !ok:
		return true, nil
	case info.Mode()&fs.ModeSymlink == 0:
		return false, errors.New("it is not a link")
	}
	if to, err := os.Readlink(h.path(control.StationShell)); err != nil || to != control.StationProgram {
		return false, errors.New("it does not point to " + control.StationProgram)
	}
	return false, nil
}

// confMissing reports whether the tmpfiles rule is missing or differs; one that exists must be a regular file.
func (h Host) confMissing(p string) (bool, error) {
	info, ok, err := h.lstat(p)
	switch {
	case err != nil:
		return false, err
	case !ok:
		return true, nil
	case !info.Mode().IsRegular():
		return false, errors.New("it is not a regular file")
	}
	got, err := os.ReadFile(h.path(p))
	return !bytes.Equal(got, tmpfilesRule), err
}

func (h Host) writeConf(p string) error {
	if err := os.MkdirAll(filepath.Dir(h.path(p)), dirMode); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(h.path(p)), ".qhost-control-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(tmpfilesRule); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(fileMode); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Lchown(tmp.Name(), h.Owner, h.Group); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), h.path(p))
}
