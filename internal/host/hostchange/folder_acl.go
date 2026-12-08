package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// ActionFolderSetACL adds, changes or removes entries of the ACL of a folder, the one that applies to the
// folder and the default that new files and folders inside get. Its arguments are built by ACLArgs.
const ActionFolderSetACL = "folder.set-acl"

// ACLRequest is one ACL change as the interface knows it.
type ACLRequest struct {
	// Path is the real path of the folder: absolute, clean and without a link on the way.
	Path string
	// Edits are of the form <access|default>:<user|group>:<name>=<rwx|remove>, for example access:user:demo-user=r-x.
	Edits []string
	// Recursive applies the change to everything below the folder as well.
	Recursive bool
	// SystemPath acknowledges a system path; the root side refuses such a path without it.
	SystemPath bool
}

// ACLArgs builds the arguments of ActionFolderSetACL.
func ACLArgs(r ACLRequest) []string {
	args := append([]string{r.Path}, r.Edits...)
	if r.Recursive {
		args = append(args, optionRecursive)
	}
	if r.SystemPath {
		args = append(args, optionSystemPath)
	}
	return args
}

func aclPermWords(bits uint16) string {
	var w []string
	for i, name := range []string{"read", "write", "execute"} {
		if bits&(hostadmin.ACLRead>>i) != 0 {
			w = append(w, name)
		}
	}
	switch len(w) {
	case 0:
		return "no access"
	case 1:
		return w[0]
	}
	return strings.Join(w[:len(w)-1], ", ") + " and " + w[len(w)-1]
}

func (e aclEdit) sentence() string {
	s := fmt.Sprintf("%s %s gets %s", e.Kind, e.Name, aclPermWords(e.Perm))
	if e.Remove {
		s = fmt.Sprintf("the entry of %s %s is removed", e.Kind, e.Name)
	}
	if e.Scope == aclScopeDefault {
		s = "for new files, " + s
	}
	return s
}

// splitACLArgs separates the edits from the options.
func splitACLArgs(args []string) (edits []string, recursive, ack bool, err error) {
	for _, a := range args {
		switch {
		case strings.Contains(a, "="):
			edits = append(edits, a)
		case a == optionRecursive && !recursive:
			recursive = true
		case a == optionSystemPath && !ack:
			ack = true
		default:
			return nil, false, false, Argf("unknown or repeated option %q for %s", a, ActionFolderSetACL)
		}
	}
	return edits, recursive, ack, nil
}

func (f folderActions) planSetACL(args []string, _ []byte) (Plan, error) {
	if len(args) < 2 {
		return Plan{}, Argf("%s needs a path and at least one edit", ActionFolderSetACL)
	}
	path := args[0]
	if err := checkFolderPath(path); err != nil {
		return Plan{}, err
	}
	editArgs, recursive, ack, err := splitACLArgs(args[1:])
	if err != nil {
		return Plan{}, err
	}
	edits, err := parseACLEdits(editArgs)
	if err != nil {
		return Plan{}, err
	}
	system, err := checkFolderTarget(path, recursive, ack)
	if err != nil {
		return Plan{}, err
	}
	scope := aclOnce
	sentence := "Change the ACLs of " + path
	if recursive {
		scope = optionRecursive
		sentence += " and everything below it"
	}
	var parts []string
	for _, e := range edits {
		parts = append(parts, e.sentence())
	}
	sentence += ": " + strings.Join(parts, "; ") + "."
	if system {
		sentence += " This is a system path."
	}

	var state aclState
	var ids []idEdit
	return Plan{
		Sentence: sentence,
		Commands: []Command{{Argv: append([]string{stepFolderACLEdit, path, scope}, editArgs...), Builtin: true}},
		// A recursive change can fail midway; the inverse sets every recorded entry to its recorded value.
		PartialSteps: true,
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			var err error
			if ids, err = f.checkACLTarget(path, edits); err != nil {
				return nil, err
			}
			if state, err = f.captureACL(path, recursive); err != nil {
				return nil, err
			}
			return json.Marshal(state)
		},
		Check: func(ctx context.Context) error { return aclEditsApplied(f.ops(), state.Entries, ids) },
	}, nil
}

func (f folderActions) ops() aclOps { return f.h.acl.orSystem() }

// checkACLTarget refuses a folder that is not real and edits of users or groups that do not exist.
func (f folderActions) checkACLTarget(path string, edits []aclEdit) ([]idEdit, error) {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, Refusef("%s does not exist", path)
		}
		return nil, err
	}
	if real != path {
		return nil, Refusef("%s is or lies behind a link to %s; change the real folder instead", path, real)
	}
	return resolveACLEdits(f.h.Accounts, edits)
}

// captureACL reads the ACLs and the mode of the folder and, when asked, everything below it.
func (f folderActions) captureACL(path string, recursive bool) (aclState, error) {
	entries, err := collectTree(path, recursive, false)
	if errors.Is(err, ErrTooManyEntries) {
		return aclState{}, Refusef("%s has more than %d entries; change a smaller folder", path, MaxFolderEntries)
	}
	if err != nil {
		return aclState{}, err
	}
	st := aclState{Path: path, Recursive: recursive}
	for _, e := range entries {
		es, err := readACLEntry(f.ops(), e)
		if errors.Is(err, unix.ENOTSUP) {
			return aclState{}, Refusef("the file system of %s does not support ACLs", e.Path)
		}
		if err != nil {
			return aclState{}, Refusef("the ACLs of %s cannot be read: %v", e.Path, err)
		}
		st.Entries = append(st.Entries, es)
	}
	return st, nil
}

func (f folderActions) inverseSetACL(prev json.RawMessage) (Plan, error) {
	var st aclState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	if err := validateACLState(st); err != nil {
		return Plan{}, err
	}
	input, err := json.Marshal(st)
	if err != nil {
		return Plan{}, err
	}
	what := "the folder " + st.Path
	if st.Recursive {
		what = fmt.Sprintf("the folder %s and everything below it (%d entries)", st.Path, len(st.Entries))
	}
	return Plan{
		Sentence: "Restore the previous ACLs and permissions of " + what + ".",
		Commands: []Command{{Argv: []string{stepFolderACLRestore, st.Path}, Builtin: true, Secret: input,
			SecretLabel: "<recorded ACLs>"}},
		Check: func(ctx context.Context) error { return aclsRestored(f.ops(), st) },
	}, nil
}
