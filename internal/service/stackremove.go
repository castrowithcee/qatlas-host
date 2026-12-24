package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/appnet"
	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/containermetrics"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/dbdump"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/failurehistory"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/grants"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// projectRemover is what a removal asks of the container engine; *compose.Deployer implements it.
type projectRemover interface {
	networkRemover
	ProjectParts(ctx context.Context, project, dir string, log compose.Logger) (compose.ProjectParts, error)
	ExternalNames(ctx context.Context, st stacks.Stack, log compose.Logger) (volumes, networks []string, err error)
	ForgetLabels(ctx context.Context, st stacks.Stack, log compose.Logger) error
	HasProxyNetwork(ctx context.Context, stack string, log compose.Logger) (bool, error)
	RemoveContainers(ctx context.Context, ids []string, log compose.Logger) error
	RemoveVolumes(ctx context.Context, names []string, log compose.Logger) error
	RemoveNetworks(ctx context.Context, names []string, log compose.Logger) error
}

// backupPurger deletes every backup of a stack; *backup.Manager implements it.
type backupPurger interface{ Purge(stack string) error }

// removeService answers stack.remove.plan and stack.remove.
type removeService struct {
	eng     *sourceSet
	engine  projectRemover
	docker  Docker
	joins   *appnet.Store
	records removalRecords
	dumps   dbdump.Store
	dumping *sync.Mutex
	backups Backups
	grants  *grants.Store
	// metrics and history are what is stored about the containers; nil without a runtime database.
	metrics  *containermetrics.Store
	history  *failurehistory.Store
	secrets  *secretBook
	rootless bool
	log      *slog.Logger
	now      func() time.Time
	// mounts lists the mount points of the host; tests replace it.
	mounts func() ([]string, error)
	// networkWait is how long the last call waits for the proxy to leave the network of the stack: the run that the
	// removed route starts has to end first. networkPoll is the time between two looks.
	networkWait, networkPoll time.Duration
}

func registerRemoveCommands(r *control.Registry, eng *sourceSet, cfg Config, c *containerService, g *grants.Store, metrics *containermetrics.Store) error {
	s := &removeService{
		eng: eng, docker: c.docker, joins: appnet.Open(cfg.StateDir), records: removalRecords{cfg.StateDir},
		dumps: c.dumps.store, dumping: &c.dumps.running, backups: cfg.Backups, grants: g, metrics: metrics, history: c.history, secrets: c.secrets,
		rootless: rootlessEngine(cfg.Engine), log: c.log, now: c.now, mounts: mountPoints,
		networkWait: 3 * time.Minute, networkPoll: 3 * time.Second,
	}
	s.engine, _ = cfg.Deployer.(projectRemover)
	return errors.Join(
		r.Register(control.StackRemovePlanCommand, inStack(reading(s.handlePlan), stackField)),
		r.Register(control.StackRemoveCommand, inStack(changing(s.handleRemove), stackField)))
}

// check refuses what no removal is made for. Of a rootless engine only an import that never ran is taken back, with the
// help of the caller for the files of its containers.
func (s *removeService) check(stack string, imported bool) error {
	switch {
	case !backup.ValidStack(stack):
		return control.NewError(control.CodeInvalid, "the stack name is not valid")
	case s.rootless && !imported:
		return errRootlessRemoval
	case s.engine == nil || s.records.stateDir == "":
		return control.NewError(control.CodeNoDeployer, "stacks cannot be removed in this version")
	}
	return nil
}

var errRootlessRemoval = control.NewError(control.CodeInvalid, "stacks of a rootless engine cannot be removed with this command; it removes stacks of the system engine only")

func (s *removeService) handlePlan(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.StackRemovePlanArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if err := s.check(a.Stack, a.Imported); err != nil {
		return nil, err
	}
	p, err := s.plan(ctx, a.Stack, a.Imported)
	if err != nil {
		return nil, s.answer(a.Stack, err)
	}
	if snap, err := p.t.src.eng.Snapshot(); err == nil && snap.Active[a.Stack] != "" {
		p.Blocked = append(p.Blocked, "a run or other work on the stack is under way; remove it when that has ended")
	}
	out := p.StackRemovePlan
	out.Entries, out.EntriesMore = capList(out.Entries)
	out.Changes, out.ChangesMore = capList(out.Changes)
	return out, fitAnswer(out, "the plan is too large for one answer")
}

func capList[T any](l []T) ([]T, int) {
	if len(l) <= control.MaxStackRemoveList {
		return l, 0
	}
	return l[:control.MaxStackRemoveList], len(l) - control.MaxStackRemoveList
}

// answer maps an error of a plan or of the steps before the first change. Texts of Docker and Git are redacted.
func (s *removeService) answer(stack string, err error) error {
	var ce *control.Error
	if errors.As(err, &ce) {
		return ce
	}
	if ans := runsAnswer(err); errors.As(ans, &ce) && ce.Code != control.CodeLocalChanges {
		return ans
	}
	var refused *gitrepo.RemoteRejectedError
	switch {
	case errors.Is(err, engine.ErrBusy):
		return control.NewError(control.CodeBusy, printable(err.Error()))
	case errors.Is(err, engine.ErrRemovalRefused):
		return control.NewError(control.CodeInvalid, printable(err.Error()))
	case errors.Is(err, gitrepo.ErrPushRejected):
		return control.NewError(control.CodePushRejected, "the remote branch moved twice and the commit could not be pushed; nothing was removed")
	case errors.As(err, &refused):
		return control.NewError(control.CodePushRejected, refusedText(refused)+"; nothing was removed"+wayPushRemote)
	case errors.Is(err, engine.ErrPushUnclear):
		return control.NewError(control.CodeRemote, s.text(stack, err)+"; nothing was removed on the host; run the command again once the remote answers")
	}
	return control.NewError(control.CodeRemote, "nothing was removed: "+s.text(stack, err))
}

// text is an error made fit for an answer.
func (s *removeService) text(stack string, err error) string {
	return printable(s.secrets.apply(stack, err.Error()))
}

// removeTarget is the stack a removal is about.
type removeTarget struct {
	src *source
	// st is the stack as the working copy has it when listed, else only its name and folder.
	st     stacks.Stack
	listed bool
	// folder tells that st.Folder is the stack's and goes with it.
	folder bool
	// rec is the record of an unfinished removal, nil when there is none.
	rec *removalRecord
}

func (t removeTarget) git() engine.RemovalTarget {
	g := engine.RemovalTarget{Name: t.st.Name, Local: t.src.conf.Kind == kindLocal}
	if t.folder {
		g.Folder = t.st.Folder
	}
	if t.rec != nil {
		g.Landed = t.rec.Commit
	}
	return g
}

// target finds the stack: by the record of an unfinished removal, else in the working copies, else by the entry that
// stays of a stack whose folder left the repository.
func (s *removeService) target(ctx context.Context, name string) (removeTarget, error) {
	rec, err := s.records.load(name)
	if err != nil {
		return removeTarget{}, control.NewError(control.CodeInternal, "the record of the unfinished removal cannot be used: "+printable(err.Error()))
	}
	var listed *stackRef
	r := s.eng.resolve()
	if i := slices.IndexFunc(r.owned, func(ref stackRef) bool { return ref.st.Name == name }); i >= 0 {
		listed = &r.owned[i]
	}
	if rec != nil {
		t, ok, err := s.resumed(ctx, *rec, listed)
		if ok || err != nil {
			return t, err
		}
	}
	if listed != nil {
		return listedTarget(*listed)
	}
	for _, src := range s.eng.sources() {
		if st, ok, err := src.eng.Stack(name); err != nil {
			return removeTarget{}, errors.New("the engine state cannot be read")
		} else if ok {
			return goneTarget(src, name, st)
		}
	}
	return removeTarget{}, engine.ErrUnknownStack
}

// resumed is the target of an unfinished removal. ok is false when its folder came back by a later commit: the
// stack there is a new one.
func (s *removeService) resumed(ctx context.Context, rec removalRecord, listed *stackRef) (t removeTarget, ok bool, err error) {
	srcs := s.eng.sources()
	i := slices.IndexFunc(srcs, func(src *source) bool { return src.conf.ID == rec.Source })
	if i < 0 {
		return t, false, control.NewError(control.CodeNoSuchSource, "a removal of the stack did not finish, and its stack folder is no longer bound; bind the folder again, then run the command again")
	}
	t = removeTarget{src: srcs[i], rec: &rec, folder: rec.DeletesFolder}
	if rec.DeletesFolder {
		if back, err := t.src.eng.FolderReturned(ctx, rec.Folder, rec.Commit); err != nil || back {
			return t, false, err
		}
	}
	if listed != nil && listed.src == t.src && listed.st.Err == nil && listed.st.Folder == rec.Folder {
		t.st, t.listed = listed.st, true
		return t, true, nil
	}
	t.st = bareStack(t.src, rec.Stack, rec.Folder)
	return t, true, nil
}

// bareStack is a stack of which only the name and the folder are known.
func bareStack(src *source, name, folder string) stacks.Stack {
	if folder == "" {
		folder = name
	}
	return stacks.Stack{Name: name, Folder: folder, Dir: filepath.Join(src.conf.Path, folder)}
}

// listedTarget takes a stack of the working copy. One that cannot be read is refused: its name and its external
// volumes are then not certain. Broken settings are no obstacle.
func listedTarget(ref stackRef) (removeTarget, error) {
	st := ref.st
	if st.Err != nil && stacks.IsSettingsError(st.Err) {
		if plain, ok := stacks.WithSettings(ref.src.conf.Path, st.Folder, nil); ok && plain.Name == st.Name {
			st = plain
		}
	}
	if st.Err != nil {
		return removeTarget{}, control.NewError(control.CodeUnreadable, "the stack cannot be read, so it is not certain what belongs to it; nothing was removed: "+printable(st.Err.Error()))
	}
	return removeTarget{src: ref.src, st: st, listed: true, folder: true}, nil
}

// goneTarget takes a stack the engine only remembers. Its folder goes too unless another stack has it now or it
// was the root of the source, where nobody can tell any more what was the stack's.
func goneTarget(src *source, name string, state engine.StackState) (removeTarget, error) {
	list, err := stacks.Load(src.conf.Path)
	if err != nil {
		return removeTarget{}, control.NewError(control.CodeUnreadable, "the stack folder cannot be read, so it is not certain whether the stack is gone; nothing was removed")
	}
	t := removeTarget{src: src, st: bareStack(src, name, state.Folder)}
	if !stackFolderShape(t.st.Folder) {
		return t, control.NewError(control.CodeInternal, "the recorded folder of the stack is not usable")
	}
	t.folder = t.st.Folder != stacks.RootFolder
	for _, st := range list {
		if st.Folder != t.st.Folder {
			continue
		}
		if st.Err != nil {
			return t, control.NewError(control.CodeUnreadable, "the folder of the stack is still there and cannot be read, so its name is not certain; nothing was removed: "+printable(st.Err.Error()))
		}
		t.folder = false
	}
	return t, nil
}

// message is the subject of the commit of the removal.
func (p *removalPlan) message() string {
	if p.imported {
		return "qhost: revert the import of stack " + p.Stack
	}
	return "qhost: remove stack " + p.Stack
}

// engineFailed is the answer to a container engine that cannot be asked.
func (s *removeService) engineFailed(stack, what string, err error) error {
	return control.NewError(control.CodeStackAction, printable(what+": "+s.secrets.apply(stack, err.Error()))+"; nothing was removed")
}

// names joins a list for a sentence.
func names(l []string) string { return printable(strings.Join(l, ", ")) }
