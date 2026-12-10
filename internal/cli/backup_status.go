package cli

import (
	"errors"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/hostservice"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
	"github.com/castrowithcee/qatlas-host/internal/window"
)

// newBackupReadCommands are status and snapshots, which read what the last run of the regular backup left through the
// host service. The service cannot open the repository, so both show the state of the last run.
func newBackupReadCommands(program *cobracli.Program, state *notRunning) []*cobra.Command {
	status := &cobra.Command{
		Use:   "status",
		Short: "Show whether the regular backup is on, its target, schedule and the result of its last run (reads only)",
		Long: "status asks the host service for the regular backup and changes nothing. It shows whether the backup is switched\n" +
			"on, its target, the time and weekdays of the backup place of the schedule and, from the result the last run left\n" +
			"in " + backuprun.ResultPath + ", when it ended, how long it took, how much it read, how much of that was new\n" +
			"data and, for a run that failed, the step that failed and the end of its error text. last_dumps_failed names the\n" +
			"databases whose dump failed before the run ('qhost backup dumps'); the run saved their files as they are. notice says what the\n" +
			"Overview warns about while the backup is on: missing (no usable result yet), failed (the last run did not end\n" +
			"well) or stale (the last result is older than the longest gap between two days of the backup place plus one\n" +
			"day). Root and administrators in the group qhost may read; run it without sudo.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			var res control.HostBackupResult
			if err := hostCall(c, state, control.HostBackupCommand, nil, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: backupStatusFields(res, backupPlaceText())})
		},
	}
	snapshots := &cobra.Command{
		Use:   "snapshots",
		Short: "List the snapshots of the regular backup as its last run saw them (reads only)",
		Long: "snapshots lists the snapshots of the regular backup, newest first, with their short ID, time, size and new data.\n" +
			"The host service cannot open the repository, since only the backup unit decrypts its key: the unit lists the\n" +
			"snapshots at the end of each run into " + backuprun.SnapshotsPath + ", so the list is as old as the last run, and a\n" +
			"warning names why a run could not refresh it. Size is what the snapshot read, new data what it added to the\n" +
			"repository; both are empty for a snapshot restic did not report them for. Root and administrators in the group\n" +
			"qhost may read; run it without sudo.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			var res control.HostBackupResult
			if err := hostCall(c, state, control.HostBackupCommand, nil, &res); err != nil {
				return err
			}
			if res.SnapshotsError != "" {
				_, _ = c.ErrOrStderr().Write([]byte("warning: the list of the snapshots was not refreshed: " + res.SnapshotsError + "\n"))
			}
			if res.SnapshotsMore > 0 {
				_, _ = c.ErrOrStderr().Write([]byte("warning: the list is not complete, the oldest snapshots are left out\n"))
			}
			rows := []output.Row{}
			for _, s := range res.Snapshots {
				row := output.Row{"id": s.ID, "time": s.Time.UTC().Format(time.RFC3339), "size": "", "new_data": ""}
				if s.Bytes > 0 {
					row["size"], row["new_data"] = bytesText(uint64(s.Bytes)), bytesText(uint64(s.Added))
				}
				rows = append(rows, row)
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{Columns: []string{"id", "time", "size", "new_data"}, Rows: rows})
		},
	}
	return []*cobra.Command{status, snapshots}
}

// backupPlaceText is the weekdays and time of the backup place, or "" when the schedule cannot be read.
func backupPlaceText() string {
	s, _, err := schedule.Read(schedulePaths())
	if err != nil {
		return ""
	}
	for _, p := range s.Places() {
		if p.Name == schedule.PlaceBackup {
			return strings.Join(p.Days.Names(), ",") + " " + window.FormatStart(p.Start) + " " + s.Zone
		}
	}
	return ""
}

func backupStatusFields(res control.HostBackupResult, place string) []output.Field {
	fields := []output.Field{{Name: "enabled", Value: res.Enabled}, {Name: "target", Value: res.Target}, {Name: "schedule", Value: place},
		{Name: "notice", Value: res.Notice}}
	last := res.Last
	if last == nil {
		return append(fields, output.Field{Name: "last_result", Value: "none"}, output.Field{Name: "last_error", Value: res.ResultError})
	}
	result := "ok"
	if !last.OK {
		result = "failed"
	}
	f := func(name string, v any) { fields = append(fields, output.Field{Name: name, Value: v}) }
	f("last_result", result)
	f("last_finished", last.Finished.UTC().Format(time.RFC3339))
	f("last_duration", durationText(last.Seconds))
	f("last_size", sizeOrEmpty(last.Bytes))
	f("last_new_data", sizeOrEmpty(last.Added))
	f("last_failed_step", last.FailedStep)
	f("last_error", last.Error)
	f("last_dumps_failed", strings.Join(last.DumpsFailed, ", "))
	f("snapshots_error", res.SnapshotsError)
	return fields
}

func sizeOrEmpty(n int64) string {
	if n <= 0 {
		return ""
	}
	return bytesText(uint64(n))
}

func durationText(seconds int64) string {
	if seconds <= 0 {
		return ""
	}
	return (time.Duration(seconds) * time.Second).String()
}

// hostBackupConfig is where the host service reads the regular backup. A result counts as too old after the longest
// gap between two days of the backup place of the schedule and a day more.
func hostBackupConfig() *hostservice.BackupConfig {
	return &hostservice.BackupConfig{ResultPath: backuprun.ResultPath, SnapshotsPath: backuprun.SnapshotsPath,
		ServicePath: backuprun.ServicePath, SettingsPath: backuprun.SettingsPath, DumpsPath: backuprun.DumpsPath,
		StaleAfter: func() (time.Duration, error) {
			s, _, err := schedule.Read(schedulePaths())
			if err != nil {
				return 0, err
			}
			for _, p := range s.Places() {
				if p.Name == schedule.PlaceBackup {
					return backuprun.StaleAfter(p.Days.Has), nil
				}
			}
			return 0, errors.New("the schedule has no backup place")
		}}
}
