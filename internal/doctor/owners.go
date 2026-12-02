package doctor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
)

const areaOwners = "owners of qhost paths"

// ownerDirs are the directories whose entries named qhost-* the services read as root.
var ownerDirs = []string{"/etc", "/var/lib", "/run"}

// registerOwners reports an owner or group without an account at the entries /etc/qhost-*, /var/lib/qhost-* and
// /run/qhost-*. The service reads them as root, and an account created later would inherit the number.
func registerOwners(reg *kit.Registry, env Env) error {
	return register(reg, kit.Check{ID: "qhost-owners", Title: "owner and group of the qhost paths have accounts", Area: areaOwners,
		Run: env.checkOwners})
}

func (e Env) checkOwners(context.Context) ([]kit.Finding, error) {
	var out []kit.Finding
	slugs := slugger{}
	for _, dir := range ownerDirs {
		entries, err := os.ReadDir(filepath.Join(e.Root, dir))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case errors.Is(err, fs.ErrPermission):
			out = append(out, kit.Finding{ID: "qhost-owners." + slugs.of(dir), Severity: kit.SeverityUnchecked, Subject: dir, Reason: NoRootReason})
			continue
		case err != nil:
			return nil, err
		}
		for _, entry := range entries {
			if !strings.HasPrefix(entry.Name(), "qhost-") {
				continue
			}
			f, err := e.ownerFinding(path.Join(dir, entry.Name()), entry, slugs)
			if err != nil {
				return nil, err
			}
			if f != nil {
				out = append(out, *f)
			}
		}
	}
	return out, nil
}

func (e Env) ownerFinding(p string, entry fs.DirEntry, slugs slugger) (*kit.Finding, error) {
	info, err := entry.Info() // does not follow a link
	if err != nil {
		return nil, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return nil, nil
	}
	var causes []string
	haveUser, err := e.userExists(st.Uid)
	if err != nil {
		return nil, err
	}
	if !haveUser {
		causes = append(causes, fmt.Sprintf("owner uid %d has no account", st.Uid))
	}
	haveGroup, err := e.groupExists(st.Gid)
	if err != nil {
		return nil, err
	}
	if !haveGroup {
		causes = append(causes, fmt.Sprintf("group gid %d has no group", st.Gid))
	}
	if len(causes) == 0 {
		return nil, nil
	}
	return &kit.Finding{ID: "qhost-owners." + slugs.of(p), Severity: kit.SeverityError, Subject: p,
		Cause:    strings.Join(causes, "; ") + "; services read this path as root, and an account created later would inherit the number",
		NextStep: "Give the path to an existing account and group with chown -h, or remove it if it is left of a removed service."}, nil
}

func (e Env) userExists(id uint32) (bool, error) {
	if e.UserIDExists != nil {
		return e.UserIDExists(id)
	}
	_, err := user.LookupId(strconv.FormatUint(uint64(id), 10))
	var unknown user.UnknownUserIdError
	if errors.As(err, &unknown) {
		return false, nil
	}
	return err == nil, err
}

func (e Env) groupExists(id uint32) (bool, error) {
	if e.GroupIDExists != nil {
		return e.GroupIDExists(id)
	}
	_, err := user.LookupGroupId(strconv.FormatUint(uint64(id), 10))
	var unknown user.UnknownGroupIdError
	if errors.As(err, &unknown) {
		return false, nil
	}
	return err == nil, err
}

// slugger turns texts into finding ID suffixes, each different from the ones before.
type slugger map[string]bool

func (s slugger) of(text string) string {
	var b strings.Builder
	dash := true // no leading dash
	for _, r := range strings.ToLower(text) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	id := strings.TrimSuffix(b.String(), "-")
	if id == "" || id[0] < 'a' {
		id = "x" + id
	}
	for n, base := 2, id; s[id]; n++ {
		id = base + "-" + strconv.Itoa(n)
	}
	s[id] = true
	return id
}
