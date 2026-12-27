package doctor

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/doctor/syscheck"
	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/credentials"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
)

// credScope is the credential store of one deploy service: the ID of its check, its state directory, the account
// that owns it and the unit that reads it.
type credScope struct{ id, stateDir, owner string }

// maxCopyBytes bounds the private copy of a hardlinked file; the store itself reads 64 KiB at most.
const maxCopyBytes = 1 << 20

// registerDeployCredentials checks the credential store of the deploy service of the system engine.
func registerDeployCredentials(reg *kit.Registry, env Env) error {
	if !env.deploySetUp() {
		return nil
	}
	sc := credScope{id: "deploy-credentials", stateDir: DeployStateDir, owner: "root"}
	return register(reg, env.restartAfter(env.credentialsCheck(sc, "credential store of the deploy service", areaDeploy), deploysetup.Service))
}

func (e Env) credentialsCheck(sc credScope, title, area string) kit.Check {
	return kit.Check{ID: sc.id, Title: title, Area: area, NeedsRoot: true,
		Run: func(context.Context) ([]kit.Finding, error) { return e.checkCredentials(sc) }}
}

// credEntry is one path of the store with the kind it must have.
type credEntry struct {
	path string
	dir  bool
}

// storeEntries lists what the service reads in the store without following a link, and the findings of the
// paths of the entries it refuses by name. The state directory itself is the finding of the check of that directory.
func (e Env) storeEntries(sc credScope) (list []credEntry, unexpected []string, err error) {
	top, err := os.ReadDir(filepath.Join(e.Root, sc.stateDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	for _, d := range top {
		if credentials.ValidKeyName(d.Name()) {
			list = append(list, credEntry{path: path.Join(sc.stateDir, d.Name())})
		}
	}
	values := path.Join(sc.stateDir, credentials.ValuesDir)
	list = append(list, credEntry{path: values, dir: true})
	info, err := os.Lstat(filepath.Join(e.Root, values))
	if err != nil || !info.IsDir() {
		return list, nil, nil // missing, a link or no directory: the entry itself is the finding
	}
	inner, err := os.ReadDir(filepath.Join(e.Root, values))
	if err != nil {
		return nil, nil, err
	}
	for _, d := range inner {
		p := path.Join(values, d.Name())
		switch {
		case credentials.IsLeftover(d.Name()):
		case !credentials.ValidName(d.Name()):
			unexpected = append(unexpected, p)
		default:
			list = append(list, credEntry{path: p})
		}
	}
	return list, unexpected, nil
}

func (e Env) checkCredentials(sc credScope) ([]kit.Finding, error) {
	list, unexpected, err := e.storeEntries(sc)
	if err != nil {
		return nil, err
	}
	slugs := slugger{}
	var out []kit.Finding
	for _, p := range unexpected {
		out = append(out, kit.Finding{ID: sc.id + "." + slugs.of(p), Severity: kit.SeverityError, Subject: p,
			Cause:    "the entry is no credential of the store, which the service refuses and does not start",
			NextStep: "Move the entry out of the credentials folder; qhost does not touch it."})
	}
	for _, en := range list {
		f, err := e.examineEntry(sc, en, slugs.of(en.path))
		if err != nil {
			return nil, err
		}
		if f != nil {
			out = append(out, *f)
		}
	}
	return out, nil
}

// examineEntry finds what makes the service refuse the entry. A missing entry is no finding.
func (e Env) examineEntry(sc credScope, en credEntry, slug string) (*kit.Finding, error) {
	info, err := os.Lstat(filepath.Join(e.Root, en.path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	bad := func(cause, next string, rep *kit.Repair) (*kit.Finding, error) {
		return &kit.Finding{ID: sc.id + "." + slug, Severity: kit.SeverityError, Subject: en.path, Cause: cause, NextStep: next, Repair: rep}, nil
	}
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		return bad("the entry is a symbolic link, which the service refuses and does not start; qhost never follows it",
			"Set the link aside with 'sudo qhost doctor "+sc.id+"."+slug+"', which keeps it, then set the value again.", e.linkAside(sc, en.path))
	case info.IsDir() != en.dir || !info.IsDir() && !info.Mode().IsRegular():
		return bad("the entry has the wrong type, which the service refuses and does not start",
			"Move the entry out of the store; qhost does not touch it.", nil)
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && !en.dir && st.Nlink > 1 {
		return bad(fmt.Sprintf("the file has %d names, so it may be reachable from outside the store, and the service refuses it and does not start", st.Nlink),
			"Replace it with a private copy with 'sudo qhost doctor "+sc.id+"."+slug+"'; another name of the old file may remain outside the store, and qhost does not touch it.",
			e.copyRepair(sc, en.path))
	}
	return e.ownerAndMode(sc, en, slug)
}

// ownerAndMode is the path check of owner and mode with its repair, which does not follow a link.
func (e Env) ownerAndMode(sc credScope, en credEntry, slug string) (*kit.Finding, error) {
	mode := fs.FileMode(0o600)
	if en.dir {
		mode = fs.ModeDir | 0o700
	}
	check := syscheck.NewPaths(kit.Check{ID: sc.id, Title: sc.id}, e.paths(syscheck.PathSpec{
		ID: slug, Path: en.path, Dir: en.dir, Owner: sc.owner, Mode: mode}))
	found, err := check.Run(context.Background())
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

// linkAside moves a link out of the store, into the state directory, where the service reads no such name. The
// name of a store entry would stay refused next to it. The link is moved, never followed or opened.
func (e Env) linkAside(sc credScope, p string) *kit.Repair {
	flat := strings.ReplaceAll(strings.TrimPrefix(p, sc.stateDir+"/"), "/", "-")
	dst := e.asideName(path.Join(sc.stateDir, "aside-"+flat))
	return &kit.Repair{
		Summary: "Move the link " + p + " aside to " + dst + ", which keeps it; the value of the credential is to be set again",
		Display: []string{"rename " + p + " " + dst + " (without following the link)"}, NeedsRoot: true,
		Run: func(context.Context) error { return renameLink(filepath.Join(e.Root, p), filepath.Join(e.Root, dst)) },
	}
}

// renameLink renames the link src to the free name dst. Both parents are opened without following a link, the
// entry is checked to be a link on that descriptor, and a name that is taken fails instead of being replaced.
func renameLink(src, dst string) error {
	open := func(dir string) (int, error) {
		return unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	}
	sd, err := open(filepath.Dir(src))
	if err != nil {
		return err
	}
	defer unix.Close(sd)
	dd, err := open(filepath.Dir(dst))
	if err != nil {
		return err
	}
	defer unix.Close(dd)
	var st unix.Stat_t
	if err := unix.Fstatat(sd, filepath.Base(src), &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFLNK {
		return fmt.Errorf("%s is no longer a link; run the check again", src)
	}
	return unix.Renameat2(sd, filepath.Base(src), dd, filepath.Base(dst), unix.RENAME_NOREPLACE)
}

// copyRepair replaces a hardlinked file by a private copy of its content.
func (e Env) copyRepair(sc credScope, p string) *kit.Repair {
	return &kit.Repair{
		Summary: "Replace the file " + p + " by a private copy (mode 0600, owner " + sc.owner + ") in the same folder; " +
			"another name of the old file outside the store may remain and is not touched",
		Display:   []string{"copy " + p + " to a private file next to it and rename that over " + p},
		NeedsRoot: true,
		Run: func(context.Context) error {
			uid, err := e.uidOf(sc.owner)
			if err != nil {
				return err
			}
			return privateCopy(filepath.Join(e.Root, p), int(uid))
		},
	}
}

func (e Env) uidOf(name string) (uint32, error) {
	if e.LookupUser != nil {
		return e.LookupUser(name)
	}
	u, err := user.Lookup(name)
	if err != nil {
		return 0, err
	}
	id, err := strconv.ParseUint(u.Uid, 10, 32)
	return uint32(id), err
}

// privateCopy writes the content of the file at p to a new file next to it that only uid reads, and renames it
// over p. The copy is private from its creation and owned before it gets data, so no moment shows the content
// with a wider mode. The name of a leftover is the one the store sweeps.
func privateCopy(p string, uid int) (err error) {
	src, err := os.OpenFile(p, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer src.Close()
	if info, err := src.Stat(); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("%s is no longer a regular file; run the check again", p)
	}
	var rnd [8]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(p), ".tmp-"+hex.EncodeToString(rnd[:]))
	dst, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			dst.Close()
			os.Remove(tmp)
		}
	}()
	if err = dst.Chown(uid, -1); err != nil {
		return err
	}
	if err = dst.Chmod(0o600); err != nil {
		return err
	}
	n, err := io.Copy(dst, io.LimitReader(src, maxCopyBytes+1))
	if err == nil && n > maxCopyBytes {
		err = errors.New("the file is larger than a credential can be")
	}
	if err == nil {
		err = dst.Sync()
	}
	if err == nil {
		err = dst.Close()
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
