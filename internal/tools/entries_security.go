package tools

func init() {
	entries = append(entries,
		hostCmd("security.accept", ClassChange, "Mark an open finding of security.read as known, named by its ID, for this content of the file.",
			object([]string{"id"}, props{"id": integer()}), "host security accept"),
	)
}
