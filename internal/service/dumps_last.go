package service

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/dbdump"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// handleLast answers backup.dumps.last from the stack settings, the images of the containers and the result file
// of the last run. A container list that cannot be read leaves the kinds out; the ways by setting still show.
func (d *dumpService) handleLast(ctx context.Context, raw json.RawMessage) (any, error) {
	if err := decodeArgs(raw, &struct{}{}); err != nil {
		return nil, err
	}
	refs, _, err := d.c.eng.ownedStacks()
	if err != nil {
		return nil, err
	}
	kinds := map[string][]string{}
	if all, err := d.c.docker.List(ctx); err == nil {
		for _, ct := range all {
			if k := dbdump.Detect(ct.Image); k != "" && !slices.Contains(kinds[ct.Labels[projectLabel]], string(k)) {
				kinds[ct.Labels[projectLabel]] = append(kinds[ct.Labels[projectLabel]], string(k))
			}
		}
	}
	last, err := d.lastRun()
	if err != nil {
		return nil, err
	}
	res := control.BackupDumpsLastResult{Finished: last.Finished, Stacks: []control.DumpStackState{}}
	for _, ref := range refs {
		st := control.DumpStackState{Stack: printable(ref.st.Name), Way: stackWay(ref.st, kinds[ref.st.Name]), Kinds: kinds[ref.st.Name]}
		for _, i := range last.Dumps {
			if i.Stack != ref.st.Name {
				continue
			}
			if i.DowntimeMillis > 0 {
				st.DowntimeMillis = i.DowntimeMillis
			}
			if worse(i.State, st.State) {
				st.State, st.Error = i.State, printable(i.Error)
			}
		}
		res.Stacks = append(res.Stacks, st)
	}
	slices.SortFunc(res.Stacks, func(a, b control.DumpStackState) int {
		switch {
		case a.Stack < b.Stack:
			return -1
		case a.Stack > b.Stack:
			return 1
		}
		return 0
	})
	return res, fitAnswer(res, "the state of the dumps is too large for one answer")
}

// stackWay is the setting backup.database of the stack when it counts, else the dump by image, else the files.
func stackWay(st stacks.Stack, kinds []string) string {
	if r := st.Rules; st.Err == nil && r != nil && !r.BackupOff {
		switch r.Database {
		case stacks.DatabaseCommand:
			return control.DumpWayCommand
		case stacks.DatabaseStop:
			return control.DumpWayStop
		}
	}
	if len(kinds) > 0 {
		return control.DumpWayDump
	}
	return control.DumpWayFiles
}

// worse reports whether state a is more serious than b: failed, then skipped, then saved, then none.
func worse(a, b string) bool {
	rank := func(s string) int {
		switch s {
		case control.DumpFailed:
			return 3
		case control.DumpSkipped:
			return 2
		case control.DumpSaved:
			return 1
		}
		return 0
	}
	return rank(a) > rank(b)
}

// lastRun reads the result file of the last run; no file is no run, a damaged one is an error.
func (d *dumpService) lastRun() (control.BackupDumpsResult, error) {
	if !filepath.IsAbs(d.store.Dir) {
		return control.BackupDumpsResult{}, nil
	}
	data, err := d.store.ReadResult()
	if errors.Is(err, fs.ErrNotExist) {
		return control.BackupDumpsResult{}, nil
	}
	var f struct {
		Format int `json:"format"`
		control.BackupDumpsResult
	}
	if err == nil {
		err = json.Unmarshal(data, &f)
	}
	if err == nil && f.Format != dumpResultFormat {
		err = errors.New("another format number")
	}
	if err != nil {
		return control.BackupDumpsResult{}, control.NewError(control.CodeNoBackups, "the result of the last dumps cannot be read; the next run of the backup writes it again")
	}
	return f.BackupDumpsResult, nil
}
