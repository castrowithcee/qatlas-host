package tools

// Whether a deploy service answers the control stations of the host, apart from the main list to keep its size.
func init() {
	entries = append(entries,
		deployCmd("station.access.show", ClassRead, ScopeDeploy, "Show whether this deploy service answers the control stations of the host about its stacks.",
			none, "control stacks-access"),
		deployCmd("station.access.set", ClassChange, ScopeDeploy, "Switch whether the deploy service of a user who is no administrator answers the control stations of the host about its stacks. "+
			"That of the system engine and the instance of an administrator always answer.",
			object([]string{"on"}, props{"on": boolean()}), "control stacks-access"))
}
