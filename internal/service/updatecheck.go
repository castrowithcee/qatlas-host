package service

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/updates"
)

// planShare is how many stacks one control.UpdatesRefreshTimeout has to do for when an update plans many: the
// registries are asked one after another, and a client waits far longer for an update than for a refresh.
const planShare = 200

// storeChecks keeps the results of a registry check, all of them with one write of the engine state.
func (s *updatesService) storeChecks(checks map[string]engine.UpdateCheck, log *slog.Logger, label string) {
	if len(checks) == 0 {
		return
	}
	err := s.eng.Together(func() {
		for _, name := range slices.Sorted(maps.Keys(checks)) {
			if err := s.eng.RecordUpdates(name, checks[name]); err != nil {
				log.Warn(label+": the registry check cannot be stored", "stack", name, "error", err)
			}
		}
	})
	if err != nil {
		log.Warn(label+": the registry checks cannot be stored", "error", err)
	}
}

// refresh asks the registries for the stacks that may be asked now and records the answers. A caller without
// root is held back per stack for registryWait since the last query; held names those stacks. A stack the time did not
// reach comes back as failed with the timeout text and keeps its stored check.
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
	fresh, _, cerr := s.detector.CheckHinted(rctx, ask)
	if cerr != nil && len(fresh) == 0 {
		return nil, nil, control.NewError(control.CodeBusy, "the update check did not finish in time")
	}
	var refused error
	err = s.eng.Together(func() {
		for name, check := range fresh {
			refused = errors.Join(refused, s.eng.RecordUpdates(name, check))
		}
	})
	if errors.Join(err, refused) != nil {
		return nil, nil, errors.New("the engine state cannot be written")
	}
	if cerr != nil {
		late := updates.Unchecked(ask, fresh, time.Now())
		for name := range late {
			s.changelog.waits.drop(waitKey("registry", name))
		}
		maps.Copy(fresh, late)
	}
	return fresh, held, nil
}

// planUpdates checks and plans every stack before the first one changes. A stack that is refused gets its
// reason in refused; with exactly one stack the refusal is the error of the call instead.
func (s *updatesService) planUpdates(ctx context.Context, a control.UpdateRunArgs) (plans [][]engine.VersionStep, refused []string, err error) {
	plans = make([][]engine.VersionStep, len(a.Stacks))
	refused = make([]string, len(a.Stacks))
	pctx, cancel := context.WithTimeout(ctx, control.UpdatesRefreshTimeout*time.Duration(1+len(a.Stacks)/planShare))
	defer cancel()
	plan := s.detector.Planner()
	for i, base := range s.eng.CheckUpdates(pctx, a.Stacks) {
		err := base.Err
		if err == nil {
			plans[i], err = plan(pctx, base.Stack, a.Version, a.Variable, nil)
		}
		if err == nil {
			continue
		}
		answer := updateAnswer(pctx, err)
		var ce *control.Error
		if len(a.Stacks) == 1 || !errors.As(answer, &ce) {
			return nil, nil, forStack(a.Stacks[i], answer)
		}
		plans[i], refused[i] = nil, printable(ce.Message)
	}
	return plans, refused, nil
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
	// What the time did not reach stays as it was.
	fresh, _, _ := s.detector.CheckHinted(ctx, list)
	s.storeChecks(fresh, slog.New(slog.DiscardHandler), "")
}
