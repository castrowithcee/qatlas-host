package tools

// The commands that bring a new device to the hosts of a control station.
func init() {
	const person = " Only a person runs it: the command line refuses an agent."
	entries = append(entries,
		hostCmd("control.device.request", ClassChange, "Make the text of this host as a new device of another control station: its name and public keys, no secret. Contacts no host."+person,
			object([]string{"name"}, props{"name": str()}), "control device request"),
		hostCmd("control.device.propose", ClassChange, "Ask the coupled hosts how the device of a text stands and, with confirm, propose once to each host without a proposal to give it access. "+
			"Answers the state per host and the list of the hosts for the device. Nothing changes on a host until an administrator there applies the proposal."+person,
			object([]string{"text", "role"}, props{"text": str(), "role": str(), "group": str(), "reason": str(), "confirm": boolean()}), "control device propose"),
		hostCmd("control.device.import", ClassChange, "Show what a list of hosts from another control station adds here and, with confirm, keep the new hosts as waiting for their admission and ask them. "+
			"A host that is coupled already is never changed."+person,
			object([]string{"text"}, props{"text": str(), "confirm": boolean()}), "control device import"))
}
