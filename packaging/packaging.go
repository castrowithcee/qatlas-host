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

// HeavyTurnUnit is the template unit that holds a turn in the line of heavy tasks for a service of the system. The
// program installs it with the update; it is not in the release archive, because the archive allows
// no '@' in its paths.
//
//go:embed qhost-heavy-turn@.service
var HeavyTurnUnit []byte
