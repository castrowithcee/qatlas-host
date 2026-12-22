package service

// The ways out of refusals, each one sentence naming the qhost action that clears the refusal.
const (
	wayNoRepo        = "no stacks repository is bound; 'qhost repo set' or 'qhost source add' binds one"
	wayNoRepoCopy    = "the working copy cannot be read; 'qhost repo set' binds the repository again"
	wayRunActive     = "a run of this stack is already active; 'qhost stack runs' shows it, run the command again when it has ended"
	wayUnreadable    = "the stack cannot be read; 'qhost stack check' names the problem"
	wayGrantNoCover  = "a grant covers only a container of its own stack; run the command as root, or add a grant for the stack of this container with 'qhost grant add'"
	wayGrantEnded    = "the grant for this ended before its turn came, so it did not begin"
	wayRightEnded    = "the right to this update ended, so this step did not begin"
	wayGrantsFile    = "the grants file cannot be read and is left unchanged; no grant counts until 'sudo qhost doctor --fix' sets it aside"
	wayPushRemote    = "; 'qhost source remote' points the folder at another remote"
	wayGitUnsafe     = "; for a folder of the system engine 'sudo qhost source secure' makes its .git root-only"
	wayRepoBound     = "the stack folder is already bound to another repository; 'qhost source remove' unbinds it first"
	wayOtherEngine   = "; restore it with 'qhost stack backup restore --engine' naming the engine it was made in"
	wayProjectFolder = "; 'qhost source inspect' shows what the folder holds"
	wayOverlap       = "; 'qhost source remove' unbinds the stack folder bound earlier"
)
