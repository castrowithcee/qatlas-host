package cli

// notifyShortHelp is the short form of the commands about notification channels.
var notifyShortHelp = map[string]string{
	"notify": `A channel receives the events it selected: a webhook, a Slack channel, a Telegram chat or an e-mail address.

- list shows the channels, add creates one, remove deletes one and test sends one test message.
- The parts that grant the right to send are stored as credentials by the service and never shown again.
- list needs no sudo for an administrator in the group qhost; add, remove and test need sudo. See 'qhost help notifications'.

Example:
  qhost notify list`,

	"notify list": `list shows each channel with its type, its events and its settings, never its secret parts.

- It needs no sudo for an administrator in the group qhost.
- --engine selects the deploy service whose channels are shown.

Example:
  qhost notify list`,

	"notify add": `add stores a channel. A name has 1 to 32 characters: lowercase letters, digits or '-', starting with a letter.

- --type is webhook, slack, telegram or smtp. Webhook and slack take no settings; telegram takes --chat-id and optionally --base-url; smtp takes --host, --from and --to, optionally --port, --security and --user.
- --events takes a comma list of succeeded, failed, rolled-back, rollback-failed, not-ready, ready, container-failed, recovered, recovery-failed, update-available and check-failed; without it the channel receives all of them.
- --digest-wait is the quiet time in seconds, 0 to 600, and --immediate-events the events that never wait; defaults are 60 and rollback-failed, recovery-failed for smtp, telegram and slack, and 0 for a webhook, which takes only 0. The channel collects its other events and sends them as one message once no new event came for the wait, at the latest after 5 minutes. list shows both. An older qhost refuses the notify.json written with them as newer.
- --send-logs adds the last 10 log lines of each container that was not ready to rolled-back and rollback-failed. WARNING: a password or token the application prints itself is not replaced and leaves the host. Without it no log line is sent.
- Secret parts are never an argument: they are asked for without echo, or piped on standard input.

Example:
  sudo qhost notify add ops --type webhook --events rolled-back,check-failed`,

	"notify remove": `remove deletes the channel and the credentials stored for it; they cannot be brought back.

- At a terminal it asks first, default no. Without a terminal it refuses unless --yes is given; with --agent, --yes is always needed.
- It needs sudo.

Example:
  sudo qhost notify remove ops --yes`,

	"notify test": `test sends a short message through the channel once, without retries, and reports the outcome.

- A failure carries the error class of the delivery, for example auth, unreachable, tls or timeout, as its exit code.
- It needs sudo.

Example:
  sudo qhost notify test ops`,
}
