package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// ActionUpdatesAutoSetup sets up the automatic updates of the system's own service at the time of a place of
// the schedule, installing the service's package when asked. Its arguments are built by AutoSetupArgs. The
// files of the system stay as they are: qhost writes its own files, which come later in the reading order.
const ActionUpdatesAutoSetup = "updates.auto-setup"

const (
	optionInstall = "install"
	wordNoReboot  = "no-reboot"
)

// WordReboot is the argument of updates.auto-setup that switches the automatic restart on.
const WordReboot = "reboot"

// AutoSetupRequest is one setup as the interface knows it.
type AutoSetupRequest struct {
	// Select is pkgmgr.SelectAll or pkgmgr.SelectSecurity.
	Select string
	Reboot bool
	// Days are the weekdays (mon..sun) on which the updates start, already moved when the place lies after
	// midnight; Start is the minute of the day and Zone the clock of the schedule.
	Days  []string
	Start int
	Zone  string
	// Install lets the setup install the system's package when it is missing. Without it a missing package
	// refuses the setup.
	Install bool
}

// AutoSetupArgs builds the arguments of ActionUpdatesAutoSetup.
func AutoSetupArgs(r AutoSetupRequest) []string {
	reboot := wordNoReboot
	if r.Reboot {
		reboot = WordReboot
	}
	args := []string{r.Select, reboot, strings.Join(r.Days, ","), fmt.Sprintf("%02d:%02d", r.Start/60, r.Start%60), r.Zone}
	if r.Install {
		args = append(args, optionInstall)
	}
	return args
}

var startArg = regexp.MustCompile(`^([01][0-9]|2[0-3]):([0-5][0-9])$`)

func parseAutoArgs(args []string) (AutoSetupRequest, error) {
	var r AutoSetupRequest
	if len(args) < 5 || len(args) > 6 {
		return r, Argf("%s needs %s or %s, %s or %s, the weekdays, the start time HH:MM, the time zone and optionally %s",
			ActionUpdatesAutoSetup, pkgmgr.SelectAll, pkgmgr.SelectSecurity, WordReboot, wordNoReboot, optionInstall)
	}
	r.Select = args[0]
	if !(pkgmgr.AutoSettings{Select: r.Select}).Valid() {
		return r, Argf("%q is not a choice of updates (%s or %s)", args[0], pkgmgr.SelectAll, pkgmgr.SelectSecurity)
	}
	switch args[1] {
	case WordReboot:
		r.Reboot = true
	case wordNoReboot:
	default:
		return r, Argf("%q is neither %s nor %s", args[1], WordReboot, wordNoReboot)
	}
	r.Days = strings.Split(args[2], ",")
	m := startArg.FindStringSubmatch(args[3])
	if m == nil {
		return r, Argf("the start time must be HH:MM on the 24-hour clock")
	}
	var h, min int
	fmt.Sscanf(m[1]+" "+m[2], "%d %d", &h, &min)
	r.Start, r.Zone = h*60+min, args[4]
	if len(args) == 6 {
		if args[5] != optionInstall {
			return r, Argf("unknown option %q for %s", args[5], ActionUpdatesAutoSetup)
		}
		r.Install = true
	}
	if _, err := pkgmgr.OnCalendar(r.Days, r.Start, r.Zone); err != nil {
		return r, Argf("%v", err)
	}
	return r, nil
}

// AutoHost names what the setup reads as root. Tests point it at an invented host.
type AutoHost struct {
	// Root is put in front of every path the setup writes; empty is the real root.
	Root string
	// Env reads the host: files below the root, and systemctl.
	Env pkgmgr.Env
}

// DefaultAutoHost is the real host.
func DefaultAutoHost() AutoHost { return AutoHost{Env: pkgmgr.SystemEnv()} }

// RegisterAutoUpdateActions adds the action of the automatic updates, reading the host through h.
func RegisterAutoUpdateActions(r *Registry, h AutoHost) error {
	return r.Register(Definition{ID: ActionUpdatesAutoSetup, Plan: h.planSetup, Inverse: h.inverseSetup})
}

// autoState is the journaled state of the setup: what an undo puts back.
type autoState struct {
	Files []fileState `json:"files"`
	// NewDirs are the folders the setup creates; the undo removes them again while empty.
	NewDirs []string `json:"new_dirs,omitempty"`
	// Timers are the timers before. The undo takes the commands from the backend, never from here.
	Timers []pkgmgr.TimerState `json:"timers"`
	// Installed is set when the setup installed the package, which the undo then removes.
	Installed bool `json:"installed,omitempty"`
}

func (h AutoHost) backend() (pkgmgr.Backend, error) {
	be := pkgmgr.DetectAuto(h.Env)
	if be == nil {
		return nil, Refusef("%v", pkgmgr.ErrNoAuto)
	}
	return be, nil
}

func (h AutoHost) files(spec pkgmgr.AutoSpec, set pkgmgr.AutoSettings, calendar string) []pkgmgr.AutoFile {
	files := spec.Files(set, calendar)
	for i := range files {
		files[i].Path = h.Root + files[i].Path
	}
	return files
}

func (h AutoHost) planSetup(args []string, _ []byte) (Plan, error) {
	req, err := parseAutoArgs(args)
	if err != nil {
		return Plan{}, err
	}
	be, err := h.backend()
	if err != nil {
		return Plan{}, err
	}
	spec := be.AutoSpec()
	variants := h.runningVariants(be, spec)
	calendar, _ := pkgmgr.OnCalendar(req.Days, req.Start, req.Zone)
	files := h.files(spec, pkgmgr.AutoSettings{Select: req.Select, Reboot: req.Reboot}, calendar)
	var cmds []Command
	if req.Install {
		cmds = append(cmds, Command{Argv: spec.Install})
	}
	write, redact, err := writeCommands(files)
	if err != nil {
		return Plan{}, err
	}
	cmds = append(cmds, write...)
	cmds = append(cmds, Command{Argv: []string{"systemctl", "daemon-reload"}})
	if len(variants) > 0 {
		cmds = append(cmds, Command{Argv: append([]string{"systemctl", "disable", "--now", "--"}, variants...)})
	}
	cmds = append(cmds, Command{Argv: append([]string{"systemctl", "enable", "--now", "--"}, spec.Timers...)},
		Command{Argv: []string{"systemctl", "restart", "--", spec.RunTimer}})
	var state autoState
	return Plan{
		Sentence:     autoSentence(req, spec, calendar, variants),
		Commands:     cmds,
		PartialSteps: true,
		Redact:       redact,
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			st, err := h.capture(ctx, be, files, req.Install)
			state = st
			if err != nil {
				return nil, err
			}
			return json.Marshal(st)
		},
		Seal: func(context.Context) (json.RawMessage, error) {
			for i := range state.Files {
				after, err := resultOf(state.Files[i].Path)
				if err != nil {
					return nil, err
				}
				state.Files[i].After = &after
			}
			return json.Marshal(state)
		},
		Check: func(ctx context.Context) error { return h.check(ctx, be, files, calendar) },
	}, nil
}

// runningVariants names the variant timers of the system's service that run now; the preview shows what the
// setup stops. A backend without variants is not asked.
func (h AutoHost) runningVariants(be pkgmgr.Backend, spec pkgmgr.AutoSpec) []string {
	if len(spec.Variants) == 0 {
		return nil
	}
	cur, err := be.AutoUpdates(context.Background(), h.Env)
	if err != nil {
		return nil
	}
	var units []string
	for _, t := range activeVariants(cur) {
		units = append(units, t.Unit)
	}
	return units
}

// writeCommands are the steps that create the folders and write the files, and the content to hide from the
// preview.
func writeCommands(files []pkgmgr.AutoFile) (cmds []Command, redact [][]byte, err error) {
	for _, dir := range uniqueDirs(files) {
		cmds = append(cmds, Command{Argv: []string{"mkdir", "-p", "--", dir}})
	}
	for _, f := range files {
		input, err := json.Marshal(writeInput{Content: []byte(f.Content)})
		if err != nil {
			return nil, nil, err
		}
		cmds = append(cmds, Command{Argv: []string{stepFileWrite, f.Path}, Builtin: true, Secret: input, SecretLabel: contentLabel})
		redact = append(redact, []byte(f.Content))
	}
	return cmds, redact, nil
}

func uniqueDirs(files []pkgmgr.AutoFile) []string {
	var dirs []string
	for _, f := range files {
		if d := filepath.Dir(f.Path); !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	return dirs
}

func autoSentence(req AutoSetupRequest, spec pkgmgr.AutoSpec, calendar string, variants []string) string {
	what := "all updates"
	if req.Select == pkgmgr.SelectSecurity {
		what = "only security updates"
	}
	reboot := "The host is not restarted by it."
	if req.Reboot {
		reboot = "The host restarts by itself after an update that needs it, which stops all services and stacks for a moment."
	}
	s := fmt.Sprintf("Set up automatic updates with the system's service %s: %s are installed at %s (systemd time). %s "+
		"qhost writes its own files for this and leaves the files of the system as they are.", spec.Package, what, calendar, reboot)
	if len(variants) > 0 {
		s += fmt.Sprintf(" The timer %s of %s runs here as well; it is stopped and switched off so that the updates are not installed twice, and an undo switches it back on.",
			strings.Join(variants, ", "), spec.Package)
	}
	if req.Install {
		s = fmt.Sprintf("Install the package %s if it is missing. ", spec.Package) + s
	}
	return s
}

// activeVariants are the variant timers that are active or enabled.
func activeVariants(a pkgmgr.AutoUpdates) []pkgmgr.TimerState {
	var on []pkgmgr.TimerState
	for _, t := range a.Variants {
		if t.Active == "active" || t.Enabled == "enabled" {
			on = append(on, t)
		}
	}
	return on
}

// capture reads everything the setup changes. A missing package without the install option refuses the setup.
func (h AutoHost) capture(ctx context.Context, be pkgmgr.Backend, files []pkgmgr.AutoFile, install bool) (autoState, error) {
	var st autoState
	cur, err := be.AutoUpdates(ctx, h.Env)
	if err != nil {
		return st, err
	}
	if !cur.Installed && !install {
		return st, Refusef("%s is not installed; set up with the install option to install it", cur.Package)
	}
	st.Installed = !cur.Installed
	st.Timers = append(slices.Clone(cur.Timers), activeVariants(cur)...)
	for _, dir := range uniqueDirs(files) {
		switch _, err := os.Lstat(dir); {
		case errors.Is(err, fs.ErrNotExist):
			if _, err := os.Lstat(filepath.Dir(dir)); err != nil {
				return st, Refusef("%s does not exist; qhost creates one folder level only", filepath.Dir(dir))
			}
			st.NewDirs = append(st.NewDirs, dir)
		case err != nil:
			return st, err
		}
	}
	for _, f := range files {
		fst := fileState{Path: f.Path}
		if !slices.Contains(st.NewDirs, filepath.Dir(f.Path)) {
			if fst, err = captureFile(f.Path); err != nil {
				return st, err
			}
		}
		st.Files = append(st.Files, fst)
	}
	return st, nil
}

// check reads the result back: the new timer time as systemd reports it, the timers running and the setting in
// force.
func (h AutoHost) check(ctx context.Context, be pkgmgr.Backend, files []pkgmgr.AutoFile, calendar string) error {
	spec := be.AutoSpec()
	for _, f := range files {
		res, err := resultOf(f.Path)
		if err != nil {
			return err
		}
		if !res.Exists || res.SHA256 != sha256Hex([]byte(f.Content)) {
			return fmt.Errorf("%s does not hold the new content after the change", f.Path)
		}
	}
	out, err := h.Env.Run(ctx, "systemctl", "show", "-p", "TimersCalendar", "--", spec.RunTimer)
	if err != nil {
		return err
	}
	if got := pkgmgr.TimersCalendar(string(out)); len(got) != 1 || !pkgmgr.SameCalendar(got[0], calendar) {
		return fmt.Errorf("%s runs at %q, not at %q as set", spec.RunTimer, got, calendar)
	}
	now, err := be.AutoUpdates(ctx, h.Env)
	if err != nil {
		return err
	}
	if !now.Active {
		return fmt.Errorf("the automatic updates are not running after the change: %s", spec.RunTimer)
	}
	if on := activeVariants(now); len(on) > 0 {
		return fmt.Errorf("%s still runs after the change, so the updates would be installed twice", on[0].Unit)
	}
	return nil
}

func (h AutoHost) inverseSetup(prev json.RawMessage) (Plan, error) {
	var st autoState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	be, err := h.backend()
	if err != nil {
		return Plan{}, err
	}
	spec := be.AutoSpec()
	cmds, err := h.undoCommands(spec, st)
	if err != nil {
		return Plan{}, err
	}
	sentence := "Put the files of the automatic updates and the timers back as they were before the setup."
	if st.Installed {
		sentence += fmt.Sprintf(" Remove the package %s, which the setup installed.", spec.Package)
	}
	return Plan{Sentence: sentence, Commands: cmds,
		// An undo checks every file before its first step (prepareUndo), so that a refusal leaves nothing half undone.
		Resolve: func(context.Context) ([]Command, error) {
			if err := h.prepareUndo(&st); err != nil {
				return nil, err
			}
			return h.undoCommands(spec, st)
		}}, nil
}

// undoCommands are the steps that put the recorded state back.
func (h AutoHost) undoCommands(spec pkgmgr.AutoSpec, st autoState) ([]Command, error) {
	known := h.files(spec, pkgmgr.AutoSettings{Select: pkgmgr.SelectAll}, "x")
	bad := errors.New("the recorded state of the automatic updates is not usable")
	var cmds []Command
	for _, f := range st.Files {
		if !slices.ContainsFunc(known, func(k pkgmgr.AutoFile) bool { return k.Path == f.Path }) || checkFileState(f) != nil {
			return nil, bad
		}
		if !f.Existed && f.After != nil && !f.After.Exists {
			continue // the change never wrote it
		}
		input, err := json.Marshal(f)
		if err != nil {
			return nil, err
		}
		cmds = append(cmds, Command{Argv: []string{stepFileRestore, f.Path}, Builtin: true, Secret: input, SecretLabel: previousContentLabel})
	}
	for _, d := range st.NewDirs {
		if !slices.ContainsFunc(known, func(k pkgmgr.AutoFile) bool { return filepath.Dir(k.Path) == d }) {
			return nil, bad
		}
		cmds = append(cmds, Command{Argv: []string{stepFolderRemove, d}, Builtin: true})
	}
	cmds = append(cmds, Command{Argv: []string{"systemctl", "daemon-reload"}})
	timers, err := restoreTimers(spec, st.Timers)
	if err != nil {
		return nil, bad
	}
	cmds = append(cmds, timers...)
	if st.Installed {
		cmds = append(cmds, Command{Argv: spec.Remove})
	}
	return cmds, nil
}

// restoreTimers brings each recorded timer back to enabled or disabled and to running or stopped; a state
// systemctl does not set with enable or disable (static, masked, unknown) stays as it is.
func restoreTimers(spec pkgmgr.AutoSpec, timers []pkgmgr.TimerState) ([]Command, error) {
	var boot, run []Command
	for _, t := range timers {
		if !slices.Contains(spec.Timers, t.Unit) && !slices.Contains(spec.Variants, t.Unit) {
			return nil, errors.New("unknown timer")
		}
		switch t.Enabled {
		case "enabled":
			boot = append(boot, Command{Argv: []string{"systemctl", "enable", "--", t.Unit}})
		case "disabled":
			boot = append(boot, Command{Argv: []string{"systemctl", "disable", "--", t.Unit}})
		}
		verb := "stop"
		if t.Active == "active" {
			verb = "restart"
		}
		run = append(run, Command{Argv: []string{"systemctl", verb, "--", t.Unit}})
	}
	return append(boot, run...), nil
}
