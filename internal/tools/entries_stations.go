package tools

// Whether a deploy service answers the control stations of the host and what they may run without an approval, apart from the main list to keep its size.
func init() {
	entries = append(entries,
		deployCmd("station.access.show", ClassRead, ScopeDeploy, "Show whether this deploy service answers the control stations of the host about its stacks.",
			none, "control stacks-access"),
		deployCmd("station.access.set", ClassChange, ScopeDeploy, "Switch whether the deploy service of a user who is no administrator answers the control stations of the host about its stacks. "+
			"That of the system engine and the instance of an administrator always answer.",
			object([]string{"on"}, props{"on": boolean()}), "control stacks-access"),
		local("host.control.permission.list", ClassRead, ScopeHost, "List what control stations may run on this host without an approval: station, group, actions, last day and state; only the state valid allows anything.",
			none, "control permission list"),
		local("host.control.permission.add", ClassRoot, ScopeHost, "Allow a control station of the role propose a group of fixed actions without an approval; as the action control.permission-add of host.apply. "+
			"key is the fingerprint the station itself shows (station_key of control allowed there), not the one this host lists.",
			object([]string{"id", "group", "key"}, props{"id": str(), "group": str(), "key": str(), "expires": str()}), "control permission add"),
		local("host.control.permission.remove", ClassRoot, ScopeHost, "Take a group of actions from a control station again; as the action control.permission-remove of host.apply.",
			object([]string{"id", "group"}, props{"id": str(), "group": str()}), "control permission remove"))
}
