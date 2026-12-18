package tools

// The display name of the host is its own file of entries, so the main list stays within its size.
func init() {
	entries = append(entries,
		local("host.display-name.show", ClassRead, ScopeHost, "Show the display name of the host that notifications show next to its host name.",
			none, "host display-name show"),
		local("host.display-name.switch", ClassRoot, ScopeHost, "Set or clear the display name of the host; an empty name clears it.",
			nameArg, "host display-name set", "host display-name clear"))
}
