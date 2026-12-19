package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// commitCallLimit bounds the commit of one group, which pushes and, when the branch moved, pushes again.
const commitCallLimit = control.StackSettingsTimeout

// rolloutEntry is one group the command line chose, as it was when the command began.
type rolloutEntry struct {
	target  engineTarget
	id      string
	path    string
	stacks  []string
	files   []string
	state   string // the state the caller saw, empty when it passed none
	missing bool   // the group was not among the changes when the command began
}

// rolloutRunner works the groups one after the other.
type rolloutRunner struct {
	ctx      context.Context
	state    *notRunning
	sudoUID  uint32
	progress func(rolloutProgress)
	// halted holds, by engine and folder, why a push failure stops the later groups of that folder.
	halted map[string]string
}

func (e rolloutEntry) key() string { return e.target.id() + " " + e.path }

func rolloutErrorText(err error) string {
	var remote *control.Error
	if errors.As(err, &remote) {
		return remote.Message
	}
	return err.Error()
}

// group takes one group through its steps and reports how far it came.
func (r *rolloutRunner) group(i int, e rolloutEntry) rolloutGroup {
	out := rolloutGroup{Index: i, Folder: e.path, ID: e.id, Engine: e.target.id(), Stacks: slices.Clone(e.stacks),
		Files: slices.Clone(e.files), Result: rolloutNotStarted, Runs: []rolloutRun{}}
	if out.Stacks == nil {
		out.Stacks = []string{}
	}
	defer func() {
		r.progress(rolloutProgress{Index: i, State: rolloutDone, Commit: out.Commit, Result: out.Result, Reason: out.Reason})
	}()
	if why := r.halted[e.key()]; why != "" {
		out.Reason = why
		return out
	}
	if err := r.ctx.Err(); err != nil {
		out.Result, out.Reason = rolloutNotStarted, "interrupted before it began"
		return out
	}
	r.progress(rolloutProgress{Index: i, State: rolloutChecking, Folder: e.path, Stacks: strings.Join(e.stacks, ",")})
	group, head, why := r.recheck(e)
	if why != "" {
		out.Reason = why
		return out
	}
	out.Files = fileList(group)
	r.progress(rolloutProgress{Index: i, State: rolloutCommitting, Folder: e.path, Stacks: strings.Join(e.stacks, ",")})
	res, err := r.commit(e, out.Files, head)
	if err != nil {
		out.Reason = rolloutErrorText(err)
		if why := pushHalt(e, err); why != "" {
			r.halted[e.key()] = why
		}
		if !definite(err) {
			out.Result, out.Reason = rolloutUnknown, "the answer to the commit was lost, check 'qhost source log': "+out.Reason
		}
		return out
	}
	out.Commit = res.Commit
	r.settle(&out, e, group.Stacks)
	return out
}

func fileList(g control.SourceChangeGroup) []string {
	files := make([]string, len(g.Files))
	for i, f := range g.Files {
		files[i] = f.Path
	}
	return files
}

// recheck reads the changes again and finds the group in them. It returns the group and the head it was read
// at, or the reason it cannot be committed.
func (r *rolloutRunner) recheck(e rolloutEntry) (control.SourceChangeGroup, string, string) {
	var none control.SourceChangeGroup
	if e.missing {
		return none, "", "changed since it was selected"
	}
	var all control.SourceChangesAllResult
	if err := r.call(e.target, control.SourceChangesAllCommand, nil, &all, client.CallTimeout); err != nil {
		return none, "", "the changes could not be read: " + rolloutErrorText(err)
	}
	for _, f := range all.Folders {
		if f.Path != e.path {
			continue
		}
		if f.Error != "" {
			return none, "", f.Error
		}
		for _, g := range f.Groups {
			if !slices.Equal(g.Stacks, e.stacks) && !(len(g.Stacks) == 0 && len(e.stacks) == 0) {
				continue
			}
			if e.state != "" && g.State != e.state {
				return none, "", "changed since it was selected"
			}
			if !g.Ready {
				return none, "", g.Detail
			}
			return g, f.Head, ""
		}
	}
	return none, "", "changed since it was selected"
}

func (r *rolloutRunner) commit(e rolloutEntry, files []string, head string) (control.SourceCommitResult, error) {
	var res control.SourceCommitResult
	a := control.SourceCommitArgs{Path: e.path, Files: files, Head: head, SudoUID: r.sudoUID}
	return res, r.call(e.target, control.SourceCommitCommand, a, &res, commitCallLimit)
}

func (r *rolloutRunner) call(t engineTarget, command string, args, result any, limit time.Duration) error {
	err := callFor(r.ctx, limit, t.endpoint(), command, args, result)
	if errors.Is(err, client.ErrNotRunning) {
		r.state.seen = true
	}
	return err
}

// definite says an error is the answer of the service, so the commit did not happen.
func definite(err error) bool {
	var remote *control.Error
	return errors.As(err, &remote) || errors.Is(err, client.ErrNotRunning)
}

// pushHalt is the reason the later groups of the folder stop when the push of this one failed. A refusal for a
// secret, a moved head or anything else before the push concerns this group alone.
func pushHalt(e rolloutEntry, err error) string {
	var remote *control.Error
	if !errors.As(err, &remote) || remote.Code == control.CodeSecrets ||
		remote.Code != control.CodePushRejected && !strings.HasPrefix(remote.Message, "the push failed") {
		return ""
	}
	return fmt.Sprintf("the push of an earlier group of %s failed: %s", e.path, remote.Message)
}

// settle waits for the run of every stack of a committed group and sets its result and reason.
func (r *rolloutRunner) settle(out *rolloutGroup, e rolloutEntry, stacks []string) {
	out.Result = rolloutSucceeded
	if len(stacks) == 0 {
		return
	}
	r.progress(rolloutProgress{Index: out.Index, State: rolloutRunning, Folder: e.path, Commit: out.Commit})
	w := &runWaiter{ctx: r.ctx, ep: e.target.endpoint(), folder: e.id, commit: out.Commit, committed: time.Now(),
		note: func(stack, run string) {
			r.progress(rolloutProgress{Index: out.Index, State: rolloutRunning, Stack: stack, Commit: out.Commit, Run: run})
		}}
	out.Runs = w.wait(stacks)
	for _, run := range out.Runs {
		if worse(run.Result, out.Result) {
			out.Result, out.Reason = run.Result, run.Stack
			if run.Reason != "" {
				out.Reason += ": " + run.Reason
			}
		}
	}
}
