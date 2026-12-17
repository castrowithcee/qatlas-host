package control

import "time"

// StackRemovePlanCommand answers the plan of removing a stack: everything that goes and everything that stays. It
// reads only, also from Git as last fetched. StackRemoveCommand removes the stack by exactly that plan, which its
// fingerprint binds: a plan that is another one by now answers CodePlanChanged and nothing is removed. Only root
// may run it, no grant covers it and no proposal carries it. A removal that stopped half way is continued by
// another plan and another call, also when the folder or the containers are gone already. Only the deploy service
// of the system engine removes stacks.
const (
	StackRemovePlanCommand = "stack.remove.plan"
	StackRemoveCommand     = "stack.remove"
)

// CodePlanChanged refuses a removal whose plan is no longer the confirmed one.
const CodePlanChanged = "plan-changed"

// StackRemoveTimeout is how long a client should wait for StackRemoveCommand: the stop of the containers, the
// deletion of their data, two Git round trips and the wait for the proxy to leave the network.
const StackRemoveTimeout = time.Hour

// StackRemovePlanArgs are the arguments of StackRemovePlanCommand. Imported says that the caller takes back an import
// that did not finish: whatever lies in the folder and every volume of the Compose project came with it, so neither a
// subfolder with a compose file of its own nor a configuration Compose cannot read blocks the removal. The commit is then
// named as the revert of the import, the engine forgets the stack as if it never was there, and backups, grants and
// settings of other stacks, which an import does not make, are left alone. It counts only until a run of the stack
// succeeded.
type StackRemovePlanArgs struct {
	Stack    string `json:"stack"`
	Imported bool   `json:"imported,omitempty"`
}

// StackRemoveArgs are the arguments of StackRemoveCommand. Confirm repeats the name of the stack. Finish says that
// the caller is done with the parts outside of the deploy service (routes, webhooks, ports): only then does the
// service forget an unfinished removal, so that a caller that broke off before still finds the ports. Imported is that
// of the plan.
type StackRemoveArgs struct {
	Stack       string `json:"stack"`
	Confirm     string `json:"confirm"`
	Fingerprint string `json:"fingerprint"`
	Finish      bool   `json:"finish,omitempty"`
	Imported    bool   `json:"imported,omitempty"`
}

// StackRemovePlan is the plan. Every list holds only what is there now, so the plan of a removal that stopped half
// way shows the rest. Blocked holds the reasons that keep the stack from being removed; the list is empty when
// nothing does. Nothing tells that the service has nothing left to remove.
type StackRemovePlan struct {
	Stack string `json:"stack"`
	// Listed tells that the stack is in the working copy; false for one whose folder left the repository before.
	Listed bool `json:"listed"`
	// Resumed tells that an earlier removal of the stack did not finish.
	Resumed bool `json:"resumed"`
	Nothing bool `json:"nothing"`
	// Source is the bound folder the stack lies in. Folder is the folder that is deleted, "" when none is. Root
	// says that Folder is the source itself: its content goes, .git and .qatlas and the binding stay.
	Source string `json:"source"`
	Folder string `json:"folder"`
	Root   bool   `json:"root,omitempty"`
	// Entries are the files and folders directly in Folder, EntriesMore how many the list leaves out.
	Entries     []string `json:"entries,omitempty"`
	EntriesMore int      `json:"entries_more,omitempty"`
	// Settings is the settings file of the stack, relative to Source, "" when there is none.
	Settings string `json:"settings,omitempty"`
	// Changes are the uncommitted changes that are lost, because no commit keeps them, ChangesMore how many the
	// list leaves out.
	Changes     []StackRemoveChange `json:"changes,omitempty"`
	ChangesMore int                 `json:"changes_more,omitempty"`
	// Commit is the commit that deletes the folder and the settings file, nil when the branch has neither.
	Commit *StackRemoveCommit `json:"commit,omitempty"`
	// Containers go with their anonymous volumes. Volumes and Networks are those Compose made for the stack.
	Containers       []string `json:"containers,omitempty"`
	Volumes          []string `json:"volumes,omitempty"`
	AnonymousVolumes []string `json:"anonymous_volumes,omitempty"`
	Networks         []string `json:"networks,omitempty"`
	// ProxyNetwork is the network with the reverse proxy that qhost made for the stack, "" when there is none.
	ProxyNetwork string `json:"proxy_network,omitempty"`
	// Backups counts the backups before updates; Dumps tells that the dumps of its databases are kept.
	Backups int  `json:"backups,omitempty"`
	Dumps   bool `json:"dumps,omitempty"`
	// Grants are the grants on the stack, each as "<user> <action>". PromoteRefs are the stacks whose settings name
	// this one as update.promote_source; each gets a commit of its own that drops the entry.
	Grants      []string `json:"grants,omitempty"`
	PromoteRefs []string `json:"promote_refs,omitempty"`
	// Ports are the ports of the host the stack publishes. The service closes none.
	Ports []StackRemovePort `json:"ports,omitempty"`
	// Keeps is what stays although it belongs to or was used by the stack.
	Keeps    []StackRemoveKept `json:"keeps"`
	Warnings []string          `json:"warnings,omitempty"`
	Blocked  []string          `json:"blocked"`
	// Fingerprint binds StackRemoveCommand to this plan.
	Fingerprint string `json:"fingerprint"`
}

// MaxStackRemoveList bounds Entries and Changes of a plan; its fingerprint covers what they leave out.
const MaxStackRemoveList = 200

// StackRemoveChange is an uncommitted change, its path relative to the source.
type StackRemoveChange struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
}

// StackRemoveCommit is the commit of a removal. Paths are all it deletes. Remote is the address it is pushed to, ""
// for a source without a remote.
type StackRemoveCommit struct {
	Message string   `json:"message"`
	Paths   []string `json:"paths"`
	Remote  string   `json:"remote,omitempty"`
}

// PublishedPort is a range of ports of the host; From equals To for one port. Protocol is tcp or udp.
type PublishedPort struct {
	From     int    `json:"from"`
	To       int    `json:"to"`
	Protocol string `json:"protocol"`
}

// Overlaps tells whether two ranges share a port of the same protocol.
func (p PublishedPort) Overlaps(o PublishedPort) bool {
	return p.Protocol == o.Protocol && p.From <= o.To && o.From <= p.To
}

// StackRemovePort is a published port of the stack with the containers of others that publish it as well.
type StackRemovePort struct {
	PublishedPort
	UsedBy []string `json:"used_by,omitempty"`
}

// Kinds of a StackRemoveKept.
const (
	StackKeptRuns       = "runs"        // the runs, their logs, the action log and the entry of the stack as removed
	StackKeptGitHistory = "git-history" // the Git history with its tags
	StackKeptTargets    = "backup-targets"
	StackKeptImages     = "images"
	StackKeptVolume     = "volume"     // a volume that is external, in use elsewhere or not made by the stack
	StackKeptNetwork    = "network"    // likewise a network
	StackKeptBind       = "bind-mount" // a host path outside of the folder of the stack
	StackKeptFile       = "file"       // a file or folder next to the stack that qhost cannot tell to be its own
)

// StackRemoveKept is one thing that stays, with the reason.
type StackRemoveKept struct {
	Kind   string `json:"kind"`
	Name   string `json:"name,omitempty"`
	Reason string `json:"reason"`
}

// Parts of a StackRemoveResult in the order they are done. The command line adds the parts outside of the service.
const (
	StackPartCommit       = "commit"
	StackPartContainers   = "containers"
	StackPartVolumes      = "volumes"
	StackPartNetworks     = "networks"
	StackPartFolder       = "folder"
	StackPartWorkingCopy  = "working-copy"
	StackPartProxyNetwork = "proxy-network"
	StackPartBackups      = "backups"
	StackPartDumps        = "dumps"
	StackPartGrants       = "grants"
	StackPartPromoteRefs  = "promote-source"
	StackPartRoute        = "route"
	StackPartWebhook      = "webhook"
	StackPartPort         = "port"
)

// States of a StackRemovePart.
const (
	StackPartDone    = "done"
	StackPartNothing = "nothing" // there was nothing to remove
	StackPartFailed  = "failed"
	StackPartSkipped = "skipped" // not tried, because an earlier part failed
	StackPartKept    = "kept"    // left in place by a decision, such as a port that stays open
)

// StackRemovePart is what became of one part.
type StackRemovePart struct {
	Part   string `json:"part"`
	State  string `json:"state"`
	Detail string `json:"detail,omitempty"`
}

// StackRemoveResult answers StackRemoveCommand once the removal has begun; a request refused before that answers an
// error and removed nothing. Complete is true when no part failed or was skipped. Halted is true when a part failed
// that the later ones need, so the parts outside of the service wait for the next call too.
type StackRemoveResult struct {
	Stack    string            `json:"stack"`
	Commit   string            `json:"commit,omitempty"`
	Parts    []StackRemovePart `json:"parts"`
	Complete bool              `json:"complete"`
	Halted   bool              `json:"halted,omitempty"`
}
