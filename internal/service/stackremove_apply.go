package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// removal carries out one plan and notes what became of each part.
type removal struct {
	s      *removeService
	p      *removalPlan
	git    *engine.Removal
	finish bool
	res    control.StackRemoveResult
}

func (s *removeService) handleRemove(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.StackRemoveArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if err := s.check(a.Stack, a.Imported); err != nil {
		return nil, err
	}
	// No grant has this command; this keeps it so whatever the grants learn.
	if _, granted := grantOf(ctx); granted {
		return nil, control.NewError(control.CodeNotRoot, "only root can remove a stack")
	}
	if a.Confirm != a.Stack {
		return nil, control.NewError(control.CodeConfirmation, "removing a stack deletes its data and cannot be undone; the request must repeat the name of the stack")
	}
	ctx, cancel := context.WithTimeout(ctx, control.StackRemoveTimeout)
	defer cancel()
	res, err := s.remove(ctx, a)
	if err != nil {
		err = s.answer(a.Stack, err)
		s.log.Warn("stack remove", "target", a.Stack, "result", "refused", "error", err.Error())
		return nil, err
	}
	s.log.Info("stack remove", "target", a.Stack, "result", "ended", "complete", res.Complete, "commit", res.Commit)
	return res, nil
}

// remove checks the plan again once the stack is locked and carries it out. An error means that nothing was removed.
func (s *removeService) remove(ctx context.Context, a control.StackRemoveArgs) (*control.StackRemoveResult, error) {
	if !s.dumping.TryLock() {
		return nil, control.NewError(control.CodeBusy, "the databases of the stacks are being dumped for the backup; nothing was removed, run the command again when that has ended")
	}
	s.dumping.Unlock()
	t, err := s.target(ctx, a.Stack)
	if err != nil {
		return nil, err
	}
	git, err := t.src.eng.BeginRemoval(ctx, t.git())
	if err != nil {
		return nil, err
	}
	defer git.Close()
	// Read again now that nothing else works on the stack; the source must still be the one that is locked.
	p, err := s.plan(ctx, a.Stack, a.Imported)
	if err != nil {
		return nil, err
	}
	if p.Fingerprint != a.Fingerprint || p.t.src != t.src || p.t.git() != t.git() {
		return nil, control.NewError(control.CodePlanChanged, "the plan of the removal is another one now; nothing was removed, look at it again")
	}
	if len(p.Blocked) > 0 {
		return nil, control.NewError(control.CodeInvalid, "the stack cannot be removed; nothing was removed: "+strings.Join(p.Blocked, "; "))
	}
	git.Imported = p.imported
	r := &removal{s: s, p: p, git: git, finish: a.Finish, res: control.StackRemoveResult{Stack: a.Stack, Parts: []control.StackRemovePart{}}}
	if p.Nothing {
		r.res.Complete = true
		return &r.res, nil
	}
	if err := r.commit(ctx); err != nil {
		return nil, err
	}
	r.run(ctx)
	return &r.res, nil
}

// record is what a later call needs to go on from here.
func (r *removal) record() removalRecord {
	rec := removalRecord{Stack: r.p.Stack, Started: r.s.now().UTC().Truncate(time.Second), Source: r.p.t.src.conf.ID,
		Folder: r.p.t.st.Folder, DeletesFolder: r.p.t.folder, ExternalVolumes: r.p.external.volumes, ExternalNetworks: r.p.external.networks}
	if old := r.p.t.rec; old != nil {
		if !r.p.t.listed {
			return *old
		}
		rec.Started, rec.Commit = old.Started, old.Commit
	}
	if r.p.Root {
		rec.Entries = r.p.entries
	}
	for _, p := range r.p.Ports {
		rec.Ports = append(rec.Ports, p.PublishedPort)
	}
	return rec
}

// commit writes the record and publishes the deletion. An error means that the host is as before; the record then
// goes again, unless the remote may have taken the commit.
func (r *removal) commit(ctx context.Context) error {
	rec := r.record()
	if err := r.s.records.save(rec); err != nil {
		return fmt.Errorf("the record of the removal cannot be written: %w", err)
	}
	commit, err := r.git.Commit(ctx, r.p.message())
	if err != nil && commit == "" {
		if r.p.t.rec == nil && !errors.Is(err, engine.ErrPushUnclear) {
			if derr := r.s.records.drop(r.p.Stack); derr != nil {
				r.s.log.Warn("the record of a removal that did not begin cannot be deleted", "target", r.p.Stack, "error", derr.Error())
			}
		}
		return err
	}
	if commit != "" {
		rec.Commit, r.res.Commit = commit, commit
		err = errors.Join(err, r.s.records.save(rec))
	}
	if err != nil {
		// The commit is on the branch, so this is no refusal any more.
		r.s.log.Warn("stack remove", "target", r.p.Stack, "part", "state", "error", r.s.text(r.p.Stack, err))
	}
	if r.p.t.src.conf.Kind != kindLocal {
		r.note(control.StackPartCommit, commit != "", nil, commit)
	}
	return nil
}

// note adds a part: failed with err, else done when there was something to do.
func (r *removal) note(part string, did bool, err error, detail string) bool {
	e := control.StackRemovePart{Part: part, State: control.StackPartNothing, Detail: printable(detail)}
	switch {
	case err != nil:
		e.State, e.Detail = control.StackPartFailed, r.s.text(r.p.Stack, err)
		r.s.log.Warn("stack remove", "target", r.p.Stack, "part", part, "result", "failed", "error", e.Detail)
	case did:
		e.State = control.StackPartDone
		r.s.log.Info("stack remove", "target", r.p.Stack, "part", part, "result", "ok")
	}
	if e.State == control.StackPartNothing {
		e.Detail = ""
	}
	r.res.Parts = append(r.res.Parts, e)
	return err == nil
}

// skip notes parts that were not tried.
func (r *removal) skip(why string, parts ...string) {
	for _, p := range parts {
		r.res.Parts = append(r.res.Parts, control.StackRemovePart{Part: p, State: control.StackPartSkipped, Detail: why})
	}
	r.res.Halted = true
}

// run does the parts after the commit. A part that fails does not keep the independent ones from being done, but the
// data goes only once no container can write to it, and the working copy follows only once the folder is gone.
func (r *removal) run(ctx context.Context) {
	s, p, log := r.s, r.p, &projectLog{}
	if !r.note(control.StackPartContainers, len(p.containers) > 0, s.engine.RemoveContainers(ctx, p.containers, log), names(p.Containers)) {
		r.skip("the containers are still there", control.StackPartVolumes, control.StackPartNetworks, control.StackPartFolder, control.StackPartWorkingCopy,
			control.StackPartProxyNetwork, control.StackPartBackups, control.StackPartDumps, control.StackPartGrants, control.StackPartPromoteRefs)
		return
	}
	r.note(control.StackPartVolumes, len(p.Volumes) > 0, s.engine.RemoveVolumes(ctx, p.Volumes, log), names(p.Volumes))
	r.note(control.StackPartNetworks, len(p.Networks) > 0, s.engine.RemoveNetworks(ctx, p.Networks, log), names(p.Networks))
	if r.note(control.StackPartFolder, p.Folder != "" || p.Settings != "", r.deleteFiles(), p.Folder) {
		r.follow(ctx)
	} else {
		r.skip("the folder is still there", control.StackPartWorkingCopy)
	}
	r.note(control.StackPartProxyNetwork, p.ProxyNetwork != "", r.leaveProxy(ctx), p.ProxyNetwork)
	r.note(control.StackPartBackups, p.Backups > 0, r.purgeBackups(), fmt.Sprintf("%d", p.Backups))
	r.note(control.StackPartDumps, p.Dumps, s.dumps.Drop(p.Stack), "")
	s.forgetMetrics(ctx, p.Stack)
	if !p.imported {
		gone, err := s.grants.RemoveStack(p.Stack)
		r.note(control.StackPartGrants, len(gone) > 0, err, names(p.Grants))
		r.note(control.StackPartPromoteRefs, len(p.PromoteRefs) > 0, r.dropPromoteRefs(ctx), names(p.PromoteRefs))
	}

	r.res.Complete = !slices.ContainsFunc(r.res.Parts, func(e control.StackRemovePart) bool {
		return e.State == control.StackPartFailed || e.State == control.StackPartSkipped
	})
	if r.res.Complete && r.finish {
		if err := s.records.drop(p.Stack); err != nil {
			s.log.Warn("the record of a finished removal cannot be deleted", "target", p.Stack, "error", err.Error())
		}
	}
}

// deleteFiles looks at the mounts once more right before it deletes the folder and the settings file.
func (r *removal) deleteFiles() error {
	source := r.p.t.src.conf.Path
	if r.p.Folder != "" {
		mounts, err := r.s.mounts()
		if err != nil {
			return err
		}
		if inside, err := mountedIn(mounts, r.p.Folder, r.p.Root); err != nil || len(inside) > 0 {
			return errors.Join(err, fmt.Errorf("something is mounted in the folder: %s", names(inside)))
		}
		if err := deleteEntries(source, r.p.t.st.Folder, r.p.entries); err != nil {
			return err
		}
	}
	return deleteSettingsFile(source, r.p.Stack)
}

func (r *removal) follow(ctx context.Context) {
	commit, err := r.git.Follow(ctx, r.p.message())
	if commit != "" {
		r.res.Commit = commit
		rec := r.record()
		rec.Commit = commit
		if serr := r.s.records.save(rec); serr != nil {
			r.s.log.Warn("the record of the removal cannot be written", "target", r.p.Stack, "error", serr.Error())
		}
	}
	if r.p.t.src.conf.Kind == kindLocal {
		r.note(control.StackPartCommit, commit != "", err, commit)
		return
	}
	r.note(control.StackPartWorkingCopy, r.p.follow, err, "")
}

// leaveProxy removes qhost's files of the join and the network. A proxy that is in it for labels alone leaves at once;
// one with a route leaves at its own next rollout, which the removal of the route starts, so the last call waits for
// that for a while.
func (r *removal) leaveProxy(ctx context.Context) error {
	if r.p.ProxyNetwork == "" {
		return nil
	}
	if r.p.join {
		if err := r.s.joins.Remove(r.p.t.st); err != nil {
			return err
		}
	}
	// The folder is gone, so the calls to docker must not start in it.
	st := r.p.t.st
	st.Dir = "/"
	out := &projectLog{}
	if err := r.s.engine.ForgetLabels(ctx, st, out); err != nil {
		return errors.New(out.reason(err))
	}
	for end := r.s.now().Add(r.s.networkWait); ; {
		out := &projectLog{}
		_, note, err := r.s.engine.RemoveProxyNetwork(ctx, st, out)
		switch {
		case err != nil:
			return errors.New(out.reason(err))
		case note == "":
			return nil
		case !r.finish || !r.s.now().Before(end):
			return errors.New(note)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(r.s.networkPoll):
		}
	}
}

func (r *removal) purgeBackups() error {
	if r.p.Backups == 0 {
		return nil
	}
	b, ok := r.s.backups.(backupPurger)
	if !ok {
		return errors.New("the backups cannot be deleted in this version")
	}
	return b.Purge(r.p.Stack)
}

// dropPromoteRefs takes the stack out of the settings of the others, a commit per stack as for any change of
// settings.
func (r *removal) dropPromoteRefs(ctx context.Context) error {
	var errs []error
	for _, ref := range r.s.promoteRefs(r.p.Stack) {
		rules := *ref.st.Rules
		rules.Update.PromoteSource = ""
		if _, err := ref.src.eng.SetSettings(ctx, ref.st.Name, &rules); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", ref.st.Name, err))
		}
	}
	return errors.Join(errs...)
}

// forgetMetrics deletes the stored container metrics and the failure history of the stack. It is no part of the result: what a failure leaves
// behind is deleted by the retention.
func (s *removeService) forgetMetrics(ctx context.Context, stack string) {
	if s.metrics != nil {
		if err := s.metrics.Forget(ctx, stack); err != nil {
			s.log.Warn("the container metrics of a removed stack cannot be deleted", "target", stack, "error", err.Error())
		}
	}
	if s.history != nil {
		if err := s.history.Forget(ctx, stack); err != nil {
			s.log.Warn("the failure history of a removed stack cannot be deleted", "target", stack, "error", err.Error())
		}
	}
}
