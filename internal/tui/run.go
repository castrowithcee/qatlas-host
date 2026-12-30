package tui

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/castrowithcee/qatlas-kit/hostmetrics"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// Options is what Run needs to start the interface on a terminal.
type Options struct {
	Backend Backend
	// Folders prepares a stack folder on the host before the service clones into it; nil skips the step.
	Folders Folders
	// Deploy sets up the deploy service on the host; nil means the interface cannot offer it.
	Deploy  DeploySetup
	In, Out *os.File
	// Prefs are the device-local preferences; PrefsWarnings the problems found while loading them, which the
	// interface shows at start.
	Prefs         uiprefs.Prefs
	PrefsWarnings []string
	// SavePrefs writes the preferences to the device; nil when this device has no place for them.
	SavePrefs func(uiprefs.Prefs) error
	// Sudo makes sudo forget its password when the interface ends and after the idle time; the zero value leaves sudo
	// alone.
	Sudo SudoForget
	// Tooltips is whether tooltips show and how the device store learns a change.
	Tooltips tuiparts.Tooltips
	// HostRun builds the qhost commands the interface runs as root, as the changes of the System area and, without
	// root, the changes the deploy service would refuse; nil offers no such change.
	HostRun HostRunner
	// HostLog reads the action log of the host service for the System area; nil shows that it cannot be read.
	HostLog HostLog
	// HostStations reads the control stations of the host service for the System area; nil shows that they cannot be read.
	HostStations HostStations
	// StationGrants reads the permissions of the control stations; nil shows that they cannot be read.
	StationGrants StationGrants
	// HostProposals reads the proposals of the host service for the System area; nil shows that they cannot be read.
	HostProposals HostProposals
	// Doctor runs the checks of the findings view; nil leaves the view out.
	Doctor DoctorRun
	// SelfUpdate checks for a newer release of qhost; nil leaves U without a way to check.
	SelfUpdate SelfUpdateCheck
	// Version is the running version of qhost, shown in the header; "dev" marks a development build, which is never
	// checked for a newer release.
	Version string
	// NoReleaseCheck switches the background check for a newer release off whatever the preferences say.
	NoReleaseCheck bool
	// HostUsage reads the load of the host for the Overview; nil shows that it cannot be read.
	HostUsage HostUsage
	// HostStorage reads the stores of the host service for Settings; nil leaves them out.
	HostStorage HostStorage
	// HostProfiles reads the profile source of the host service for the Profiles page; nil leaves it out.
	HostProfiles HostProfileSource
	// HostAlerts reads the processes the kernel ended for lack of memory for the Overview; nil leaves them out.
	HostAlerts HostAlerts
	// ProfileRoot compares the profiles with the host as root for the Profiles page; nil where the interface has no root.
	ProfileRoot ProfileCompare
	// HostsReader reads the coupled hosts for the Control area; nil shows that they cannot be read.
	HostsReader HostsReader
	// ControlArea reads whether the purpose area control is on; nil keeps the area hidden.
	ControlArea func() bool
	// HostBackups reads the regular backup for the Backups area; nil shows that it cannot be read.
	HostBackups HostBackupReader
	// Orders reads the changes that wait for a confirmation before their deadline; nil leaves the notice out.
	Orders OpenOrders
	// RestorePending says that a guided restore of this host is not finished, which starts the interface on the offer to
	// go on; nil never offers it.
	RestorePending func() bool
	// FirstSetup starts the interface on the page of the first setup; nil leaves the page without a way to run it.
	FirstSetup *FirstSetup
}

// PrefsSchema is what the preferences file of the interface may hold.
func PrefsSchema() (uiprefs.Schema, error) {
	themes, err := tuiparts.NewThemeSet()
	if err != nil {
		return uiprefs.Schema{}, err
	}
	var ids []string
	for _, a := range areas() {
		if !a.Window {
			ids = append(ids, string(a.ID))
		}
	}
	return uiprefs.Schema{Themes: themes.Names(), Areas: ids, DefaultArea: string(areaOverview),
		Navigations: tuiparts.Navigations(), DefaultNavigation: uiprefs.NavigationSidebar, UsageLine: true, StatusBar: true, ReleaseCheck: true, RightClick: true, Pictures: true,
		Rewrite: rewritePrefs}, nil
}

// formerStarts maps the start values of the areas the navigation had before it was grouped to their new area.
var formerStarts = map[string]kittui.AreaID{
	"stacks": areaDeployment, "runs": areaDeployment, "containers": areaDeployment, "proposals": areaDeployment,
	"system": areaHost,
}

// rewritePrefs lets a file written by an earlier version load without a warning.
func rewritePrefs(raw map[string]any) {
	if start, ok := raw["start"].(string); ok {
		if area, ok := formerStarts[start]; ok {
			raw["start"] = string(area)
		}
	}
	tuiparts.RewritePrefs(raw)
	dropAreaBinding(raw)
}

// dropAreaBinding takes the binding of the former action "area", which switched the areas by digit, out of a
// stored file, so it loads without a warning. An empty keys section goes with it.
func dropAreaBinding(raw map[string]any) {
	keys, ok := raw["keys"].(map[string]any)
	if !ok {
		return
	}
	delete(keys, "area")
	if len(keys) == 0 {
		delete(raw, "keys")
	}
}

// requestContext is the context of every request of the interface: it claims the origin tui, a terminal and no
// agent. The claims are for the action log only.
func requestContext() context.Context {
	return client.WithCaller(client.WithOrigin(context.Background(), control.OriginTUI), true, false)
}

// Run shows the interface on the terminal of opts until the person quits.
func Run(opts Options) error {
	ctx, cancel := context.WithCancel(requestContext())
	defer cancel()
	env := os.Environ()
	profile := kittui.DetectColorProfile(opts.Out, env)
	m, err := newModel(config{ctx: ctx, backend: opts.Backend, folders: opts.Folders, deploy: opts.Deploy, lang: uiprefs.Language(opts.Prefs.Language),
		theme: opts.Prefs.Theme, profile: profile, charset: kittui.DetectCharsetMode(env), environ: env,
		start: kittui.AreaID(opts.Prefs.Start), loc: time.Local, warnings: opts.PrefsWarnings, mouse: opts.Prefs.MouseEnabled,
		prefs: opts.Prefs, savePrefs: opts.SavePrefs, root: hostRoot{run: opts.HostRun}, hostLog: opts.HostLog, hostStations: opts.HostStations, stationGrants: opts.StationGrants, hosts: opts.HostsReader, controlArea: opts.ControlArea, hostProps: opts.HostProposals, doctor: opts.Doctor, selfCheck: opts.SelfUpdate, rel: releaseState{version: opts.Version, off: opts.NoReleaseCheck}, hostUsage: opts.HostUsage, hostStorage: opts.HostStorage, orders: opts.Orders, sudo: opts.Sudo, tips: opts.Tooltips})
	if err != nil {
		return err
	}
	// A platform without a source leaves the line without values, which the frame does not draw.
	if s, err := hostmetrics.New(hostmetrics.Options{}); err == nil {
		m.usage.sample = s.Sample
	}
	m.rebootSrc = readRebootNeeded
	m.alerts.src = readAlertsFrom(opts.HostAlerts)
	m.alerts.compare, _ = opts.HostAlerts.(ProfileCompare)
	m.alerts.compareRoot = opts.ProfileRoot
	m.set.profilePage.host = opts.HostProfiles
	m.bk.reg.src = readBackupRegularFrom(opts.HostBackups)
	m.bk.reg.foreignSrc = readForeignBackupsSystem
	if p, ok := opts.Backend.(StackRestorePlanner); ok {
		m.bk.reg.stackArgs = p.RestoreStackArgs
	}
	m.ts.src = readTailscaleSystem
	m.bk.src = readBackupTargetsSystem
	m.bk.kept.src = readKeptKeysSystem
	m.sw.src = readSoftwareSystem
	m.sw.rt.src = readRoutesSystem(opts.Backend)
	m.nb.src = readNetbirdSystem
	m.ts.vpn.src = readVPNSystem
	m.ts.vpn.dnsSrc = checkNameSystem
	m.ts.nw.src, m.ts.nw.check = netshow.System().Read, netshow.System().Check
	m.sec.fw.src, m.sec.fw.takeSrc = readFirewallSystem, readTakeoverSystem
	m.sec.as.src = readAssessSystem
	m.offerRestore(opts.RestorePending)
	m.startFirstSetup(opts.FirstSetup)
	if opts.In != nil {
		// A command that takes the screen over, such as sudo asking for the password, reads the real terminal.
		m.root.in = opts.In
	}
	input := kittui.NewInputFilter(nil)
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(sigs)
	program := newProgram(ctx, m, sigs, tea.WithInput(opts.In), tea.WithOutput(opts.Out),
		tea.WithFilter(input.Filter), tea.WithColorProfile(colorProfile(profile)))
	input.Attach(program.Send)
	m.send = program.Send
	final, err := program.Run()
	m.forgetSudoOnQuit()
	if done, ok := final.(*Model); ok && opts.Out != nil {
		for _, line := range done.quitNotes {
			_, _ = fmt.Fprintln(opts.Out, line)
		}
	}
	return err
}

func colorProfile(p kittui.ColorProfile) colorprofile.Profile {
	switch p {
	case kittui.ProfileTrueColor:
		return colorprofile.TrueColor
	case kittui.ProfileANSI256:
		return colorprofile.ANSI256
	case kittui.ProfileANSI16:
		return colorprofile.ANSI
	case kittui.ProfileMono:
		return colorprofile.ASCII
	}
	return colorprofile.NoTTY
}
