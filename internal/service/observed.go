package service

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

func observeInfo(o *engine.Observation) *control.ObserveInfo {
	return &control.ObserveInfo{Run: printable(o.Run), Commit: printable(o.Commit), Since: o.Since, Until: o.Until,
		Variable: printable(o.Variable), ToVersion: printable(o.Version)}
}

// sparingObserved makes retention keep the backup of an update that is still under observation, so that its
// rollback stays possible. A state that cannot be read spares nothing.
func sparingObserved(ctx context.Context, eng interface {
	Stack(string) (engine.StackState, bool, error)
}, stack string) context.Context {
	cur, _, err := eng.Stack(stack)
	if err != nil || cur.Observe == nil || !time.Now().Before(cur.Observe.Until) {
		return ctx
	}
	return backup.WithSpare(ctx, cur.Observe.Backup)
}

// observedFrom is the version the observed update started from. The engine state stores no such field, so it
// is read from the head line of the update run's log, "run <stack> at <commit> (<trigger> <variable> <from> ->
// <to>)", a group step naming each variable, joined by ", ". It is empty when the log is gone, cut or does not name the step.
func observedFrom(o *control.ObserveInfo, readLog func(string) (string, error)) string {
	if o.Run == "" || o.Variable == "" || o.ToVersion == "" {
		return ""
	}
	text, err := readLog(o.Run)
	if err != nil {
		return ""
	}
	head, _, _ := strings.Cut(text, "\n")
	re := regexp.MustCompile(` ` + regexp.QuoteMeta(o.Variable) + ` (\S+) -> ` + regexp.QuoteMeta(o.ToVersion) + `(?:,|\)$)`)
	if m := re.FindStringSubmatch(head); m != nil {
		return printable(m[1])
	}
	return ""
}
