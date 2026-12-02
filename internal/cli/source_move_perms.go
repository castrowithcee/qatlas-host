package cli

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// setPermissions gives the service group of a rootless engine the folder and the planned files, as source add
// does for a folder of files, and takes the permissions of others from a secrets.env that has them, for either
// engine. It remembers group and mode of every path first.
func (m *moveRun) setPermissions() error {
	rootless := targetOf(m.ctx).inst != nil
	plan := &permPlan{dir: m.target, gid: -1}
	if rootless {
		_, gid, err := folders.owner(targetOf(m.ctx).account())
		if err != nil {
			return fmt.Errorf("cannot find the service account %s: %w", targetOf(m.ctx).account(), err)
		}
		if plan, err = planListedFiles(m.target, gid, m.res.PlannedFiles, m.res.BindMounts); err != nil {
			return err
		}
		for _, set := range []struct {
			paths []string
			dir   bool
		}{{plan.dirs, true}, {plan.files, false}} {
			for _, p := range set.paths {
				m.remember(p, set.dir)
			}
		}
	}
	// The preview is looked at again here: the file is read as it is now, and a bind-mount source stays out.
	if !underAny(stacks.SecretsFile, cleanMounts(m.target, m.res.BindMounts)) {
		plan.secrets = planSecretsEnv(m.target, []string{stacks.SecretsFile}, rootless)
	}
	for _, s := range plan.secrets {
		m.remember(s.path, false)
	}
	if plan.changed() == 0 {
		return nil
	}
	return folders.applyPermissions(m.ctx, plan)
}

// remember notes group and mode of a path of the moved folder for the way back, once.
func (m *moveRun) remember(p string, dir bool) {
	info, ok := plainBelow(m.target, p, dir)
	rel, _ := filepath.Rel(m.target, p)
	if !ok || slices.ContainsFunc(m.perms, func(x pathMode) bool { return x.rel == rel }) {
		return
	}
	m.perms = append(m.perms, pathMode{rel: rel, dir: dir, gid: int(info.Sys().(*syscall.Stat_t).Gid),
		mode: info.Mode() & (fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky)})
}

// addMoveSecrets adds to the preview the change of a secrets.env that other users can reach, as the move makes
// it: it reads the mode only and changes nothing.
func addMoveSecrets(rootless bool, res control.SourceMoveResult) control.SourceMoveResult {
	if res.Target == "" || underAny(stacks.SecretsFile, cleanMounts(res.Path, res.BindMounts)) {
		return res
	}
	for _, s := range planSecretsEnv(res.Path, []string{stacks.SecretsFile}, rootless) {
		res.SecretsEnv = &control.SecretsEnvChange{Path: s.path, From: fmt.Sprintf("%04o", s.from),
			To: fmt.Sprintf("%04o", s.to), GroupRead: rootless}
	}
	return res
}

// secretsEnvText is the line of the preview that names the change of the secrets.env.
func secretsEnvText(c *control.SecretsEnvChange) string {
	text := fmt.Sprintf("%s: mode %s -> %s, others lose their permissions", c.Path, c.From, c.To)
	if c.GroupRead {
		text += ", the group of the service account gets read"
	}
	return text + "; the owner stays"
}

// restorePermissions puts back group and mode in the old folder; a path that is gone or became a link is left.
func (m *moveRun) restorePermissions() error {
	for _, p := range m.perms {
		path := filepath.Join(m.path, p.rel)
		if _, ok := plainBelow(m.path, path, p.dir); !ok {
			continue
		}
		if err := folders.lchown(path, -1, p.gid); err != nil {
			return fmt.Errorf("cannot set the group of %s back: %w", path, err)
		}
		if _, ok := plainBelow(m.path, path, p.dir); !ok {
			continue
		}
		if err := folders.chmod(path, p.mode); err != nil {
			return fmt.Errorf("cannot set the mode of %s back: %w", path, err)
		}
	}
	return nil
}

// permsTodo names the group and mode of each path as they were, limited to the first ones.
func (m *moveRun) permsTodo() string {
	var parts []string
	for i, p := range m.perms {
		if i == listLimit {
			parts = append(parts, fmt.Sprintf("and %d more", len(m.perms)-listLimit))
			break
		}
		parts = append(parts, fmt.Sprintf("%s gid %d mode %04o", filepath.Join(m.path, p.rel), p.gid, p.mode.Perm()|setBits(p.mode)))
	}
	return "set group and mode back: " + strings.Join(parts, ", ")
}

func setBits(mode fs.FileMode) fs.FileMode {
	var bits fs.FileMode
	if mode&fs.ModeSetuid != 0 {
		bits |= 0o4000
	}
	if mode&fs.ModeSetgid != 0 {
		bits |= 0o2000
	}
	if mode&fs.ModeSticky != 0 {
		bits |= 0o1000
	}
	return bits
}
