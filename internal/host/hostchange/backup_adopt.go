package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"regexp"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/backupforeign"
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// ActionBackupAdopt takes over a backup that exists without qhost (internal/backupforeign): it sets up a backup target
// with the key the backup has used so far, once its tool opened the repository with it, switches the regular backup on
// to that target and switches off what started the old backup. It cannot be proposed: it needs the key.
const ActionBackupAdopt = "backup.adopt"

// adoptTools are the tools whose backups a target of qhost can take over, each with the tool of the target that keeps
// its repository.
var adoptTools = map[string]backuptarget.Tool{"restic": backuptarget.ToolRestic, "resticprofile": backuptarget.ToolRestic,
	"borg": backuptarget.ToolBorg, "borgmatic": backuptarget.ToolBorg}

// AdoptTool is the tool of the target that takes over a backup found with the tool; false for a tool qhost cannot take
// over.
func AdoptTool(tool string) (backuptarget.Tool, bool) {
	t, ok := adoptTools[tool]
	return t, ok
}

var (
	findingID = regexp.MustCompile(`^[0-9a-f]{12}$`)
	timerName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9:_.@\\-]*\.timer$`)
)

// adoptUnits are the unit files of the regular backup, each with its timer unit or "" for a service.
var adoptUnits = []struct{ path, timer string }{
	{backuprun.ServicePath, ""}, {backuprun.TimerPath, backuprun.TimerUnit},
	{backuprun.CheckServicePath, ""}, {backuprun.CheckTimerPath, backuprun.CheckTimerUnit},
}

// adoption is the backup that backup.adopt takes over and the target it becomes.
type adoption struct {
	id, tool, trigger, source string
	name, calendar            string
	target                    backuptarget.Target
}

// adoptState is the journaled state of backup.adopt: what the change made, so that its undo takes back only that. Files
// are the unit files it wrote, Timer the old timer it disabled and Cron the cron file whose line of the backup ID it
// commented out.
type adoptState struct {
	Target string   `json:"target"`
	ID     string   `json:"id"`
	Files  []string `json:"files,omitempty"`
	Timer  string   `json:"timer,omitempty"`
	Cron   string   `json:"cron,omitempty"`
	// Open is what cutOffAdopt needs where the change did not finish, before Seal knows the rest.
	Open *adoptOpen `json:"open,omitempty"`
	Cut  bool       `json:"cut,omitempty"`
}

// adoptOpen is what starts the old backup, whether that was a timer that is enabled, and the unit files of qhost before.
type adoptOpen struct {
	Trigger string          `json:"trigger"`
	Source  string          `json:"source"`
	Enabled bool            `json:"enabled,omitempty"`
	Units   map[string]bool `json:"units,omitempty"`
}

// BackupAdoptArgs builds the arguments of ActionBackupAdopt: the id, tool, trigger and source of the finding f, the
// name of the new target, the weekdays, start (minutes after midnight) and zone of the backup place of the schedule,
// and the kind and settings of the target. The target gets the tool of the finding: borg for borg and borgmatic.
func BackupAdoptArgs(f backupforeign.Finding, name string, days []string, start int, zone string, t backuptarget.Target) []string {
	if tool, ok := adoptTools[f.Tool]; ok {
		t.Tool = ""
		if tool == backuptarget.ToolBorg {
			t.Tool = tool
		}
	}
	args := append([]string{f.ID, f.Tool, f.Trigger, f.Source}, BackupEnableArgs(name, days, start, zone)...)
	return append(args, t.Args()...)
}

func parseAdopt(args []string) (adoption, error) {
	if len(args) < 9 || !findingID.MatchString(args[0]) {
		return adoption{}, Argf("%s takes the id, tool, trigger and source of a backup that qhost found, the name of the new "+
			"target, the weekdays, the start time HH:MM, the time zone and the kind and settings of the target", ActionBackupAdopt)
	}
	a := adoption{id: args[0], tool: args[1], trigger: args[2], source: args[3]}
	tool, ok := adoptTools[a.tool]
	if !ok {
		return adoption{}, Argf("unknown backup tool %q", a.tool)
	}
	if err := checkTrigger(a.trigger, a.source); err != nil {
		return adoption{}, err
	}
	var err error
	if a.name, a.calendar, err = parseEnable(args[4:8]); err != nil {
		return adoption{}, err
	}
	if a.target, err = backuptarget.ParseArgs(args[8], args[9:]); err != nil {
		return adoption{}, Argf("%v", err)
	}
	if a.target.Program() != tool {
		return adoption{}, Argf("a backup with %s is taken over by a target with the tool %s", a.tool, tool)
	}
	return a, nil
}

// checkTrigger checks that source is what the trigger names: a timer unit, a cron file Detect reads or a file.
func checkTrigger(trigger, source string) error {
	var ok bool
	switch trigger {
	case backupforeign.TriggerTimer:
		ok = timerName.MatchString(source)
	case backupforeign.TriggerCron:
		ok = backupforeign.IsCronFile(source)
	case backupforeign.TriggerConfigFile:
		ok = path.IsAbs(source) && path.Clean(source) == source
	default:
		return Argf("unknown trigger %q", trigger)
	}
	if !ok {
		return Argf("the source %q does not fit the trigger %s", source, trigger)
	}
	return nil
}

// planAdopt reads nothing from the host: Capture finds the backup again, as root, and makes the unit files.
func (h BackupHost) planAdopt(args []string, secret []byte) (Plan, error) {
	a, err := parseAdopt(args)
	if err != nil {
		return Plan{}, err
	}
	in, err := backuptarget.ParseExistingInput(secret)
	if err != nil {
		return Plan{}, Argf("%v", err)
	}
	access, err := backuptarget.AccessContent(a.target, in.Access)
	if err != nil {
		return Plan{}, Argf("%v", err)
	}
	kept, keep, err := keepNewKey(a.name)
	if err != nil {
		return Plan{}, err
	}
	setup := append(targetCommands(a.name, a.target, in.Key, access, "adopt", openToAdopt), keep...)
	commands := func(files []backupFile) []Command {
		return slices.Concat(setup, h.enableCommands(files), a.offCommands())
	}
	var files []backupFile
	var before map[string]bool
	wasEnabled := false
	return Plan{
		Sentence: a.sentence() + kept,
		Commands: commands(h.preview(backuprun.ServicePath, backuprun.TimerPath, backuprun.SettingsPath,
			backuprun.CheckServicePath, backuprun.CheckTimerPath)),
		Redact: append(in.Secrets(), access),
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if files, err = h.adoptFiles(a); err != nil {
				return nil, err
			}
			before = h.unitFiles()
			wasEnabled = a.trigger == backupforeign.TriggerTimer && h.unitEnabled(ctx, a.source)
			return json.Marshal(adoptState{Target: a.name, ID: a.id,
				Open: &adoptOpen{Trigger: a.trigger, Source: a.source, Enabled: wasEnabled, Units: before}})
		},
		Resolve: func(context.Context) ([]Command, error) { return commands(files), nil },
		Seal: func(ctx context.Context) (json.RawMessage, error) {
			return json.Marshal(h.adoptedState(ctx, a, before, wasEnabled))
		},
		Check:  func(ctx context.Context) error { return h.checkAdopt(ctx, a, files) },
		Notice: func() string { return notKeptNotice(a.name) },
	}, nil
}

func (a adoption) sentence() string {
	old := map[string]string{
		backupforeign.TriggerTimer: "stop and disable its timer " + a.source + " with systemctl disable --now; its unit files stay",
		backupforeign.TriggerCron: fmt.Sprintf("comment out its one line in %s with the mark %q in front, so cron no longer starts it; "+
			"the rest of the file stays", a.source, cronMark(a.id)),
		backupforeign.TriggerConfigFile: "leave its configuration file " + a.source + " as it is, since qhost found nothing that starts it",
	}[a.trigger]
	open, kept := "restic cat config", "its snapshots stay"
	if a.target.Program() == backuptarget.ToolBorg {
		open = "borg list, which opens only a repository that keeps its key inside and is encrypted (repokey)"
		kept = "its archives stay, and the retention and the lists of qhost touch only the archives whose names start with " +
			backuptarget.Tag + "-"
	}
	return fmt.Sprintf("Take over the backup %s with %s, started by %s %s: encrypt the key you typed and the access with "+
		"systemd-creds into %s as the backup target %s with %s at %s, open the repository with %s to check the key, "+
		"add the target to %s, switch the regular backup of the host on to it at %s (systemd time) as %s does, with the "+
		"service %s, the timer %s and the weekly check, and %s. If the repository does not open, the encrypted files are "+
		"removed again and nothing else changes. From then on the repository receives the scope of the regular backup of "+
		"qhost; %s. Nothing secret is written in plain text.", a.id, a.tool, a.trigger, a.source,
		backuptarget.CredentialDir, a.name, a.target.Program(), a.target.Repository(), open, backuptarget.FilePath, a.calendar,
		ActionBackupEnable, backuprun.ServicePath, backuprun.TimerPath, old, kept)
}

// borgOpenScript runs the open command and, when it fails because the repository keeps its key in a file (keyfile) or
// is not encrypted, says first that qhost takes over only a repository with its key inside, before what borg printed.
// The text is fixed; the command comes as arguments.
const borgOpenScript = `out=$("$@" 2>&1); rc=$?; if [ "$rc" -ne 0 ]; then case "$out" in ` +
	`*"No key file"*) echo "qhost takes over only a borg repository that keeps its key inside (repokey); this one keeps it in a key file (keyfile).";; ` +
	`*"unencrypted repository"*) echo "qhost takes over only an encrypted borg repository (repokey); this one is not encrypted.";; ` +
	`esac; fi; printf '%s\n' "$out"; exit "$rc"`

// openToAdopt opens the repository with its key and changes nothing; for borg it explains a repository qhost cannot
// take over.
func openToAdopt(r backuptarget.Repo) []string {
	if r.Target.Program() != backuptarget.ToolBorg {
		return r.Open()
	}
	return append([]string{"/bin/sh", "-c", borgOpenScript, "borg-open"}, r.Open()...)
}

// offCommands switch off what started the old backup; a configuration file stays as it is.
func (a adoption) offCommands() []Command {
	switch a.trigger {
	case backupforeign.TriggerTimer:
		return []Command{{Argv: []string{"systemctl", "disable", "--now", "--", a.source}}}
	case backupforeign.TriggerCron:
		return []Command{{Argv: []string{stepBackupCron, cronOff, a.source, a.id}, Builtin: true}}
	}
	return nil
}

// adoptFiles refuses what the change may not take over and makes the unit files with the new target.
func (h BackupHost) adoptFiles(a adoption) ([]backupFile, error) {
	if err := refuseTakenTarget(a.name); err != nil {
		return nil, err
	}
	if h.TimerExists() {
		return nil, Refusef("the regular backup of qhost is switched on already; switch it off with %s before it takes over another backup", ActionBackupDisable)
	}
	if err := h.requireFinding(a); err != nil {
		return nil, err
	}
	s, err := h.settings()
	if err != nil {
		return nil, err
	}
	s.Target = a.name
	return h.filesWith(s, a.target, a.calendar)
}

// requireFinding refuses a backup that is no longer found as it was when the change was asked for.
func (h BackupHost) requireFinding(a adoption) error {
	root := h.Root
	if root == "" {
		root = "/"
	}
	for _, f := range backupforeign.Detect(root).Findings {
		if f.ID == a.id && f.Tool == a.tool && f.Trigger == a.trigger && f.Source == a.source {
			return nil
		}
	}
	return Refusef("the backup %s is no longer found as it was: it was changed or removed. Run 'qhost backup found' again", a.id)
}

func (h BackupHost) unitEnabled(ctx context.Context, unit string) bool {
	_, err := h.Env.Run(ctx, "systemctl", "is-enabled", "--quiet", "--", unit)
	return err == nil
}

// unitFiles lists the unit files of the regular backup that exist.
func (h BackupHost) unitFiles() map[string]bool {
	out := map[string]bool{}
	for _, u := range adoptUnits {
		if _, err := os.Lstat(h.path(u.path)); err == nil {
			out[u.path] = true
		}
	}
	return out
}

// adoptedState records what the commands that ran made: the unit files that are new, the old timer when it was enabled
// and no longer is, and the cron file when its line carries the mark.
func (h BackupHost) adoptedState(ctx context.Context, a adoption, before map[string]bool, wasEnabled bool) adoptState {
	st := adoptState{Target: a.name, ID: a.id}
	now := h.unitFiles()
	for _, u := range adoptUnits {
		if now[u.path] && !before[u.path] {
			st.Files = append(st.Files, u.path)
		}
	}
	if wasEnabled && !h.unitEnabled(ctx, a.source) {
		st.Timer = a.source
	}
	if a.trigger == backupforeign.TriggerCron && h.cronMarked(a.source, a.id) {
		st.Cron = a.source
	}
	return st
}

// cutOffAdopt completes the state of a change that did not finish and leaves out what its undo took back already.
func (h BackupHost) cutOffAdopt(ctx context.Context, st *adoptState) error {
	if o := st.Open; o != nil {
		if checkTrigger(o.Trigger, o.Source) != nil {
			return errors.New("the recorded state of the backup taken over is not usable")
		}
		*st = h.adoptedState(ctx, adoption{id: st.ID, name: st.Target, trigger: o.Trigger, source: o.Source}, o.Units, o.Enabled)
	}
	now := h.unitFiles()
	st.Files = slices.DeleteFunc(st.Files, func(f string) bool { return !now[f] })
	if st.Timer != "" && h.unitEnabled(ctx, st.Timer) {
		st.Timer = ""
	}
	if st.Cron != "" && !h.cronMarked(st.Cron, st.ID) {
		st.Cron = ""
	}
	st.Cut = true
	return nil
}

func (h BackupHost) checkAdopt(ctx context.Context, a adoption, files []backupFile) error {
	if err := checkBackupTarget(a.name, true); err != nil {
		return err
	}
	if err := checkBackupFiles(files); err != nil {
		return err
	}
	if err := timerAt(ctx, h.Env, backuprun.TimerUnit, a.calendar); err != nil {
		return err
	}
	switch {
	case a.trigger == backupforeign.TriggerTimer && h.unitEnabled(ctx, a.source):
		return fmt.Errorf("the timer %s is still enabled after the change", a.source)
	case a.trigger == backupforeign.TriggerCron && !h.cronMarked(a.source, a.id):
		return fmt.Errorf("the line of the backup %s in %s is not switched off after the change", a.id, a.source)
	}
	return nil
}

// valid checks the recorded state, which names the units and files its undo acts on.
func (st adoptState) valid() bool {
	for _, f := range st.Files {
		if !slices.ContainsFunc(adoptUnits, func(u struct{ path, timer string }) bool { return u.path == f }) {
			return false
		}
	}
	return backuptarget.ValidName(st.Target) && findingID.MatchString(st.ID) &&
		(st.Timer == "" || timerName.MatchString(st.Timer)) && (st.Cron == "" || backupforeign.IsCronFile(st.Cron))
}

// inverseAdopt gives the backup back to what started it before and removes what the change made: the unit files it
// wrote and the target with its encrypted key and access. The repository and the settings stay.
func (h BackupHost) inverseAdopt(prev json.RawMessage) (Plan, error) {
	var st adoptState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	if !st.valid() {
		return Plan{}, errors.New("the recorded state of the backup taken over is not usable")
	}
	var cmds []Command
	old := "nothing that qhost switched off needs to start again"
	switch {
	case st.Timer != "":
		cmds = append(cmds, Command{Argv: []string{"systemctl", "enable", "--now", "--", st.Timer}})
		old = "enable and start the old timer " + st.Timer + " again"
	case st.Cron != "":
		cmds = append(cmds, Command{Argv: []string{stepBackupCron, cronOn, st.Cron, st.ID}, Builtin: true})
		old = "remove the mark of qhost from the line of the old backup in " + st.Cron + ", so cron starts it again"
	}
	cmds = append(cmds, h.removeUnitCommands(st.Files)...)
	if st.Cut && len(st.Files) == 0 { // systemd may not have learned yet that they are gone
		cmds = append(cmds, Command{Argv: []string{"systemctl", "daemon-reload"}})
	}
	cmds = append(cmds, removeBackupCommands(st.Target)...)
	return Plan{
		Sentence: fmt.Sprintf("Give the backup %s back to what started it before: %s, switch off the regular backup of qhost and "+
			"delete the units this change wrote, and remove the backup target %s with its encrypted key, the copies of it for control stations and its access. The "+
			"repository with its snapshots and the settings in %s stay.", st.ID, old, st.Target, backuprun.SettingsPath),
		Commands: cmds,
		Check: func(context.Context) error {
			if st.Cron != "" && h.cronMarked(st.Cron, st.ID) {
				return fmt.Errorf("the line of the backup %s in %s is still switched off", st.ID, st.Cron)
			}
			return checkBackupTarget(st.Target, false)
		},
	}, nil
}

// removeUnitCommands stop and delete the unit files of the regular backup in files; none gives no command.
func (h BackupHost) removeUnitCommands(files []string) []Command {
	if len(files) == 0 {
		return nil
	}
	var timers, paths []string
	for _, u := range adoptUnits {
		if slices.Contains(files, u.path) {
			paths = append(paths, h.path(u.path))
			if u.timer != "" {
				timers = append(timers, u.timer)
			}
		}
	}
	var cmds []Command
	if len(timers) > 0 {
		cmds = append(cmds, Command{Argv: append([]string{"systemctl", "disable", "--now", "--"}, timers...)})
	}
	return append(cmds, Command{Argv: append([]string{"rm", "-f", "--"}, paths...)}, Command{Argv: []string{"systemctl", "daemon-reload"}})
}
