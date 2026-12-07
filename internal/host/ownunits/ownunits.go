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
)

const suffix = ".service"

// Is reports whether the unit, with or without its .service suffix, is one of qhost: qhost itself and every unit
// in its name space, qhost-*, including the instances of a template.
func Is(unit string) bool {
	name := strings.TrimSuffix(unit, suffix)
	return name == Host || strings.HasPrefix(name, Host+"-")
}
