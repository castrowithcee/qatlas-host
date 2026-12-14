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

// The profile actions keep which profile is assigned to a layer, as one file per layer in profile.Dir. They write
// only that folder and change nothing else on the host: an assigned profile has no effect until something compares
// it with the host. The profile text comes in like the content of file.write, on standard input.
const (
	// ActionProfileAssign is "profile.assign <layer>" with the profile on standard input. It replaces the profile
	// the layer has.
	ActionProfileAssign = "profile.assign"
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
	err := r.Register(Definition{ID: ActionProfileAssign, WantsSecret: true, PreviewSecret: []byte(profilePreview),
		Plan: h.planAssign, Inverse: h.inverseAssign})
	if err != nil {
		return err
	}
	return r.Register(Definition{ID: ActionProfileUnassign, Plan: h.planUnassign, Inverse: inverseRemove})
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

// profileState is the journaled state: the file before the change, and whether the change made the folder.
type profileState struct {
	Layer         string    `json:"layer"`
	FolderCreated bool      `json:"folder_created,omitempty"`
	File          fileState `json:"file"`
}

func (h ProfileHost) planAssign(args []string, content []byte) (Plan, error) {
	l, path, err := h.layer(args, ActionProfileAssign)
	if err != nil {
		return Plan{}, err
	}
	if err := profile.Validate(l, content); err != nil {
		return Plan{}, Argf("%v", err)
	}
	st := &profileState{Layer: string(l)}
	write, _ := json.Marshal(writeInput{Content: content})
	mkdir := Command{Argv: []string{stepFolderCreate, h.dir()}, Builtin: true}
	put := Command{Argv: []string{stepFileWrite, path}, Builtin: true, Secret: write, SecretLabel: contentLabel}
	return Plan{
		Sentence: fmt.Sprintf("Assign the profile on standard input to the layer %s: write it to %s, which replaces the profile the layer has. "+
			"Nothing else on the host changes; the profile has no effect until it is compared with the host. Undo writes the file back as it was.", l, path),
		Commands:     []Command{mkdir, put},
		PartialSteps: true,
		Capture: func(context.Context) (json.RawMessage, error) {
			if _, err := os.Stat(h.Root + reasonsDir); err != nil {
				return nil, Refusef("%s does not exist; qhost does not create it", reasonsDir)
			}
			if fi, err := os.Lstat(h.dir()); err == nil && !fi.IsDir() {
				return nil, Refusef("%s is not a plain folder; qhost leaves it as it is", profile.Dir)
			} else if errors.Is(err, os.ErrNotExist) {
				st.FolderCreated = true
			} else if err != nil {
				return nil, err
			}
			if st.File, err = captureFileOrMissingFolder(path); err != nil {
				return nil, err
			}
			return json.Marshal(st)
		},
		Resolve: func(context.Context) ([]Command, error) {
			if st.FolderCreated {
				return []Command{mkdir, put}, nil
			}
			return []Command{put}, nil
		},
		Seal: func(context.Context) (json.RawMessage, error) {
			after, err := resultOf(path)
			if err != nil {
				return nil, err
			}
			st.File.After = &after
			return json.Marshal(st)
		},
		Check: func(context.Context) error {
			if got, err := os.ReadFile(path); err != nil || string(got) != string(content) {
				return fmt.Errorf("%s does not hold the profile after the change", path)
			}
			return nil
		},
	}, nil
}

// inverseAssign writes the recorded file back, or removes it and the folder the change made, only while they are
// unchanged since.
func (h ProfileHost) inverseAssign(prev json.RawMessage) (Plan, error) {
	var st profileState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	_, path, err := h.layer([]string{st.Layer}, ActionProfileAssign)
	if err != nil {
		return Plan{}, fmt.Errorf("the recorded layer is not usable: %w", err)
	}
	if err := checkFileState(st.File); err != nil || st.File.Path != path {
		return Plan{}, errors.New("the recorded state of the profile file is not usable")
	}
	restore, err := json.Marshal(st.File)
	if err != nil {
		return Plan{}, err
	}
	cmds := []Command{{Argv: []string{stepFileRestore, path}, Builtin: true, Secret: restore, SecretLabel: previousContentLabel}}
	if st.FolderCreated {
		cmds = append(cmds, Command{Argv: []string{stepFolderRemove, h.dir()}, Builtin: true})
	}
	return Plan{
		Sentence: fmt.Sprintf("Take the change back: write %s as it was before, if nobody changed it since.", path),
		Commands: cmds,
	}, nil
}

// planUnassign removes the file of the layer the way file.remove does, so that its journal keeps the file for the undo.
func (h ProfileHost) planUnassign(args []string, _ []byte) (Plan, error) {
	l, path, err := h.layer(args, ActionProfileUnassign)
	if err != nil {
		return Plan{}, err
	}
	plan, err := planRemove(FileArgs(path), nil)
	if err != nil {
		return Plan{}, err
	}
	plan.Sentence = fmt.Sprintf("Remove the profile of the layer %s: delete %s. Nothing else on the host changes. "+
		"The journal keeps the file, so that undo can put it back.", l, path)
	return plan, nil
}
