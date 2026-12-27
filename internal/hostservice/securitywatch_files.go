package hostservice

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/filecheck"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

const (
	// filesReportedKey is the meta entry with the highest number of a change that was reported, filesBaselineKey the one with
	// the stored state that the number belongs to. The numbers begin again when the stored state is made anew.
	filesReportedKey = "files.reported"
	filesBaselineKey = "files.baseline"
	// maxFilesNamed bounds the files that a message names for one folder.
	maxFilesNamed = 3
)

// lookFiles reports the changes of system files that were not reported yet, in one event for a run. Root decides what is
// a change and gives each a higher number than those before, so nothing but the last number is kept here.
func (w *securityWatch) lookFiles(ctx context.Context) {
	if w.hooks.Files == nil {
		return
	}
	rep, ok, err := w.hooks.Files(w.now())
	w.warn("files", "the result of the look for changed system files cannot be read", err)
	if err != nil || !ok || rep.Outcome == filecheck.Started || rep.Baseline.IsZero() {
		return
	}
	reported, _, err := w.store.Meta(ctx, filesReportedKey)
	baseline, _, baselineErr := w.store.Meta(ctx, filesBaselineKey)
	if err = cmpErr(err, baselineErr); err != nil {
		w.warn("store", "the security store cannot be read", err)
		return
	}
	if baseline != rep.Baseline.Unix() {
		reported = 0
	}
	var fresh []filecheck.Group
	last := reported
	for _, g := range rep.Groups {
		if g.LastFile > reported {
			fresh = append(fresh, g)
			last = max(last, g.LastFile)
		}
	}
	if last == reported && baseline == rep.Baseline.Unix() {
		return
	}
	// First stored, then sent: a restart in between loses a message instead of sending it twice.
	err = cmpErr(w.store.SetMeta(ctx, filesReportedKey, last), w.store.SetMeta(ctx, filesBaselineKey, rep.Baseline.Unix()))
	w.warn("store", "the security store cannot be written", err)
	if err == nil {
		w.reportFiles(rep, fresh, reported)
	}
}

func (w *securityWatch) reportFiles(rep filecheck.Report, fresh []filecheck.Group, reported int64) {
	if len(fresh) == 0 || w.submit == nil {
		return
	}
	var named []string
	count, size := 0, 0
	for i, g := range fresh {
		// New is 0 when the run that found them was missed, for example while this service was stopped.
		n := g.New
		if n == 0 {
			n = g.Count
		}
		count += n
		one := fileGroupDetail(g, n, reported)
		if len(named) < i || len(named) == maxProgramsNamed || len(named) > 0 && size+len(one) > maxProgramText {
			continue
		}
		named, size = append(named, one), size+len(one)
	}
	detail := strings.Join(named, "; ")
	if rest := len(fresh) - len(named); rest > 0 {
		detail += "; and " + strconv.Itoa(rest) + " more folders"
	}
	w.submit(notifier.Event{Type: notifier.EventSystemFilesChanged, Detail: detail, Count: count, Time: rep.Finished,
		Subject: notifier.Subject{Area: "security", Name: notifier.EventSystemFilesChanged + " " + strconv.FormatInt(fresh[0].LastFile, 10)}})
}

// fileGroupDetail is such as "/etc: 2 changed (hosts, passwd)".
func fileGroupDetail(g filecheck.Group, n int, reported int64) string {
	var names []string
	for _, f := range g.Files {
		if f.ID > reported && len(names) < maxFilesNamed {
			names = append(names, strings.TrimPrefix(f.Path, strings.TrimSuffix(g.Folder, "/")+"/"))
		}
	}
	text := g.Folder + ": " + strconv.Itoa(n) + " " + string(g.Kind) + " (" + strings.Join(names, ", ")
	if n > len(names) {
		text += ", ..."
	}
	return text + ")"
}

// fileCheck says how the last look went and what is open, for who asks for the findings. Without the software recipe and
// without a result of it there is none.
func (w *securityWatch) fileCheck() (*control.HostFileCheck, []control.HostFileGroup) {
	if w.hooks.Files == nil || w.hooks.FilesOn == nil || !w.hooks.FilesOn() {
		return nil, nil
	}
	now := w.now()
	rep, ok, err := w.hooks.Files(now)
	if err != nil {
		w.log.Warn("the result of the look for changed system files cannot be read", "error", err)
		return &control.HostFileCheck{Unreadable: true}, nil
	}
	if !ok {
		return &control.HostFileCheck{}, nil
	}
	at := rep.Finished
	if at.IsZero() {
		at = rep.Started
	}
	age := max(now.Sub(at), 0)
	groups := make([]control.HostFileGroup, 0, len(rep.Groups))
	for _, g := range rep.Groups {
		one := control.HostFileGroup{ID: filecheck.GroupID(g.ID), Folder: maskText(g.Folder), Kind: string(g.Kind), Count: g.Count, New: g.New,
			Since: g.Since, Files: make([]control.HostFileChange, 0, len(g.Files))}
		for _, f := range g.Files {
			one.Files = append(one.Files, control.HostFileChange{ID: filecheck.FileID(f.ID), Path: maskText(f.Path), Since: f.Since})
		}
		groups = append(groups, one)
	}
	return &control.HostFileCheck{Started: rep.Started, Finished: rep.Finished, Outcome: string(rep.Outcome), Reason: string(rep.Reason),
		Baseline: rep.Baseline, Compared: rep.Compared, Explained: rep.Explained, Unread: rep.Unread, Open: rep.Open,
		AgeSeconds: int64(age / time.Second), Stale: age > programStale}, groups
}
