package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// The profile actions keep which profile is assigned to a layer, as one file per layer in profile.Dir, and next to it,
// for a profile taken from the profile source or received from a control station, the record of where it came from (profile.Origin). They write only that
// folder and change nothing else on the host: an assigned profile has no effect until something compares it with the
// host. The profile text comes in like the content of file.write, on standard input.
const (
	// ActionProfileAssign is "profile.assign <layer>" with the profile on standard input. It replaces the profile
	// the layer has, and the record of where that one came from goes with it.
	ActionProfileAssign = "profile.assign"
	// ActionProfileTake is "profile.take <layer> <file> <commit>" with the content of that file of the profile source
	// at that commit on standard input. It is profile.assign with the record of where the profile came from.
	ActionProfileTake = "profile.take"
	// ActionProfileReceive is "profile.receive <layer> <station>" with the profile a control station proposed on
	// standard input. It is profile.assign with the record of which station it came from.
	ActionProfileReceive = "profile.receive"
	// ActionProfileUnassign is "profile.unassign <layer>".
	ActionProfileUnassign = "profile.unassign"
)

// profilePreview stands in for the profile where the plan is only shown.
const profilePreview = "format: 1\n"

// ProfileHost names what the profile actions read and write. Tests point it at an invented host.
type ProfileHost struct {
	// Root is put in front of the folder path; empty is the real root.
	Root string
}

// DefaultProfileHost is the real host.
func DefaultProfileHost() ProfileHost { return ProfileHost{} }

// RegisterProfileActions adds the profile actions, reading the host through h.
func RegisterProfileActions(r *Registry, h ProfileHost) error {
	for _, d := range []Definition{
		{ID: ActionProfileAssign, WantsSecret: true, LooksWithoutSecret: true, PreviewSecret: []byte(profilePreview), Plan: h.planAssign, Inverse: h.inverseAssign, CutOff: cutOff(cutOffProfile)},
		{ID: ActionProfileTake, WantsSecret: true, LooksWithoutSecret: true, PreviewSecret: []byte(profilePreview), Plan: h.planTake, Inverse: h.inverseAssign, CutOff: cutOff(cutOffProfile)},
		{ID: ActionProfileReceive, WantsSecret: true, LooksWithoutSecret: true, PreviewSecret: []byte(profilePreview), Plan: h.planReceive, Inverse: h.inverseAssign, CutOff: cutOff(cutOffProfile)},
		{ID: ActionProfileUnassign, Plan: h.planUnassign, Inverse: h.inverseUnassign},
	} {
		if err := r.Register(d); err != nil {
			return err
		}
	}
	return nil
}

func (h ProfileHost) dir() string { return h.Root + profile.Dir }

func (h ProfileHost) layer(args []string, action string) (profile.Layer, string, error) {
	if len(args) != 1 {
		return "", "", Argf("%s needs one layer", action)
	}
	l, err := profile.ParseLayer(args[0])
	if err != nil {
		return "", "", Argf("%v", err)
	}
	return l, filepath.Join(h.dir(), l.File()), nil
}

// profileState is the journaled state: the file before the change, whether the change made the folder, and the record
// of origin before the change, as Origin when the change writes it and as OriginRemoved when it removes it.
type profileState struct {
	Layer         string       `json:"layer"`
	FolderCreated bool         `json:"folder_created,omitempty"`
	File          fileState    `json:"file"`
	Origin        *fileState   `json:"origin,omitempty"`
	OriginRemoved *removeState `json:"origin_removed,omitempty"`
}

func (h ProfileHost) planAssign(args []string, content []byte) (Plan, error) {
	l, path, err := h.layer(args, ActionProfileAssign)
	if err != nil {
		return Plan{}, err
	}
	if err := profile.Validate(l, content); err != nil {
		return Plan{}, Argf("%v", err)
	}
	w := profileWrite{h: h, path: path, originPath: h.originPath(l), content: content, st: &profileState{Layer: string(l)}}
	return w.plan(fmt.Sprintf("Assign the profile on standard input to the layer %s: write it to %s, which replaces the profile the layer has. "+
		"If that one came from the profile source, the record of it is removed. Nothing else on the host changes; the profile has no effect until "+
		"it is compared with the host. Undo writes everything back as it was.", l, path)), nil
}

func (h ProfileHost) planTake(args []string, content []byte) (Plan, error) {
	if len(args) != 3 {
		return Plan{}, Argf("%s needs a layer, a file of the profile source and a commit", ActionProfileTake)
	}
	l, path, err := h.layer(args[:1], ActionProfileTake)
	if err != nil {
		return Plan{}, err
	}
	o := profile.Origin{Path: args[1], Commit: args[2]}
	if err := o.Validate(); err != nil {
		return Plan{}, Argf("%v", err)
	}
	if err := profile.Validate(l, content); err != nil {
		return Plan{}, Argf("%v", err)
	}
	w := profileWrite{h: h, path: path, originPath: h.originPath(l), content: content, origin: o.Encode(), st: &profileState{Layer: string(l)}}
	return w.plan(fmt.Sprintf("Take the profile %s of the profile source at commit %s for the layer %s: write it to %s, which replaces the profile "+
		"the layer has, and record the file and the commit in %s. Nothing else on the host changes; the profile has no effect until it is compared "+
		"with the host. Undo writes both files back as they were.", o.Path, o.Commit, l, path, w.originPath)), nil
}

func (h ProfileHost) planReceive(args []string, content []byte) (Plan, error) {
	if len(args) != 2 {
		return Plan{}, Argf("%s needs a layer and a control station", ActionProfileReceive)
	}
	l, path, err := h.layer(args[:1], ActionProfileReceive)
	if err != nil {
		return Plan{}, err
	}
	o := profile.Origin{Station: args[1]}
	if o.Station == "" {
		return Plan{}, Argf("%s needs a control station", ActionProfileReceive)
	}
	if err := o.Validate(); err != nil {
		return Plan{}, Argf("%v", err)
	}
	if err := profile.Validate(l, content); err != nil {
		return Plan{}, Argf("%v", err)
	}
	w := profileWrite{h: h, path: path, originPath: h.originPath(l), content: content, origin: o.Encode(), st: &profileState{Layer: string(l)}}
	return w.plan(fmt.Sprintf("Assign the profile that the control station %s proposed to the layer %s: write it to %s, which replaces the profile "+
		"the layer has, and record the station in %s. Nothing else on the host changes; the profile has no effect until it is compared "+
		"with the host. Undo writes both files back as they were.", o.Station, l, path, w.originPath)), nil
}

func (h ProfileHost) originPath(l profile.Layer) string {
	return filepath.Join(h.dir(), l.OriginFile())
}

// checkOrigin refuses a record of origin this version does not read, so that it is never overwritten or removed.
func (h ProfileHost) checkOrigin(l profile.Layer) error {
	if _, _, err := profile.ReadOrigin(h.dir(), l); err != nil {
		return Refusef("%v", err)
	}
	return nil
}

// captureOriginRemoval records the record of origin at path for its removal; nil means there is none.
func (h ProfileHost) captureOriginRemoval(l profile.Layer) (*removeState, error) {
	if _, err := os.Lstat(h.originPath(l)); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err := h.checkOrigin(l); err != nil {
		return nil, err
	}
	st, err := captureRemove(h.originPath(l), false)
	return &st, err
}

// profileWrite is one write of a profile to its layer. With origin the record of origin is written with it, without
// it a record that is there is removed.
type profileWrite struct {
	h                ProfileHost
	path, originPath string
	content, origin  []byte
	st               *profileState
}

func (w profileWrite) plan(sentence string) Plan {
	mkdir := Command{Argv: []string{stepFolderCreate, w.h.dir()}, Builtin: true}
	write := func(path string, content []byte, label string) Command {
		in, _ := json.Marshal(writeInput{Content: content})
		return Command{Argv: []string{stepFileWrite, path}, Builtin: true, Secret: in, SecretLabel: label}
	}
	cmds := []Command{{Argv: []string{stepFileRemove, w.originPath}, Builtin: true}, write(w.path, w.content, contentLabel)}
	if w.origin != nil {
		cmds = []Command{write(w.path, w.content, contentLabel), write(w.originPath, w.origin, "<record of origin>")}
	}
	return Plan{
		Sentence:     sentence,
		Commands:     append([]Command{mkdir}, cmds...),
		PartialSteps: true,
		Capture:      w.capture,
		Resolve: func(context.Context) ([]Command, error) {
			run := cmds
			if w.origin == nil && w.st.OriginRemoved == nil {
				run = cmds[1:]
			}
			if w.st.FolderCreated {
				run = append([]Command{mkdir}, run...)
			}
			return run, nil
		},
		Seal:  func(context.Context) (json.RawMessage, error) { return w.seal() },
		Check: func(context.Context) error { return w.check() },
	}
}

func (w profileWrite) capture(ctx context.Context) (json.RawMessage, error) {
	if _, err := os.Stat(w.h.Root + reasonsDir); err != nil {
		return nil, Refusef("%s does not exist; qhost does not create it", reasonsDir)
	}
	if fi, err := os.Lstat(w.h.dir()); err == nil && !fi.IsDir() {
		return nil, Refusef("%s is not a plain folder; qhost leaves it as it is", profile.Dir)
	} else if errors.Is(err, os.ErrNotExist) {
		w.st.FolderCreated = true
	} else if err != nil {
		return nil, err
	}
	var err error
	if w.st.File, err = captureFileOrMissingFolder(w.path); err != nil {
		return nil, err
	}
	w.st.File.writes(ctx, w.content)
	l := profile.Layer(w.st.Layer)
	if w.origin == nil {
		if w.st.OriginRemoved, err = w.h.captureOriginRemoval(l); err != nil {
			return nil, err
		}
		return json.Marshal(w.st)
	}
	if err := w.h.checkOrigin(l); err != nil {
		return nil, err
	}
	origin, err := captureFileOrMissingFolder(w.originPath)
	if err != nil {
		return nil, err
	}
	origin.writes(ctx, w.origin)
	w.st.Origin = &origin
	return json.Marshal(w.st)
}

func (w profileWrite) seal() (json.RawMessage, error) {
	after, err := resultOf(w.path)
	if err != nil {
		return nil, err
	}
	w.st.File.After = &after
	if w.st.Origin != nil {
		after, err := resultOf(w.originPath)
		if err != nil {
			return nil, err
		}
		w.st.Origin.After = &after
	}
	return json.Marshal(w.st)
}

func (w profileWrite) check() error {
	if got, err := os.ReadFile(w.path); err != nil || string(got) != string(w.content) {
		return fmt.Errorf("%s does not hold the profile after the change", w.path)
	}
	got, err := os.ReadFile(w.originPath)
	if w.origin == nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%s still exists after the change", w.originPath)
	}
	if string(got) != string(w.origin) {
		return fmt.Errorf("%s does not hold the record of origin after the change", w.originPath)
	}
	return nil
}

// cutOffProfile completes the files of an assignment that did not finish. A removed record of origin and the folder need
// nothing: putting the one back and removing the other pass over what is done already.
func cutOffProfile(_ context.Context, st *profileState) error {
	if err := st.File.settleOnly(nil); err != nil || st.Origin == nil {
		return err
	}
	return st.Origin.settleOnly(nil)
}

// inverseAssign writes the recorded files back, or removes them and the folder the change made, only while they are
// unchanged since.
func (h ProfileHost) inverseAssign(prev json.RawMessage) (Plan, error) {
	var st profileState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	l, path, err := h.layer([]string{st.Layer}, ActionProfileAssign)
	if err != nil {
		return Plan{}, fmt.Errorf("the recorded layer is not usable: %w", err)
	}
	p := Plan{Sentence: fmt.Sprintf("Take the change back: write %s as it was before, and with it the record of where it came from, "+
		"if nobody changed them since.", path)}
	restore := func(f fileState, path string) error {
		if err := checkFileState(f); err != nil || f.Path != path {
			return errors.New("the recorded state of the profile file is not usable")
		}
		in, err := json.Marshal(f)
		p.Commands = append(p.Commands, Command{Argv: []string{stepFileRestore, path}, Builtin: true, Secret: in, SecretLabel: previousContentLabel})
		return err
	}
	if err := restore(st.File, path); err != nil {
		return Plan{}, err
	}
	if st.Origin != nil {
		if err := restore(*st.Origin, h.originPath(l)); err != nil {
			return Plan{}, err
		}
	}
	if st.OriginRemoved != nil {
		if err := putBackFile(&p, *st.OriginRemoved, h.originPath(l)); err != nil {
			return Plan{}, err
		}
	}
	if st.FolderCreated {
		p.Commands = append(p.Commands, Command{Argv: []string{stepFolderRemove, h.dir()}, Builtin: true})
	}
	return p, nil
}

// putBackFile adds the steps that put the removed file at path back.
func putBackFile(p *Plan, st removeState, path string) error {
	if st.Path != path {
		return errors.New("the recorded state of the profile file is not usable")
	}
	prev, err := json.Marshal(st)
	if err != nil {
		return err
	}
	back, err := inverseRemove(prev)
	if err != nil {
		return err
	}
	p.Commands, p.Redact = append(p.Commands, back.Commands...), append(p.Redact, back.Redact...)
	return nil
}

// unassignState is the journaled state of profile.unassign: the profile and, if it had one, its record of origin.
type unassignState struct {
	Layer   string       `json:"layer"`
	Profile removeState  `json:"profile"`
	Origin  *removeState `json:"origin,omitempty"`
}

// planUnassign removes the files of the layer the way file.remove does, so that its journal keeps them for the undo.
func (h ProfileHost) planUnassign(args []string, _ []byte) (Plan, error) {
	l, path, err := h.layer(args, ActionProfileUnassign)
	if err != nil {
		return Plan{}, err
	}
	plan, err := planRemove(FileArgs(path), nil)
	if err != nil {
		return Plan{}, err
	}
	plan.Sentence = fmt.Sprintf("Remove the profile of the layer %s: delete %s and, if it came from the profile source, the record of it. "+
		"Nothing else on the host changes. The journal keeps the files, so that undo can put them back.", l, path)
	cmds := append(plan.Commands, Command{Argv: []string{stepFileRemove, h.originPath(l)}, Builtin: true})
	plan.Commands = cmds
	st := unassignState{Layer: string(l)}
	plan.Capture = func(context.Context) (json.RawMessage, error) {
		var err error
		if st.Profile, err = captureRemove(path, false); err != nil {
			return nil, err
		}
		if st.Origin, err = h.captureOriginRemoval(l); err != nil {
			return nil, err
		}
		return json.Marshal(st)
	}
	plan.Resolve = func(context.Context) ([]Command, error) {
		if st.Origin == nil {
			return cmds[:1], nil
		}
		return cmds, nil
	}
	gone := plan.Check
	plan.Check = func(ctx context.Context) error {
		if _, err := os.Lstat(h.originPath(l)); !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%s still exists after the removal", h.originPath(l))
		}
		return gone(ctx)
	}
	return plan, nil
}

func (h ProfileHost) inverseUnassign(prev json.RawMessage) (Plan, error) {
	var st unassignState
	if err := decodeState(prev, &st); err != nil {
		// An entry of an earlier version holds the state of the removed profile alone.
		return inverseRemove(prev)
	}
	l, path, err := h.layer([]string{st.Layer}, ActionProfileUnassign)
	if err != nil {
		return Plan{}, fmt.Errorf("the recorded layer is not usable: %w", err)
	}
	p := Plan{Sentence: fmt.Sprintf("Put the profile of the layer %s back as it was before the removal, and with it the record of where it "+
		"came from, if %s is still free.", l, path)}
	if err := putBackFile(&p, st.Profile, path); err != nil {
		return Plan{}, err
	}
	if st.Origin != nil {
		if err := putBackFile(&p, *st.Origin, h.originPath(l)); err != nil {
			return Plan{}, err
		}
	}
	return p, nil
}
