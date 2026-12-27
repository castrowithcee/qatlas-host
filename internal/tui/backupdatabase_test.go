package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// dumpsBackend answers the dumps of the stack demo-stack over a fake backend.
type dumpsBackend struct {
	*fakeBackend
	res control.BackupDumpsLastResult
}

func (d dumpsBackend) BackupDumps(context.Context, string) (control.BackupDumpsLastResult, error) {
	return d.res, nil
}

func dumpsModel(t *testing.T, st control.DumpStackState) *Model {
	return dumpsModelIn(t, "en", st)
}

func dumpsModelIn(t *testing.T, lang string, st control.DumpStackState) *Model {
	st.Stack = "demo-stack"
	b := dumpsBackend{demoBackend(), control.BackupDumpsLastResult{Finished: at(30, 3, 10), Stacks: []control.DumpStackState{st}}}
	m := newTestModel(t, goldenLangs[lang], b, wideWidth, detailRows)
	send(m, "enter")
	return m
}

func TestDetailShowsHowTheDataIsSavedConsistently(t *testing.T) {
	for name, tc := range map[string]struct {
		st   control.DumpStackState
		want []string
	}{
		"dump":    {control.DumpStackState{Way: control.DumpWayDump, Kinds: []string{"mariadb"}, State: control.DumpSaved}, []string{"dump of its database (mariadb)", "Last run 2026-10-30 03:10: saved."}},
		"command": {control.DumpStackState{Way: control.DumpWayCommand, State: control.DumpFailed, Error: "exit status 2"}, []string{"backup command of the stack", "failed (exit status 2)"}},
		"stop":    {control.DumpStackState{Way: control.DumpWayStop, State: control.DumpSaved, DowntimeMillis: 4000}, []string{"short stop", "Down for 4s."}},
		"files":   {control.DumpStackState{Way: control.DumpWayFiles}, []string{"saves its files as they are"}},
		"no run":  {control.DumpStackState{Way: control.DumpWayStop}, []string{"No run yet"}},
	} {
		t.Run(name, func(t *testing.T) {
			m := dumpsModel(t, tc.st)
			send(m, "end") // the lines are the last of the detail
			contains(t, m, tc.want...)
		})
	}
}

func TestDetailShowsEveryDumpWayWithoutAFormatError(t *testing.T) {
	for lang := range goldenLangs {
		for way, tc := range map[string]struct {
			id    kittui.TextID
			kinds []string
		}{
			control.DumpWayDump:    {textDumpWayDump, []string{"mariadb", "redis"}},
			control.DumpWayCommand: {textDumpWayCommand, nil},
			control.DumpWayStop:    {textDumpWayStop, nil},
			control.DumpWayFiles:   {textDumpWayFiles, nil},
		} {
			t.Run(lang+"/"+way, func(t *testing.T) {
				m := dumpsModelIn(t, lang, control.DumpStackState{Way: way, Kinds: tc.kinds})
				want := strings.Replace(m.text.Lookup(tc.id), "%s", "mariadb, redis", 1)
				got := strings.Join(strings.Fields(ansi.Strip(strings.Join(m.dumpLines(wideWidth), " "))), " ")
				if !strings.HasPrefix(got, want) || strings.Contains(got, "%!") {
					t.Errorf("got %q, want it to start with %q", got, want)
				}
			})
		}
	}
}

func TestBackupFormOffersTheDatabaseWaysAndNeedsTheCommandForOwnCommand(t *testing.T) {
	b := backupBackend()
	s := b.stackSettings["demo-stack"]
	s.Backup.Command = nil
	b.stackSettings["demo-stack"] = s
	m := newSettingsModel(t, b)
	send(m, toDatabase...)
	contains(t, m, "none: files as they are", "It needs a command", "The stack is down meanwhile")
	send(m, "pick:next")
	contains(t, m, "own command")
	send(m, "ctrl+s")
	contains(t, m, "needs a backup command")
	if len(b.settingsSets) != 0 {
		t.Fatal("saved without a command")
	}
}

func TestBackupFormSavesTheShortStop(t *testing.T) {
	b := backupBackend()
	m := newSettingsModel(t, b)
	send(m, toDatabase...)
	send(m, "pick:next", "pick:next", "ctrl+s", "y")
	if len(b.settingsSets) != 1 || b.settingsSets[0].Settings.Backup.Database != "stop" {
		t.Fatalf("sets %+v", b.settingsSets)
	}
}

func TestChannelBackendSpeaksTheDumpsCommand(t *testing.T) {
	ctx, ep := startBackendService(t)
	_, err := NewBackend(ep).BackupDumps(ctx, "demo-stack")
	checkSpeaks(t, "dumps", err)
}
