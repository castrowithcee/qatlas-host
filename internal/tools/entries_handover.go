package tools

// The handovers of stacks between two hosts are their own file of entries, so the main list stays within its size.
func init() {
	args := object([]string{"id", "stack"}, props{"id": str(), "stack": str(), "proposal": str(), "receipt": str()})
	entries = append(entries,
		deployCmd("handover.list", ClassRead, ScopeDeploy, "List the handovers of stacks to or from another host that a control station leads, with their state, the fingerprint of the key and the checksum of the archive to compare on both hosts. No key, receipt or path.",
			object(nil, props{"id": str()}), "stack handover list"),
		deployCmd("handover.open", ClassChange, ScopeStack, "Read where the archive of a handover lies and the private key that opens it, as long as its import is proposed or runs; only root runs it, during the approval of the import.", args),
		deployCmd("handover.begin", ClassChange, ScopeStack, "Begin the export, the import or the removal of a handover whose proposal is being approved; only root runs it, during the approval.", args),
		deployCmd("handover.done", ClassChange, ScopeStack, "Report the end of the export, the import or the removal of a handover; after a failed export the service starts the stack again when it ran. Only root runs it, during the approval.",
			object([]string{"id", "stack", "outcome"}, props{"id": str(), "stack": str(), "outcome": oneOf("done", "failed", "retry"), "size": integer(), "sha256": str(),
				"receipt_sha256": str(), "receipt": str(), "restarted": boolean(), "message": str()})))
}
