package stacks

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// dataRoot is the host's own data folder of a stack. It is always a data folder, whether or not a compose
// file mounts it.
const dataRoot = "data"

// DataMounts returns the bind-mount sources of the stack, relative to Dir, that hold data and not
// configuration: a source is left out when the compose files refer to it, to a file inside it, or to a folder
// that holds it, as read-only content, build context, env file or secret. A writable mounted file is not data
// here (see WritableFileMounts). The mounts of a stack that cannot be read are all listed, since its
// references are incomplete.
func (s Stack) DataMounts() []string {
	var out []string
	for _, bm := range s.BindMounts {
		if s.Err == nil && s.refersTo(s.RepoPath(bm)) {
			continue
		}
		out = append(out, bm)
	}
	return out
}

// HostMounts returns the bind-mount sources of the stack, relative to Dir, that the host owns: every one but
// a read-only file or folder that the compose files refer to, which is configuration and belongs to the
// repository. A writable mount stays the host's, also when something else refers to it, and so does every
// mount of a stack that cannot be read. What lies untracked below a host mount is never versioned.
func (s Stack) HostMounts() []string {
	var out []string
	for _, bm := range s.BindMounts {
		rel := s.RepoPath(bm)
		config := s.Err == nil && (slices.Contains(s.Refs.Files, rel) || slices.Contains(s.Refs.Dirs, rel)) &&
			!slices.Contains(s.Refs.Writable, rel) && !slices.Contains(s.Refs.WritableDirs, rel)
		if !config {
			out = append(out, bm)
		}
	}
	return out
}

// refersTo tells whether the references of the stack name the repository path rel, a file or folder inside
// it, or a folder it lies in.
func (s Stack) refersTo(rel string) bool {
	for _, list := range [][]string{s.Refs.Files, s.Refs.Writable, s.Refs.Secrets, s.Refs.Dirs} {
		if slices.ContainsFunc(list, func(p string) bool { return p == rel || strings.HasPrefix(p, rel+"/") }) {
			return true
		}
	}
	return slices.ContainsFunc(s.Refs.Dirs, func(p string) bool { return strings.HasPrefix(rel, p+"/") })
}

// Uses tells whether the compose files of the stack name the file rel, a path from the repository root, or a
// folder it lies in. A reference to the whole repository, such as a build context, does not count: it says
// nothing about a single file.
func (s Stack) Uses(rel string) bool {
	for _, list := range [][]string{s.Refs.Files, s.Refs.Writable, s.Refs.Secrets} {
		if slices.Contains(list, rel) {
			return true
		}
	}
	return slices.ContainsFunc(s.Refs.Dirs, func(p string) bool { return strings.HasPrefix(rel, p+"/") })
}

// WritableFileMounts returns the bind-mount sources of the stack, relative to Dir, that are existing files
// mounted writable: they may hold data, but a backup saves only folders.
func (s Stack) WritableFileMounts() []string {
	var out []string
	for _, bm := range s.BindMounts {
		if slices.Contains(s.Refs.Writable, s.RepoPath(bm)) {
			out = append(out, bm)
		}
	}
	return out
}

// DataDirs returns the data folders of the stack, relative to Dir, sorted and without a folder inside
// another: data/ and every data mount that git does not track, because a restore empties the folder and must
// never delete versioned files. It does not look whether a folder exists. Where git cannot tell, a mount
// counts as tracked.
func (s Stack) DataDirs() []string {
	var cands []string
	for _, m := range s.DataMounts() {
		if m != dataRoot {
			cands = append(cands, m)
		}
	}
	tracked := trackedMounts(s.Dir, cands)
	all := []string{dataRoot}
	for _, c := range cands {
		if !slices.Contains(tracked, c) {
			all = append(all, c)
		}
	}
	slices.Sort(all)
	var out []string
	for _, d := range all {
		if !slices.ContainsFunc(all, func(o string) bool { return strings.HasPrefix(d, o+"/") }) && !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	return out
}

// InDataDir tells whether rel is a data folder of the stack or lies below one.
func (s Stack) InDataDir(rel string) bool {
	return slices.ContainsFunc(s.DataDirs(), func(d string) bool { return rel == d || strings.HasPrefix(rel, d+"/") })
}

// WithSettings reads the stack in folder below root as Load does, with rules in place of the settings it has.
// It tells whether rules fit the stack: the result's Err is set when they or the stack cannot be used. ok is
// false when folder holds no stack, even with these rules.
func WithSettings(root, folder string, rules *Rules) (s Stack, ok bool) {
	s, ok = loadStack(root, folder, func(string) (*Rules, error) { return rules, nil })
	if ok && s.Err == nil && rules != nil && rules.Backup != nil {
		for _, p := range rules.Backup.Paths {
			if !s.InDataDir(p) {
				s.Err = &RulesError{Err: fmt.Errorf("backup.paths: %q is not a data folder of the stack or below one; a backup saves only data folders "+
					"(data/ and the mounted folders that are neither configuration nor tracked by git), because a restore empties the folder", p)}
				break
			}
		}
	}
	if ok && s.Err == nil && rules != nil {
		s.Err = groupError(s, rules)
	}
	return s, ok
}

// groupError is why the groups of rules do not fit the stack: a variable no image uses, or variables that do
// not carry one version. Saved settings that drifted this way are only reported, see qhost stack check.
func groupError(s Stack, rules *Rules) error {
	for _, u := range s.UnusedRules {
		if u.Field == "update.groups" {
			return &RulesError{Err: fmt.Errorf("update.groups: %s is not used as a tag by any service image of the stack", u.Variable)}
		}
	}
	if p := GroupProblems(rules, s.Images); len(p) > 0 {
		return &RulesError{Err: errors.New(p[0])}
	}
	return nil
}
