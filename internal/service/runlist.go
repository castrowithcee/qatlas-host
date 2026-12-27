package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// runsBudget bounds the encoded runs of one answer. The history of many stacks is far longer than any answer.
const runsBudget = control.MaxResponseBytes - 64<<10

// runsHandler answers RunsCommand with the newest runs that fit the budget, and says when there are more.
func runsHandler(eng *sourceSet, budget int) control.Handler {
	return func(_ context.Context, raw json.RawMessage) (any, error) {
		var a control.RunsArgs
		if err := decodeArgs(raw, &a); err != nil {
			return nil, err
		}
		runs, err := eng.Runs(a.Stack)
		if err != nil {
			return nil, errors.New("the engine state cannot be read")
		}
		if a.Before != "" {
			runs = runsBefore(runs, a.Before)
		}
		res := control.RunsResult{Runs: []control.RunInfo{}}
		size := 0
		for _, rec := range runs {
			info := runInfo(eng, rec)
			b, err := json.Marshal(info)
			if err != nil {
				return nil, err
			}
			if size += len(b) + 1; size > budget {
				res.More = true
				break
			}
			res.Runs = append(res.Runs, info)
		}
		return res, nil
	}
}

// runsBefore returns the runs after the one with the id in a list with the newest first. An id begins with the time of
// its run, so a run that left the history since still marks its place.
func runsBefore(runs []engine.RunRecord, id string) []engine.RunRecord {
	if i := slices.IndexFunc(runs, func(r engine.RunRecord) bool { return r.ID == id }); i >= 0 {
		return runs[i+1:]
	}
	if i := slices.IndexFunc(runs, func(r engine.RunRecord) bool { return r.ID < id }); i >= 0 {
		return runs[i:]
	}
	return nil
}

func runInfo(eng *sourceSet, rec engine.RunRecord) control.RunInfo {
	var unreadable string
	if err := eng.LogFormat(rec.ID); err != nil {
		unreadable = printable(err.Error())
	}
	return control.RunInfo{
		ID: printable(rec.ID), Stack: printable(rec.Stack), Commit: printable(rec.Commit),
		Trigger: printable(rec.Trigger), Started: rec.Started, DurationMS: rec.Duration.Milliseconds(),
		Result: printable(rec.Result), Error: printable(rec.Error), Tag: printable(rec.Tag), Backup: printable(rec.Backup), LogUnreadable: unreadable, Images: fingerprintInfos(rec.Images),
	}
}
