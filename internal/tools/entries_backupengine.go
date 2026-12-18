package tools

// The entry of what the regular backup records of a container engine.
func init() {
	entries = append(entries,
		deployCmd("backup.engine", ClassRead, ScopeDeploy, "Read what the regular backup records of the container engine: the ID mapping of its containers, the folder of its volumes and the folder of each stack.", none),
	)
}
