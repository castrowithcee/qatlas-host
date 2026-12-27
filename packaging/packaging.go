// Package packaging carries the unit files of the services, so the program can install the deploy units
// without a release archive at hand.
package packaging

import _ "embed"

// DeployUnit is the systemd unit of the deploy service, as shipped in the release archive.
//
//go:embed qhost-deploy.service
var DeployUnit []byte

// DeployInstanceUnit is the template unit of a deploy service instance for the rootless engine of a user. It is
// not in the release archive, because the archive allows no '@' in its paths; the setup writes it.
//
//go:embed qhost-deploy@.service
var DeployInstanceUnit []byte

// HookUnit is the systemd unit of the webhook receiver. The setup installs it; it is not in the release archive.
//
//go:embed qhost-hook.service
var HookUnit []byte

// HostUnit is the systemd unit of the host service, as shipped in the release archive. The doctor compares the
// installed unit with it.
//
//go:embed qhost.service
var HostUnit []byte

// HelperSocketUnit is the socket unit of the root helper. It is not in the release archive: the program writes it
// together with the template unit, so that both come from one program.
//
//go:embed qhost-helper.socket
var HelperSocketUnit []byte

// HelperServiceUnit is the template unit the socket starts for each connection of the root helper. The release
// archive allows no '@' in its paths, so the program writes it.
//
//go:embed qhost-helper@.service
var HelperServiceUnit []byte

// HeavyTurnUnit is the template unit that holds a turn in the line of heavy tasks for a service of the system. The
// program installs it with the update; it is not in the release archive, because the archive allows
// no '@' in its paths.
//
//go:embed qhost-heavy-turn@.service
var HeavyTurnUnit []byte

// ProgramCheckUnit is the unit that compares the installed programs with their packages once a day. The program writes it
// with its timer, whose time comes from the schedule of the host; it is not in the release archive.
//
//go:embed qhost-program-check.service
var ProgramCheckUnit []byte

// FileCheckUnit is the unit that looks for changed system files with AIDE once a day, where the recipe is installed. The
// program writes it with its timer, as ProgramCheckUnit.
//
//go:embed qhost-file-check.service
var FileCheckUnit []byte

// StationRunnerSocketUnit is the socket unit of the runner of the orders of control stations, StationRunnerServiceUnit
// the template unit it starts for each connection. The program writes both, as those of the root helper.
//
//go:embed qhost-station-runner.socket
var StationRunnerSocketUnit []byte

//go:embed qhost-station-runner@.service
var StationRunnerServiceUnit []byte

// StationRunnerNetSocketUnit and StationRunnerNetServiceUnit are those of the runner for the orders that need the
// network, for updates, recipes and profiles. The first runner stays without one.
//
//go:embed qhost-station-runner-net.socket
var StationRunnerNetSocketUnit []byte

//go:embed qhost-station-runner-net@.service
var StationRunnerNetServiceUnit []byte

// BreakInReactionSocketUnit is the socket unit of the reaction to a suspicion of a break-in, BreakInReactionServiceUnit the
// template unit it starts for each connection. The program writes both, as those of the root helper.
//
//go:embed qhost-break-in-reaction.socket
var BreakInReactionSocketUnit []byte

//go:embed qhost-break-in-reaction@.service
var BreakInReactionServiceUnit []byte
