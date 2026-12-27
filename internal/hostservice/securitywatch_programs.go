package hostservice

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/programcheck"
	"github.com/castrowithcee/qatlas-host/internal/host/securitystore"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

const (
	// programRunKey is the meta entry with the start of the last comparison that was evaluated.
	programRunKey = "program.run"
	// programStale is how old the last comparison may be: it runs daily and may wait for other heavy tasks.
	programStale = 48 * time.Hour
	// maxProgramsNamed and maxProgramText bound what one message names; host security show lists all.
	maxProgramsNamed, maxProgramText = 10, 1500
)

// lookPrograms evaluates each comparison of the installed programs once. The first one that compared something only
// learns: what differs already is an open finding without a message. A comparison that failed without a single finding
// is no first one, so that the next one does not report everything that differed already.
func (w *securityWatch) lookPrograms(ctx context.Context) {
	if w.hooks.Programs == nil {
		return
	}
	now := w.now()
	rep, ok, err := w.hooks.Programs(now)
	w.warn("programs", "the result of the comparison of the installed programs cannot be read", err)
	if err != nil || !ok || rep.Outcome == programcheck.Started {
		return
	}
	last, _, err := w.store.Meta(ctx, programRunKey)
	w.warn("store", "the security store cannot be read", err)
	if err != nil || last == rep.Started.Unix() {
		return
	}
	found := make([]securitystore.ChangedProgram, 0, len(rep.Programs))
	for _, p := range rep.Programs {
		found = append(found, securitystore.ChangedProgram{Path: p.Path, Package: p.Package, SHA256: p.SHA256})
	}
	quiet := !w.baselined(ctx, srcPrograms)
	added, err := w.store.SyncPrograms(ctx, now, found, rep.Outcome == programcheck.Complete)
	w.warn("store", "the security store cannot be written", err)
	if err != nil {
		return
	}
	w.warn("store", "the security store cannot be written", w.store.SetMeta(ctx, programRunKey, rep.Started.Unix()))
	if !quiet {
		w.reportPrograms(added)
	} else if rep.Outcome != programcheck.Failed || len(found) > 0 {
		w.setBaselined(ctx, srcPrograms)
	}
}

// reportPrograms sends one event for all new findings of a comparison, so that many of them do not flood a channel.
func (w *securityWatch) reportPrograms(found []securitystore.TraceFinding) {
	if len(found) == 0 || w.submit == nil {
		return
	}
	var named []string
	size := 0
	for _, f := range found {
		one := programDetail(f.Path, f.Target)
		if len(named) == maxProgramsNamed || len(named) > 0 && size+len(one) > maxProgramText {
			break
		}
		named, size = append(named, one), size+len(one)
	}
	detail := strings.Join(named, "; ")
	if rest := len(found) - len(named); rest > 0 {
		detail += "; and " + strconv.Itoa(rest) + " more"
	}
	w.submit(notifier.Event{Type: notifier.EventProgramChanged, Detail: detail, Count: len(found), Time: found[0].Time,
		Subject: notifier.Subject{Area: "security", Name: notifier.EventProgramChanged + " " + found[0].Path + " " + strconv.FormatInt(found[0].ID, 10)}})
}

// programDetail names the file and its package.
func programDetail(path, pkg string) string {
	if pkg == "" {
		return path + " (package no longer installed)"
	}
	return path + " (package " + pkg + ")"
}

// programCheck says how the last comparison went, for who asks for the findings.
func (w *securityWatch) programCheck() *control.HostProgramCheck {
	if w.hooks.Programs == nil {
		return nil
	}
	now := w.now()
	rep, ok, err := w.hooks.Programs(now)
	if err != nil {
		w.log.Warn("the result of the comparison of the installed programs cannot be read", "error", err)
		return &control.HostProgramCheck{Unreadable: true}
	}
	if !ok {
		return &control.HostProgramCheck{}
	}
	at := rep.Finished
	if at.IsZero() {
		at = rep.Started
	}
	age := max(now.Sub(at), 0)
	return &control.HostProgramCheck{Started: rep.Started, Finished: rep.Finished, Outcome: string(rep.Outcome), Reason: string(rep.Reason),
		Compared: rep.Compared, WithoutSums: rep.WithoutSums, AgeSeconds: int64(age / time.Second), Stale: age > programStale}
}
