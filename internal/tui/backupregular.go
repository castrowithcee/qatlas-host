package tui

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/backupforeign"
	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
)

// The regular backup of the host is the second page of the Backups area. It shows the result the host service reads
// from the files the backup unit leaves, and starts the changes of the unit and the timer as root through sudo.

// HostBackupReader reads the regular backup from the host service; nil leaves the page without a reading.
type HostBackupReader interface {
	Backup(ctx context.Context) (control.HostBackupResult, error)
}

// Backup implements HostBackupReader.
func (h *HostChannel) Backup(ctx context.Context) (res control.HostBackupResult, err error) {
	err = client.Do(ctx, h.endpoint, client.CallTimeout, control.HostBackupCommand, nil, &res)
	return res, err
}

// regularBackup is the page as read last, and the list of the snapshots of the language it was built for.
type regularBackup struct {
	// src reads the regular backup; nil reads nothing, as in tests.
	src   func(context.Context) (control.HostBackupResult, error)
	res   control.HostBackupResult
	place SchedulePlace
	zone  string
	// placeProblem is why the time of the backup place is unknown.
	placeProblem string
	gen          int
	read         bool
	err          error
	// shown is the list read from a target in place of the one the last run left; nil shows the latter.
	shown *targetSnapshots
	list  *kittui.List
	lang  i18n.Lang
	// hosts says the list has the column of the host.
	hosts bool
	// foreignSrc looks for backups qhost does not run; nil looks for none, as in tests.
	foreignSrc func() backupforeign.Result
	// stackArgs names the arguments of the restore of a stack; nil offers none.
	stackArgs   func(ctx context.Context, target, snapshot, stack string) ([]string, error)
	foreign     backupforeign.Result
	foreignRead bool
}

type backupRegularMsg struct {
	gen   int
	res   control.HostBackupResult
	err   error
	sched ScheduleInfo
	// foreign is nil when the page looks for none.
	foreign *backupforeign.Result
}

// readBackupRegular reads the regular backup and the schedule off the event loop.
func (m *Model) readBackupRegular() tea.Cmd {
	r := &m.bk.reg
	if r.src == nil {
		return nil
	}
	r.gen++
	gen, src, ctx, b, fsrc := r.gen, r.src, m.ctx, m.backend, r.foreignSrc
	return func() tea.Msg {
		res, err := src(ctx)
		msg := backupRegularMsg{gen: gen, res: res, err: err, sched: readSchedule(ctx, b)}
		if fsrc != nil {
			f := fsrc()
			msg.foreign = &f
		}
		return msg
	}
}

// applyTo takes a reading; a failed one keeps what was read before.
func (msg backupRegularMsg) applyTo(m *Model) {
	r := &m.bk.reg
	if msg.gen != r.gen {
		return
	}
	r.read, r.err = true, msg.err
	if msg.foreign != nil {
		r.foreign, r.foreignRead = *msg.foreign, true
	}
	if msg.err == nil {
		r.res = msg.res
	}
	r.place, r.zone, r.placeProblem = SchedulePlace{}, msg.sched.Zone, msg.sched.Problem
	for _, p := range msg.sched.Places {
		if p.Name == placeBackup {
			r.place = p
		}
	}
	if r.place.Name == "" && r.placeProblem == "" {
		r.placeProblem = "no backup place"
	}
	m.fillBackupSnapshots()
}

// backupSnapshotList is the list of the snapshots, built again when the language changed or the snapshots turn out to be
// of several hosts; nil where the kit refused it.
func (m *Model) backupSnapshotList() *kittui.List {
	r := &m.bk.reg
	hosts := r.severalHosts()
	if r.list != nil && r.lang == m.lang && r.hosts == hosts {
		return r.list
	}
	columns := []kittui.Column{{Title: textColBkrSnapshot}, {Title: textColBkrTime, Flex: true}, {Title: textColBkrSize}, {Title: textColBkrAdded}}
	if hosts {
		columns = slices.Insert(columns, 1, kittui.Column{Title: textColBkrHost})
	}
	l, err := kittui.NewList(kittui.ListSpec{Columns: columns, Keys: listKeys(), Search: kittui.SearchNone, Empty: textBkrSnapEmpty}, m.keys, m.text)
	if err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return nil
	}
	r.list, r.lang, r.hosts = l, m.lang, hosts
	m.fillBackupSnapshots()
	return l
}

func (m *Model) fillBackupSnapshots() {
	l := m.backupSnapshotList()
	if l == nil {
		return
	}
	_, list := m.bk.reg.listed()
	items := make([]kittui.ListItem, len(list))
	for i, s := range list {
		cells := []string{kittui.Escape(s.ID), m.alertTime(s.Time), sizeCell(s.Bytes), sizeCell(s.Added)}
		if m.bk.reg.hosts {
			cells = slices.Insert(cells, 1, kittui.Escape(s.Host))
		}
		items[i] = kittui.ListItem{ID: kittui.ItemID(s.ID), Cells: cells}
	}
	if err := l.SetItems(items); err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
	}
}

// sizeCell is a size, or a dash where the tool did not report one.
func sizeCell(n int64) string {
	if n <= 0 {
		return "-"
	}
	return humanSize(n)
}

// backupPlaceText is the weekdays and time of the backup place, as 'qhost schedule show' prints them.
func (r *regularBackup) placeText() string {
	if r.placeProblem != "" {
		return ""
	}
	return strings.Join(r.place.Days, ",") + " " + r.place.Start + " " + r.zone
}

// backupRegularView draws the state of the regular backup and the list of its snapshots.
func (m *Model) backupRegularView(width, height int) string {
	r, t := &m.bk.reg, m.text
	state, style := t.Lookup(textBkrOff), kittui.StyleText
	switch {
	case r.err != nil:
		state, style = t.Lookup(textBkrUnreadState), kittui.StyleWarn
	case !r.read:
		state = t.Lookup(textBkrReadingState)
	case r.res.Enabled:
		state = t.Lookup(textBkrOn)
	}
	head := m.framed(t.Lookup(textBkrTitle), state, width, 0, func(w int) []string { return m.regularLines(w, style) })
	l := m.backupSnapshotList()
	head = append(head, m.regularSnapshotHead(width)...)
	head = head[:min(len(head), max(height-minListRows, 0))]
	if l == nil {
		return strings.Join(head, "\n")
	}
	l.SetFocused(m.focus() == kittui.ZoneRows)
	return strings.Join(append(head, m.listView(l, width, max(height-len(head), 1), len(head))), "\n")
}

// regularLines are the lines of the panel: target, time, the last run and what the Overview warns about.
func (m *Model) regularLines(width int, style kittui.TextStyle) []string {
	r, t := &m.bk.reg, m.text
	if r.err != nil {
		return m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(textBkrUnread, r.err.Error()), width)
	}
	if !r.read {
		return []string{m.line(detailIndent, kittui.StyleHint, t.Lookup(textBkrReading), width)}
	}
	target, when := t.Lookup(textBkrNoTarget), t.Lookup(textBkrNoPlace)
	if r.res.Target != "" {
		target = r.res.Target
		if tg, ok := m.bk.st.Targets[target]; ok && m.bk.read {
			target += " (" + string(tg.Program()) + ")"
		}
	}
	if p := r.placeText(); p != "" {
		when = p
	}
	out := m.wrapped(detailIndent, style, t.Lookup(textBkrTarget, target), width)
	out = append(out, m.wrapped(detailIndent, style, t.Lookup(textBkrTime, when), width)...)
	out = append(out, m.lastRunLines(width)...)
	out = append(out, m.checkLines(width)...)
	out = append(out, m.backupForeignLines(width)...)
	if n, ok := backupNoticeTexts[r.res.Notice]; ok && r.res.Enabled {
		out = append(out, m.wrapped(detailIndent, kittui.StyleWarn, m.styles.Glyph(kittui.GlyphWarning)+" "+t.Lookup(n), width)...)
	}
	// The scope comes last, so a low window cuts it and not the results.
	return append(out, m.wrapped(detailIndent, style, t.Lookup(textBkrScope, strings.Join(backuprun.DefaultInclude, ", ")), width)...)
}

// lastRunLines tell the last result: when it ended, how long it took, how much it read and added, or what failed.
func (m *Model) lastRunLines(width int) []string {
	r, t := &m.bk.reg, m.text
	last := r.res.Last
	if last == nil {
		if r.res.ResultError != "" {
			return m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textBkrResultError, r.res.ResultError), width)
		}
		return []string{m.line(detailIndent, kittui.StyleText, t.Lookup(textBkrLastNone), width)}
	}
	took := t.Lookup(textNoValue)
	if last.Seconds > 0 {
		took = formatDuration(time.Duration(last.Seconds) * time.Second)
	}
	at := m.alertTime(last.Finished)
	var dumps []string
	if len(last.DumpsFailed) > 0 {
		dumps = m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textBkrDumpsFailed, strings.Join(last.DumpsFailed, ", ")), width)
	}
	if last.OK {
		return append(m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textBkrLastOK, at, took, sizeCell(last.Bytes), sizeCell(last.Added)), width), dumps...)
	}
	step := last.FailedStep
	if step == "" {
		step = last.ServiceResult
	}
	out := m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(textBkrLastFailed, at, took, step), width)
	if last.Error != "" {
		out = append(out, m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(textBkrLastError, last.Error), width)...)
	}
	return append(out, dumps...)
}

// checkLines tell the last weekly check: when it ended, how much data it read, how many files came back intact, or the
// step that failed and the end of its error text.
func (m *Model) checkLines(width int) []string {
	r, t := &m.bk.reg, m.text
	c := r.res.Check
	if c == nil {
		if r.res.CheckError != "" {
			return m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textBkrCheckUnread, r.res.CheckError), width)
		}
		if !r.res.Enabled {
			return nil
		}
		return m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textBkrCheckNone), width)
	}
	took := t.Lookup(textNoValue)
	if c.Seconds > 0 {
		took = formatDuration(time.Duration(c.Seconds) * time.Second)
	}
	at := m.alertTime(c.Finished)
	switch {
	case !c.OK:
		step := cmp.Or(c.FailedStep, c.ServiceResult)
		if id, ok := backupCheckSteps[step]; ok {
			step = t.Lookup(id)
		}
		out := m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(textBkrCheckFailed, at, took, step, c.DataPercent, c.FilesRestored, c.FilesChosen), width)
		if c.Error != "" {
			out = append(out, m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(textBkrCheckError, c.Error), width)...)
		}
		return out
	case c.Skipped:
		return m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textBkrCheckSkipped, at, took, c.DataPercent), width)
	}
	return m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textBkrCheckOK, at, took, c.DataPercent, c.FilesRestored, c.FilesChosen), width)
}

// regularSnapshotHead is the line above the list: how old the list is, why it was not refreshed and how many are left out.
func (m *Model) regularSnapshotHead(width int) []string {
	r, t := &m.bk.reg, m.text
	if r.shown != nil {
		return m.shownHead(width)
	}
	out := []string{""}
	if r.res.SnapshotsAt != nil {
		out = append(out, m.line(detailMargin, kittui.StyleHint, t.Lookup(textBkrSnapAt, m.alertTime(*r.res.SnapshotsAt)), width))
	}
	if r.res.SnapshotsError != "" {
		out = append(out, m.wrapped(detailMargin, kittui.StyleWarn, t.Lookup(textBkrSnapError, r.res.SnapshotsError), width)...)
	}
	if r.res.SnapshotsMore > 0 {
		out = append(out, m.line(detailMargin, kittui.StyleWarn, t.Lookup(textBkrSnapMore, r.res.SnapshotsMore), width))
	}
	if r.read && r.err == nil {
		out = append(out, m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textBkrSettings), width)...)
	}
	return out
}

// readBackupRegularFrom is the source of the page: the host service.
func readBackupRegularFrom(h HostBackupReader) func(context.Context) (control.HostBackupResult, error) {
	if h == nil {
		return nil
	}
	return h.Backup
}
