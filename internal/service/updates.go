package service

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/changelog"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/credentials"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/registry"
	"github.com/castrowithcee/qatlas-host/internal/registrylogin"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/updates"
)

// registryCredentialFrom returns the lookup that decides which credential a registry host gets: none stored
// or no valid name means anonymous; an unreadable or malformed credential is an error.
func registryCredentialFrom(store *credentials.Store) func(string) (registry.Credential, error) {
	return func(host string) (registry.Credential, error) {
		name, ok := registrylogin.Name(host)
		if !ok {
			return registry.Credential{}, nil
		}
		value, err := store.Value(name)
		if errors.Is(err, credentials.ErrNotFound) {
			return registry.Credential{}, nil
		}
		if err != nil {
			return registry.Credential{}, err
		}
		return registrylogin.Parse(value)
	}
}

type updatesService struct {
	repo      *repoService
	eng       *sourceSet
	detector  *updates.Detector
	changelog *changelogSource
	// grants lets the holder of an update.check grant skip the waits; nil until the service has wired it.
	grants *grantService
}

func registerUpdateCommands(r *control.Registry, repo *repoService, eng *sourceSet, store *credentials.Store, opts registry.Options, clog changelog.Options) (*updatesService, error) {
	cs := newChangelogSource(store, opts, clog, filepath.Join(repo.stateDir, changelogCacheDir))
	cs.clean()
	s := &updatesService{repo: repo, eng: eng, detector: &updates.Detector{Credential: registryCredentialFrom(store), Options: opts}, changelog: cs}
	// A refresh and the release notes ask a registry or GitHub, but change nothing of a stack: they are reads,
	// and a caller without root waits between two fresh queries (see skipsWait). The record of a refresh is
	// serialized by the engine state lock, not by the class.
	for name, h := range map[string]control.Command{
		control.UpdatesListCommand: inStack(reading(s.handleList), stackField), control.UpdateRunCommand: inStack(changing(s.handleRun), stackList),
		control.ChangelogShowCommand:  inStack(reading(s.handleChangelog), stackField),
		control.UpdatesSuggestCommand: inStack(reading(s.handleSuggest), stackField),
		control.ReturnCheckCommand:    inStack(reading(s.handleReturnCheck), stackField),
		control.ReturnRunCommand:      inStack(changing(noticed(s.eng, control.ObserveActionRollback, s.handleReturn)), stackField),
	} {
		if err := r.Register(name, h); err != nil {
			return nil, err
		}
	}
	if err := registerPromoteCommands(r, s); err != nil {
		return nil, err
	}
	return s, nil
}

// loadStacks reads the working copies, keeps the stacks that own their name and narrows them to the named
// stack; an empty name keeps all of them. Like the stack list it takes no lock: it reads the working copies as
// they are.
func (s *updatesService) loadStacks(name string) ([]stacks.Stack, error) {
	owned, _, err := s.eng.ownedStacks()
	if err != nil {
		return nil, err
	}
	list := make([]stacks.Stack, 0, len(owned))
	for _, ref := range owned {
		list = append(list, ref.st)
	}
	if name != "" {
		i := slices.IndexFunc(list, func(st stacks.Stack) bool { return st.Name == name })
		switch {
		case i < 0:
			return nil, runsAnswer(engine.ErrUnknownStack)
		case list[i].Err != nil:
			return nil, runsAnswer(engine.ErrUnreadable)
		case list[i].EnvErr != nil:
			return nil, runsAnswer(engine.ErrNotUpdatable)
		}
		list = list[i : i+1]
	}
	return list, nil
}

func (s *updatesService) handleChangelog(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.ChangelogArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if a.Stack == "" {
		return nil, control.NewError(control.CodeBadRequest, "a stack name is required")
	}
	if a.Variable != "" && a.Version == "" {
		return nil, control.NewError(control.CodeInvalid, "a variable needs a version")
	}
	if a.Major && a.Version != "" {
		return nil, control.NewError(control.CodeInvalid, "major does not combine with a version")
	}
	list, err := s.loadStacks(a.Stack)
	if err != nil {
		return nil, err
	}
	var img stacks.ImageVar
	if a.Version != "" {
		if img, err = targetVariable(list[0], a.Variable); err != nil {
			return nil, err
		}
	}
	snap, err := s.eng.Snapshot()
	if err != nil {
		return nil, errors.New("the engine state cannot be read")
	}
	res := control.ChangelogResult{Stack: printable(list[0].Name), Items: []control.ChangelogInfo{}}
	check := snap.State.Stacks[list[0].Name].Updates
	if check != nil {
		res.Checked = check.Checked
	}
	cctx, cancel := context.WithTimeout(ctx, control.ChangelogTimeout)
	defer cancel()
	budget := &changelogBudget{left: maxChangelogBytes}
	skip := s.skipsWait(ctx, control.ChangelogShowCommand, raw)
	switch {
	case a.Version != "":
		res.Items = []control.ChangelogInfo{s.changelog.forTarget(cctx, list[0], img, a.Version, budget, skip)}
	case check != nil:
		res.Items = s.changelog.forStackKinds(cctx, list[0], *check, a.Major, budget, skip)
	}
	return res, nil
}

// targetVariable returns the image version variable a chosen version applies to: the one named, or the
// stack's only one.
func targetVariable(st stacks.Stack, variable string) (stacks.ImageVar, error) {
	var vars []stacks.ImageVar
	var names []string
	for _, img := range st.Images {
		if !slices.ContainsFunc(vars, func(v stacks.ImageVar) bool { return v.Var == img.Var }) {
			vars = append(vars, img)
			names = append(names, printable(img.Var))
		}
	}
	switch {
	case variable != "":
		if i := slices.IndexFunc(vars, func(v stacks.ImageVar) bool { return v.Var == variable }); i >= 0 {
			return vars[i], nil
		}
		return stacks.ImageVar{}, control.NewError(control.CodeInvalid, "the stack has no image version variable "+
			printable(variable)+"; its variables are "+strings.Join(names, ", "))
	case len(vars) == 0:
		return stacks.ImageVar{}, control.NewError(control.CodeInvalid, "the stack has no image version variable")
	case len(vars) > 1:
		return stacks.ImageVar{}, control.NewError(control.CodeInvalid, "the stack has several image version variables; name one with --var: "+
			strings.Join(names, ", "))
	}
	return vars[0], nil
}

func (s *updatesService) handleList(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.UpdatesArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	list, err := s.loadStacks(a.Stack)
	if err != nil {
		return nil, err
	}

	skip := (a.Refresh || a.Changelog) && s.skipsWait(ctx, control.UpdatesListCommand, raw)
	var fresh map[string]engine.UpdateCheck
	var held map[string]bool
	if a.Refresh {
		if fresh, held, err = s.refresh(ctx, list, skip); err != nil {
			return nil, err
		}
	}
	snap, err := s.eng.Snapshot()
	if err != nil {
		return nil, errors.New("the engine state cannot be read")
	}

	// Everything below comes from the working copy and the state and may reach a terminal.
	res := control.UpdatesResult{Stacks: make([]control.StackUpdates, 0, len(list))}
	var budget *changelogBudget
	cctx := ctx
	if a.Changelog {
		var cancel context.CancelFunc
		cctx, cancel = context.WithTimeout(ctx, control.ChangelogTimeout)
		defer cancel()
		budget = &changelogBudget{left: maxChangelogBytes}
	}
	for _, st := range list {
		info := control.StackUpdates{Name: printable(st.Name), Update: st.UpdateMode(), Items: []control.UpdateInfo{}, Cached: held[st.Name]}
		if st.Err != nil {
			info.Error = printable(st.Err.Error())
		}
		info.Window = windowInfo(snap.State.Stacks[st.Name].Window)
		check, ok := fresh[st.Name]
		if !ok && snap.State.Stacks[st.Name].Updates != nil {
			check, ok = *snap.State.Stacks[st.Name].Updates, true
		}
		if ok {
			info.Checked = check.Checked
			if a.Changelog {
				info.Changelogs = s.changelog.forStackKinds(cctx, st, check, a.Major, budget, skip)
			}
			info.Items = append(info.Items, updateInfos(check.Items, st.Rules)...)
		}
		res.Stacks = append(res.Stacks, info)
	}
	return res, nil
}

// refresh asks the registries for the stacks that may be asked now and records the answers. A caller without
// root is held back per stack for registryWait since the last query; held names those stacks.
func (s *updatesService) refresh(ctx context.Context, list []stacks.Stack, skip bool) (fresh map[string]engine.UpdateCheck, held map[string]bool, err error) {
	held = map[string]bool{}
	ask := make([]stacks.Stack, 0, len(list))
	for _, st := range list {
		if s.changelog.waits.take(waitKey("registry", st.Name), registryWait, skip) {
			ask = append(ask, st)
		} else {
			held[st.Name] = true
		}
	}
	rctx, cancel := context.WithTimeout(ctx, control.UpdatesRefreshTimeout)
	defer cancel()
	if fresh, err = s.detector.Check(rctx, ask); err != nil {
		return nil, nil, control.NewError(control.CodeBusy, "the update check did not finish in time")
	}
	for name, check := range fresh {
		if err := s.eng.RecordUpdates(name, check); err != nil {
			return nil, nil, errors.New("the engine state cannot be written")
		}
	}
	return fresh, held, nil
}

// updateInfos is the stored items as the channel shows them.
func updateInfos(items []engine.UpdateItem, rules *stacks.Rules) []control.UpdateInfo {
	var out []control.UpdateInfo
	for _, it := range items {
		var group string
		if rules != nil {
			group, _ = rules.Update.GroupOf(it.Variable)
		}
		out = append(out, control.UpdateInfo{Group: printable(group),
			Variable: printable(it.Variable), Image: printable(it.Image), Current: printable(it.Current),
			Selected: printable(it.Selected), Next: printable(it.Next), MajorAvailable: printable(it.MajorAvailable),
			Status: printable(it.Status), Error: printable(it.Error), Origin: printable(it.Origin),
		})
	}
	return out
}

// planUpdates checks and plans every stack before the first one changes. A stack that is refused gets its
// reason in refused; with exactly one stack the refusal is the error of the call instead.
func (s *updatesService) planUpdates(ctx context.Context, a control.UpdateRunArgs) (plans [][]engine.VersionStep, refused []string, err error) {
	plans = make([][]engine.VersionStep, len(a.Stacks))
	refused = make([]string, len(a.Stacks))
	pctx, cancel := context.WithTimeout(ctx, control.UpdatesRefreshTimeout)
	defer cancel()
	for i, name := range a.Stacks {
		st, err := s.eng.CheckUpdate(pctx, name)
		if err == nil {
			plans[i], err = s.detector.Plan(pctx, st, a.Version, a.Variable, nil)
		}
		if err == nil {
			continue
		}
		answer := updateAnswer(pctx, err)
		var ce *control.Error
		if len(a.Stacks) == 1 || !errors.As(answer, &ce) {
			return nil, nil, forStack(name, answer)
		}
		plans[i], refused[i] = nil, printable(ce.Message)
	}
	return plans, refused, nil
}

func (s *updatesService) handleRun(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.UpdateRunArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if len(a.Stacks) == 0 || len(a.Stacks) > control.MaxUpdateStacks {
		return nil, control.NewError(control.CodeInvalid, "name at least one stack")
	}
	if a.Variable != "" && a.Version == "" {
		return nil, control.NewError(control.CodeInvalid, "a variable needs a version")
	}
	if a.Version != "" && len(a.Stacks) != 1 {
		return nil, control.NewError(control.CodeInvalid, "a version can only be given for exactly one stack")
	}
	for i, name := range a.Stacks {
		if slices.Contains(a.Stacks[:i], name) {
			return nil, control.NewError(control.CodeInvalid, "a stack is named more than once")
		}
	}

	plans, refused, err := s.planUpdates(ctx, a)
	if err != nil {
		return nil, err
	}

	res := control.UpdateRunResult{Stacks: make([]control.StackUpdateRun, 0, len(a.Stacks))}
	var done []string
	for i, name := range a.Stacks {
		item := control.StackUpdateRun{Name: printable(name), Steps: []control.UpdateStepInfo{}}
		item.Error = refused[i]
		if len(plans[i]) > 0 {
			steps, err := s.eng.Update(ctx, name, plans[i])
			if err != nil {
				var ce *control.Error
				if !errors.As(updateAnswer(ctx, err), &ce) {
					ce = control.NewError(control.CodeInternal, "the update could not be started")
				}
				item.Error = ce.Message
			} else {
				done = append(done, name)
			}
			for _, st := range steps {
				item.Steps = append(item.Steps, control.UpdateStepInfo{
					Variable: printable(st.Names()), From: printable(st.From), To: printable(st.To), Run: printable(st.Run),
					Commit: printable(st.Commit), Result: printable(st.Result), Error: printable(st.Error),
				})
			}
		}
		res.Stacks = append(res.Stacks, item)
	}
	s.recheck(ctx, done)
	return res, nil
}

func returnArgs(raw json.RawMessage) (control.ReturnArgs, engine.ReturnData, error) {
	var a control.ReturnArgs
	if err := decodeArgs(raw, &a); err != nil {
		return a, "", err
	}
	if a.Stack == "" || a.Run == "" {
		return a, "", control.NewError(control.CodeInvalid, "a stack and a run are required")
	}
	switch a.Data {
	case control.ReturnRestoreData:
		return a, engine.DataRestore, nil
	case control.ReturnKeepData:
		return a, engine.DataKeep, nil
	}
	return a, "", control.NewError(control.CodeInvalid, "the data choice must be restore or keep")
}

func returnCheckResult(a control.ReturnArgs, plan engine.ReturnPlan) control.ReturnCheckResult {
	res := control.ReturnCheckResult{Stack: printable(a.Stack), Run: printable(plan.Run), Data: string(plan.Data),
		Backup: printable(plan.Backup), Head: printable(plan.Head), Steps: make([]control.ReturnStepInfo, 0, len(plan.Steps))}
	for _, st := range plan.Steps {
		res.Steps = append(res.Steps, control.ReturnStepInfo{Variable: printable(st.Variable), From: printable(st.From), To: printable(st.To)})
	}
	return res
}

func (s *updatesService) handleReturnCheck(ctx context.Context, raw json.RawMessage) (any, error) {
	a, data, err := returnArgs(raw)
	if err != nil {
		return nil, err
	}
	plan, err := s.eng.CheckReturn(ctx, a.Stack, a.Run, data)
	if err != nil {
		return nil, returnAnswer(err)
	}
	return returnCheckResult(a, plan), nil
}

func (s *updatesService) handleReturn(ctx context.Context, raw json.RawMessage) (any, error) {
	a, data, err := returnArgs(raw)
	if err != nil {
		return nil, err
	}
	res, err := s.eng.Return(ctx, a.Stack, a.Run, data)
	if err != nil {
		return nil, returnAnswer(err)
	}
	if res.Result == engine.ResultSucceeded {
		s.recheck(ctx, []string{a.Stack})
	}
	return control.ReturnRunResult{ReturnCheckResult: returnCheckResult(a, res.ReturnPlan), ReturnRun: printable(res.RunID),
		Commit: printable(res.Commit), Result: printable(res.Result), Error: printable(res.Error)}, nil
}

// returnAnswer maps the refusals of a return to fixed answers: those of an update, and its own.
func returnAnswer(err error) error {
	switch {
	case errors.Is(err, engine.ErrBackupMissing):
		return control.NewError(control.CodeNoSuchBackup, "the backup of that update is missing; return with --keep-data instead")
	case errors.Is(err, engine.ErrNoCurrentBackup):
		return control.NewError(control.CodeNoBackupRules, "the stack has no backup rules, so its current data cannot be saved before the restore; return with --keep-data instead")
	case errors.Is(err, engine.ErrNotReturnable):
		return control.NewError(control.CodeNotUpdatable, "the run is not a successful update of the stack's versions")
	case errors.Is(err, engine.ErrNothingToReturn):
		return control.NewError(control.CodeNotUpdatable, "the stack already has the versions from before that update")
	case errors.Is(err, engine.ErrReturnData):
		return control.NewError(control.CodeInvalid, "the data choice must be restore or keep")
	}
	return updateAnswer(context.Background(), err)
}

// recheck replaces the stored detection of the updated stacks, so it shows their new versions. A failure
// leaves the old detection; the next check replaces it.
func (s *updatesService) recheck(ctx context.Context, names []string) {
	if len(names) == 0 {
		return
	}
	list, err := s.loadStacks("")
	if err != nil {
		return
	}
	list = slices.DeleteFunc(list, func(st stacks.Stack) bool { return !slices.Contains(names, st.Name) })
	ctx, cancel := context.WithTimeout(ctx, control.UpdatesRefreshTimeout)
	defer cancel()
	fresh, err := s.detector.Check(ctx, list)
	if err != nil {
		return
	}
	for name, check := range fresh {
		_ = s.eng.RecordUpdates(name, check)
	}
}

// updateAnswer maps the refusals of an update to fixed answers; the texts of the engine's and the planner's
// errors are fixed apart from variable names, which pass printable.
func updateAnswer(ctx context.Context, err error) error {
	var pe *updates.PlanError
	switch {
	case errors.As(err, &pe):
		code := control.CodeNotUpdatable
		switch pe.Kind {
		case updates.PlanVersion:
			code = control.CodeBadVersion
		case updates.PlanRegistry:
			code = control.CodeRegistry
		}
		return control.NewError(code, printable(pe.Error()))
	case errors.Is(err, engine.ErrNotDeployed), errors.Is(err, engine.ErrUndeployed), errors.Is(err, engine.ErrStalePlan):
		return control.NewError(control.CodeNotUpdatable, err.Error())
	case ctx.Err() != nil:
		return control.NewError(control.CodeBusy, "the update check did not finish in time")
	}
	return runsAnswer(err)
}

// forStack names the stack in an answer; other errors stay as they are.
func forStack(name string, err error) error {
	var ce *control.Error
	if !errors.As(err, &ce) {
		return err
	}
	return control.NewError(ce.Code, printable(name)+": "+ce.Message)
}

// hintDetector is the detector of the window and interval runs: besides the versions it looks for patches and
// for newer images under floating tags, which it compares with the fingerprints the state holds at its start.
func (s *updatesService) hintDetector() *updates.Detector {
	d := s.detector.WithPatches()
	if snap, err := s.eng.Snapshot(); err == nil {
		d.Running = func(stack string) []engine.ImageFingerprint { return snap.State.Stacks[stack].Images }
	}
	return d
}
