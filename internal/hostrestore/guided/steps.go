// Package guided leads through the restore of a whole host: its steps in their order, what became of each and which one
// comes next. The command of each step runs its change and records it here, so a restore goes on after an abort, a
// restart or a new login, and in the interface as on the command line. The progress says what was tried; what a step
// still has to do is always read again from the snapshot and this server.
package guided

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
)

// ID names a step in the progress and on the command line.
type ID string

// The steps.
const (
	StepTarget   ID = "target"
	StepSnapshot ID = "snapshot"
	StepCompare  ID = "compare"
	StepOldOff   ID = "old-server-off"
	StepPackages ID = "packages"
	StepRecipes  ID = "recipes"
	StepAccounts ID = "accounts"
	StepData     ID = "data"
	StepServices ID = "services"
	StepQhost    ID = "qhost"
	StepDeploy   ID = "deploy"
	StepStacks   ID = "stacks"
	StepFirewall ID = "firewall"
	StepSSH      ID = "ssh"
	StepStations ID = "stations"
	StepBackup   ID = "backup"
	StepDoctor   ID = "doctor"
	StepReboot   ID = "reboot"
)

// Step is one step of the restore.
type Step struct {
	ID    ID
	Title string
	// Command is the command below 'qhost backup' that runs the change of the step and Action its action; both are empty
	// for a step without a change of its own.
	Command, Action string
	// After are the steps whose result this one builds on. They are a hint and lock nothing.
	After []ID
	// Deadline says that the change is taken back unless a new login confirms it.
	Deadline bool
	// Manual says that a person marks the step as done.
	Manual bool
}

func change(id ID, title, command, action string, after ...ID) Step {
	return Step{ID: id, Title: title, Command: command, Action: action, After: after}
}

func timed(s Step) Step { s.Deadline = true; return s }

// Steps are all steps in their order. Firewall and SSH come late, because only they can lock somebody out.
var Steps = []Step{
	{ID: StepTarget, Title: "Connect the backup target with its key"},
	{ID: StepSnapshot, Title: "Choose the snapshot", After: []ID{StepTarget}},
	{ID: StepCompare, Title: "Compare the old server with this one", After: []ID{StepSnapshot}, Manual: true},
	{ID: StepOldOff, Title: "Make sure that the old server is off", Manual: true},
	change(StepPackages, "Package sources and packages", "restore-packages", hostchange.ActionBackupRestorePackages),
	change(StepRecipes, "Software recipes and Docker", "restore-recipes", hostchange.ActionBackupRestoreRecipes, StepPackages),
	change(StepAccounts, "Accounts and groups", "restore-accounts", hostchange.ActionBackupRestoreAccounts, StepPackages),
	change(StepData, "Files of the accounts and services", "restore-data", hostchange.ActionBackupRestoreData, StepAccounts),
	change(StepServices, "Jobs, own units and system settings", "restore-services", hostchange.ActionBackupRestoreServices, StepPackages, StepAccounts, StepData),
	change(StepQhost, "Qatlas Host with its vault", "restore-qhost", hostchange.ActionBackupRestoreQhost),
	change(StepDeploy, "Deploy services and sources", "restore-deploy", hostchange.ActionBackupRestoreDeploy, StepRecipes, StepAccounts, StepData),
	change(StepStacks, "Stacks with their data", "restore-stacks", hostchange.ActionBackupRestoreStacks, StepOldOff, StepDeploy),
	timed(change(StepFirewall, "Open ports of the firewall", "restore-firewall", hostchange.ActionBackupRestoreFirewall, StepServices, StepStacks)),
	timed(change(StepSSH, "SSH keys and settings of the server", "restore-ssh", hostchange.ActionBackupRestoreSSH, StepOldOff, StepFirewall)),
	change(StepStations, "Control stations", "restore-stations", hostchange.ActionBackupRestoreStations, StepSSH),
	{ID: StepBackup, Title: "Switch the regular backup on", After: []ID{StepOldOff, StepQhost, StepStacks}},
	{ID: StepDoctor, Title: "Check the host with doctor", After: []ID{StepStations, StepBackup}, Manual: true},
	{ID: StepReboot, Title: "Restart the server as a test", After: []ID{StepDoctor}, Manual: true},
}

// Lookup finds a step.
func Lookup(id ID) (Step, bool) { return find(func(s Step) bool { return s.ID == id }) }

func byAction(action string) (Step, bool) {
	return find(func(s Step) bool { return s.Action != "" && s.Action == action })
}

func find(match func(Step) bool) (Step, bool) {
	if i := slices.IndexFunc(Steps, match); i >= 0 {
		return Steps[i], true
	}
	return Step{}, false
}

// planSteps are the steps that bring back a part of the plan of a comparison (backupcompare.Part), by the ID of the part.
var planSteps = map[string]ID{
	"package-sources": StepPackages, "packages": StepPackages, "docker-config": StepRecipes, "recipe-tools": StepRecipes, "accounts": StepAccounts,
	"home": StepData, "root-home": StepData, "srv-opt": StepData, "usr-local": StepData,
	"cron": StepServices, "sysctl": StepServices, "timezone": StepServices, "sudo": StepServices, "hosts": StepServices, "hostname": StepServices,
	"own-units": StepServices, "package-services": StepServices, "wireguard": StepServices,
	"qhost-state": StepQhost, "vault": StepQhost, "qhost-config": StepQhost, "metrics-copy": StepQhost, "journal": StepQhost,
	"deploy-state": StepDeploy, "deploy-dumps": StepStacks, "stacks": StepStacks,
	"firewall": StepFirewall, "ssh-host-keys": StepSSH, "ssh-config": StepSSH, "control-keys": StepStations,
}

// StepOf is the step that brings a part of the plan back; false for a part that is made anew or stays out.
func StepOf(part string) (ID, bool) {
	if strings.HasPrefix(part, "stack:") {
		return StepStacks, true
	}
	id, ok := planSteps[part]
	return id, ok
}

// Args are the arguments after qhost for the step: confirmed they run it, and the output is read with
// hostrestore.ParseResults. With "--list" in more they only list its entries for hostrestore.ParseEntries.
func (s Step) Args(target, snapshot string, choice hostrestore.Selection, confirm bool, more ...string) []string {
	args := []string{"backup", s.Command, target, snapshot}
	for _, id := range choice.Skip {
		args = append(args, "--skip="+id)
	}
	for _, id := range choice.Add {
		args = append(args, "--add="+id)
	}
	args = append(args, more...)
	if confirm {
		args = append(args, "--confirm")
	}
	return args
}

// guide is the command that shows and leads the progress.
const guide = "sudo qhost backup restore-host"

func shown(args []string) string {
	return hostchange.Command{Argv: append([]string{"sudo", "qhost"}, args...)}.Display()
}

// commands are the commands of a person for the step as it stands now. Target and snapshot are empty before the start.
func (s Step) commands(target, snapshot string, v StepView) []string {
	named := target
	if named == "" {
		named = "<target>"
	}
	switch s.ID {
	case StepTarget:
		return []string{"sudo qhost backup target add <name> <kind> [key=value]... --existing --confirm"}
	case StepSnapshot:
		return []string{"sudo qhost backup target snapshots " + named + " --confirm", guide + " start " + named + " <snapshot>"}
	case StepBackup:
		return []string{"sudo qhost backup enable " + named + " --confirm"}
	case StepOldOff:
		return []string{guide + " done " + string(s.ID)}
	case StepDoctor:
		return []string{"sudo qhost doctor", guide + " done " + string(s.ID)}
	case StepReboot:
		return []string{"sudo qhost host apply " + hostchange.ActionHostReboot + " --confirm"}
	}
	switch {
	case snapshot == "":
		return nil
	case v.Cause == Unfinished:
		return []string{"sudo qhost host undo " + v.Entry}
	case v.State == Waiting:
		return []string{"sudo qhost host confirm " + v.Entry}
	case s.ID == StepCompare:
		return []string{shown([]string{"backup", "compare", target, snapshot}), guide + " done " + string(s.ID)}
	}
	return []string{shown(s.Args(target, snapshot, v.Choice, false))}
}
