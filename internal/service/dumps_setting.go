package service

import (
	"context"
	"io"
	"path/filepath"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// commandOutFile is the file of the output of backup.command in the folder of a stack.
const commandOutFile = "command.out"

// settingDumps runs backup.database of every own stack that sets it and of which the backups are on, after the
// dumps by image. It adds the files it saved to keep. A stack with a known database and the setting gets both:
// the setting is the admin's explicit choice, so the dump by image does not replace it.
func (d *dumpService) settingDumps(ctx context.Context, keep map[string][]string) []control.DumpInfo {
	refs, _, err := d.c.eng.ownedStacks()
	if err != nil {
		return nil
	}
	var out []control.DumpInfo
	for _, ref := range refs {
		if r := ref.st.Rules; ref.st.Err == nil && r != nil && r.Database != "" && !r.BackupOff {
			info, files := d.settingDump(ctx, ref.st.Name, r.Database)
			if info.State == control.DumpSaved {
				keep[ref.st.Name] = append(keep[ref.st.Name], files...)
			}
			out = append(out, info)
		}
	}
	return out
}

// settingDump runs the setting mode of the stack while holding its run slot, so no update runs meanwhile. The
// stack is started again by the copy itself before the slot is released, also when it failed.
func (d *dumpService) settingDump(ctx context.Context, name, mode string) (control.DumpInfo, []string) {
	info := control.DumpInfo{Stack: printable(name), Kind: control.DumpKindCommand}
	if mode == stacks.DatabaseStop {
		info.Kind = control.DumpKindCopy
	}
	var files []string
	var size int64
	save := func(file string, write func(io.Writer) error) error {
		_, n, err := d.store.SaveFile(name, file, write)
		size += n
		files = append(files, file)
		return err
	}
	err := d.c.eng.WithStack(ctx, name, "backup dump", func(ctx context.Context, st stacks.Stack, _ string) error {
		if d.copier == nil {
			return control.NewError(control.CodeNoBackups, "backups are not available in this version")
		}
		log := backupLog{d.c.log, name}
		if mode == stacks.DatabaseCommand {
			return save(commandOutFile, func(w io.Writer) error { return d.copier.RunCommand(ctx, st, log, w) })
		}
		down, err := d.copier.CopyStopped(ctx, st, log, backup.Saver(save))
		info.DowntimeMillis = down.Milliseconds()
		return err
	})
	if err != nil {
		info.State, info.Error = control.DumpFailed, printable(d.c.freeText(control.ContainerKindOwn, name)(err.Error()))
		d.c.log.Warn("dump by setting failed", "stack", name, "mode", mode, "error", info.Error)
		return info, nil
	}
	info.State, info.Size = control.DumpSaved, size
	info.File = filepath.Join(d.store.Dir, name)
	if mode == stacks.DatabaseCommand {
		info.File = filepath.Join(info.File, commandOutFile)
	}
	d.c.log.Info("dump by setting saved", "stack", name, "mode", mode, "bytes", size, "downtime_ms", info.DowntimeMillis)
	return info, files
}
