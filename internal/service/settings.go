package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// registerSettingsCommands registers stack.settings.get, stack.settings.set and stack.settings.remove.
func registerSettingsCommands(r *control.Registry, eng *sourceSet, hostBackupOff func() bool, rootless bool, redact func(string) string, log *slog.Logger) error {
	commands := map[string]control.Command{
		control.StackSettingsGetCommand: inStack(reading(settingsGet(eng, hostBackupOff, redact)), stackField),
		control.StackSettingsSetCommand: inStack(changing(noticed(eng, control.ObserveActionSettingsSet, func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a control.StackSettingsSetArgs
			if err := decodeArgs(raw, &a); err != nil {
				return nil, err
			}
			if !backup.ValidStack(a.Stack) {
				return nil, control.NewError(control.CodeInvalid, "the stack name is not valid")
			}
			data, err := json.Marshal(a.Settings)
			if err != nil {
				return nil, control.NewError(control.CodeBadRequest, "the arguments are not valid")
			}
			rules, err := stacks.ParseSettings(data)
			if err != nil {
				return nil, control.NewError(control.CodeInvalid, printable(err.Error()))
			}
			ctx, cancel := context.WithTimeout(ctx, control.StackSettingsTimeout)
			defer cancel()
			commit, err := eng.SetSettings(ctx, a.Stack, rules)
			if err != nil {
				ans := settingsAnswer(err, redact)
				log.Info("stack settings", "target", a.Stack, "result", "failed", "error", printable(redact(err.Error())))
				return nil, ans
			}
			log.Info("stack settings", "target", a.Stack, "result", "ok", "changed", commit != "", "commit", commit)
			s, err := settingsOf(rules)
			if err != nil {
				return nil, err
			}
			return control.StackSettingsSetResult{Stack: a.Stack, Settings: s, Changed: commit != "", Commit: commit, Warnings: savedWarnings(ctx, eng, a.Stack, rootless)}, nil
		})), stackField),
		control.StackSettingsRemoveCommand: inStack(changing(settingsRemove(eng, redact, log)), stackField),
	}
	for name, h := range commands {
		if err := r.Register(name, h); err != nil {
			return err
		}
	}
	return nil
}

// settingsGet answers stack.settings.get: the settings of the stack with its effective backup and, when a write
// would be turned away now, why.
func settingsGet(eng *sourceSet, hostBackupOff func() bool, redact func(string) string) func(context.Context, json.RawMessage) (any, error) {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		var a control.StackSettingsArgs
		if err := decodeArgs(raw, &a); err != nil {
			return nil, err
		}
		if !backup.ValidStack(a.Stack) {
			return nil, control.NewError(control.CodeInvalid, "the stack name is not valid")
		}
		st, err := eng.LoadStack(ctx, a.Stack)
		if err != nil {
			return nil, settingsAnswer(err, redact)
		}
		res := control.StackSettingsResult{Stack: a.Stack, Backup: backupOrigin(stacks.EffectiveBackup(st, hostIsOff(hostBackupOff)))}
		if st.Rules != nil {
			s, err := settingsOf(st.Rules)
			if err != nil {
				return nil, err
			}
			res.Settings = &s
		}
		// The hint is best effort: a working copy that cannot be read now is no reason to refuse the read.
		if runs, local, err := eng.SettingsHold(ctx, a.Stack); err == nil && (len(runs) > 0 || local != "") {
			res.Hold = &control.StackSettingsHold{Runs: runs, Local: printable(redact(local))}
		}
		return res, nil
	}
}

// settingsRemove answers stack.settings.remove.
func settingsRemove(eng *sourceSet, redact func(string) string, log *slog.Logger) func(context.Context, json.RawMessage) (any, error) {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		var a control.StackSettingsArgs
		if err := decodeArgs(raw, &a); err != nil {
			return nil, err
		}
		if !backup.ValidStack(a.Stack) {
			return nil, control.NewError(control.CodeInvalid, "the stack name is not valid")
		}
		ctx, cancel := context.WithTimeout(ctx, control.StackSettingsTimeout)
		defer cancel()
		commit, err := eng.RemoveSettings(ctx, a.Stack)
		if err != nil {
			ans := settingsAnswer(err, redact)
			log.Info("stack settings remove", "target", a.Stack, "result", "failed", "error", printable(redact(err.Error())))
			return nil, ans
		}
		log.Info("stack settings remove", "target", a.Stack, "result", "ok", "commit", commit)
		return control.StackSettingsRemoveResult{Stack: a.Stack, Commit: commit}, nil
	}
}

// savedWarnings names what is wrong with settings that are saved already: an HTTP target the stack does not
// meet and entries that have no effect. A stack that cannot be read gives none.
func savedWarnings(ctx context.Context, eng *sourceSet, stack string, rootless bool) []string {
	st, err := eng.LoadStack(ctx, stack)
	if err != nil {
		return nil
	}
	var out []string
	if te := stacks.UnmetHTTPTarget(st, rootless); te != nil {
		out = append(out, printable(te.Error())+"; "+stacks.HTTPTargetConsequence)
	}
	return append(out, unusedRuleWarnings(st)...)
}

// unusedRuleWarnings names the settings entries of the stack that have no effect, with the way out of a renamed
// variable, and the line settings update.major: direct does not apply to.
func unusedRuleWarnings(st stacks.Stack) []string {
	if len(st.UnusedRules) == 0 {
		return stacks.LineWarnings(st.Rules)
	}
	var out []string
	for _, u := range st.UnusedRules {
		out = append(out, printable(u.String()))
	}
	out = append(out, stacks.UnusedRuleFix)
	return append(out, stacks.LineWarnings(st.Rules)...)
}

// settingsOf turns rules into their wire form, which has the field names of the file.
func settingsOf(rules *stacks.Rules) (control.StackSettings, error) {
	var out control.StackSettings
	data, err := json.Marshal(rules.Settings())
	if err == nil {
		err = json.Unmarshal(data, &out)
	}
	if err != nil {
		return control.StackSettings{}, errors.New("the stack settings cannot be encoded")
	}
	return out, nil
}

// settingsAnswer maps the refusals of the engine to fixed answers. Settings that do not fit and a failed git
// call keep their redacted text, which names the field or the remote's answer.
func settingsAnswer(err error, redact func(string) string) error {
	switch {
	case errors.Is(err, engine.ErrInvalidSettings):
		return control.NewError(control.CodeInvalid, printable(redact(err.Error())))
	case errors.Is(err, engine.ErrNoSettings):
		return control.NewError(control.CodeNoSettings, "the stack has no settings; it is already deployed only")
	case errors.Is(err, engine.ErrUnreadable):
		return control.NewError(control.CodeUnreadable, "the stack cannot be read; 'qhost stack check' names the problem")
	case errors.Is(err, engine.ErrLocalChanges):
		return control.NewError(control.CodeLocalChanges, printable(redact(err.Error()))+"; commit or discard them first")
	case errors.Is(err, context.DeadlineExceeded):
		return control.NewError(control.CodeBusy, "the stacks repository did not answer in time; try again")
	}
	var ce *control.Error
	if ans := runsAnswer(err); errors.As(ans, &ce) {
		return ans
	}
	return control.NewError(control.CodeRemote, printable(redact(err.Error())))
}

// currentSettings returns the settings the stack has now in their wire form, nil when it has none.
func (s *sourceSet) currentSettings(name string) (*control.StackSettings, error) {
	ctx, cancel := context.WithTimeout(context.Background(), control.StackSettingsTimeout)
	defer cancel()
	st, err := s.LoadStack(ctx, name)
	if err != nil || st.Rules == nil {
		return nil, err
	}
	out, err := settingsOf(st.Rules)
	return &out, err
}
