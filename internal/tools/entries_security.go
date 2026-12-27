package tools

func init() {
	entries = append(entries,
		hostCmd("security.accept", ClassChange, "Mark an open finding of security.read as known, named by its ID, for this content of the file.",
			object([]string{"id"}, props{"id": integer()}), "host security accept"),
		local("host.security.reaction", ClassRead, ScopeHost, "Show whether Qatlas Host answers a suspicion of a break-in after a login by itself, and for how long it then blocks the address.",
			none, "host security reaction show"),
		local("host.security.check", ClassRoot, ScopeHost, "Start the comparison of the installed programs with their packages now, unless a run is there already.",
			none, "host security check"),
		local("host.security.check-files", ClassRoot, ScopeHost, "Start the look for changed system files with AIDE now, unless a run is there already. Needs the software recipe aide.",
			none, "host security check-files"),
		local("host.security.accept-files", ClassRoot, ScopeHost, "Take an open change of system files of security.read into the stored state, with the content that the last run saw. The ID is that of a file, such as f12, or of a group, such as g3.",
			object([]string{"id"}, props{"id": str()}), "host security accept"),
	)
}
