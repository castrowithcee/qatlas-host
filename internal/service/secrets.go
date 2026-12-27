package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"

	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// registerStackSecrets puts the values of the stack's secrets.env and of its .env variables with a secret-like
// name into the redactor. The values stay in memory; a file that cannot be read adds nothing, and the Compose
// call reports the problem itself.
// It reports whether secrets.env could be read.
func registerStackSecrets(r *redact.Redactor, st stacks.Stack) bool {
	for k, v := range st.Env {
		if stacks.SecretLikeKey(k) {
			r.Add(v)
		}
	}
	values, err := stacks.SecretValues(st.Dir)
	if err != nil {
		return false
	}
	for _, v := range values {
		r.Add(v)
	}
	return true
}

// secretBook holds the secrets of every stack twice: all is the redactor for outputs that span stacks, such as
// the service log, and only grows until the service restarts. The per-stack redactors serve the outputs of one
// stack and are rebuilt on every fill, so a value that left the stack's secrets is no longer replaced there.
type secretBook struct {
	all *redact.Redactor
	// host holds the secrets of no stack, such as notification and registry credentials. It applies to every
	// output of a stack too.
	host *redact.Redactor
	mu   sync.Mutex
	by   map[string]*redact.Redactor
}

// register fills all and replaces the redactor of the stack. A secrets.env that cannot be read keeps the
// stack's previous redactor, so a failed read never unredacts its output.
func (b *secretBook) register(st stacks.Stack) {
	registerStackSecrets(b.all, st)
	own := &redact.Redactor{}
	ok := registerStackSecrets(own, st)
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, had := b.by[st.Name]; ok || !had {
		if b.by == nil {
			b.by = map[string]*redact.Redactor{}
		}
		b.by[st.Name] = own
	}
}

// apply redacts text of the stack with its own secrets. A stack without a fill gets all: the narrower reading
// for secrets, which may falsify a text but never shows a secret.
func (b *secretBook) apply(stack, text string) string {
	b.mu.Lock()
	r := b.by[stack]
	b.mu.Unlock()
	if r == nil {
		r = b.all
	}
	if b.host != nil && r != b.all {
		text = b.host.Apply(text)
	}
	return r.Apply(text)
}

// redactingDeployer registers the secrets of the stack before every step, so a value Compose prints is
// redacted in the run log.
type redactingDeployer struct {
	next engine.Deployer
	r    *secretBook
}

func (d redactingDeployer) Stop(ctx context.Context, st stacks.Stack, log *engine.Log) error {
	d.r.register(st)
	return d.next.Stop(ctx, st, log)
}

func (d redactingDeployer) Backup(ctx context.Context, st stacks.Stack, deployed string, log *engine.Log) (string, error) {
	d.r.register(st)
	return d.next.Backup(ctx, st, deployed, log)
}

func (d redactingDeployer) Pull(ctx context.Context, st stacks.Stack, set map[string]string, log *engine.Log) error {
	d.r.register(st)
	return d.next.Pull(ctx, st, set, log)
}

func (d redactingDeployer) Up(ctx context.Context, st stacks.Stack, log *engine.Log) error {
	d.r.register(st)
	return d.next.Up(ctx, st, log)
}

// MissingDataDirs implements engine.DataDirChecker; a deployer without the check finds nothing.
func (d redactingDeployer) MissingDataDirs(ctx context.Context, st stacks.Stack,
	versioned func(context.Context, string) (bool, error), log *engine.Log) ([]engine.MissingDir, error) {
	c, ok := d.next.(engine.DataDirChecker)
	if !ok {
		return nil, nil
	}
	d.r.register(st)
	return c.MissingDataDirs(ctx, st, versioned, log)
}

// ImageFingerprints implements engine.ImageFingerprinter; a deployer without it reads none.
func (d redactingDeployer) ImageFingerprints(ctx context.Context, st stacks.Stack, log *engine.Log) ([]engine.ImageFingerprint, error) {
	c, ok := d.next.(engine.ImageFingerprinter)
	if !ok {
		return nil, nil
	}
	d.r.register(st)
	return c.ImageFingerprints(ctx, st, log)
}

// LoadedImage implements engine.LoadedImageReader. A deployer that cannot read images is engine.ErrNoImageCheck,
// because the wrapper always satisfies the interface.
func (d redactingDeployer) LoadedImage(ctx context.Context, ref string, log *engine.Log) (engine.ImageFingerprint, error) {
	c, ok := d.next.(engine.LoadedImageReader)
	if !ok {
		return engine.ImageFingerprint{}, engine.ErrNoImageCheck
	}
	return c.LoadedImage(ctx, ref, log)
}

// WillBackup implements engine.BackupPlanner; a deployer that cannot tell is assumed to back up.
func (d redactingDeployer) WillBackup(st stacks.Stack) bool {
	p, ok := d.next.(engine.BackupPlanner)
	return !ok || p.WillBackup(st)
}

// BackupSpace implements engine.BackupSpaceChecker; a deployer that cannot look has no warning.
func (d redactingDeployer) BackupSpace(ctx context.Context, st stacks.Stack, backup bool) string {
	c, ok := d.next.(engine.BackupSpaceChecker)
	if !ok {
		return ""
	}
	d.r.register(st)
	return c.BackupSpace(ctx, st, backup)
}

// BackupRules implements engine.BackupRuler; a deployer that cannot tell leaves the settings as written.
func (d redactingDeployer) BackupRules(st stacks.Stack) *stacks.Backup {
	if p, ok := d.next.(engine.BackupRuler); ok {
		return p.BackupRules(st)
	}
	if st.Rules == nil {
		return nil
	}
	return st.Rules.Backup
}

func (d redactingDeployer) Start(ctx context.Context, st stacks.Stack, log *engine.Log) error {
	d.r.register(st)
	return d.next.Start(ctx, st, log)
}

// MissingContainers implements engine.ContainerCreator; a deployer without it misses none.
func (d redactingDeployer) MissingContainers(ctx context.Context, st stacks.Stack, log *engine.Log) (bool, error) {
	c, ok := d.next.(engine.ContainerCreator)
	if !ok {
		return false, nil
	}
	d.r.register(st)
	return c.MissingContainers(ctx, st, log)
}

// Create implements engine.ContainerCreator; it is only called after MissingContainers found some.
func (d redactingDeployer) Create(ctx context.Context, st stacks.Stack, log *engine.Log) error {
	c, ok := d.next.(engine.ContainerCreator)
	if !ok {
		return d.Start(ctx, st, log)
	}
	d.r.register(st)
	return c.Create(ctx, st, log)
}

// NetworkGone implements engine.ContainerCreator; a deployer without it knows of none.
func (d redactingDeployer) NetworkGone(ctx context.Context, st stacks.Stack, log *engine.Log) (bool, error) {
	c, ok := d.next.(engine.ContainerCreator)
	if !ok {
		return false, nil
	}
	d.r.register(st)
	return c.NetworkGone(ctx, st, log)
}

// Recreate implements engine.ContainerCreator; it is only called after NetworkGone found one.
func (d redactingDeployer) Recreate(ctx context.Context, st stacks.Stack, log *engine.Log) error {
	c, ok := d.next.(engine.ContainerCreator)
	if !ok {
		return d.Start(ctx, st, log)
	}
	d.r.register(st)
	return c.Recreate(ctx, st, log)
}

// StartExcept implements engine.ContainerKeeper; a deployer without it starts the whole stack.
func (d redactingDeployer) StartExcept(ctx context.Context, st stacks.Stack, off []string, log *engine.Log) error {
	k, ok := d.next.(engine.ContainerKeeper)
	if !ok {
		return d.Up(ctx, st, log)
	}
	d.r.register(st)
	return k.StartExcept(ctx, st, off, log)
}

// CheckExcept implements engine.ContainerKeeper.
func (d redactingDeployer) CheckExcept(ctx context.Context, st stacks.Stack, off []string, log *engine.Log) error {
	k, ok := d.next.(engine.ContainerKeeper)
	if !ok {
		return d.Check(ctx, st, log)
	}
	d.r.register(st)
	return k.CheckExcept(ctx, st, off, log)
}

func (d redactingDeployer) Restart(ctx context.Context, st stacks.Stack, log *engine.Log) error {
	d.r.register(st)
	return d.next.Restart(ctx, st, log)
}

func (d redactingDeployer) Check(ctx context.Context, st stacks.Stack, log *engine.Log) error {
	d.r.register(st)
	return d.next.Check(ctx, st, log)
}

// Diagnose implements engine.FailureDiagnoser; a deployer without it has nothing to say.
func (d redactingDeployer) Diagnose(ctx context.Context, st stacks.Stack, log *engine.Log) engine.Findings {
	d.r.register(st)
	if g, ok := d.next.(engine.FailureDiagnoser); ok {
		return g.Diagnose(ctx, st, log)
	}
	return engine.Findings{}
}

func (d redactingDeployer) Restore(ctx context.Context, st stacks.Stack, id string, log *engine.Log) error {
	d.r.register(st)
	return d.next.Restore(ctx, st, id, log)
}

// HasBackup implements engine.BackupChecker; a deployer without the check has no backup.
func (d redactingDeployer) HasBackup(ctx context.Context, st stacks.Stack, id string) (bool, error) {
	c, ok := d.next.(engine.BackupChecker)
	if !ok {
		return false, nil
	}
	return c.HasBackup(ctx, st, id)
}

// setSecretIn sets a secret and refreshes the book before and after: the old values are known while the file
// is read, and the new value is replaced from then on.
// A key that also stands in .env is set with a warning that names the key only.
func setSecretIn(book *secretBook, st stacks.Stack, stack, key, value string) (control.SecretResult, error) {
	book.register(st)
	replaced, err := stacks.SetSecret(st, key, value)
	if err != nil {
		return control.SecretResult{}, err
	}
	book.register(st)
	res := control.SecretResult{Stack: stack, Key: key, Replaced: replaced}
	if stacks.SecretShadowsEnv(st, key) {
		res.Warnings = []string{"The key " + key + " also stands in .env of the stack. The value in secrets.env applies at deploy, " +
			"and the value in .env stays visible in Git until you remove it there."}
	}
	return res, nil
}

// deleteSecretIn deletes a secret; the stack's own redactor drops the value, the service log keeps it.
func deleteSecretIn(book *secretBook, st stacks.Stack, key string) error {
	err := stacks.DeleteSecret(st, key)
	if err == nil {
		book.register(st)
	}
	return err
}

func registerSecretCommands(r *control.Registry, eng *sourceSet,
	secrets *redact.Redactor, book *secretBook, log *slog.Logger) error {
	checkStack := func(name string) error {
		if !backup.ValidStack(name) {
			return control.NewError(control.CodeInvalid, "the stack name is not valid")
		}
		return nil
	}
	// answer maps an error to a fixed text: nothing from the file or the request is passed on.
	answer := func(stack string, err error) error {
		switch {
		case errors.Is(err, stacks.ErrInvalidSecretKey), errors.Is(err, stacks.ErrInvalidSecretValue):
			return control.NewError(control.CodeInvalid, err.Error())
		case errors.Is(err, stacks.ErrKeyIsVersionVar):
			return control.NewError(control.CodeKeyExists, err.Error())
		case errors.Is(err, stacks.ErrNoSecret):
			return control.NewError(control.CodeNoSuchSecret, err.Error())
		}
		var ce *control.Error
		if ans := runsAnswer(err); errors.As(ans, &ce) {
			return ans
		}
		log.Error("secrets.env cannot be changed", "stack", stack, "error", secrets.Apply(err.Error()))
		return control.NewError(control.CodeInternal, "secrets.env of the stack cannot be changed")
	}

	commands := map[string]control.Command{
		control.SecretSetCommand: inStack(changing(func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a control.SecretSetArgs
			if err := decodeArgs(raw, &a); err != nil {
				return nil, err
			}
			// A value that reached the service is never logged, even if the request is refused.
			secrets.Add(a.Value)
			if err := checkStack(a.Stack); err != nil {
				return nil, err
			}
			var res control.SecretResult
			err := eng.WithStack(ctx, a.Stack, "secret", func(_ context.Context, st stacks.Stack, _ string) error {
				var err error
				res, err = setSecretIn(book, st, a.Stack, a.Key, a.Value)
				return err
			})
			if err != nil {
				return nil, answer(a.Stack, err)
			}
			return res, nil
		}), stackField),
		control.SecretDeleteCommand: inStack(changing(func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a control.SecretKeyArgs
			if err := decodeArgs(raw, &a); err != nil {
				return nil, err
			}
			if err := checkStack(a.Stack); err != nil {
				return nil, err
			}
			err := eng.WithStack(ctx, a.Stack, "secret", func(_ context.Context, st stacks.Stack, _ string) error {
				return deleteSecretIn(book, st, a.Key)
			})
			if err != nil {
				return nil, answer(a.Stack, err)
			}
			return control.SecretResult{Stack: a.Stack, Key: a.Key}, nil
		}), stackField),
		control.SecretListCommand: inStack(reading(func(_ context.Context, raw json.RawMessage) (any, error) {
			var a control.SecretListArgs
			if err := decodeArgs(raw, &a); err != nil {
				return nil, err
			}
			if err := checkStack(a.Stack); err != nil {
				return nil, err
			}
			// The file is replaced atomically, so reading without the stack's run slot never sees a half
			// written file and works while a run is active.
			// The stack is found by its project name, which may differ from its folder. A stack with Err is
			// still answered: only key names are read.
			owned, _, err := eng.ownedStacks()
			if err != nil {
				return nil, err
			}
			dir := ""
			for _, ref := range owned {
				if ref.st.Name == a.Stack {
					dir = ref.st.Dir
					break
				}
			}
			if dir == "" {
				return nil, control.NewError(control.CodeNoSuchStack, "no such stack in the working copy")
			}
			keys, _, err := stacks.SecretKeys(dir)
			if err != nil {
				return nil, answer(a.Stack, err)
			}
			if keys == nil {
				keys = []string{}
			}
			return control.SecretListResult{Stack: a.Stack, Keys: keys}, nil
		}), stackField),
	}
	for name, h := range commands {
		if err := r.Register(name, h); err != nil {
			return err
		}
	}
	return nil
}
