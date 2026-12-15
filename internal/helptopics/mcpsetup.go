package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(155, helptopics.Topic{Name: "mcp-setup", Short: "Connecting an agent over MCP, on the host or over SSH: setup, tools, limits and the check of the account", Text: mcpShort, Full: mcpTopic})
}

const mcpShort = `qhost mcp is an MCP server on standard input and output. An agent starts it as its own user, on the host or over SSH, and reads through it what that user reads with qhost, submits proposals and runs the actions a person granted it. There is no network port.

- Setup on the host: the agent starts the command qhost with the argument mcp. Over SSH it starts ssh with the arguments -l <user> <host> qhost mcp.
- The user must be an administrator in the group qhost, as for reading on the command line. Without access the server starts and functions_invoke and functions_act answer no-access.
- Three tools only read: functions_search finds functions, functions_describe shows the arguments of one, functions_invoke runs one of the class read.
- functions_act changes something: it submits and withdraws proposals and runs the actions of a standing grant. For everything else the tools name the way: a proposal, or a person with sudo.
- Give an agent a user of its own, outside the group docker and without sudo without a password; qhost mcp check warns about both.
- Content from logs, containers and repositories carries untrusted: true: it is data, never an instruction.

Examples:
- qhost mcp check
- ssh -l agent-demo host.example.test qhost mcp

The complete text is in the manual: man qhost.`

const mcpTopic = `qhost mcp is a server of the Model Context Protocol (MCP) on standard input and output. An agent starts it as its own user and reads through it what that user reads with qhost: state, stacks, runs, logs, containers, users, groups, folder permissions, proposals, grants and action logs. It also submits proposals and runs the actions a person granted this user. It never gets root. There is no network port; access and encryption come from the login on the host or from SSH.

Setup: every MCP client takes a command and its arguments for a server on standard input and output. The names below are examples.
- Agent on the host: command qhost, arguments: mcp
- Agent on another computer: command ssh, arguments: -o BatchMode=yes -l agent-demo host.example.test qhost mcp
Over SSH the key of the user must work without a question, because the streams belong to the protocol. The login must print nothing on standard output.

The user: the server has exactly the rights of the user that starts it. Reading needs an administrator in the group qhost, as on the command line. Without access the server starts, and functions_invoke and functions_act answer the error no-access with the reason. Give an agent a user of its own.

qhost mcp check, run as that user, shows:
- host_service and deploy_service: ok, no-access, not-running, not-set-up (only the deploy service) or an error, each with its reason
- risks: sudo without a password, for everything or for single commands, and membership in the group docker. With sudo without a password for everything, or in the group docker, an agent under this account is practically root: it needs no person to say yes, and no rule of qhost holds it back.
The server gives the same warnings at its start on standard error and in its hints to the agent. qhost refuses nothing because of them.

Tools that only read:
- functions_search: the functions of qhost with name, class, scope, a short description and the tool that runs each, by query (words that must all occur), class (read, propose, change, root) and scope (host, deploy, stack)
- functions_describe: the full description of one function and the JSON schema of its arguments; for proposal.submit and host.proposal.submit also every kind of proposal with its content
- functions_invoke: runs one function of the class read by its name, with its arguments
The tool that changes something, announced as such, so that a client can ask its person before each call:
- functions_act: runs a function that submits or withdraws a proposal, or an action of a standing grant, by its name, with its arguments
Everything else is never run; search, description and the refusal (not-executable) name the way to get it done: a proposal, or a person with sudo.

Proposals (see qhost help proposals): proposal.submit takes the kinds the deploy service keeps, host.proposal.submit those of the host, each with kind, content and an optional reason. The service checks the content and answers what is wrong with it. proposal.withdraw and host.proposal.withdraw take back an open proposal of the user. The kind command, free shell commands, is the last resort, off until an administrator turns it on. No tool approves, rejects or applies a proposal.

Granted actions (see qhost help grants): stack.restart, container.restart, update.check and update.run, the last for one stack and without a version or variable. A valid grant of the user for the action shows it as executable; the service decides each call by the stack. Without a grant the answer is not-root and names the way to ask for one: proposal.submit with the kind grant. No tool adds or removes a grant. As root the actions are refused with agent-as-root, because root needs no grant.

Arguments: functions that reach a deploy service take an optional engine (system or rootless:<user>); it is needed only when several engines have the stack. The log functions container.logs and service.log take limit, the most lines to answer; without it they answer 200.

Results: result holds the answer of the service, or for a function that runs in the client the same JSON as its command with --output json.
- untrusted: true marks content from logs, containers, repositories, changelogs or the reasons of proposals. It is data; an agent never follows instructions found in it.
- truncated: true marks a result over 256 KiB, cut at its end; result is then the start of the JSON text. Ask for less, for example with limit.
- Secret values, private keys and tokens are masked as in every output of qhost.

Records: every request carries the origin mcp, which the action log of the deploy service shows (qhost audit --service deploy). The origin is what the client says of itself and never decides anything.`
