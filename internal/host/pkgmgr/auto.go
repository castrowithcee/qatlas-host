package pkgmgr

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Which updates the automatic run installs.
const (
	SelectAll      = "all"
	SelectSecurity = "security"
)

// AutoSettings is what qhost sets for the automatic updates of the system.
type AutoSettings struct {
	// Select is SelectAll or SelectSecurity.
	Select string `json:"select"`
	// Reboot restarts the host after an update that needs it, as part of the automatic run.
	Reboot bool `json:"reboot"`
}

// Valid reports whether Select names one of the two choices.
func (s AutoSettings) Valid() bool { return s.Select == SelectAll || s.Select == SelectSecurity }

// TimerState is one timer of the system as the host reports it: ActiveState and UnitFileState of systemd,
// empty when unknown.
type TimerState struct {
	Unit    string `json:"unit"`
	Active  string `json:"active"`
	Enabled string `json:"enabled"`
}

// AutoUpdates is what is already set up for automatic updates, read without root.
type AutoUpdates struct {
	Supported bool   `json:"supported"`
	Backend   string `json:"backend,omitempty"`
	// Package is the system's package for the automatic updates and Installed whether it is installed.
	Package   string `json:"package,omitempty"`
	Installed bool   `json:"installed"`
	// Timers are the timers the automatic run needs, in the order of AutoSpec.Timers.
	Timers []TimerState `json:"timers"`
	// Variants are the timers of AutoSpec.Variants, in that order, empty for a backend without any.
	Variants []TimerState `json:"variants,omitempty"`
	// Periodic holds the values of the system's own settings file that decide whether the run happens, by key.
	Periodic map[string]string `json:"periodic,omitempty"`
	// PackageConfig is set when the package's own configuration file exists. qhost never changes it.
	PackageConfig bool `json:"package_config"`
	// Own is what the file of qhost sets, nil when that file does not exist.
	Own *AutoSettings `json:"own,omitempty"`
	// OwnTimer is set when qhost's timer drop-in exists.
	OwnTimer bool `json:"own_timer"`
	// Active is set when the package is installed and the run is switched on and has its timer running.
	Active bool `json:"active"`
}

// AutoFile is one file of qhost that sets up the automatic updates.
type AutoFile struct {
	Path    string
	Content string
}

// AutoSpec says how one package manager sets up automatic updates.
type AutoSpec struct {
	// Package is the system's package that runs them.
	Package string
	// Timers must be enabled and running; RunTimer, one of them, starts the upgrade at the time of the place.
	Timers   []string
	RunTimer string
	// Variants are timers of the same package that run the same job in another way. The setup stops and disables
	// the ones that are on, so that the updates are not installed twice, and the undo puts them back.
	Variants []string
	// Install and Remove are the commands for Package, non-interactive and waiting for the lock of the package manager.
	Install, Remove []string
	// Files returns the files of qhost, among them the drop-in of RunTimer with the given OnCalendar value.
	Files func(set AutoSettings, calendar string) []AutoFile
}

// autoSpecs are the setups of all backends that have automatic updates.
var autoSpecs = map[string]AutoSpec{"apt": aptAutoSpec, "dnf": dnfAutoSpec}

// AutoPaths lists the files qhost may have written for automatic updates on any supported system, for the
// removal.
func AutoPaths() []string {
	var paths []string
	for _, name := range []string{"apt", "dnf"} {
		paths = append(paths, AutoPathsOf(name)...)
	}
	return paths
}

// AutoPathsOf lists the files qhost writes for automatic updates with the backend of that name.
func AutoPathsOf(backend string) []string {
	var paths []string
	for _, f := range autoSpecs[backend].Files(AutoSettings{Select: SelectAll}, "x") {
		paths = append(paths, f.Path)
	}
	return paths
}

// RunSwitch reports whether the system's own setting switches the automatic run on, and whether it is known.
// The setting is APT::Periodic::Unattended-Upgrade on apt and apply_updates on dnf.
func (a AutoUpdates) RunSwitch() (on, known bool) {
	if v, ok := a.Periodic["apply_updates"]; ok {
		switch strings.ToLower(v) {
		case "yes", "true", "1", "on":
			return true, true
		}
		return false, true
	}
	v, ok := a.Periodic["Unattended-Upgrade"]
	return ok && v != "" && v != "0", ok
}

// ErrNoAuto marks a host without a backend for automatic updates.
var ErrNoAuto = errors.New("this host has no supported package manager for automatic updates")

// DetectAuto returns the backend of the host when it sets up automatic updates, or nil.
func DetectAuto(env Env) Backend {
	if be := Detect(env); be != nil && be.AutoSpec().Package != "" {
		return be
	}
	return nil
}

// ReadAuto returns the automatic update setup of the host. A host without a backend for automatic updates
// yields Supported false.
func ReadAuto(ctx context.Context, env Env) (AutoUpdates, error) {
	be := DetectAuto(env)
	if be == nil {
		return AutoUpdates{Timers: []TimerState{}}, nil
	}
	a, err := be.AutoUpdates(ctx, env)
	if err != nil {
		return AutoUpdates{}, err
	}
	a.Supported, a.Backend = true, be.Name()
	return a, nil
}

var (
	dayNames  = []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}
	zoneRe    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+-]*(/[A-Za-z0-9_+-]+)*$`)
	calSpace  = regexp.MustCompile(`\s+`)
	calendars = regexp.MustCompile(`OnCalendar=(.*?) ;`)
)

// OnCalendar renders the OnCalendar value of a systemd timer that fires at start (minutes after midnight) on
// the given weekdays (mon..sun, lower case, each at most once; all seven mean every day). A zone other than
// "local" or "" ends the value, which systemd reads as that time zone.
func OnCalendar(days []string, start int, zone string) (string, error) {
	if len(days) == 0 || start < 0 || start >= 24*60 {
		return "", errors.New("a weekday and a time of day from 00:00 to 23:59 are needed")
	}
	var names []string
	for _, d := range dayNames {
		if slices.Contains(days, d) {
			names = append(names, strings.ToUpper(d[:1])+d[1:])
		}
	}
	if len(names) != len(days) {
		return "", errors.New("a weekday is unknown or named more than once")
	}
	spec := fmt.Sprintf("*-*-* %02d:%02d:00", start/60, start%60)
	if len(names) < 7 {
		spec = strings.Join(names, ",") + " " + spec
	}
	switch {
	case zone == "" || zone == "local":
	case zoneRe.MatchString(zone) && len(zone) <= 64:
		spec += " " + zone
	default:
		return "", errors.New("the time zone is not a zone name")
	}
	return spec, nil
}

// TimersCalendar returns the OnCalendar values in the output of `systemctl show -p TimersCalendar`.
func TimersCalendar(out string) []string {
	var specs []string
	for _, m := range calendars.FindAllStringSubmatch(out, -1) {
		specs = append(specs, m[1])
	}
	return specs
}

// SameCalendar compares two OnCalendar values of the form OnCalendar renders, as systemd prints them back:
// it writes consecutive weekdays as a range such as Mon..Fri.
func SameCalendar(a, b string) bool { return calendarKey(a) == calendarKey(b) }

func calendarKey(spec string) string {
	f := strings.Fields(calSpace.ReplaceAllString(spec, " "))
	days := ""
	if len(f) > 0 && !strings.Contains(f[0], "*") {
		days, f = f[0], f[1:]
	}
	set := map[string]bool{}
	for _, part := range strings.Split(days, ",") {
		lo, hi, isRange := strings.Cut(part, "..")
		if !isRange {
			set[strings.ToLower(lo)] = true
			continue
		}
		i, j := slices.Index(dayNames, strings.ToLower(lo)), slices.Index(dayNames, strings.ToLower(hi))
		for k := i; i >= 0 && j >= 0; k = (k + 1) % 7 {
			set[dayNames[k]] = true
			if k == j {
				break
			}
		}
	}
	var in []string
	for _, d := range dayNames {
		if set[d] {
			in = append(in, d)
		}
	}
	if days == "" {
		in = dayNames
	}
	return strings.Join(in, ",") + " " + strings.Join(f, " ")
}
