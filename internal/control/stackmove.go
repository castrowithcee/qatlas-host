package control

// StackMoveCheckCommand reports what the move of a stack to another host would take along, what blocks it and
// what it warns of. It only reads: no file is written, no container is touched and nothing is fetched.
const StackMoveCheckCommand = "stack.move-check"

// The codes of StackMoveIssue. A code names one condition, in Blocks or in Warnings.
const (
	// StackMoveRootStack: the stack is the whole folder of its source; it blocks the import into an existing source.
	StackMoveRootStack = "root-stack"
	// StackMoveRecipe: the stack belongs to a recipe of qhost.
	StackMoveRecipe = "recipe-stack"
	// StackMoveNotSystem: the stack runs in a rootless engine.
	StackMoveNotSystem = "engine-not-system"
	// StackMoveUncommitted: the stack folder has changes that are not committed.
	StackMoveUncommitted = "uncommitted-changes"
	// StackMoveRunActive: a run of the stack is going on.
	StackMoveRunActive = "run-active"
	// StackMoveOutsideBind: a bind mount, or a named volume, keeps its data outside the stack folder.
	StackMoveOutsideBind = "outside-bind-mount"
	// StackMoveOutsideFile: a file the compose files need lies outside the stack folder.
	StackMoveOutsideFile = "outside-file"
	// StackMoveAbsoluteBind: a bind mount names a path inside the stack folder as an absolute path.
	StackMoveAbsoluteBind = "absolute-bind-mount"
	// StackMoveSystemPath: a bind mount names a system path of the fixed list; it does not move and the other host needs it.
	StackMoveSystemPath = "system-path"
	// StackMoveUnreadable: the stack cannot be read.
	StackMoveUnreadable = "stack-unreadable"

	// StackMoveExternalNetwork: the stack joins a network declared external.
	StackMoveExternalNetwork = "external-network"
	// StackMoveExternalVolume: the stack uses a volume declared external.
	StackMoveExternalVolume = "external-volume"
	// StackMoveAnonymousVolume: a service has a volume without a name.
	StackMoveAnonymousVolume = "anonymous-volume"
	// StackMoveDumpWay: the data of a database is saved by a command or by stopping the container.
	StackMoveDumpWay = "dump-way"
	// StackMoveWebhook: a webhook calls the stack; its address belongs to this host.
	StackMoveWebhook = "webhook"
	// StackMoveGrants: grants name the stack.
	StackMoveGrants = "grants"
	// StackMovePromoteSource: settings of other stacks name this stack as the source of a promotion.
	StackMovePromoteSource = "promote-source"
	// StackMoveRegistryLogin: the stack pulls from a registry this instance holds a login for.
	StackMoveRegistryLogin = "registry-login"
)

// StackMoveFirewall is the What of StackMoveUnchecked for the ports of the firewall.
const StackMoveFirewall = "firewall"

// StackMoveIntoExisting is the Condition of a block that stops only the import into an existing source; the import
// as a source of its own stays possible.
const StackMoveIntoExisting = "import-into-existing-source"

// StackMoveIssue is a block or a warning: the condition, why it matters and what to do. Items are the names, keys
// and paths the condition is about; they never hold a value of .env, secrets.env or a command. A block with a
// Condition holds only where the Condition holds; without one it holds always.
type StackMoveIssue struct {
	Code      string   `json:"code"`
	Reason    string   `json:"reason"`
	Fix       string   `json:"fix"`
	Condition string   `json:"condition,omitempty"`
	Items     []string `json:"items,omitempty"`
}

// StackMoveRoute is a route of the reverse proxy that leads to the port Port of a service of the stack, with the kind of
// its certificate.
type StackMoveRoute struct {
	Domain  string `json:"domain"`
	Service string `json:"service"`
	Port    int    `json:"port,omitempty"`
	Cert    string `json:"cert,omitempty"`
}

// StackMovePort is a host port the stack publishes to every address. Open says the firewall lets everyone reach
// it, Reason is the reason the firewall gives for it.
type StackMovePort struct {
	Service string `json:"service"`
	Port    int    `json:"port"`
	Open    bool   `json:"open"`
	Reason  string `json:"reason,omitempty"`
}

// StackMoveImage is an image of the stack. Architecture is empty when the engine does not have the image locally
// or cannot tell.
type StackMoveImage struct {
	Image        string `json:"image"`
	Architecture string `json:"architecture,omitempty"`
}

// StackMoveUnchecked names a part of the check that could not be done and why. A part that is not here was checked.
// Blocker says a block may hide in the part: the move is not clear until it is.
type StackMoveUnchecked struct {
	What    string `json:"what"`
	Reason  string `json:"reason"`
	Blocker bool   `json:"blocker"`
}

// StackMoveCheckArgs are the arguments of StackMoveCheckCommand.
type StackMoveCheckArgs struct {
	Stack string `json:"stack"`
}

// StackMoveCheckResult answers StackMoveCheckCommand. Engine is the engine of the stack, EngineSystem or
// "rootless:<user>". The service fills the blocks, the warnings, Ports without Open and Reason, and Images; the
// client adds Routes, Open and Reason of the ports and the webhooks, and names in NotChecked what it could not
// read. A part named in NotChecked is unknown, not empty.
type StackMoveCheckResult struct {
	Stack      string               `json:"stack"`
	Engine     string               `json:"engine,omitempty"`
	Blocks     []StackMoveIssue     `json:"blocks"`
	Warnings   []StackMoveIssue     `json:"warnings"`
	Routes     []StackMoveRoute     `json:"routes,omitempty"`
	Ports      []StackMovePort      `json:"ports,omitempty"`
	Images     []StackMoveImage     `json:"images,omitempty"`
	NotChecked []StackMoveUnchecked `json:"not_checked,omitempty"`
}

// BlockerUnchecked tells whether a part that may hide a block could not be checked.
func (r StackMoveCheckResult) BlockerUnchecked() bool {
	for _, n := range r.NotChecked {
		if n.Blocker {
			return true
		}
	}
	return false
}

// FirewallUnchecked tells whether the firewall could not be read, so Open of the ports says nothing.
func (r StackMoveCheckResult) FirewallUnchecked() bool {
	for _, n := range r.NotChecked {
		if n.What == StackMoveFirewall {
			return true
		}
	}
	return false
}

// UnconditionalBlock tells whether a block holds whatever the target is.
func (r StackMoveCheckResult) UnconditionalBlock() bool {
	for _, b := range r.Blocks {
		if b.Condition == "" {
			return true
		}
	}
	return false
}

// CanExport tells whether the stack can be exported: no block holds unconditionally and every part that may hide
// one was checked. A block with a Condition stops only the import under that condition.
func (r StackMoveCheckResult) CanExport() bool {
	return !r.UnconditionalBlock() && !r.BlockerUnchecked()
}

// CanImportIntoExisting tells whether the stack can also be imported into an existing source: no block at all and
// every part that may hide one was checked.
func (r StackMoveCheckResult) CanImportIntoExisting() bool {
	return len(r.Blocks) == 0 && !r.BlockerUnchecked()
}
