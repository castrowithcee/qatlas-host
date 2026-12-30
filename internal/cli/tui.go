package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/admins"
	"github.com/castrowithcee/qatlas-host/internal/areas"
	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/stationgate"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

// runTUI shows the interface; tests replace it.
var runTUI = tui.Run

// terminalStreams returns standard input and stdout when both are terminals. A buffer or a pipe is no terminal.
func terminalStreams(stdout io.Writer) (in, out *os.File, ok bool) {
	in, inOK := stdinStream().(*os.File)
	out, outOK := stdout.(*os.File)
	if !inOK || !outOK || !isTerminal(in) || !isTerminal(out) {
		return nil, nil, false
	}
	return in, out, true
}

// prefsPath is the device-local preferences file of the interface, ~/.qatlas/qhost/tui.yaml.
func prefsPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return prefsPathIn(home), nil
}

func prefsPathIn(home string) string { return uiprefs.Path(filepath.Join(home, ".qatlas", "qhost")) }

func newTUICommand() *cobra.Command {
	return &cobra.Command{
		Use:   "tui",
		Short: "Open the terminal interface",
		Long: "tui opens the terminal interface. Its main points are Overview, Host, Security, Backups, Monitoring,\n" +
			"Software, Network, Deployment and Control (each once it is switched on) and Settings. They stand in a sidebar at the\n" +
			"left, where the interface starts, with their pages below them; the menu (m) and the command line (:) lead there too. It starts by\n" +
			"default in Overview (Settings > General changes the start point). Up and down move in the sidebar, left and right\n" +
			"fold a main point, enter shows a page, and tab or enter again leads into it; esc leads back to the sidebar. " + tuiLongOverview +
			"Deployment (shown only where a deploy service is wanted) holds the stacks and what belongs to them, on\n" +
			"pages below it: Stacks lists every stack with its current and available version, update\n" +
			"mode, state, last run and findings, under a row for each stack folder with its kind and last poll, and\n" +
			"enter opens the detail of a stack with its image versions, changelog, backups and last runs, as sections\n" +
			"under Stacks, which a also opens on its container in Containers or its run in Runs, and esc leaves for\n" +
			"where it opened; Runs lists the runs, and enter opens the log of a run, which follows a run in progress;\n" +
			"Containers lists every container of the host; Proposals lists the proposals of agents; behind them stand\n" +
			"the settings of the deploy service instances: Credentials, Maintenance window, Notifications, Webhooks\n" +
			"and Backups. Settings, at the end of the sidebar, opens a window over the page with a search over all its sections:\n" +
			"Appearance and General for this device, Host, Schedule, Host channels, Storage and Areas for the whole host. Host lists the users and groups of the host,\n" +
			"its latest changes and the action log of the host service and of each deploy service (I chooses the\n" +
			"service, A saves its entries).\n" +
			"? opens the help, R reads the service again, q quits. 'qhost' without a command at a terminal opens it too.\n\n" +
			"The key | collapses the sidebar to a strip of icons and expands it; on the strip enter opens the list of the pages\n" +
			"of a main point. Drag the line beside the sidebar to set its width. Both are kept on this device. Below 100\n" +
			"columns only the strip stands, and | lays the names over the page. Leaving a form with unsaved changes first\n" +
			"asks whether to discard them; General saves each change at once.\n\n" +
			"In Deployment > Stacks the keys act on the stack under the cursor, or on the stacks ticked with space, one stack\n" +
			"after another: u update, a deploy, p pause, P unpause, y pin, Y unpin, g resume (only for a stack paused\n" +
			"after a failed rollback), G asking the registries about the stack and K about all stacks. Every action first asks:\n" +
			"y runs it, n, esc and enter cancel. The update question lists the version change of each variable and\n" +
			"the changelog, and a newer major version is flagged as not installed automatically. A failed stack does\n" +
			"not stop the others; the result lists every stack, the stacks that failed stay ticked, and l opens the\n" +
			"log of the run an action started, or Deployment > Runs when it started several. One action runs at a time.\n\n" +
			"B sets a stack back to the versions before a successful update run: in Deployment > Runs on the run under the cursor, in\n" +
			"the stack detail on the newest such run of the stack. The dialog lists the versions it sets (as root; otherwise they\n" +
			"stand in the result) and offers with data, which restores the backup\n" +
			"that update made and loses everything written since, or version only, which keeps the data and may leave\n" +
			"it to a version that does not understand it; without a backup of the run only version only is offered. y\n" +
			"then runs qhost stack rollback through sudo, and the stack stays pinned until Y unpins it.\n\n" +
			"The stack folders are managed in Deployment > Stacks too: n adds a folder (with the steps of qhost source add; an\n" +
			"empty host starts there), and on a folder row F fetches it, d releases it after a question and e shows,\n" +
			"generates or stores its deploy key; a folder with no remote has no key to offer. The private key is\n" +
			"never shown. On the row of a local folder A adds a remote: it asks for the SSH address, the host key and\n" +
			"the deploy key (without one, the key view opens), then compares the folder with the repository. A\n" +
			"repository without a commit receives the history, an equal one is taken over, and for a different one\n" +
			"the paths are listed and the state of the host is put on it as one commit after your answer. Secret-like\n" +
			"files in what would be pushed stop it, with no way around. Adding a folder of files offers the same\n" +
			"comparison with an address. Without sudo, adding a folder, adding a remote and taking over a foreign\n" +
			"project in Deployment > Containers run through sudo: the folder is read with sudo qhost source inspect at once, the host\n" +
			"key and the comparison ask the git server and are asked first with their command, and the last question\n" +
			"shows the exact sudo qhost source add or source remote with the confirmed fingerprint. That command\n" +
			"changes nothing and says so when the folder or its remote changed since it was shown.\n\n" +
			"Host lists the local users and groups of the host, read from its account files, so it works without the\n" +
			"deploy service; Users, Groups, Folders, Proposals, Changes, Log, Updates, Control stations, Services and Profiles are its pages. On Users, n creates a user with an initial\n" +
			"password that must be changed at the first login, e or enter offers the changes of the marked user\n" +
			"(administrator, Docker, groups, password, SSH keys, lock and unlock) and d deletes it, keeping its home\n" +
			"unless deleting it is chosen. On Groups, n creates a group, e or enter adds and removes members of the\n" +
			"marked group, several at once, r renames it and d deletes it. On Folders, enter chooses a folder and e\n" +
			"changes its owner, group and what the owner, the group and everyone else may (nothing, read, or read and\n" +
			"write), optionally for everything below it, which names the number of entries first. Every change shows a\n" +
			"sentence and the exact commands; y hands the terminal to sudo qhost host apply, which asks for the password\n" +
			"itself, and started with sudo the interface runs it directly. A password or key is never shown and never\n" +
			"goes into a command line. Changes of root, of system accounts, of system groups and of system paths and\n" +
			"every rename of a group ask in red (see qhost help host-tui).\n\n" +
			"Changes lists the latest changes of the host from the journal, which only root can read: started with\n" +
			"sudo the interface reads it on its own, otherwise R reads it through sudo qhost host journal. enter on a\n" +
			"change asks to undo it with the sentence and the exact commands, and y runs sudo qhost host undo; a change\n" +
			"that cannot be undone says why instead. Proposals lists the proposals of administrators for the host, shows\n" +
			"the sentence, the exact commands and a proposed key, marks Docker rights and changes of root, system\n" +
			"accounts, groups and paths in red, and y approves through sudo qhost host apply --proposal, x rejects.\n" +
			"Log shows the action log of the host service with the result of\n" +
			"the check of its chain of hashes; it is read when the page opens for the first time, after a change and on R.\n\n" +
			"Monitoring > Usage draws the load of the host in large charts, live and from the stored history. A click on the\n" +
			"usage line opens it.\n" +
			"Monitoring > Logs shows the system log of the host: a summary of the errors and warnings per service with\n" +
			"explanations of known patterns, and all entries with filters (see qhost help host-tui). Only root may read it,\n" +
			"so without sudo the page reads nothing before R, which runs sudo qhost logs.\n\n" +
			"The actions of a page stand in the action bar at the top; its buttons name no key, and k opens the overview of\n" +
			"actions with their keys; its search is active at once, so typing narrows the list and esc closes it. The mouse works too: click a page in the sidebar, an action or a button, or a row, and turn the wheel\n" +
			"to scroll. One click opens an Overview entry; a right click, alt+click or long press opens a list entry's menu. A click does what the key does, so every action still asks first. Hover highlights, a tooltip names effect and key. With the mouse on (the default), hold Shift to select text. Settings > General switches it off.\n\n" +
			"A small icon stands before the product name, before each main point in the sidebar and before many actions.\n" +
			"Settings > Appearance chooses them under Icons: unicode (the default), nerdfont (needs a Nerd Font patched terminal font) or\n" +
			"none. A terminal without Unicode shows no icons; one that draws pictures shows them as pictures (switch: Pictures).\n\n" +
			"It needs a terminal on both standard input and output. Root and administrators in\n" +
			"the group qhost may open it. Without sudo a change shows the command sudo qhost ... and runs it after y;\n" +
			"sudo asks for the password itself. This covers data folders, setting up the deploy service and deciding a proposal of the deploy\n" +
			"service as well. On a host with several deploy services, the one of the system engine and the instance of each\n" +
			"rootless engine, the interface reads all of them and sends an action to the service that has the stack; a service\n" +
			"that cannot be asked is named, and the others are still shown. A host with only instances of rootless engines\n" +
			"counts as set up. The interface always starts. A deploy service that does not exist, is set up but not\n" +
			"running, or refuses the channel is no failure: the Deployment pages say\n" +
			"which of the three it is, and Host and Settings stay usable. With y after a question the interface can set it up\n" +
			"(O; without sudo through sudo qhost deploy-service setup). For a service that is set up and does not answer, O opens the findings of the doctor on the deploy service instead.\n" +
			"The command :doctor opens the findings of every check of qhost doctor on every page; the repair action in the bar at the top repairs the marked finding after a question with its plan, through sudo qhost doctor without root, and R checks again. The service log in Host names why the service does not answer.\n" +
			"Missing rights, such as no access to the channel, still end before the interface draws. Device-local preferences are read from ~/.qatlas/qhost/tui.yaml; a missing file means\n" +
			"the defaults. Change them in Settings > Appearance and General (theme, start area, language, icons, pictures, status, mouse, right click, tooltips)\n" +
			"instead of editing the file by hand." + tuiLongMore,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error { return openInterface(c) },
	}
}

// openInterface opens the interface of the host, or first that of the own control station of a person where qhost does
// not administer this computer.
func openInterface(c *cobra.Command) error {
	in, out, ok := terminalStreams(c.OutOrStdout())
	if !ok {
		return usageFailure("the terminal interface needs a terminal on standard input and standard output",
			"Run 'qhost tui' in a terminal, or use the commands such as 'qhost status' in scripts.")
	}
	if host, err := openStationInterface(in, out); err != nil || !host {
		return err
	}
	backend := newEngineBackend().withVersion(version)
	// The interface refuses before it takes the terminal, so missing rights fail as every channel command
	// does. A deploy service that does not answer is no failure: it is the case where the interface is
	// needed. It shows the cause in the areas that need the service and offers the setup or the repair.
	if _, err := backend.Status(client.WithCaller(client.WithOrigin(c.Context(), control.OriginTUI), true, false)); err != nil && !deployUnanswered(err) {
		if handled, failed := regroup(err, c.ErrOrStderr()); handled {
			return failed
		}
		return failureOf(err)
	}
	opts, err := interfaceOptions(backend, in, out)
	if err != nil {
		return err
	}
	return startInterface(opts, "qhost tui")
}

// interfaceOptions are the options of the terminal interface on the terminal in and out, with the preferences of
// this device.
func interfaceOptions(backend tui.Backend, in, out *os.File) (tui.Options, error) {
	hostChannel := tui.NewHostChannel(hostEndpoint())
	opts := tui.Options{Backend: backend, Folders: tuiFolders{}, Deploy: tuiDeploySetup{}, In: in, Out: out, HostRun: hostRunner,
		HostLog: hostChannel, HostStations: hostChannel, StationGrants: stationgate.System(), HostsReader: hostChannel, ControlArea: func() bool { return readAreaState(areas.Control).On }, HostProposals: hostChannel, HostUsage: hostChannel, HostStorage: hostChannel, HostProfiles: hostChannel, HostAlerts: hostChannel, HostBackups: hostChannel, Orders: func() ([]roothelper.OpenOrder, error) { return roothelper.ReadOrders("") }, Doctor: tuiDoctorRun, SelfUpdate: tuiSelfUpdateCheck, Version: version, NoReleaseCheck: noReleaseCheck(), RestorePending: restorePending}
	if hostEnv.euid() == 0 {
		opts.ProfileRoot = profileAsRoot{}
	}
	schema, err := tui.PrefsSchema()
	if err != nil {
		return opts, &cli.Failure{Code: output.CodeRuntime, Message: "the terminal interface cannot start: " + err.Error(),
			NextStep: "Report this as a bug of qhost.", Cause: err}
	}
	loadPrefs(&opts, schema)
	return opts, nil
}

// startInterface runs the interface until the person quits; again is the command to run it again.
func startInterface(opts tui.Options, again string) error {
	if err := runTUI(opts); err != nil {
		return &cli.Failure{Code: output.CodeRuntime, Message: "the terminal interface failed: " + err.Error(),
			NextStep: "Run '" + again + "' again; if it keeps failing, use the commands such as 'qhost status'.", Cause: err}
	}
	return nil
}

// deployUnanswered reports whether err says that the deploy service does not answer: nothing listens on its
// channel, or the channel refused this connection.
func deployUnanswered(err error) bool {
	return errors.Is(err, client.ErrNotRunning) || errors.Is(err, localipc.ErrRefused)
}

// The calls hostRunner and regroup make to the host; variables so a test can stand in for them.
var (
	lookPath          = exec.LookPath
	thisProgram       = os.Executable
	execv             = unix.Exec
	tuiEuid           = os.Geteuid
	sessionLacksGroup = lacksServiceGroup
	regroupArgs       = func() []string { return os.Args[1:] }
)

// hostRunner builds `sudo <this program> <command> ...` for the changes the interface makes as root, such as `host
// apply` on a Host page or `container restart` on Deployment > Containers. sudo prompts on the terminal, so the
// password never reaches this program. Standard input belongs to that prompt, so a request with a secret runs in
// two steps: the interface first runs the Validate request (sudo -v) on the terminal, then this one with sudo -n,
// which never prompts, and the secret on the standard input of the command. The secret goes into no argument and no
// environment variable. Every sudo runs with the C locale, so the interface recognises what sudo answers. An
// interface that runs as root runs the command itself and needs no password check.
func hostRunner(req tui.HostRequest) (*exec.Cmd, error) {
	if !req.Validate && (len(req.Args) == 0 || strings.HasPrefix(req.Args[0], "-")) {
		return nil, errors.New("no qhost command to run")
	}
	exe, err := thisProgram()
	if err != nil {
		return nil, fmt.Errorf("cannot find this program: %w", err)
	}
	if tuiEuid() == 0 {
		if req.Validate {
			return nil, nil
		}
		cmd := exec.Command(exe, req.Args...)
		switch {
		case len(req.Secret) > 0 || req.EmptyInput:
			cmd.Stdin = bytes.NewReader(req.Secret)
		case req.Terminal:
			cmd.Stdin = os.Stdin
		}
		return cmd, nil
	}
	sudo, err := lookPath("sudo")
	if err != nil {
		return nil, tui.ErrNoSudo
	}
	var cmd *exec.Cmd
	switch {
	case req.Validate:
		cmd = exec.Command(sudo, "-v")
	case len(req.Secret) == 0 && !req.EmptyInput:
		cmd = exec.Command(sudo, append([]string{exe}, req.Args...)...)
	default:
		cmd = exec.Command(sudo, append([]string{"-n", exe}, req.Args...)...)
		cmd.Stdin = bytes.NewReader(req.Secret)
	}
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	return cmd, nil
}

// regroup starts the interface again under sudo -g qhost when the channel refused this user only because the
// login session predates the membership in the group qhost, as after an administrator gave the access. It returns
// only when that does not apply (not handled) or the new start failed.
func regroup(err error, stderr io.Writer) (handled bool, failed error) {
	if !errors.Is(err, client.ErrNoAccess) || !sessionLacksGroup() {
		return false, nil
	}
	sudo, lookErr := lookPath("sudo")
	if lookErr != nil {
		return false, nil
	}
	exe, exeErr := thisProgram()
	if exeErr != nil {
		return false, nil
	}
	fmt.Fprintf(stderr, "This login session lacks the group %s; starting the interface again under sudo -g %s.\n",
		control.ServiceGroup, control.ServiceGroup)
	argv := append([]string{"sudo", "-g", control.ServiceGroup, exe}, regroupArgs()...)
	if execErr := execv(sudo, argv, os.Environ()); execErr != nil {
		return true, &cli.Failure{Code: output.CodePermission, Message: "cannot start the interface under sudo -g " + control.ServiceGroup + ": " + execErr.Error(),
			NextStep: "Log in again so the session has the group " + control.ServiceGroup + ", then run 'qhost tui'.", Cause: execErr}
	}
	return true, nil
}

// lacksServiceGroup reports whether this user administers the host per the group database, the group qhost
// included, while the process holds no group qhost: the login session started before the membership.
func lacksServiceGroup() bool {
	if ok, err := (admins.Database{}).Admin(uint32(os.Getuid())); err != nil || !ok {
		return false
	}
	g, err := user.LookupGroup(control.ServiceGroup)
	if err != nil {
		return false
	}
	gid, err := strconv.Atoi(g.Gid)
	if err != nil || os.Getegid() == gid {
		return false
	}
	groups, err := os.Getgroups()
	return err == nil && !slices.Contains(groups, gid)
}

// tuiSelfUpdateCheck is the check U runs in the terminal interface; it needs no root.
func tuiSelfUpdateCheck(ctx context.Context) (tui.SelfUpdateStatus, error) {
	res, err := selfUpdate.client().Check(ctx)
	if err != nil {
		return tui.SelfUpdateStatus{}, selfUpdateFailure(err)
	}
	return tui.SelfUpdateStatus{Installed: res.Current, Latest: res.Latest, Available: res.UpdateAvailable}, nil
}
