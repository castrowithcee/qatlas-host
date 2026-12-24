package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"

	"github.com/castrowithcee/qatlas-kit/configfile"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	stackLimitsFile    = "stack-limits.json"
	stackLimitsVersion = 1
	// maxHeldBytes bounds the stacks of one list of those held back, below control.MaxResponseBytes.
	maxHeldBytes = 800 << 10
)

type stackLimitsConfig struct {
	Version   int `json:"version"`
	MaxStacks int `json:"max_stacks"`
	MaxNew    int `json:"max_new"`
}

func validateStackLimits(c stackLimitsConfig) error {
	if err := formatnum.Check(stackLimitsFile, "version", c.Version, stackLimitsVersion); err != nil {
		return err
	}
	if min(c.MaxStacks, c.MaxNew) < 1 || max(c.MaxStacks, c.MaxNew) > engine.HighestLimit {
		return fmt.Errorf("a limit must be a whole number from 1 to %d", engine.HighestLimit)
	}
	return nil
}

func openStackLimits(stateDir string) (*configfile.Store[stackLimitsConfig], error) {
	path := filepath.Join(stateDir, stackLimitsFile)
	return configfile.NewStore(path, configfile.Codec[stackLimitsConfig]{
		Validate: validateStackLimits,
		Encode:   func(c stackLimitsConfig) ([]byte, error) { return json.MarshalIndent(c, "", "  ") },
		Decode: func(b []byte) (stackLimitsConfig, error) {
			if err := formatnum.CheckJSON(path, "version", b, stackLimitsVersion); err != nil {
				return stackLimitsConfig{}, err
			}
			return strictDecode[stackLimitsConfig](b)
		},
	})
}

// openLimits opens the store of the limits and refuses a file whose format number is not read.
func (s *sourceSet) openLimits() (err error) {
	if s.limits, err = openStackLimits(s.stateDir); err != nil {
		return err
	}
	if _, err := s.stackLimits(); formatnum.Is(err) {
		return err
	}
	s.engine.Admission = s.admission()
	return nil
}

// stackLimits returns the limits as they are set, the defaults when none were or the file cannot be read.
func (s *sourceSet) stackLimits() (engine.Limits, error) {
	c, _, err := s.limits.LoadVersioned()
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
		return engine.Limits{Stacks: engine.DefaultMaxStacks, New: engine.DefaultMaxNew}, err
	}
	return engine.Limits{Stacks: c.MaxStacks, New: c.MaxNew}, nil
}

// admission holds the engines of every source to the limits of the service.
func (s *sourceSet) admission() *engine.Admission {
	return &engine.Admission{
		Limits: func() engine.Limits {
			l, err := s.stackLimits()
			if err != nil {
				s.log.Error("the limits for stacks cannot be read; the defaults apply", "error", err)
			}
			return l
		},
		Engines: func() []*engine.Engine {
			var out []*engine.Engine
			for _, src := range s.sources() {
				out = append(out, src.eng)
			}
			return out
		},
	}
}

var errLimitsUnreadable = control.NewError(control.CodeInternal, "the stored limits for stacks cannot be read or written; see the service log")

func registerStackLimitCommands(r *control.Registry, s *sourceSet) error {
	for name, h := range map[string]control.Command{
		control.StackLimitsShowCommand: reading(s.handleLimitsShow),
		control.StackLimitsSetCommand:  changing(s.handleLimitsSet),
		control.HeldStacksCommand:      reading(s.handleHeld),
		control.AdmitStacksCommand:     changing(s.handleAdmit),
	} {
		if err := r.Register(name, h); err != nil {
			return err
		}
	}
	return nil
}

// limitsWith are the limits as set with the given ones in their place, checked.
func (s *sourceSet) limitsWith(maxStacks, maxNew *int) (engine.Limits, error) {
	l, err := s.stackLimits()
	if err != nil {
		s.log.Error("the limits for stacks cannot be read", "error", err)
		return l, errLimitsUnreadable
	}
	if maxStacks != nil {
		l.Stacks = *maxStacks
	}
	if maxNew != nil {
		l.New = *maxNew
	}
	if err := validateStackLimits(limitsConfig(l)); err != nil {
		return l, control.NewError(control.CodeInvalid, err.Error())
	}
	return l, nil
}

func limitsConfig(l engine.Limits) stackLimitsConfig {
	return stackLimitsConfig{Version: stackLimitsVersion, MaxStacks: l.Stacks, MaxNew: l.New}
}

func (s *sourceSet) handleLimitsShow(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.StackLimitsShowArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if a.Adding < 0 {
		return nil, control.NewError(control.CodeInvalid, "the number of further stacks must not be negative")
	}
	l, err := s.limitsWith(a.MaxStacks, a.MaxNew)
	if err != nil {
		return nil, err
	}
	res, err := s.limitsResult(ctx, l)
	if err != nil || a.Adding == 0 {
		return res, err
	}
	for _, name := range l.Reached(res.Known, a.Adding, a.Adding) {
		over := control.StackLimitOver{Limit: name, Max: l.Stacks, Count: res.Known + a.Adding}
		if name == engine.LimitNew {
			over.Max, over.Count = l.New, a.Adding
		}
		res.Over = append(res.Over, over)
	}
	return res, nil
}

func (s *sourceSet) handleLimitsSet(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.StackLimitsSetArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if a.MaxStacks == nil && a.MaxNew == nil {
		return nil, control.NewError(control.CodeInvalid, "name at least one limit")
	}
	s.limitsMu.Lock()
	defer s.limitsMu.Unlock()
	l, err := s.limitsWith(a.MaxStacks, a.MaxNew)
	if err != nil {
		return nil, err
	}
	// Read before the polls act on the new limits, so that it tells what they will do.
	res, err := s.limitsResult(ctx, l)
	if err != nil {
		return nil, err
	}
	if _, err := s.limits.Update(func(stackLimitsConfig) (stackLimitsConfig, error) { return limitsConfig(l), nil }); err != nil {
		s.log.Error("the limits for stacks cannot be written", "error", err)
		return nil, errLimitsUnreadable
	}
	s.log.Info("limits for stacks set", "max_stacks", l.Stacks, "max_new", l.New)
	s.changes.Bump()
	for _, src := range s.sources() {
		src.eng.Wake()
	}
	return res, nil
}

// limitsResult tells what the limits l lead to.
func (s *sourceSet) limitsResult(ctx context.Context, l engine.Limits) (control.StackLimitsResult, error) {
	res := control.StackLimitsResult{StackLimits: control.StackLimits{MaxStacks: l.Stacks, MaxNew: l.New},
		Defaults: control.StackLimits{MaxStacks: engine.DefaultMaxStacks, MaxNew: engine.DefaultMaxNew}, Highest: engine.HighestLimit}
	var lists []engine.HeldList
	for _, src := range s.sources() {
		snap, err := src.eng.Snapshot()
		if err != nil {
			return res, errors.New("the engine state cannot be read")
		}
		res.Known += snap.State.Known()
		list, err := src.eng.HeldStacks(ctx)
		if err != nil {
			return res, runsAnswer(err)
		}
		if list != nil {
			lists, res.Held = append(lists, *list), res.Held+list.Held.Count
		}
	}
	res.Starts, res.Left = l.Forecast(res.Known, lists)
	return res, nil
}

func heldInfo(h *engine.Held) *control.HeldInfo {
	if h == nil {
		return nil
	}
	return &control.HeldInfo{ID: h.ID, Since: h.Since, Count: h.Count, Names: mapAll(h.Names, printable), Limits: slices.Clone(h.Limits)}
}

func (s *sourceSet) handleHeld(ctx context.Context, raw json.RawMessage) (any, error) {
	if err := decodeArgs(raw, &struct{}{}); err != nil {
		return nil, err
	}
	res := control.HeldStacksResult{Sources: []control.HeldSource{}}
	size := 0
	for _, src := range s.sources() {
		list, err := src.eng.HeldStacks(ctx)
		if err != nil {
			return nil, runsAnswer(err)
		}
		if list == nil {
			continue
		}
		item := control.HeldSource{Source: src.conf.ID, Path: src.conf.Path, HeldInfo: *heldInfo(&list.Held), Stacks: []control.HeldStack{},
			Starts: list.Starts(), Digest: list.Digest}
		for _, st := range list.Stacks {
			h := control.HeldStack{Name: printable(st.Name), Folder: printable(st.Folder), Blocked: st.Blocked}
			raw, err := json.Marshal(h)
			if err != nil {
				return nil, err
			}
			if size += len(raw) + 1; size > maxHeldBytes {
				item.Truncated = true
				break
			}
			item.Stacks = append(item.Stacks, h)
		}
		res.Sources = append(res.Sources, item)
	}
	return res, nil
}

func (s *sourceSet) handleAdmit(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.AdmitStacksArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if (len(a.Stacks) == 0) == (a.Digest == "") {
		return nil, control.NewError(control.CodeInvalid, "name the stacks, or give the digest of the list to let all of them in")
	}
	srcs := s.sources()
	i := slices.IndexFunc(srcs, func(src *source) bool { return src.conf.ID == a.Source })
	if i < 0 {
		return nil, control.NewError(control.CodeNoSuchSource, "no source has this id")
	}
	got, err := srcs[i].eng.Admit(ctx, engine.Admit{Names: a.Stacks, Digest: a.Digest})
	switch {
	case errors.Is(err, engine.ErrNotHeld):
		return nil, control.NewError(control.CodeNotHeld, "a named stack is not held back; list the stacks held back again")
	case errors.Is(err, engine.ErrHeldChanged):
		return nil, control.NewError(control.CodeHeldChanged, "the stacks held back changed since they were listed; nothing was let in, list them again")
	case err != nil:
		return nil, runsAnswer(err)
	}
	return control.AdmitStacksResult{Source: a.Source, Admitted: len(got.Names), Starts: got.Starts, Left: got.Left}, nil
}

// tellHeld passes on that the source at dir began to hold stacks back.
func (s *sourceSet) tellHeld(dir string, h engine.Held) {
	if s.onHeld == nil {
		return
	}
	// The defaults apply while the file cannot be read, which admission logs.
	limits, _ := s.stackLimits()
	s.onHeld(dir, h, limits)
}

// withLimits adds the limits to the status of the engine.
func (s *sourceSet) withLimits(st control.EngineStatus) control.EngineStatus {
	if l, err := s.stackLimits(); err == nil {
		st.Limits = &control.StackLimits{MaxStacks: l.Stacks, MaxNew: l.New}
	}
	return st
}
