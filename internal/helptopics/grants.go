package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(150, helptopics.Topic{Name: "grants", Short: "Standing grants: allowing a user one action for a stack without sudo, listing and removing them", Text: grantsShort, Full: grantsTopic})
}

const grantsTopic = `A standing grant lets a person with root allow a user one action for one stack of a deploy service. The user can then take that action without sudo. The service must run.

Commands:
- sudo qhost grant add <user> <action> <stack> [--expires YYYY-MM-DD] [--engine <engine>] [--confirm]: allow the action for the stack
- qhost grant list [--stack <stack>] [--user <user>] [--engine <engine>]: show the grants with their state; runs without sudo for an administrator in the group qhost
- sudo qhost grant remove <id> [--engine <engine>] [--confirm]: withdraw the grant with that id

Actions, and no others:
- stack.restart: restart a stack
- container.restart: restart a container of the stack
- update.check: ask the registries and GitHub for the stack without the wait that applies to others
- update.run: start an update of the stack within its update rule

A user with access can ask for a grant for themselves with qhost proposal submit --kind grant; a person with root approves it with sudo qhost proposal approve (see qhost help proposals).

Adding: the user must exist and be an administrator in the group qhost, so a grant is only for users with access to the service, and the stack must exist in the deploy service. An equal grant (user, action, stack) is not stored twice: a new --expires replaces the old one and the id stays. --expires is a date that holds until the end of that day in UTC and must not lie in the past; without it the grant does not expire. A grant has the id g- and eight hex digits, the user as name and user ID, the day it was made and the user ID of the person behind sudo. A deploy service keeps at most 200 grants, valid or not.

Plan: add first shows, on standard error, the user, the action, the stack, the engine, the expiry and whether the stack has a backup and a check set up. For update.run it adds that an update started with the grant commits and pushes to the source of the stack. Without --confirm it stops there with exit code 2 and changes nothing; remove shows the grant the same way. A grant is made in the deploy service of one engine and belongs to it: add and list --stack reach the engine that has the stack, and list without a stack and remove reach the engine --engine names, else the system engine, else the only instance.

State: list shows every stored grant. A grant is valid, or not applied for one reason: expired, stack-missing (the stack no longer exists) or user-changed (the user ID belongs to another name today). Such a grant stays listed until it is removed. If the grants file cannot be read, qhost never rewrites it: list shows no grant, reports the problem with exit code 1 and every grant counts as invalid until a person has dealt with the file.

Using a grant: an administrator in the group qhost with a valid grant runs exactly these commands without sudo, and nothing else:
- stack.restart: qhost stack restart <stack>
- container.restart: qhost container restart <name> for a container that belongs to the stack by its Compose labels, without a grace period; a foreign container or one without a stack is never covered
- update.check: qhost stack updates --refresh and --changelog for the stack, and qhost stack changelog <stack>; the commands run without sudo anyway, the grant only lifts the wait between two fresh queries
- update.run: qhost stack update <stack> for that one stack, without --version and --var
Every other command and every other form, also stack start, stop, deploy, backup and container start, still needs sudo, and without a valid grant the answer is the usual request for sudo. The service reads the grants on every request: a withdrawn or expired grant ends with the next request, also on an open connection. The action log of the deploy service (qhost audit --service deploy) shows the id of the grant a request ran under in the column grant.

` + grantsTUITail
