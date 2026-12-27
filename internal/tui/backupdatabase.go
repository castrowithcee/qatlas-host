package tui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// How a stack has its data saved consistently by the regular backup: the form field for backup.database, and the
// lines of the stack detail with the way and the state of the last dumps.

// The choices of the field, the values of backup.database as the service enforces them; the interface cannot
// import the rules. none leaves the setting out.
const (
	choiceDatabaseNone = "none"
	choiceDatabaseCmd  = "command"
	choiceDatabaseStop = "stop"
)

// databaseSetting is the stored value of a choice of the field.
func databaseSetting(choice kittui.ChoiceID) string {
	if choice == choiceDatabaseNone {
		return ""
	}
	return string(choice)
}

func backupDatabaseField(cur string) kittui.FormField {
	if cur == "" {
		cur = choiceDatabaseNone
	}
	return choiceField("database", textFieldBackupDatabase, textHintBackupDatabase, []kittui.Choice{
		choice(choiceDatabaseNone, textDatabaseNone), choice(choiceDatabaseCmd, textDatabaseCommand), choice(choiceDatabaseStop, textDatabaseStop)}, cur)
}

// databaseProblems are the refusals of the field: the command way needs the command of the stack, as the service demands.
func (m *Model) databaseProblems(r backupValues) []kittui.FormProblem {
	if r.database == choiceDatabaseCmd && len(r.command) == 0 {
		return []kittui.FormProblem{m.bad("database", textProblemDatabaseCommand)}
	}
	return nil
}

// DumpsReader reads how the stacks of a service are saved consistently; a backend without it shows no such lines.
type DumpsReader interface {
	// BackupDumps asks the service that has stack; it shows no dump content.
	BackupDumps(ctx context.Context, stack string) (control.BackupDumpsLastResult, error)
}

// BackupDumps implements DumpsReader.
func (b *ChannelBackend) BackupDumps(ctx context.Context, _ string) (res control.BackupDumpsLastResult, err error) {
	err = b.call(ctx, control.BackupDumpsLastCommand, nil, &res)
	return res, err
}

// dumpsState is the read of the dumps of the stack shown; res stays nil when it is not known.
type dumpsState struct {
	loading  bool
	res      *control.DumpStackState
	finished time.Time
}

type dumpsMsg struct {
	stack string
	gen   int
	res   control.BackupDumpsLastResult
	err   error
}

// readDumps reads how the stack shown is saved consistently; a read under way is not asked twice.
func (m *Model) readDumps() tea.Cmd {
	d := &m.detail
	b, ok := m.backend.(DumpsReader)
	if !ok || d.stack == "" || d.origin.dumps.loading {
		return nil
	}
	d.origin.dumps.loading = true
	ctx, stack, gen := m.engineCtx(d.engine), d.stack, d.gen
	return func() tea.Msg {
		res, err := b.BackupDumps(ctx, stack)
		return dumpsMsg{stack: stack, gen: gen, res: res, err: err}
	}
}

// applyTo keeps the entry of the stack; without one (a failed read, an older service) the section shows none.
func (msg dumpsMsg) applyTo(m *Model) {
	d := &m.detail
	if msg.gen != d.gen || msg.stack != d.stack {
		return
	}
	d.origin.dumps = dumpsState{}
	if msg.err != nil {
		return
	}
	for i := range msg.res.Stacks {
		if msg.res.Stacks[i].Stack == msg.stack {
			d.origin.dumps.res, d.origin.dumps.finished = &msg.res.Stacks[i], msg.res.Finished
		}
	}
}

// dumpLines say how the data of the stack is saved consistently and what the last run did for it.
func (m *Model) dumpLines(width int) []string {
	s, t := m.detail.origin.dumps.res, m.text
	if s == nil {
		return nil
	}
	way := map[string]kittui.TextID{control.DumpWayDump: textDumpWayDump, control.DumpWayCommand: textDumpWayCommand,
		control.DumpWayStop: textDumpWayStop, control.DumpWayFiles: textDumpWayFiles}[s.Way]
	if way == "" {
		return nil
	}
	style := kittui.StyleText
	var args []any // only the dump text names the databases
	switch s.Way {
	case control.DumpWayDump:
		args = []any{strings.Join(s.Kinds, ", ")}
	case control.DumpWayFiles:
		style = kittui.StyleHint
	}
	out := m.wrapped(detailIndent, style, t.Lookup(way, args...), width)
	if s.Way == control.DumpWayFiles {
		return out
	}
	at, st := m.alertTime(m.detail.origin.dumps.finished), kittui.StyleText
	var last string
	switch s.State {
	case control.DumpSaved:
		last = t.Lookup(textDumpLastSaved, at)
	case control.DumpSkipped:
		last, st = t.Lookup(textDumpLastSkipped, at), kittui.StyleWarn
	case control.DumpFailed:
		last, st = t.Lookup(textDumpLastFailed, at, s.Error), kittui.StyleFail
	default:
		last, st = t.Lookup(textDumpLastNone), kittui.StyleHint
	}
	if s.DowntimeMillis > 0 {
		last += " " + t.Lookup(textDumpDowntime, formatDuration(time.Duration(s.DowntimeMillis)*time.Millisecond))
	}
	return append(out, m.wrapped(detailIndent, st, last, width)...)
}
