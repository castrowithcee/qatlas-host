package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// The actions of the regular backup of the host (internal/host/backuprun). qhost writes a service and a timer of
// systemd from the templates of backuprun, and the system runs the backup; qhost never does. backup.enable and
// backup.run can be proposed: they take no free content.
const (
	// ActionBackupEnable switches the regular backup on to a target at the time of the backup place of the
	// schedule: <target> <weekdays> <HH:MM> <zone>, built by BackupEnableArgs.
	ActionBackupEnable = "backup.enable"
	// ActionBackupDisable switches it off: it removes the service and the timer.
	ActionBackupDisable = "backup.disable"
	// ActionBackupSettings changes what the backup saves and leaves out and how long it keeps snapshots; its
	// arguments are backuprun.Settings.Args.
	ActionBackupSettings = "backup.settings"
	// ActionBackupRun starts a backup now, out of its place.
	ActionBackupRun = "backup.run"
)

// BackupHost is the host the regular backup is set up on. Tests point it at an invented one.
type BackupHost struct {
	// Root is put in front of the paths of the units and the settings; empty is the real root.
	Root string
	// Env reads the package manager of the host and runs systemctl in the checks and when the schedule changes.
	Env pkgmgr.Env
	// Services reads the state of the units of the backup; the zero value reads the real host.
	Services hostservices.Reader
}

// DefaultBackupHost is the real host.
func DefaultBackupHost() BackupHost { return BackupHost{Env: pkgmgr.SystemEnv()} }

func (h BackupHost) path(p string) string { return h.Root + p }

// TimerExists reports whether the regular backup is switched on: the timer qhost writes exists.
func (h BackupHost) TimerExists() bool {
	_, err := os.Lstat(h.path(backuprun.TimerPath))
	return err == nil
}

// BackupEnableArgs builds the arguments of ActionBackupEnable: the target and the weekdays, the start (minutes
// after midnight) and the zone of the backup place of the schedule.
func BackupEnableArgs(target string, days []string, start int, zone string) []string {
	return []string{target, strings.Join(days, ","), fmt.Sprintf("%02d:%02d", start/60, start%60), zone}
}

// RegisterBackupRunActions adds the actions of the regular backup on the host h.
func RegisterBackupRunActions(r *Registry, h BackupHost) error {
	for _, d := range []Definition{
		{ID: ActionBackupEnable, Plan: h.planEnable},
		{ID: ActionBackupDisable, Plan: h.planDisable},
		{ID: ActionBackupSettings, Plan: h.planSettings},
		{ID: ActionBackupRun, Plan: h.planRun},
		{ID: ActionBackupRemoveTarget, Plan: func(args []string, _ []byte) (Plan, error) {
			if len(args) != 1 || !backuptarget.ValidName(args[0]) {
				return Plan{}, Argf("the action takes the name of a backup target: 1 to 32 lowercase letters, digits and dashes")
			}
			return h.planBackupRemove(args[0])
		}},
		{ID: ActionBackupAdopt, WantsSecret: true, LooksWithoutSecret: true, PreviewSecret: backupPreviewSecret, Plan: h.planAdopt, Inverse: h.inverseAdopt, CutOff: cutOff(h.cutOffAdopt)},
	} {
		if err := r.Register(d); err != nil {
			return err
		}
	}
	return nil
}

// parseEnable reads the arguments of backup.enable into the target and the OnCalendar value of the timer.
func parseEnable(args []string) (target, calendar string, err error) {
	if len(args) != 4 || !backuptarget.ValidName(args[0]) {
		return "", "", Argf("%s takes the name of a backup target, the weekdays, the start time HH:MM and the time zone", ActionBackupEnable)
	}
	m := startArg.FindStringSubmatch(args[2])
	if m == nil {
		return "", "", Argf("the start time must be HH:MM on the 24-hour clock")
	}
	var hour, min int
	fmt.Sscanf(m[1]+" "+m[2], "%d %d", &hour, &min)
	if calendar, err = pkgmgr.OnCalendar(strings.Split(args[1], ","), hour*60+min, args[3]); err != nil {
		return "", "", Argf("%v", err)
	}
	return args[0], calendar, nil
}

// planEnable reads nothing from the host, so that a proposal is checked without root: the content of the files
// is made from the list of the targets, the settings and the package manager once the change runs.
func (h BackupHost) planEnable(args []string, _ []byte) (Plan, error) {
	target, calendar, err := parseEnable(args)
	if err != nil {
		return Plan{}, err
	}
	var files []backupFile
	return Plan{
		Sentence: fmt.Sprintf("Switch on the regular backup of the host to the backup target %s at %s (systemd time): write the "+
			"service %s and the timer %s and start the timer. The system then runs the tool of the target, restic or borg, as root in a sandbox that reads "+
			"everything, writes only its cache, its result %s and, for a folder on the host, the folder of the target, and reaches only the target; qhost does not run the backup. "+
			"Before it, two steps run qhost as root outside the sandbox: %s lets every deploy service dump the databases of its stacks, and %s writes a description of the host (system, hardware, software, accounts, network, without a secret) into the saved data; a failed step does not stop the backup. "+
			"Once a week, never beside a backup, a second service %s with the timer %s checks the backups: it reads a part of the "+
			"data from the target (borg checks all of it where it lies), restores a few random files of the last snapshot into a private folder, verifies them and "+
			"deletes them, in a sandbox that writes only its own folders and its result %s. "+
			"The choice of the target is kept in %s.", target, calendar, backuprun.ServicePath, backuprun.TimerPath,
			backuprun.ResultPath, strings.Join(backuprun.DumpsCommand, " "), strings.Join(backuprun.DescribeCommand[len(backuprun.DescribeCommand)-3:], " "), backuprun.CheckServicePath, backuprun.CheckTimerPath, backuprun.CheckResultPath, backuprun.SettingsPath),
		Commands: h.enableCommands(h.preview(backuprun.ServicePath, backuprun.TimerPath, backuprun.SettingsPath,
			backuprun.CheckServicePath, backuprun.CheckTimerPath)),
		NotReversible: "it is switched off again with " + ActionBackupDisable,
		Capture: func(context.Context) (json.RawMessage, error) {
			var made error
			files, made = h.enableFiles(target, calendar)
			return nil, made
		},
		Resolve: func(context.Context) ([]Command, error) { return h.enableCommands(files), nil },
		Check: func(ctx context.Context) error {
			if err := checkBackupFiles(files); err != nil {
				return err
			}
			return timerAt(ctx, h.Env, backuprun.TimerUnit, calendar)
		},
	}, nil
}

func (h BackupHost) enableCommands(files []backupFile) []Command {
	return append(writeBackupFiles(files),
		Command{Argv: []string{"systemctl", "daemon-reload"}},
		Command{Argv: []string{"systemctl", "enable", "--", backuprun.TimerUnit}},
		Command{Argv: []string{"systemctl", "restart", "--", backuprun.TimerUnit}},
		Command{Argv: []string{"systemctl", "enable", "--now", "--", backuprun.CheckTimerUnit}})
}

// enableFiles makes the service, the timer and the settings with the target chosen.
func (h BackupHost) enableFiles(target, calendar string) ([]backupFile, error) {
	s, err := h.settings()
	if err != nil {
		return nil, err
	}
	s.Target = target
	t, err := h.target(s)
	if err != nil {
		return nil, err
	}
	return h.filesWith(s, t, calendar)
}

// filesWith makes the service, the timer and the settings for the settings s and their target t.
func (h BackupHost) filesWith(s backuprun.Settings, t backuptarget.Target, calendar string) ([]backupFile, error) {
	service, err := h.serviceFile(s, t)
	if err != nil {
		return nil, err
	}
	settings, err := h.settingsFile(s)
	if err != nil {
		return nil, err
	}
	check, err := h.checkServiceFile(s, t)
	if err != nil {
		return nil, err
	}
	return []backupFile{service, {path: h.path(backuprun.TimerPath), content: backuprun.Timer(calendar)}, settings, check,
		{path: h.path(backuprun.CheckTimerPath), content: backuprun.CheckTimer()}}, nil
}

func (h BackupHost) planDisable(args []string, _ []byte) (Plan, error) {
	if len(args) != 0 {
		return Plan{}, Argf("%s takes no arguments", ActionBackupDisable)
	}
	paths := []string{h.path(backuprun.TimerPath), h.path(backuprun.ServicePath),
		h.path(backuprun.CheckTimerPath), h.path(backuprun.CheckServicePath)}
	return Plan{
		Sentence: fmt.Sprintf("Switch off the regular backup of the host: stop and disable the timer %s and delete it and the "+
			"service %s, and do the same for the weekly check, its timer %s and its service %s. A backup or a check that runs "+
			"now still ends. The settings in %s, the backup targets and the snapshots at the targets stay.",
			backuprun.TimerUnit, backuprun.ServicePath, backuprun.CheckTimerUnit, backuprun.CheckServicePath, backuprun.SettingsPath),
		Commands: []Command{
			{Argv: []string{"systemctl", "disable", "--now", "--", backuprun.TimerUnit, backuprun.CheckTimerUnit}},
			{Argv: append([]string{"rm", "-f", "--"}, paths...)},
			{Argv: []string{"systemctl", "daemon-reload"}},
		},
		NotReversible: "it is switched on again with " + ActionBackupEnable,
		Capture:       func(context.Context) (json.RawMessage, error) { return nil, h.requireEnabled() },
		Check: func(context.Context) error {
			for _, p := range paths {
				if _, err := os.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
					return fmt.Errorf("%s is still there after the change", p)
				}
			}
			return nil
		},
	}, nil
}

func (h BackupHost) planRun(args []string, _ []byte) (Plan, error) {
	if len(args) != 0 {
		return Plan{}, Argf("%s takes no arguments", ActionBackupRun)
	}
	return Plan{
		Sentence: fmt.Sprintf("Start the regular backup of the host now, out of its place: systemd starts %s, which waits for "+
			"its turn among the heavy tasks of the host, saves the scope with the tool of the target and then removes the snapshots beyond "+
			"the retention. It runs in the background; its result appears in %s.", backuprun.ServiceUnit, backuprun.ResultPath),
		Commands:      []Command{{Argv: []string{"systemctl", "start", "--no-block", "--", backuprun.ServiceUnit}}},
		NotReversible: "a backup that started adds a snapshot and removes the snapshots beyond the retention",
		Capture:       func(context.Context) (json.RawMessage, error) { return nil, h.requireEnabled() },
	}, nil
}

func (h BackupHost) requireEnabled() error {
	if !h.TimerExists() {
		return Refusef("the regular backup is not switched on; switch it on with %s", ActionBackupEnable)
	}
	return nil
}
