package tools

// The limits for the stacks Git brings in and the stacks they hold back.
func init() {
	entries = append(entries,
		deployCmd("stacks.limits.show", ClassRead, ScopeDeploy, "Show the limits for the stacks Git brings in, and what other limits or further stacks would lead to; changes nothing.",
			object(nil, props{"max_stacks": integer(), "max_new": integer(), "adding": integer()}), "stack limits show"),
		deployCmd("stacks.limits.set", ClassChange, ScopeDeploy, "Set the limits for the stacks Git brings in; new stacks held back start at the next poll once no limit is reached any more.",
			object(nil, props{"max_stacks": integer(), "max_new": integer()}), "stack limits set"),
		deployCmd("stacks.held", ClassRead, ScopeDeploy, "List the new stacks held back by a limit, by source.", none, "stack held"),
		deployCmd("stacks.admit", ClassChange, ScopeDeploy, "Let new stacks of a source that a limit holds back in once: the named ones, or all of the list whose digest is given.",
			object([]string{"source"}, props{"source": str(), "stacks": strList(), "digest": str()}), "stack admit"))
}
