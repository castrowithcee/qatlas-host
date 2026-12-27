package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/castrowithcee/qatlas-host/internal/host/breakin"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// ActionSecurityReaction is "security.reaction on [<time>]" and "security.reaction off": whether qhost answers a suspicion
// of a break-in after a login by itself, and for how long it then blocks the address. It writes breakin.SettingFile only.
const ActionSecurityReaction = "security.reaction"

// SecurityReactionArgs builds the arguments of ActionSecurityReaction.
func SecurityReactionArgs(s breakin.Setting) []string {
	if !s.On {
		return []string{ActionSecurityReaction, "off"}
	}
	return []string{ActionSecurityReaction, "on", fmt.Sprintf("%ds", int64(s.BlockTime.Seconds()))}
}

func reactionArgs(args []string) (s breakin.Setting, err error) {
	s.BlockTime = breakin.DefaultBlockTime
	switch {
	case len(args) == 1 && args[0] == "off":
		return s, nil
	case len(args) == 0 || len(args) > 2 || args[0] != "on":
		return s, Argf("%s takes on, optionally with how long an address is blocked, or off", ActionSecurityReaction)
	}
	s.On = true
	if len(args) == 2 {
		if s.BlockTime, err = recipe.ParseDuration(args[1]); err != nil || breakin.CheckBlockTime(s.BlockTime) != nil {
			return s, Argf("%q is not how long the automatic reaction can block an address: a number with the unit s, m or h, from 1m to 24h", args[1])
		}
	}
	return s, nil
}

func reactionSentence(s breakin.Setting) string {
	if !s.On {
		return "Turn the automatic reaction to a suspicion of a break-in off. From then on Qatlas Host only reports a suspicion and proposes what to do. " +
			"Blocks that stand end at their time. Undo writes " + breakin.SettingFile + " back as it was."
	}
	return fmt.Sprintf("Turn the automatic reaction to a suspicion of a break-in on. When somebody logs in over SSH from an address that failed at least %d "+
		"times or was blocked in the 24 hours before, Qatlas Host then ends exactly this login and blocks the address for %s, at once and without asking. "+
		"An address you marked as known is never hit, and there are at most %d reactions in an hour. This can lock out an administrator too, for example after "+
		"many mistyped passwords: mark your own addresses first with 'sudo qhost host security known <address>'. "+
		"Accounts and SSH keys stay as they are until a person decides. Undo writes %s back as it was.",
		breakin.MinFailures, blockWords(s.BlockTime), breakin.MaxPerHour, breakin.SettingFile)
}

func (h SecurityHost) reactionPath() string { return h.Root + breakin.SettingFile }

func (h SecurityHost) planReaction(args []string, _ []byte) (Plan, error) {
	want, err := reactionArgs(args)
	if err != nil {
		return Plan{}, err
	}
	path, content := h.reactionPath(), want.Content()
	commands := func() []Command {
		in, _ := json.Marshal(writeInput{Content: content})
		return []Command{{Argv: []string{stepFileWrite, path}, Builtin: true, Secret: in, SecretLabel: contentLabel}}
	}
	var st fileState
	return Plan{
		Sentence:     reactionSentence(want),
		Commands:     commands(),
		PartialSteps: true,
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if _, err := os.Stat(h.Root + reasonsDir); err != nil {
				return nil, Refusef("%s does not exist; qhost does not create it", reasonsDir)
			}
			if st, err = captureFile(path); err != nil {
				return nil, err
			}
			now := breakin.Setting{BlockTime: breakin.DefaultBlockTime}
			if st.Existed {
				// A file of another format or a damaged one is never overwritten.
				if now, err = breakin.ParseSetting(breakin.SettingFile, st.Content); err != nil {
					return nil, Refusef("%v; qhost leaves it as it is", err)
				}
			}
			if !want.On {
				// The time stays for the next time it is turned on.
				want.BlockTime = now.BlockTime
			}
			if now == want {
				return nil, nothingToChangef("the automatic reaction is set like that already")
			}
			content = want.Content()
			st.writes(ctx, content)
			return json.Marshal(st)
		},
		Resolve: func(context.Context) ([]Command, error) { return commands(), nil },
		Seal: func(context.Context) (json.RawMessage, error) {
			after, err := resultOf(path)
			if err != nil {
				return nil, err
			}
			st.After = &after
			return json.Marshal(st)
		},
		Check: func(context.Context) error {
			if got, err := os.ReadFile(path); err != nil || string(got) != string(content) {
				return fmt.Errorf("%s does not hold the setting after the change", breakin.SettingFile)
			}
			return nil
		},
	}, nil
}

// inverseReaction writes the recorded file back, or removes it when the change created it, only while it is unchanged since.
func (h SecurityHost) inverseReaction(prev json.RawMessage) (Plan, error) {
	var st fileState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	if err := checkFileState(st); err != nil || st.Path != h.reactionPath() {
		return Plan{}, fmt.Errorf("the recorded state of %s is not usable", breakin.SettingFile)
	}
	restore, err := json.Marshal(st)
	if err != nil {
		return Plan{}, err
	}
	was := breakin.Setting{BlockTime: breakin.DefaultBlockTime}
	if st.Existed {
		if was, err = breakin.ParseSetting(breakin.SettingFile, st.Content); err != nil {
			return Plan{}, err
		}
	}
	state := "is off"
	if was.On {
		state = "is on and blocks an address for " + blockWords(was.BlockTime)
	}
	return Plan{
		Sentence: fmt.Sprintf("Take the change back: write %s as it was before, if nobody changed it since. The automatic reaction then %s.", breakin.SettingFile, state),
		Commands: []Command{{Argv: []string{stepFileRestore, st.Path}, Builtin: true, Secret: restore, SecretLabel: previousContentLabel}},
	}, nil
}
