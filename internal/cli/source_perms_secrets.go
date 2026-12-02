package cli

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stackcheck"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// secretFix is one secrets.env that other users can reach: it loses the permissions of others and, for a
// rootless engine, gets the group of the service account with group read. The owner never changes.
type secretFix struct {
	path     string
	from, to fs.FileMode
	group    bool
}

// secretMode is the mode a secrets.env gets: nothing for others, and group read when the service group needs it.
func secretMode(mode fs.FileMode, group bool) fs.FileMode {
	mode &^= 0o007
	if group {
		mode |= 0o040
	}
	return mode
}

// planSecretsEnv returns the files of rels, paths below dir, that are regular, reachable without a link and
// open to other users by the rule of the stack check. It looks at the mode only and changes nothing.
func planSecretsEnv(dir string, rels []string, group bool) []secretFix {
	var out []secretFix
	for _, rel := range rels {
		if !filepath.IsLocal(rel) {
			continue
		}
		full := filepath.Join(dir, rel)
		if info, ok := plainBelow(dir, full, false); ok && stackcheck.OpenSecretsMode(info.Mode().Perm()) {
			out = append(out, secretFix{full, info.Mode().Perm(), secretMode(info.Mode().Perm(), group), group})
		}
	}
	return out
}

// withSecrets adds the secrets.env files of the stacks of res to the plan, which may be nil. A secrets.env in a
// bind-mount source stays as it is, and one that the plan lists as an unreadable env file is handled here.
func withSecrets(ctx context.Context, p *permPlan, res control.SourceInspectResult) (*permPlan, error) {
	if res.Case == control.SourceCaseClone || res.Path == "" {
		return p, nil
	}
	dir := res.Path
	if p != nil {
		dir = p.dir
	}
	mounts := cleanMounts(dir, bindMounts(res))
	var rels []string
	for _, st := range res.Stacks {
		// The service's answer is not trusted: planSecretsEnv looks at the file again, as root.
		rel := path.Join(st.Folder, stacks.SecretsFile)
		if !underAny(rel, mounts) && !slices.Contains(rels, rel) {
			rels = append(rels, rel)
		}
	}
	group := targetOf(ctx).inst != nil
	fixes := planSecretsEnv(dir, rels, group)
	if len(fixes) == 0 {
		return p, nil
	}
	gid := -1
	if group {
		var err error
		if _, gid, err = folders.owner(targetOf(ctx).account()); err != nil {
			return nil, folderFailure("cannot find the service account "+targetOf(ctx).account(), err)
		}
	}
	if p == nil {
		p = &permPlan{dir: dir, gid: gid}
	}
	p.gid = gid
	p.secrets = fixes
	sort.Slice(p.secrets, func(i, j int) bool { return p.secrets[i].path < p.secrets[j].path })
	p.envFiles = slices.DeleteFunc(p.envFiles, func(f string) bool {
		return slices.ContainsFunc(fixes, func(s secretFix) bool { return s.path == f })
	})
	return p, nil
}

// secretsSummary is the part of the preview that names the secrets.env files that change.
func (p *permPlan) secretsSummary() []string {
	if len(p.secrets) == 0 {
		return nil
	}
	head := fmt.Sprintf("%d secrets.env files other users can reach lose the permissions of others; the owner stays:", len(p.secrets))
	if p.secrets[0].group {
		head = fmt.Sprintf("%d secrets.env files other users can reach lose the permissions of others and get the group of the "+
			"service account (gid %d) with group read; the owner stays:", len(p.secrets), p.gid)
	}
	lines := []string{head}
	for _, s := range p.secrets {
		rel, err := filepath.Rel(p.dir, s.path)
		if err != nil {
			rel = s.path
		}
		lines = append(lines, fmt.Sprintf("  %s: mode %04o -> %04o", rel, s.from, s.to))
	}
	return lines
}

// applySecrets changes group and mode of the planned secrets.env files, never through a link and never the owner.
func (h folderHost) applySecrets(p *permPlan) error {
	for _, s := range p.secrets {
		info, ok := plainBelow(p.dir, s.path, false)
		if !ok {
			continue
		}
		if s.group {
			if err := h.lchown(s.path, -1, p.gid); err != nil {
				return folderFailure("cannot change the group of "+s.path, err)
			}
		}
		// Anything may have changed since the check; chmod follows links, so look again.
		if again, ok := plainBelow(p.dir, s.path, false); !ok || !os.SameFile(info, again) {
			continue
		}
		keep := info.Mode() & (fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky)
		if err := h.chmod(s.path, secretMode(keep, s.group)); err != nil {
			return folderFailure("cannot change the mode of "+s.path, err)
		}
	}
	return nil
}
