#!/bin/sh
# Basic helpers of the e2e scenario: command runners on the host, steps, qhost calls and polling predicates.
# Sourced by run.sh; defines only functions and constants.

as_admin() {
	docker exec -i -u "${admin:-}" "${host:-}" sh -ec "$*"
}

# journal_undone succeeds when the journal shows the change $1 as undone.
journal_undone() {
	as_admin 'sudo qhost --output json host journal' | jq -e --arg id "$1" '[.. | objects | select(.id? == $id)][0].result == "undone"' >/dev/null
}

# as_user runs a command on the host as the test user $1.
as_user() {
	user=$1
	shift
	docker exec -i -u "$user" "${host:-}" sh -c "$*" </dev/null
}

# mcp_call lets the test user $1 call the tool $2 of qhost mcp with the JSON arguments $3 in a session of its own and
# prints the JSON answer of the server.
mcp_call() {
	jq -nc --arg tool "$2" --argjson args "$3" '{jsonrpc: "2.0", id: 1, method: "tools/call", params: {name: $tool, arguments: $args,
		_meta: {"io.modelcontextprotocol/protocolVersion": "2026-07-28", "io.modelcontextprotocol/clientCapabilities": {}}}}' |
		docker exec -i -u "$1" "${host:-}" qhost mcp 2>/dev/null
}

# host_arch prints the architecture of the host as Go and the release targets name it.
host_arch() {
	case $(docker exec "${host:-}" uname -m) in
	x86_64) echo amd64 ;;
	aarch64) echo arm64 ;;
	*) fail 'unknown architecture of the host' ;;
	esac
}

# ensure_user creates the test user $1 without sudo rights and without the group qhost, if it is missing.
ensure_user() {
	docker exec "${host:-}" id "$1" >/dev/null 2>&1 || docker exec "${host:-}" useradd --create-home --shell /bin/bash "$1" ||
		fail "cannot create the test user $1"
}

# step logs the elapsed time since scenario_t0 as [+MM:SS] before the step name, so the name follows the first "] ".
# run.sh sets scenario_t0 before the first step of the scenario and of the acceptance run.
step() {
	scenario_elapsed=$(($(date +%s) - scenario_t0))
	log "scenario: [+$(printf '%02d:%02d' $((scenario_elapsed / 60)) $((scenario_elapsed % 60)))] $*"
}

# as_rootless runs a command on the host as $rootless_user, with the environment of its rootless Docker engine.
as_rootless() {
	as_user "${rootless_user:-}" "export XDG_RUNTIME_DIR=/run/user/${rootless_uid:-} DOCKER_HOST=unix:///run/user/${rootless_uid:-}/docker.sock; $*"
}

# qd runs the qhost CLI on the host as root; stderr is merged so a failure message can be checked.
qd() {
	docker exec -i "${host:-}" qhost "$@" 2>&1 </dev/null
}

# qd_stdout runs qhost like qd but prints only its standard output and keeps its exit status. A table read from
# qd can be torn by a note on standard error, as docker exec copies both streams into one pipe in any order.
qd_stdout() {
	docker exec -i "${host:-}" qhost "$@" 2>/dev/null </dev/null
}

# qd_fails runs qd, requires a non-zero exit and prints the output.
qd_fails() {
	if out=$(qd "$@"); then
		printf '%s\n' "$out"
		return 1
	fi
	printf '%s\n' "$out"
}

# admin_commit changes a file of the admin clone with a sed expression and pushes it as a new commit.
admin_commit() {
	as_admin "cd ~/stacks && git pull -q --ff-only && sed -i '$2' $1 &&
		git -c user.name='E2E Admin' -c user.email=admin.qhoste2e.test commit -q -am '$3' && git push -q origin main"
}

# qd_in runs qd with standard input from the first argument.
qd_in() {
	input=$1
	shift
	printf '%s' "$input" | docker exec -i "${host:-}" qhost "$@" 2>&1
}

# journal prints the log of the deploy service.
journal() {
	docker exec "${host:-}" journalctl -u qhost-deploy --no-pager -o cat
}

# json_value prints the first string value of a key in compact JSON (empty when the key is absent or empty).
json_value() {
	printf '%s' "$1" | grep -o "\"$2\":\"[^\"]*\"" | head -n 1 | cut -d '"' -f 4
}

# json_values prints every string value of a key in JSON output, one per line.
json_values() {
	printf '%s' "$1" | grep -o "\"$2\": *\"[^\"]*\"" | cut -d '"' -f 4
}

health_is() {
	[ "$(docker exec "${host:-}" docker inspect -f '{{.State.Health.Status}}' "$1")" = "$2" ]
}
