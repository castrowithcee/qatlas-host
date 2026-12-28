// Package ownunits names the systemd units that qhost installs for itself. They are managed by qhost, never as
// ordinary services of the host, so every place that names or protects them reads the names from here.
package ownunits

import "strings"

// The units of qhost, without the .service suffix.
const (
	// Host is the host service.
	Host = "qhost"
	// Deploy is the deploy service; one instance Deploy@<user> runs for each rootless Docker engine.
	Deploy = "qhost-deploy"
	// Hook is the webhook receiver.
	Hook = "qhost-hook"
	// HeavyTurn is the template that holds a turn in the line of heavy tasks for a service of the system; its
	// instance is the kind of the task.
	HeavyTurn = "qhost-heavy-turn"
	// StationRunner is the template that runs one order of a control station; its socket has the same name.
	StationRunner = "qhost-station-runner"
	// StationRunnerNet is the same with network, for the orders that install packages or a recipe.
	StationRunnerNet = "qhost-station-runner-net"
	// BreakInReaction is the template that answers one suspicion of a break-in; its socket has the same name.
	BreakInReaction = "qhost-break-in-reaction"
	// ProgramCheck compares the installed programs with their packages; its timer has the same name, and so has its
	// instance of HeavyTurn.
	ProgramCheck = "qhost-program-check"
	// FileCheck looks for changed system files with AIDE; its timer and its instance of HeavyTurn have the same name.
	FileCheck = "qhost-file-check"
)

// BackupCheckTurn is the instance of HeavyTurn for the weekly check of the backups: a turn of its own in the line, so
// the check never runs beside a backup, which the instance of the kind backup could not tell apart.
const BackupCheckTurn = "backup-check"

// Template is the file name of the template unit name, as systemd names it.
func Template(name string) string { return name + "@" + suffix }

// Instance is the instance of the template unit name for instance.
func Instance(name, instance string) string { return name + "@" + instance + suffix }

const suffix = ".service"

// Is reports whether the unit, with or without its .service suffix, is one of qhost: qhost itself and every unit
// in its name space, qhost-*, including the instances of a template.
func Is(unit string) bool {
	name := strings.TrimSuffix(unit, suffix)
	return name == Host || strings.HasPrefix(name, Host+"-")
}
