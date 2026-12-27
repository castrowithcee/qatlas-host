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
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// backupFile is one file of the regular backup that an action writes.
type backupFile struct{ path, content string }

// previewContent stands in for the content of the files where a plan is only shown; the commands show it as
// <content> in any case.
const previewContent = "preview"

func (h BackupHost) preview(paths ...string) []backupFile {
	files := make([]backupFile, len(paths))
	for i, p := range paths {
		files[i] = backupFile{path: h.path(p), content: previewContent}
	}
	return files
}

// writeBackupFiles writes each file in place, or new with the owner and group of its folder: the units root:root
// 0644 in /etc/systemd/system, the settings root:qhost 0640 in /etc/qhost.
func writeBackupFiles(files []backupFile) []Command {
	cmds := make([]Command, 0, len(files))
	for _, f := range files {
		input, _ := json.Marshal(writeInput{Content: []byte(f.content)})
		cmds = append(cmds, Command{Argv: []string{stepFileWrite, f.path}, Builtin: true, Secret: input, SecretLabel: contentLabel})
	}
	return cmds
}

func checkBackupFiles(files []backupFile) error {
	for _, f := range files {
		res, err := resultOf(f.path)
		if err != nil {
			return err
		}
		if !res.Exists || res.SHA256 != sha256Hex([]byte(f.content)) {
			return fmt.Errorf("%s does not hold the new content after the change", f.path)
		}
	}
	return nil
}

// settings reads the settings of the regular backup without following a link; a missing file gives the defaults.
// A file that cannot be used refuses the change and is never overwritten.
func (h BackupHost) settings() (backuprun.Settings, error) {
	cur, err := captureFile(h.path(backuprun.SettingsPath))
	if err != nil {
		return backuprun.Settings{}, err
	}
	if !cur.Existed {
		return backuprun.NewSettings(), nil
	}
	s, err := backuprun.ParseSettings(cur.Content)
	if err != nil {
		return backuprun.Settings{}, Refusef("%v; it is not overwritten, fix it or move it aside", err)
	}
	return s, nil
}

func (h BackupHost) settingsFile(s backuprun.Settings) (backupFile, error) {
	data, err := s.Marshal()
	return backupFile{path: h.path(backuprun.SettingsPath), content: string(data)}, err
}

// target is the target the settings s name, from the list of the targets.
func (h BackupHost) target(s backuprun.Settings) (backuptarget.Target, error) {
	st, err := readBackupTargets()
	if err != nil {
		return backuptarget.Target{}, err
	}
	t, ok := st.Targets[s.Target]
	if !ok {
		return backuptarget.Target{}, Refusef("there is no backup target %q; set one up with %s", s.Target, ActionBackupAddTarget)
	}
	return t, nil
}

// checkServiceFile makes the service unit of the weekly check for the settings s and their target t.
func (h BackupHost) checkServiceFile(s backuprun.Settings, t backuptarget.Target) (backupFile, error) {
	content, err := backuprun.CheckService(s, t)
	if err != nil {
		return backupFile{}, Refusef("%v", err)
	}
	return backupFile{path: h.path(backuprun.CheckServicePath), content: content}, nil
}

// serviceFile makes the service unit for the settings s and their target t.
func (h BackupHost) serviceFile(s backuprun.Settings, t backuptarget.Target) (backupFile, error) {
	packages := backuprun.PackageList(pkgmgr.BackendName(h.Env))
	if packages == nil {
		return backupFile{}, Refusef("this host has no supported package manager, so the backup cannot save the list of its packages")
	}
	content, err := backuprun.Service(s, t, packages)
	if err != nil {
		return backupFile{}, Refusef("%v", err)
	}
	return backupFile{path: h.path(backuprun.ServicePath), content: content}, nil
}

func (h BackupHost) planSettings(args []string, _ []byte) (Plan, error) {
	s, err := backuprun.NewSettings().ApplyArgs(args)
	if err != nil {
		return Plan{}, Argf("%v", err)
	}
	var files []backupFile
	reload := Command{Argv: []string{"systemctl", "daemon-reload"}}
	return Plan{
		Sentence:      settingsSentence(s),
		Commands:      append(writeBackupFiles(h.preview(backuprun.SettingsPath, backuprun.ServicePath, backuprun.CheckServicePath)), reload),
		NotReversible: "the settings are changed again with " + ActionBackupSettings,
		Capture: func(context.Context) (json.RawMessage, error) {
			var made error
			files, made = h.settingsFiles(args)
			return nil, made
		},
		Resolve: func(context.Context) ([]Command, error) {
			if len(files) == 1 {
				return writeBackupFiles(files), nil
			}
			return append(writeBackupFiles(files), reload), nil
		},
		Check: func(context.Context) error { return checkBackupFiles(files) },
	}, nil
}

// settingsFiles makes the settings with the choices of args and, while the backup is switched on, its service.
func (h BackupHost) settingsFiles(args []string) ([]backupFile, error) {
	cur, err := h.settings()
	if err != nil {
		return nil, err
	}
	next, err := cur.ApplyArgs(args)
	if err != nil {
		return nil, err
	}
	settings, err := h.settingsFile(next)
	if err != nil {
		return nil, err
	}
	if _, err := os.Lstat(h.path(backuprun.ServicePath)); errors.Is(err, fs.ErrNotExist) {
		return []backupFile{settings}, nil
	}
	t, err := h.target(next)
	if err != nil {
		return nil, err
	}
	service, err := h.serviceFile(next, t)
	if err != nil {
		return nil, err
	}
	check, err := h.checkServiceFile(next, t)
	if err != nil {
		return nil, err
	}
	return []backupFile{settings, service, check}, nil
}

func settingsSentence(s backuprun.Settings) string {
	list := func(paths []string, none string) string {
		if len(paths) == 0 {
			return none
		}
		return strings.Join(paths, ", ")
	}
	return fmt.Sprintf("Change the settings of the regular backup: besides its standard scope it also saves %s, it also leaves "+
		"out %s, and it keeps the last snapshot of each of %d days, %d weeks and %d months. The weekly check reads %d%% of "+
		"the data and restores %d random files. Write them to %s and, while the backup is switched on, its service %s and the "+
		"service %s of the check, which the next run uses.",
		list(s.Include, "nothing"), list(s.Exclude, "nothing beyond the fixed exclusions"), s.Keep.Daily, s.Keep.Weekly,
		s.Keep.Monthly, s.CheckData(), s.CheckFileCount(), backuprun.SettingsPath, backuprun.ServicePath, backuprun.CheckServicePath)
}

// Reschedule writes the timer of the regular backup with the new time of its place, reloads systemd and
// restarts the timer. While the backup is switched off nothing changes and set is false. It runs as root, from the
// command that changed the schedule.
func (h BackupHost) Reschedule(ctx context.Context, days []string, start int, zone string) (set bool, err error) {
	calendar, err := pkgmgr.OnCalendar(days, start, zone)
	if err != nil {
		return false, err
	}
	if !h.TimerExists() {
		return false, nil
	}
	return true, retime(ctx, h.Env, h.path(backuprun.TimerPath), backuprun.Timer(calendar), backuprun.TimerUnit, calendar)
}

// WritesService reports whether content is what this version writes to path for the settings and the target that are here:
// the service of the regular backup or that of its weekly check.
func (h BackupHost) WritesService(path string, content []byte) bool {
	build := map[string]func(backuprun.Settings, backuptarget.Target) (backupFile, error){
		backuprun.ServicePath: h.serviceFile, backuprun.CheckServicePath: h.checkServiceFile}[path]
	if build == nil {
		return false
	}
	s, err := h.settings()
	if err != nil {
		return false
	}
	t, err := h.target(s)
	if err != nil {
		return false
	}
	f, err := build(s, t)
	return err == nil && f.content == string(content)
}
