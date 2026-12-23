package cli

// notifyShortHelp is the short form of the commands about notification channels.
var notifyShortHelp = map[string]string{
	"notify": `A channel receives the events it selected: a webhook, a Slack channel, a Telegram chat or an e-mail address.

- list shows the channels, add creates one, set changes its settings, remove deletes one and test sends one test message.
- follow shows or switches whether a deploy service uses the channels of the host instead of its own.
- The parts that grant the right to send are stored as credentials by the service and never shown again.
- list needs no sudo for an administrator in the group qhost; add, set, remove, test and follow on or off need sudo. See 'qhost help notifications'.

Example:
  qhost notify list`,

	"notify list": `list shows each channel with its type, its events, report setting and settings, never its secret parts.

- It needs no sudo for an administrator in the group qhost.
- --engine selects the deploy service whose channels are shown. A service that follows the host says so: its own channels then rest.

Example:
  qhost notify list`,

	"notify add": `add stores a channel. A name has 1 to 32 characters: lowercase letters, digits or '-', starting with a letter.

- --type is webhook, slack, telegram or smtp. Webhook and slack take none; telegram takes --chat-id and optionally --base-url; smtp takes --host, --from and --to, optionally --port, --security, --user, --sender-name, --accent-color, --logo, --footer.
- --events takes a comma list of succeeded, failed, rolled-back, rollback-failed, not-ready, ready, container-failed, recovered, recovery-failed, stopped-outside, update-available, patch-available, check-failed, resource-limit-near, recurring-failure and proposal-submitted, and for a channel of the host also the events of the host that 'qhost help notifications' lists; default all of them but proposal-submitted.
- --immediate-events sets events the channel gets at once, in addition to rollback-failed and recovery-failed, which always go at once; the other events are collected for 5 minutes and sent as one table (not by a webhook).
- --report off|daily|weekly: how often a channel of the host gets the security report, default weekly.
- --send-logs adds the last 10 log lines of each container that was not ready to rolled-back and rollback-failed, and those of the failed container with its healthcheck output to container-failed. WARNING: a password or token the application prints itself is not replaced and leaves the host. Without it no log line is sent.
- Secret parts are never an argument: they are asked for without echo, or piped on standard input.

Example:
  sudo qhost notify add ops --type webhook --events rolled-back,check-failed`,

	"notify set": `set changes the settings of an existing channel that are not secret. Its secret parts stay in the credential store.

- Settings: --events, --immediate-events, --send-logs, --report (channels of the host) and those of the type (smtp: --host, --port, --security, --from, --to, --user, --sender-name, --accent-color, --logo, --footer; telegram: --chat-id, --base-url).
- Only the flags given change something. A list replaces the stored one, and a setting is replaced, never cleared; --send-logs=false turns the log lines off. The own look of an smtp channel (--sender-name, --accent-color, --logo, --footer) is the exception: an empty value removes the setting.
- Narrowing --events drops the immediate events the channel no longer receives, unless --immediate-events is given. The result is checked like a new channel.
- Name, type and secret parts cannot be changed, and an smtp channel without a user cannot get one: remove and add it again.
- It needs sudo.

Example:
  sudo qhost notify set ops --events failed,rolled-back`,

	"notify remove": `remove deletes the channel and the credentials stored for it; they cannot be brought back.

- At a terminal it asks first, default no. Without a terminal it refuses unless --yes is given; with --agent, --yes is always needed.
- It needs sudo.

Example:
  sudo qhost notify remove ops --yes`,

	"notify test": `test sends a short message through the channel once, without retries, and reports the outcome.

- An smtp channel with an own look sends the test message in it.
- A failure carries the error class of the delivery, for example auth, unreachable, tls or timeout, as its exit code.
- It needs sudo.

Example:
  sudo qhost notify test ops`,

	"notify follow": `follow shows or switches whether a deploy service follows the channels of the host.

- A service that follows hands its events to the host service and sends none through its own channels, which stay and rest. 'on' needs the drop folder of the host service.
- Without an argument it shows the setting; on and off switch it and need sudo.
- --engine names the service. Without it the command reaches the service of the system engine, else the only one.
- A new service of the system engine follows the host; the instance of a rootless engine keeps its own channels. The following of a rootless instance takes effect only after an administrator switches it on with sudo: 'on' first lists the instance at the host service, then sets it; 'off' resets it first, then removes the entry. If the second step fails the message names the state and the command that repeats it.

Example:
  sudo qhost notify follow off --engine system`,
}
