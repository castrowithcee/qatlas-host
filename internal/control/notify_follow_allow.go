package control

// NotifyFollowAllowedCommand and NotifyFollowAllowCommand read and change, at the host service, the list of the
// rootless instances that may follow the channels of the host. The host service reads the events of such an
// instance only while it is on the list; only root changes it. The system instance needs no entry.
const (
	NotifyFollowAllowedCommand = "notify.follow.allowed"
	NotifyFollowAllowCommand   = "notify.follow.allow"
)

// NotifyFollowAllowArgs are the arguments of NotifyFollowAllowCommand: the user of the rootless instance and
// whether it is on the list afterwards; both are required.
type NotifyFollowAllowArgs struct {
	User    string `json:"user"`
	Allowed *bool  `json:"allowed"`
}

// NotifyFollowAllowedResult answers both commands with the users on the list, in name order.
type NotifyFollowAllowedResult struct {
	Users []string `json:"users"`
}
