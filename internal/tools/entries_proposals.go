package tools

// The proposals on a coupled host are their own file of entries, so the main list stays within its size.
func init() {
	entries = append(entries,
		hostCmd("control.propose", ClassPropose, "Propose one change to a host this host is coupled to as a control station with the role propose: all updates, refresh of the package list, the install or the settings of a recipe, "+
			"the restart of a service, or restart, update (within its update rule) or deploy of a stack. Exactly one of updates, refresh, recipe, restart_service and stack with stack_action; settings (key=value, never a secret) and configure go with recipe; "+
			"host is the name control.hosts answers, engine the Docker engine of the stack (system, the default, or rootless:<user>; control.hosts shows the engines of its stacks). Nothing changes there until an administrator of that host applies it.",
			object([]string{"host"}, props{"host": str(), "updates": boolean(), "refresh": boolean(), "recipe": str(), "settings": strList(), "configure": boolean(), "restart_service": str(), "stack": str(), "engine": str(), "stack_action": str(), "reason": str()}),
			"control propose updates", "control propose recipe", "control propose restart-service", "control propose restart-stack", "control propose update-stack", "control propose deploy-stack"),
		hostCmd("control.proposals", ClassRead, "List the proposals this host sent as a control station to a coupled host, for the host and for its stacks, newest first, with their state. Asks that host over SSH each time.",
			object([]string{"host"}, props{"host": str()}), "control proposals"),
		hostCmd("control.withdraw", ClassPropose, "Withdraw an open proposal this host sent as a control station to a coupled host. An id of a proposal for a stack (p-) needs the engine control.proposals names.",
			object([]string{"host", "id"}, props{"host": str(), "id": str(), "engine": str()}), "control withdraw"),
		hostCmd("control.permissions", ClassRead, "Show which groups of actions a coupled host lets this host, as a control station, run without an approval. Asks that host over SSH each time.",
			object([]string{"host"}, props{"host": str()}), "control allowed"),
		hostCmd("control.station-key", ClassRead, "Show the fingerprint of the key of this host that a coupled host holds, which an administrator there names to permit something. Asks no one.",
			object([]string{"host"}, props{"host": str()}), "control allowed"),
		hostCmd("control.order", ClassChange, "Run one change on a coupled host without an approval, where that host permits it: the restart of a service, its updates (all, security, or refresh for the list only) or the install of a recipe (with configure its settings). "+
			"Exactly one of restart_service, updates and recipe; settings (key=value) and configure go with recipe. Signed with the key of this station and sent once; number is 32 random hexadecimal digits.",
			object([]string{"host", "number"}, props{"host": str(), "restart_service": str(), "updates": str(), "recipe": str(), "settings": strList(), "configure": boolean(), "number": str()}),
			"control propose restart-service", "control propose updates", "control propose recipe"),
		hostCmd("control.orders", ClassRead, "List the latest orders of this host that a coupled host still keeps, newest first: action, target, state and start. Asks that host over SSH each time.",
			object([]string{"host"}, props{"host": str()}), "control order"),
		hostCmd("control.order-status", ClassRead, "Show how an order of this host stands on a coupled host: running, done, failed or unclear, with a fixed reason where it has one, the ports the software needs open and whether the host needs a restart.",
			object([]string{"host", "number"}, props{"host": str(), "number": str()}), "control order"),
		hostCmd("control.stack.allowed", ClassRead, "Show what a coupled host lets this host, as a control station, run on its stacks without an approval, by stack and engine. Asks that host over SSH each time.",
			object([]string{"host"}, props{"host": str()}), "control allowed", "control stacks"),
		hostCmd("control.stack.order", ClassChange, "Run one action on a stack of a coupled host without an approval, where that host permits it: stack.restart, container.restart (with container), update.check or update.run (within the update rule). "+
			"Signed with the key of this station and sent once; number is 32 random hexadecimal digits.",
			object([]string{"host", "number", "action", "engine", "stack"}, props{"host": str(), "number": str(), "action": str(), "engine": str(), "stack": str(), "container": str()}),
			"control propose restart-stack", "control propose update-stack", "control propose restart-container", "control propose check-stack"),
		hostCmd("control.stack.orders", ClassRead, "List the latest orders of this host for stacks of a coupled host, newest first: action, engine, stack, state and start. Asks that host over SSH each time.",
			object([]string{"host"}, props{"host": str()}), "control order"),
		hostCmd("control.stack.order-status", ClassRead, "Show how an order of this host for a stack stands on a coupled host: running, done, failed or unclear, with a fixed reason where it has one.",
			object([]string{"host", "engine", "number"}, props{"host": str(), "engine": str(), "number": str()}), "control order"))
}
