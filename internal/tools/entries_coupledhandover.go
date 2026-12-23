package tools

// The handovers this host leads as a control station are their own file of entries, so the main list stays within its size.
func init() {
	hosts := props{"source": str(), "source_engine": str(), "target": str(), "target_engine": str()}
	start := props{"stack": str()}
	known := props{"id": str()}
	for name, p := range hosts {
		start[name], known[name] = p, p
	}
	args := object([]string{"id", "source", "target"}, known)
	move := object([]string{"source", "target", "stacks"}, props{"source": str(), "target": str(), "stacks": map[string]any{"type": "array",
		"items": object([]string{"stack"}, props{"stack": str(), "source_engine": str(), "target_engine": str()})}})
	entries = append(entries,
		hostCmd("control.handover.preview", ClassRead, "Compare, as a control station, what moving several stacks from one coupled host (source) to another (target) takes with what the target has: what blocks each stack, and the free space, memory, cores, published ports and engines. It changes nothing; a finding stops nothing.",
			move, "control handover preview"),
		hostCmd("control.handover.start", ClassPropose, "Begin, as a control station, the handover of a stack from one coupled host (source) to another (target), named as control.hosts answers them: the target makes a key for it, and the export is proposed to the source. "+
			"The engines are system, the default, or rootless:<user>, and never change their kind. Nothing changes until an administrator of the source approves. The answer names the id.",
			object([]string{"stack", "source", "target"}, start), "control handover start"),
		hostCmd("control.handover.continue", ClassPropose, "Do the next step of a handover this host leads, when the states of both hosts allow one: start the transfer of the encrypted archive in the background, propose the import, hand the receipt to the source and propose the removal, or end a failed one on the target first and then on the source.",
			args, "control handover continue"),
		hostCmd("control.handover.show", ClassRead, "Show how a handover this host leads stands: the state on both hosts, what is next and who has to approve it, the progress, and the fingerprint of the key and the checksum of the archive to compare.",
			args, "control handover show"),
		hostCmd("control.handover.cancel", ClassPropose, "End a handover this host leads, the target first. The source starts the stack again when it ran before the export; it is left alone when the stack may run on the target.",
			args, "control handover cancel"))
}
