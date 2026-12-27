package hostchange

// The endings of refusals. Each names the way out through qhost, or the reason when there is none.
const (
	wayOtherAdmin = "; first make another user an administrator with 'qhost host apply user.set-admin <name> on' " +
		"(Host > Users in the terminal interface)"
	wayOtherAdminActs = "; another administrator can do that, so first make another user an administrator with " +
		"'qhost host apply user.set-admin <name> on' (Host > Users in the terminal interface) if there is none"
	wayOtherName = "; choose another name"
	// wayCertainLogin lets qhost tell the own session from the others.
	wayCertainLogin = "; run it right from a new SSH login, not in tmux, screen or the terminal of an editor"

	wayOtherGroup  = "; choose another group"
	wayStackConfig = "; change the settings of a stack with 'qhost stack settings set' or in the forms of the stack details"

	reasonSystemUser  = "; system accounts belong to the host and qhost does not delete them"
	reasonVirtualFS   = "; it shows the state of the kernel, not files that can be changed safely"
	reasonSystemRoot  = "; changing a whole system folder at once could break the host"
	reasonDevice      = "; devices are not files and cannot be copied or removed safely"
	reasonMount       = "; a mount belongs to the layout of the host and is left as it is"
	reasonNULByte     = "; the host would cut the argument at it"
	reasonSecretInArg = "; arguments are visible to every process on the host, a secret goes in on standard input only"
	reasonOwnSteps    = "; qhost runs only its own steps"
	reasonStateFile   = "; this protects every other file from being moved"
	reasonStateLink   = "; a link could lead to a file that is not a state file"
)
