package tools

// The ways to a coupled host are their own file of entries, so the main list stays within its size.
func init() {
	entries = append(entries,
		hostCmd("control.route.set", ClassChange, "Set how this control station reaches a coupled host, named as control.hosts names it: over qrelay by service, person and machine, "+
			"directly at an address and port, or with relay_only no longer directly. Nothing is sent to the host. Only a person sets it: the command line refuses an agent.",
			object([]string{"host"}, props{"host": str(), "relay": anyObject(), "relay_only": boolean(), "address": str(), "port": integer()}), "control route set"),
		hostCmd("control.route.clear", ClassChange, "Take the way over qrelay to a coupled host away, refused for a host without a direct address. Only a person does it: the command line refuses an agent.",
			object([]string{"host"}, props{"host": str()}), "control route clear"))
}
