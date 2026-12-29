package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/doctor"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostservice"
	"github.com/castrowithcee/qatlas-host/internal/rootless"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// doctorEnv is what the checks of 'qhost doctor' read; tests replace it.
var doctorEnv = func(secrets *redact.Redactor) doctor.Env {
	env := doctor.Env{
		Root: selfUpdate.root, IsRoot: func() bool { return selfUpdate.euid() == 0 },
		Transitions: doctorTransitions(), Redactor: secrets, Deploy: deploySetup.host, ApplyTransition: applyTransition, SetAside: setAside,
		Services: []doctor.Service{{Name: "host", Version: hostServiceVersion}, {Name: "deploy", Version: deployServiceVersion}},
		Ask:      askService, SELinux: selinuxSetup,
	}
	env.Folders = doctorFolders(env.Root)
	env.RootlessScan = func(ctx context.Context) rootless.Scan { return folders.detector.Scan(ctx) }
	env.InstalledVersion = func(ctx context.Context) (string, error) {
		out, err := exec.CommandContext(ctx, filepath.Join(env.Root, doctor.ProgramPath), "version", "--output", "json").Output()
		if err != nil {
			return "", err
		}
		var v struct{ Version string }
		if err := json.Unmarshal(out, &v); err != nil || v.Version == "" {
			return "", errors.New("the program gave no version")
		}
		return v.Version, nil
	}
	return env
}

// doctorTransitions are the transitions of 'update migrate' and then those only the start step of the deploy
// service runs, each name once.
func doctorTransitions() []doctor.Transition {
	var list []doctor.Transition
	seen := map[string]bool{}
	for _, group := range []struct {
		list      []transition
		startOnly bool
	}{{transitions, false}, {deployServiceTransitions, true}} {
		for _, t := range group.list {
			if !seen[t.name] {
				seen[t.name] = true
				list = append(list, doctor.Transition{Name: t.name, Done: t.done, StartOnly: group.startOnly})
			}
		}
	}
	return list
}

// applyTransition makes one transition of 'update migrate' with the code of the update; a transition the host has
// already is not made again.
func applyTransition(ctx context.Context, name string) error {
	root := selfUpdate.root
	if _, err := runTransition(ctx, root, transitions, name, os.Stderr); err != nil {
		return err
	}
	// As in 'update migrate': a run that went forward lets the deploy service start again, and the move to root is
	// done once the old account is gone.
	if err := clearTakenBack(root); err != nil {
		return err
	}
	if name == deployRootTransition.name {
		return deployHost(root).RemoveOldAccount(ctx, os.Stderr)
	}
	return nil
}

// setAside renames a stored state file next to itself with the action of the journal of the host changes, which keeps
// the file and lets 'qhost host undo' move it back. The action refuses a link, a taken name and any other file.
func setAside(ctx context.Context, src, dst string) error {
	journal, err := changeEnv.openJournal()
	if err != nil {
		return err
	}
	res, err := changeEnv.runner(journal).Apply(ctx, hostchange.ActionStateAside, []string{src, dst}, nil)
	switch {
	case err != nil:
		return err
	case res.Entry.Result != hostchange.ResultApplied:
		return fmt.Errorf("the file %s was not set aside: %s", src, res.Entry.Error)
	}
	return nil
}

// recordRepair journals a repair of 'qhost doctor' and hands it to the action log of the host service; an
// error is a warning of the command, since the repair stands.
func recordRepair(_ context.Context, a kit.Applied) error {
	journal, err := changeEnv.openJournal()
	if err != nil {
		return err
	}
	_, err = changeEnv.runner(journal).NoteRepair(hostchange.RepairNote{
		FindingID: a.ID, Sentence: a.Summary, Commands: a.Steps, Error: a.Error,
	})
	return err
}

// deployServiceVersion asks the deploy service of the system engine for its version; a service that does not run
// has none.
func deployServiceVersion(ctx context.Context) (string, error) {
	var st control.StatusResult
	err := call(ctx, serviceEndpoint(), control.StatusCommand, nil, &st)
	if errors.Is(err, client.ErrNotRunning) {
		return "", nil
	}
	return st.Version, err
}

// askService is how the checks of 'qhost doctor' read through a service without root; see doctor.Env.Ask.
func askService(ctx context.Context, target, command string, result any) error {
	switch {
	case target == doctor.TargetHost:
		return call(ctx, hostEndpoint(), command, nil, result)
	case target == doctor.TargetDeploy:
		return call(ctx, serviceEndpoint(), command, nil, result)
	}
	user, _ := doctor.InstanceUser(target)
	inst, err := deploysetup.NewInstance(user)
	if err != nil {
		return err
	}
	return call(ctx, inst.Endpoint(), command, nil, result)
}

// hostServiceVersion asks the host service for its version; a service that does not run has none.
func hostServiceVersion(ctx context.Context) (string, error) {
	var st hostservice.StatusResult
	err := call(ctx, hostEndpoint(), control.StatusCommand, nil, &st)
	if errors.Is(err, client.ErrNotRunning) {
		return "", nil
	}
	return st.Version, err
}

// doctorResult runs every check and returns the report; a finding of the severity error is not an error here.
func doctorResult(ctx context.Context, secrets *redact.Redactor) (output.Result, error) {
	reg, err := doctor.New(doctorEnv(secrets))
	if err != nil {
		return nil, err
	}
	report, err := reg.Run(ctx)
	if err != nil {
		return nil, err
	}
	return report.Result(), nil
}

func init() {
	tools.Register("host.doctor", func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		r, err := doctorResult(ctx, nil)
		return encodeResult(r, err)
	})
}

// doctorLong is the help text of 'qhost doctor'.
const doctorLong = "doctor checks the host without asking a service that may not run: it reads files and asks systemd. It reports\n" +
	"each finding with its severity (ok, info, warning, error or unchecked), what was examined, the cause and the\n" +
	"next step, as a table or with --output json. At a terminal it then shows the repairs, asks once\n" +
	"and repairs after a yes; with --confirm it repairs without a question.\n\n" +
	"The checks, in this order:\n" +
	"  host service   the unit is installed, equal to the one of this release, valid and not hidden by a complete\n" +
	"                 unit under /etc/systemd/system; systemd reports the service active; /run/qhost belongs to\n" +
	"                 qhost:qhost with mode 0750; /var/lib/qhost belongs to qhost with mode 0700; the hash chain\n" +
	"                 of the action log is intact, as 'qhost audit verify' checks it\n" +
	"                 the vault of the host service: a locked vault is a warning that names why and the way to open it\n" +
	"                 ('qhost vault unlock', or the terminal interface); credentials that lie without a vault are an info\n" +
	"                 finding that points to 'sudo qhost vault setup'; the status is read through the service, so it needs\n" +
	"                 no root. Where /var/lib/qhost-host/vault exists, the folder of the machine key belongs to root with\n" +
	"                 mode 0700 and the key file to root with mode 0600 (unchecked without root). No finding has a repair\n" +
	"  station runner the units that run the orders of control stations equal those of this release; as root, what the\n" +
	"                 stations may run without an approval (/etc/qhost/station-permissions.json) can be read and belongs\n" +
	"                 to root alone, and so can the time up to which used orders were removed. While one of them is in\n" +
	"                 doubt, every order of a control station needs an approval\n" +
	"  host changes   only where /var/lib/qhost-host exists, else no finding: the folder is root-owned and closed to\n" +
	"                 writes by others; journal, transitions and station-orders belong to root with mode 0700; the latest 50 journal\n" +
	"                 entries to root with mode 0600. The repair sets owner and mode and follows no link; a link or\n" +
	"                 another file type is reported only, to be dealt with by hand. Its journal entry is written afterwards\n" +
	"  deploy service only when 'deploy-service setup' ran, else one info finding says so: the\n" +
	"                 unit equals the one of this release and is valid; systemd reports it active; the tmpfiles rule\n" +
	"                 and /run/qhost-deploy (root:qhost, 2750) are as the setup makes them; the socket and lock\n" +
	"                 in /run/qhost-deploy belong to no other user; /etc/qhost-deploy\n" +
	"                 belongs to root:root with mode 0755; /var/lib/qhost-deploy to root with mode 0700; the user and\n" +
	"                 group qhost-deploy of earlier setups are gone; the credential store below /var/lib/qhost-deploy\n" +
	"                 (credentials/, deploy-key* and credentials/*) is private: owner root, mode 0700 for the folder and 0600\n" +
	"                 for the files, regular files with one name, no link, no other entry; the service is asked for the\n" +
	"                 limits of its running containers (without root): a container that stayed at 80 percent of a limit\n" +
	"                 or more for 10 minutes, or whose process limit refused a process, is a warning with a suggested\n" +
	"                 limit, and the containers without a memory or process limit are one info line; a service that\n" +
	"                 does not run or has no history is unchecked, with the reason\n" +
	"  deploy instances  for each rootless engine set up with 'deploy-service setup --rootless', else one info\n" +
	"                 finding says so: the template unit equals the one of this release; qhost-deploy@<user> is\n" +
	"                 active; linger is on; the user has subordinate ids; /run/qhost-deploy-<user> is <user>:qhost\n" +
	"                 with mode 2750 and /var/lib/qhost-deploy-<user> belongs to the user with mode 0700; the engine\n" +
	"                 socket accepts a connection (checked as root, nothing is sent); the user is in neither qhost nor\n" +
	"                 docker; every stored file of the instance that this version refuses is an error of its own; its\n" +
	"                 credential store is private as that of the system engine, with the user of the instance as owner;\n" +
	"                 the limits of its containers are checked as for the system engine\n" +
	"  webhook receiver only when 'hook-service setup' ran, else one info finding says so: the unit equals the\n" +
	"                 one of this release and is valid; systemd reports it active; the tmpfiles rule and the marker\n" +
	"                 folders /run/qhost-hook and /run/qhost-hook/<instance> are as the setup makes them;\n" +
	"                 /etc/qhost-hook is root:qhost-hook with mode 0755; its config.json is a regular file, not a link,\n" +
	"                 root:qhost-hook with mode 0644, within the size the receiver reads, valid and without a hash twice\n" +
	"                 (a link is only reported, never followed, and no content of the file is shown)\n" +
	"  drop folders  where a deploy service or an instance is set up: the tmpfiles rule\n" +
	"                 /etc/tmpfiles.d/qhost-events.conf and the folders /var/spool/qhost-events (root:qhost, 0751),\n" +
	"                 /var/spool/qhost-events/system (root:qhost, 2770) and /var/spool/qhost-events/<user> of each\n" +
	"                 instance (<user>:qhost, 2770) are as the setup makes them\n" +
	"  stacks for control stations  where a deploy service or an instance is set up: the tmpfiles rule\n" +
	"                 /etc/tmpfiles.d/qhost-stations.conf and the folders below /run/qhost-stations, one per role and\n" +
	"                 in it system and rootless-<user> (owned by the user of the service and the group of the account\n" +
	"                 of the role, 2750), are as the setup makes them\n" +
	"  docker engines the group docker exists, else one info finding says there is no system engine; docker is\n" +
	"                 active; /var/run/docker.sock accepts a connection (checked as root, nothing is sent); a\n" +
	"                 rootless engine without a deploy service that is set up but cannot be asked is a warning\n" +
	"                 (as root). Nothing here has a repair\n" +
	"  stack folders  for the system engine when its deploy service is set up and for each instance, else one info\n" +
	"                 finding says so, as root: every bound folder has the write grant in the drop-in, else one info\n" +
	"                 finding says none is bound; .git of a folder of the system engine is root-only, as\n" +
	"                 'qhost source secure' makes it; no data directory of a stack is missing; the findings of\n" +
	"                 'qhost stack check' of the engine are taken over with their severity; no entry of a folder,\n" +
	"                 the folder itself included and .qatlas, .env and secrets.env first, has an owner or group\n" +
	"                 without an account (an error), outside the data folders and the sources of bind mounts\n" +
	"                 and, where SELinux is active, each bound folder has the permanent rule and, to the depth of its\n" +
	"                 stacks and their entries, the type container_file_t that containers confined by SELinux need (an\n" +
	"                 error under enforcing, a warning under permissive or for a missing rule alone)\n" +
	"  owners         an owner or group without an account at /etc/qhost-*, /var/lib/qhost-* and /run/qhost-* is\n" +
	"                 an error, since the services read them as root and a later account would inherit the number\n" +
	"  SELinux        only where SELinux is active, else no finding: an info finding shows its mode (enforcing or\n" +
	"                 permissive); each qhost path that needs an SELinux label, today the folders\n" +
	"                 /var/lib/qhost-control/.ssh and /var/lib/qhost-control-propose/.ssh with the keys of the\n" +
	"                 control stations that sshd reads (type ssh_home_t), has its permanent rule in the local file\n" +
	"                 contexts and carries the type in the whole folder. Another type is an error under enforcing and a\n" +
	"                 warning under permissive, a missing rule alone a warning, since a relabel of the file system\n" +
	"                 would take the type away. Where a deploy service or instance is set up, the policy module qhost is installed as this release has it (an\n" +
	"                 error under enforcing, a warning under permissive; unchecked without root)\n" +
	"  access         a warning for each administrator account (in qhost and the admin group) that may run every command as root\n" +
	"                 with sudo without a password or is in the group docker; a rule without a password for some\n" +
	"                 commands is an info finding with the rule; without root only the own account's sudo rules are\n" +
	"                 asked, the others are unchecked. No repair: qhost changes neither sudoers nor groups\n" +
	"  transitions    every step of this release that the host does not have yet is an error; the next step is\n" +
	"                 'sudo qhost update migrate', for a step that only the deploy service runs at its start\n" +
	"                 'sudo systemctl restart qhost-deploy'\n" +
	"  stored state   every stored file of the deploy service that this version refuses by its format number, that\n" +
	"                 is damaged (not empty and no JSON object) or that it cannot read is an error of its own, with the\n" +
	"                 file and the number found and the number read, over sources, grants, notifications, window, hook\n" +
	"                 configuration (until the receiver is set up, which then checks it) and the engine state of each source; a\n" +
	"                 missing or empty file is none\n" +
	"  program        /usr/local/bin/qhost exists; the running host and deploy services run its version; no service\n" +
	"                 runs a program file that was replaced after its start; on the RHEL family the link /usr/bin/qhost\n" +
	"                 leads to the program, since sudo does not search /usr/local/bin there (a warning)\n\n" +
	"A check whose prerequisite has a finding that is not ok is not run and shows as unchecked with the reason.\n\n" +
	"Without sudo an administrator in the group qhost sees everything that is readable. The action log of the host\n" +
	"service, the stored state of each deploy service and whether its engine answers are read through a read command\n" +
	"of the service, with the same findings as with root. A check that needs root (the transitions, the journal of\n" +
	"the host changes, the credential stores, the configuration of the webhook receiver, the engine sockets of other\n" +
	"users' rootless engines and the stack folders) shows as unchecked with the hint to run 'sudo qhost doctor'; so\n" +
	"does a check whose service does not run or is too old to know the command, and a service process that only\n" +
	"root can inspect.\n\n" +
	"Exit codes: 0 when no finding has the severity error, also with warnings and unchecked checks; 3 when at\n" +
	"least one has; 1 when the command itself fails; 2 for a wrong use. The report is on standard output, so a\n" +
	"script reads the severity column.\n\n" +
	"Repairs: finding IDs as arguments restrict the report and the repairs to those findings. At a terminal (standard\n" +
	"input, output and error), without --output json and without --agent, doctor writes the report, shows on standard\n" +
	"error for each repair the sentence and the exact commands, and asks once; after a no it changes nothing.\n" +
	"--confirm repairs without a question and writes only the report of the state after the repairs, as agents and\n" +
	"scripts need it, for example 'sudo qhost doctor --confirm --output json'. Otherwise it only reports. After\n" +
	"repairs it runs the checks again. A repair that needs root is not run without it; the command names the sudo\n" +
	"call that runs it. Every repair that ran is written to the journal of the changes\n" +
	"of the host and to the action log of the host service; with the host service not running that is a\n" +
	"warning, and the repair stands. A repair that restarts a deploy service first waits up to 10 minutes for its\n" +
	"run to end, and changes nothing if a run still works then. The repairs:\n" +
	"  deploy service   the steps 'deploy-service setup' plans: unit, tmpfiles rule, channel directory,\n" +
	"                   settings directory, and the user and group of earlier setups with their state; the\n" +
	"                   state directory gets owner and mode\n" +
	"  deploy instances the steps 'deploy-service setup --rootless <user>' plans: template unit, linger, tmpfiles\n" +
	"                   rule, channel directory, start; the unit then restarts. The state directory gets owner and\n" +
	"                   mode. The engine, the subordinate ids and the groups of the user have no repair: nothing is\n" +
	"                   repaired at Docker, and qhost does not change the groups of a user\n" +
	"  webhook receiver the steps 'hook-service setup' plans with the stored address: unit, tmpfiles rule, marker\n" +
	"                   folders, settings directory, start; its config.json gets owner and mode, a file that is too large\n" +
	"                   or does not validate is set aside as under 'stored state' and 'hook-service setup' writes a new\n" +
	"                   one with the default address, the plan naming the hooks to issue again, and the hooks that share\n" +
	"                   a hash are all removed from the file and named to issue again; the receiver then restarts\n" +
	"  drop folders     the steps of the setup that plan the tmpfiles rule and the folders of all instances\n" +
	"  stack folders    the write grant of the bound folders of the system engine, as every command as root gives it;\n" +
	"                   'qhost source secure' for .git; 'qhost stack datadir <stack>' for missing data directories,\n" +
	"                   with the owner the finding proposes, which also deploys the stack; an owner or group\n" +
	"                   without an account goes to root in a folder of the system engine and to the user of the\n" +
	"                   instance and its group in a rootless one, only the number without an account, links not\n" +
	"                   followed, modes and data folders as they are; for the SELinux labels the rule with\n" +
	"                   'semanage fcontext' and 'restorecon -R' on the folder. 'stack check' findings have no repair\n" +
	"  docker engines   none: nothing is repaired at Docker\n" +
	"  host service     owner and mode of /run/qhost and /var/lib/qhost, then a restart of the service; a\n" +
	"                   broken hash chain of the action log has no repair\n" +
	"  transitions      the pending transition, with the code of 'qhost update migrate'; a step only the\n" +
	"                   deploy service runs at its start by a restart of that service\n" +
	"  program          a restart of each service that runs a replaced program file; the link /usr/bin/qhost if nothing\n" +
	"                   is there, while something else there has no repair\n" +
	"  SELinux          'semanage fcontext --add' (or --modify) with the type of the path, which needs the package\n" +
	"                   policycoreutils-python-utils, then 'restorecon -R' on the folder; the policy module qhost with\n" +
	"                   'semodule --install' from a copy in a new temporary folder; the mode of SELinux stays\n" +
	"  credential store owner and mode of the folder and files without following a link, then a restart of the\n" +
	"                   service; a link is moved to aside-<name>.aside-<UTC time stamp> in the state directory, kept and\n" +
	"                   never followed, and the value is to be set again; a file with a second name is replaced by a\n" +
	"                   private copy in the same folder (mode 0600, renamed over the name), while the other name, if it\n" +
	"                   exists outside the store, stays; an entry of another kind or name has no repair. No value is shown\n" +
	"  stored state     a stored file that this version refuses by its format number or that is damaged is renamed\n" +
	"                   next to itself (<file>.aside-<UTC time stamp>), never deleted and never replacing a file; the\n" +
	"                   journal of the host changes has it, so 'sudo qhost host undo <id>' moves it back while the old\n" +
	"                   name is free. The service that reads it, qhost-deploy, qhost-deploy@<user> or qhost-hook, then\n" +
	"                   restarts and starts afresh\n" +
	"  station runner   the units as 'qhost update migrate' writes them; a file of permissions in doubt is set aside as\n" +
	"                   under 'stored state', without a restart, and nothing is permitted until you permit it again\n" +
	"A finding without a repair is only reported, also when it is named."

// doctorOptions are the options of 'qhost doctor'; tests replace the terminal check and the answer.
var doctorOptions = kit.CommandOptions{Applied: recordRepair}

func newDoctorCommand(program *cobracli.Program, secrets *redact.Redactor) (*cobra.Command, error) {
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check the host and the qhost services and name the cause and the next step of each finding",
		Long:  doctorLong,
	}
	env := doctorEnv(secrets)
	reg, err := doctor.New(env)
	if err != nil {
		return nil, err
	}
	if err := kit.Attach(cmd, program, reg, doctorOptions); err != nil {
		return nil, err
	}
	return cmd, nil
}

// tuiDoctor is the report of the doctor in a diagnostic package of the terminal interface.
func tuiDoctor(ctx context.Context) (output.Result, error) { return doctorResult(ctx, nil) }

// tuiDoctorRun runs the checks of the findings view of the terminal interface, all or only those named by ID.
func tuiDoctorRun(ctx context.Context, ids ...string) (kit.Report, error) {
	reg, err := doctor.New(doctorEnv(nil))
	if err != nil {
		return kit.Report{}, err
	}
	return reg.Run(ctx, ids...)
}
