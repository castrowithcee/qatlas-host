package cli

// stackLimitsShortHelp is the short form of the commands about the limits for the stacks that Git brings in.
var stackLimitsShortHelp = map[string]string{
	"stack limits": `limits shows or sets how many stacks Git may bring in: max-stacks in all, max-new at once.

- New stacks over a limit do not start until a person decides; known stacks keep running.
- What a person confirms may go over a limit.
- Defaults: 256 in all, 10 at once, per deploy service.

Example:
  qhost stack limits show`,

	"stack limits show": `show names both limits, the known and the held back stacks, and how many of those start at the next poll.

- It needs no sudo for an administrator in the group qhost.
- --engine chooses the deploy service.

Example:
  qhost stack limits show`,

	"stack limits set": `set changes --max-stacks, --max-new or both.

- It asks first (default no) and says how many held stacks start; without a terminal it needs --yes.
- Run it with sudo.

Example:
  sudo qhost stack limits set --max-new 20`,

	"stack held": `held lists the new stacks a limit holds back, per source, with the number and the limit.

- None of them runs until it is let in or the limit is raised.
- It needs no sudo for an administrator in the group qhost.

Example:
  qhost stack held`,

	"stack admit": `admit lets named stacks held back, or all with --all, start once past the limits.

- It asks first (default no) and says how many start; without a terminal it needs --yes.
- --source narrows it to one source. The limits stay as they are.
- Run it with sudo.

Example:
  sudo qhost stack admit --all`,
}
