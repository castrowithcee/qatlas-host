package tools

func init() {
	entries = append(entries,
		hostCmd("security.accept", ClassChange, "Mark an open finding of security.read as known, named by its ID, for this content of the file.",
			object([]string{"id"}, props{"id": integer()}), "host security accept"),
		local("host.security.check", ClassRoot, ScopeHost, "Start the comparison of the installed programs with their packages now, unless a run is there already.",
			none, "host security check"),
	)
}
