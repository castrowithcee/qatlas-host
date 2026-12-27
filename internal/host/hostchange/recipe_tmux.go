package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// ActionRecipeTmuxConfig writes a tmux configuration to ~/.tmux.conf of one local user or to /etc/tmux.conf.
// Its arguments are "system" or "user <name>", then optionally "base". The content comes on standard input, or
// with "base" it is the base configuration of the tmux recipe and standard input is ignored. It is the file
// write of file.write with a target that only this action may choose, so an imported text, which is free
// content, can reach no other file. The journal keeps the previous file and the undo restores it.
const ActionRecipeTmuxConfig = "recipe.tmux-config"

// The words of the arguments of ActionRecipeTmuxConfig.
const (
	WordSystem = "system"
	WordUser   = "user"
	WordBase   = "base"
)

// tmuxSystemConf is the system-wide file. It is a variable so that tests can point it at a temporary tree.
var tmuxSystemConf = "/etc/tmux.conf"

// tmuxSystemOwner is the UID that must own an existing system file: root.
var tmuxSystemOwner = 0

func registerTmuxConfigAction(r *Registry, accounts *hostadmin.Host) error {
	a := tmuxConfig{accounts: accounts}
	return r.Register(markedFile(Definition{ID: ActionRecipeTmuxConfig, WantsSecret: true, LooksWithoutSecret: true, Plan: a.plan}))
}

type tmuxConfig struct{ accounts *hostadmin.Host }

// tmuxTarget is who gets the file: a user, or nobody for the system file.
type tmuxTarget struct {
	user string
	base bool
}

func parseTmuxArgs(args []string) (tmuxTarget, error) {
	var t tmuxTarget
	rest := args
	switch {
	case len(rest) >= 1 && rest[0] == WordSystem:
		rest = rest[1:]
	case len(rest) >= 2 && rest[0] == WordUser:
		if err := checkName("user", rest[1]); err != nil {
			return t, err
		}
		t.user, rest = rest[1], rest[2:]
	default:
		return t, Argf("%s needs \"%s\" or \"%s <name>\", and optionally \"%s\"", ActionRecipeTmuxConfig, WordSystem, WordUser, WordBase)
	}
	switch {
	case len(rest) == 1 && rest[0] == WordBase:
		t.base = true
	case len(rest) > 0:
		return t, Argf("%s takes only \"%s\" after the target", ActionRecipeTmuxConfig, WordBase)
	}
	return t, nil
}

func (a tmuxConfig) plan(args []string, content []byte) (Plan, error) {
	t, err := parseTmuxArgs(args)
	if err != nil {
		return Plan{}, err
	}
	if t.base {
		content = recipes.TmuxBaseConfig()
	}
	// The content is checked now, so that a preview and a proposal refuse it too; the path comes at capture.
	check, err := planFileWrite(FileArgs(tmuxSystemConf), content)
	if err != nil {
		return Plan{}, err
	}
	shown, what := tmuxSystemConf, "the system-wide tmux configuration "+tmuxSystemConf
	if t.user != "" {
		shown, what = "~"+t.user+"/.tmux.conf", ".tmux.conf in the home folder of the user "+t.user
	}
	source := "the given content"
	if t.base {
		source = "the base configuration of qhost"
	}
	input, err := json.Marshal(writeInput{Content: content})
	if err != nil {
		return Plan{}, err
	}
	var inner Plan
	return Plan{
		Sentence: fmt.Sprintf("Write %s to %s. An existing file is kept in the journal and put back by the undo and stays owned by "+
			"its owner; a new file is owned by the owner of its folder. The home folder is read from the user database when it runs.", source, what),
		Commands:     []Command{{Argv: []string{stepFileWrite, shown}, Builtin: true, Secret: input, SecretLabel: contentLabel}},
		PartialSteps: true,
		Redact:       check.Redact,
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			path, owner, err := a.target(t)
			if err != nil {
				return nil, err
			}
			if inner, err = planFileWrite(FileArgs(path), content); err != nil {
				return nil, err
			}
			prev, err := inner.Capture(ctx)
			if err != nil {
				return nil, err
			}
			var st fileState
			if err := json.Unmarshal(prev, &st); err != nil {
				return nil, err
			}
			if st.Existed && st.Meta.UID != owner {
				return nil, Refusef("%s belongs to the user with UID %d, not to the one it is written for; it is not written", path, st.Meta.UID)
			}
			return prev, nil
		},
		Resolve: func(context.Context) ([]Command, error) { return inner.Commands, nil },
		Seal:    func(ctx context.Context) (json.RawMessage, error) { return inner.Seal(ctx) },
		Check:   func(ctx context.Context) error { return inner.Check(ctx) },
	}, nil
}

// target resolves the path and the UID that must own it. For a user, the home comes from the user database, must
// be a folder the user owns and not a system path; for the system file the owner is root.
func (a tmuxConfig) target(t tmuxTarget) (path string, owner int, err error) {
	if t.user == "" {
		return tmuxSystemConf, tmuxSystemOwner, nil
	}
	usr, err := a.accounts.User(t.user)
	if errors.Is(err, hostadmin.ErrNotFound) {
		return "", 0, Refusef("there is no local user %s", t.user)
	}
	if err != nil {
		return "", 0, err
	}
	if checkCleanPath(usr.Home) != nil || IsSystemPath(usr.Home) {
		return "", 0, Refusef("the home folder of %s (%q) is not a folder of its own", t.user, usr.Home)
	}
	home, err := statFolder(usr.Home)
	if err != nil {
		return "", 0, err
	}
	if home.UID != usr.UID {
		return "", 0, Refusef("the home folder %s does not belong to %s", usr.Home, t.user)
	}
	return filepath.Join(usr.Home, ".tmux.conf"), usr.UID, nil
}
