package tools

// The proposals on a coupled host are their own file of entries, so the main list stays within its size.
func init() {
	entries = append(entries,
		hostCmd("control.propose", ClassPropose, "Propose one change to a host this host is coupled to as a control station with the role propose: all updates, the install of a recipe "+
			"the restart of a service, or restart, update (within its update rule) or deploy of a stack. Exactly one of updates, recipe, restart_service and stack with stack_action; "+
			"host is the name control.hosts answers, engine the Docker engine of the stack (system, the default, or rootless:<user>; control.hosts shows the engines of its stacks). Nothing changes there until an administrator of that host applies it.",
			object([]string{"host"}, props{"host": str(), "updates": boolean(), "recipe": str(), "restart_service": str(), "stack": str(), "engine": str(), "stack_action": str(), "reason": str()}),
			"control propose updates", "control propose recipe", "control propose restart-service", "control propose restart-stack", "control propose update-stack", "control propose deploy-stack"),
		hostCmd("control.proposals", ClassRead, "List the proposals this host sent as a control station to a coupled host, for the host and for its stacks, newest first, with their state. Asks that host over SSH each time.",
			object([]string{"host"}, props{"host": str()}), "control proposals"),
		hostCmd("control.withdraw", ClassPropose, "Withdraw an open proposal this host sent as a control station to a coupled host. An id of a proposal for a stack (p-) needs the engine control.proposals names.",
			object([]string{"host", "id"}, props{"host": str(), "id": str(), "engine": str()}), "control withdraw"))
}
