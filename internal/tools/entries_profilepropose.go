package tools

// Sending a profile to coupled hosts is its own file of entries, so the main list stays within its size.
func init() {
	entries = append(entries, hostCmd("control.profile.propose", ClassPropose, "Ask the coupled hosts, named in hosts or by their group, whether they take a profile for a layer (base, role or deviation) and, with confirm, propose it once to each that does. "+
		"Answers for each host what became of it. A profile with a password is refused. Nothing changes on a host until an administrator there approves it. Only a person runs it: the command line refuses an agent.",
		object([]string{"layer", "profile"}, props{"hosts": strList(), "group": str(), "layer": str(), "profile": str(), "reason": str(), "confirm": boolean()}), "control propose profile"))
}
