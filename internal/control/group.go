package control

import "time"

// ControlGroupSetCommand puts coupled hosts into a group, or out of any group when Group is empty, and
// ControlGroupRenameCommand renames a group. A group only orders what this control station shows: it is never sent
// to a host and grants nothing. Only root may send them. Their arguments are GroupSetArgs and GroupRenameArgs.
const (
	ControlGroupSetCommand    = "control.group.set"
	ControlGroupRenameCommand = "control.group.rename"
)

// GroupSetArgs names the hosts as control.hosts does and the group, empty for none.
type GroupSetArgs struct {
	Hosts []string `json:"hosts"`
	Group string   `json:"group"`
}

// GroupRenameArgs names the group to rename and its new name.
type GroupRenameArgs struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// The codes of a refused group change; an unknown host is CodeNotCoupled.
const (
	// CodeGroupInvalid: the name of the group is empty, too long or holds a character that does not print.
	CodeGroupInvalid = "group-invalid"
	// CodeNoSuchGroup: no coupled host belongs to the group.
	CodeNoSuchGroup = "no-such-group"
	// CodeGroupTaken: another group has the new name.
	CodeGroupTaken = "group-taken"
)

// GroupTimeout is how long a client should wait for the group commands: they only write a file.
const GroupTimeout = 30 * time.Second
