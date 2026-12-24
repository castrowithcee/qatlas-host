package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// itemsOf lists what the rules save: the data directories, then the volumes.
func itemsOf(b *stacks.Backup) []Item {
	items := make([]Item, 0, len(b.Paths)+len(b.Volumes))
	for _, p := range b.Paths {
		items = append(items, Item{Kind: KindPath, Name: p})
	}
	for _, v := range b.Volumes {
		items = append(items, Item{Kind: KindVolume, Name: v})
	}
	return items
}

// Saver takes one file of a copy: write fills it, and the file stays only if write succeeds.
type Saver func(name string, write func(io.Writer) error) error

// RunCommand runs the backup command of the stack on the host while the stack runs and passes its standard
// output to w. It is for the regular backup, which saves that output with the state of qhost.
func (m *Manager) RunCommand(ctx context.Context, st stacks.Stack, log Logger, w io.Writer) error {
	b, stackAbs, err := m.prepare(st, false)
	if err != nil {
		return err
	}
	if len(b.Command) == 0 {
		return errors.New("the stack settings have no backup command")
	}
	log.Step("command")
	return m.runCommandTo(ctx, log, stackAbs, w, b.Command)
}

// CopyStopped stops the stack if it runs, hands the tar of each data directory and volume of its backup rules to
// save and starts again the containers that ran, also when a step or the context failed. It answers how long the
// stack stood still, which is zero for a stack that did not run. As Create, it expects the caller to hold the run
// slot of the stack.
func (m *Manager) CopyStopped(ctx context.Context, st stacks.Stack, log Logger, save Saver) (down time.Duration, err error) {
	b, stackAbs, err := m.prepare(st, false)
	if err != nil {
		return 0, err
	}
	targets, err := m.resolve(ctx, st, stackAbs, itemsOf(b), true, log)
	if err != nil {
		return 0, err
	}
	if len(targets) == 0 {
		return 0, errors.New("the stack has no data directory or volume to copy")
	}
	running, err := m.Exec.RunningContainers(ctx, st, log)
	if err != nil {
		return 0, err
	}
	if len(running) > 0 {
		began := m.now()
		defer func() {
			if uerr := m.resume(ctx, st, running, log); uerr != nil {
				err = errors.Join(err, fmt.Errorf("the stack could not be started again: %w", uerr))
			}
			down = m.now().Sub(began)
		}()
		log.Step("stop")
		if err = m.Exec.Stop(ctx, st, log); err != nil {
			return 0, err
		}
	}
	for _, t := range targets {
		log.Step("copy " + t.Kind + " " + t.Name)
		if err = save(t.File, func(w io.Writer) error { return m.archiveTo(ctx, log, stackAbs, w, t) }); err != nil {
			return 0, err
		}
	}
	return 0, nil
}
