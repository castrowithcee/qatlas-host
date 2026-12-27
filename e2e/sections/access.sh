#!/bin/sh
# Section access: the action log of the deploy service, standing grants and the proposal of a grant. qhost host
# firewall names the firewall of the host and lists a port that a container publishes with its engine, for root and for
# the administrator without sudo. host apply firewall.open and firewall.close change ufw, which the section turns on
# itself and puts back off, without rules, before it checks anything. On the Rocky Linux hosts, which have firewalld and
# no ufw, access-firewalld.sh takes the place of the steps with ufw.
# Needs deploy: demo-stack and demo-cache deployed and running.
# Sourced by run.sh; defines only functions and constants.

# scenario_deploy_audit proves the action log of the deploy service: a listing by the administrator without sudo and
# a restart by root appear in 'qhost audit --service deploy' with their two different users, the stack of the
# restart and the origin of the command line, and the chain of the log checks out.
scenario_deploy_audit() {
	step 'the action log of the deploy service shows a request without sudo and one with sudo with their users'
	admin_uid=$(as_admin 'id -u')
	[ "$admin_uid" != 0 ] || fail 'the administrator is root'
	out=$(as_admin 'qhost stack list 2>&1') || fail "qhost stack list without sudo failed: $out"
	out=$(qd stack restart demo-stack --yes) || fail "stack restart failed: $out"
	out=$(as_admin 'qhost --output json audit --service deploy --limit 200 2>&1') || fail "qhost audit --service deploy failed: $out"
	flat=$(printf '%s' "$out" | tr -d '\n')
	printf '%s' "$flat" | grep -q "\"command\": *\"stacks.list\"[^}]*\"client_uid\": *$admin_uid\b\|\"client_uid\": *$admin_uid\b[^}]*\"command\": *\"stacks.list\"" ||
		fail "the audit log of the deploy service has no stacks.list request of user $admin_uid: $out"
	printf '%s' "$flat" | grep -q '"command": *"stack.restart"' || fail "the audit log of the deploy service has no stack.restart request: $out"
	printf '%s' "$flat" | grep -q '"stack": *"demo-stack"' || fail "the audit log of the deploy service does not name the stack of the restart: $out"
	printf '%s' "$flat" | grep -q '"client_uid": *0\b' || fail "the audit log of the deploy service has no request of root: $out"
	printf '%s' "$flat" | grep -q '"origin": *"cli"' || fail "the audit log of the deploy service does not show the origin cli: $out"
	printf '%s' "$flat" | grep -q '"terminal": *\(true\|false\)' || fail "the audit log of the deploy service does not show whether a terminal was there: $out"
	printf '%s' "$flat" | grep -q '"service": *"deploy"' || fail "the audit output does not name the service: $out"
	printf '%s' "$flat" | grep -q '"engine": *"system"' || fail "the audit output does not name the engine: $out"
	if printf '%s' "$out" | grep -qF -- not-a-real-secret-e2e; then fail "a secret value shows in the audit log of the deploy service: $out"; fi
	out=$(as_admin 'qhost audit verify --service deploy 2>&1') || fail "qhost audit verify --service deploy failed: $out"
	printf '%s' "$out" | grep -q 'intact' || fail "qhost audit verify --service deploy does not report the log as intact: $out"
	[ "$(docker exec "$host" stat -c %U:%a /var/lib/qhost-deploy/audit)" = root:700 ] || fail 'the audit log of the deploy service has the wrong owner or mode'
	log 'scenario: the audit log of the deploy service named both users, the stack and the origin, and its chain is intact'
}

# scenario_grants proves the standing grants of demo-stack: a plan without --confirm stores nothing, sudo qhost grant
# add --confirm allows an administrator of the group qhost one action, the grant is listed by that user without sudo
# and by a stack filter, adding it without sudo is refused, the user restarts demo-stack without sudo (named in the audit
# log) while stop and a restart of demo-cache are refused, and sudo qhost grant remove --confirm takes it away, after
# which the restart is refused too.
scenario_grants() {
	step 'grant add without --confirm shows the plan and stores nothing'
	ensure_user e2e-grantee
	docker exec "$host" usermod -aG "qhost,$(admin_group)" e2e-grantee || fail 'cannot make e2e-grantee an administrator of the group qhost'
	if out=$(as_admin 'sudo qhost grant add e2e-grantee stack.restart demo-stack 2>&1 </dev/null'); then fail "grant add without --confirm succeeded: $out"; fi
	printf '%s' "$out" | grep -q 'e2e-grantee' || fail "the plan does not name the user: $out"
	printf '%s' "$out" | grep -q 'stack.restart' || fail "the plan does not name the action: $out"
	printf '%s' "$out" | grep -q 'demo-stack' || fail "the plan does not name the stack: $out"
	printf '%s' "$out" | grep -q 'backup:' || fail "the plan does not show the backup state: $out"
	out=$(as_user e2e-grantee 'qhost --output json grant list 2>&1') || fail "qhost grant list without sudo failed: $out"
	[ "$(printf '%s' "$out" | jq 'length')" = 0 ] || fail "a plan stored a grant: $out"

	step 'a grant needs sudo to be added'
	if out=$(as_user e2e-grantee 'qhost grant add e2e-grantee stack.restart demo-stack --confirm 2>&1'); then fail "grant add without sudo succeeded: $out"; fi
	printf '%s' "$out" | grep -q 'must run as root' || fail "the refusal of grant add without sudo is unclear: $out"

	step 'sudo qhost grant add --confirm stores the grant and the user lists it without sudo'
	out=$(as_admin 'sudo qhost --output json grant add e2e-grantee stack.restart demo-stack --confirm 2>&1 </dev/null') || fail "grant add failed: $out"
	grant_id=$(printf '%s' "$out" | jq -er '.id') || fail "grant add printed no id: $out"
	printf '%s' "$grant_id" | grep -Eq '^g-[0-9a-f]{8}$' || fail "the grant id $grant_id has an unexpected form"
	out=$(as_user e2e-grantee 'qhost --output json grant list 2>&1') || fail "qhost grant list without sudo failed: $out"
	printf '%s' "$out" | jq -e --arg id "$grant_id" '[.[] | select(.id == $id and .user == "e2e-grantee" and .action == "stack.restart" and .stack == "demo-stack" and .state == "valid")] | length == 1' >/dev/null ||
		fail "qhost grant list does not show the grant $grant_id as valid: $out"
	out=$(as_user e2e-grantee 'qhost --output json grant list --stack demo-cache 2>&1') || fail "qhost grant list --stack failed: $out"
	[ "$(printf '%s' "$out" | jq 'length')" = 0 ] || fail "the stack filter shows a grant of another stack: $out"

	step 'the grant lets e2e-grantee restart demo-stack without sudo and nothing else'
	ids=$(docker exec "$host" docker ps -q --filter label=com.docker.compose.project=demo-stack)
	started_before=$(docker exec "$host" docker inspect -f '{{.State.StartedAt}}' $ids)
	out=$(as_user e2e-grantee 'qhost stack restart demo-stack --yes 2>&1') || fail "stack restart under a grant failed: $out"
	started_after=$(docker exec "$host" docker inspect -f '{{.State.StartedAt}}' $ids)
	[ "$started_before" != "$started_after" ] || fail 'stack restart under a grant did not restart demo-stack'
	stack_healthy demo-stack || fail 'demo-stack is not healthy after the restart under a grant'
	if out=$(as_user e2e-grantee 'qhost stack stop demo-stack --yes 2>&1'); then fail "stack stop under a restart grant succeeded: $out"; fi
	printf '%s' "$out" | grep -q 'only root may use the service' || fail "the refusal of stack stop is unclear: $out"
	if out=$(as_user e2e-grantee 'qhost stack restart demo-cache --yes 2>&1'); then fail "stack restart of another stack under the grant succeeded: $out"; fi
	printf '%s' "$out" | grep -q 'only root may use the service' || fail "the refusal of stack restart of another stack is unclear: $out"
	[ "$(running_containers demo-stack)" -gt 0 ] || fail 'the refused stack stop stopped demo-stack'
	[ -z "$(stack_field demo-stack stopped)" ] || fail 'the refused stack stop marked demo-stack as stopped'
	out=$(as_admin 'qhost --output json audit --service deploy --limit 200 2>&1') || fail "qhost audit --service deploy failed: $out"
	printf '%s' "$out" | jq -e --arg id "$grant_id" 'any(.[]; .command == "stack.restart" and .stack == "demo-stack" and .grant == $id)' >/dev/null ||
		fail "the audit log of the deploy service does not name the grant $grant_id on the restart: $out"

	step 'grant remove without a terminal keeps the grant, at a terminal a no keeps it and a yes removes it'
	if out=$(as_admin "sudo qhost grant remove $grant_id 2>&1 </dev/null"); then fail "grant remove without --confirm succeeded: $out"; fi
	out=$(as_user e2e-grantee 'qhost --output json grant list 2>&1') || fail "qhost grant list failed after the plan: $out"
	printf '%s' "$out" | jq -e --arg id "$grant_id" 'any(.[]; .id == $id)' >/dev/null || fail "a remove without --confirm took the grant away: $out"
	for answer in n y; do
		tui_tmux kill-server >/dev/null 2>&1 || true
		tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'sudo qhost grant remove $grant_id; echo remove-exit=\$?; sleep 600'" ||
			fail 'cannot start tmux for grant remove'
		tui_wait '[y/N]' 60
		tui_type "$answer"
		tui_send Enter
		tui_wait 'remove-exit=' 60
		if [ "$answer" = n ]; then
			out=$(as_user e2e-grantee 'qhost --output json grant list 2>&1') || fail "qhost grant list failed after the no: $out"
			printf '%s' "$out" | jq -e --arg id "$grant_id" 'any(.[]; .id == $id)' >/dev/null || fail "a no at the terminal took the grant away: $out"
		fi
	done
	tui_has 'remove-exit=0' || fail "grant remove failed for $grant_id after the yes"
	tui_tmux kill-server >/dev/null 2>&1 || true
	out=$(as_user e2e-grantee 'qhost --output json grant list 2>&1') || fail "qhost grant list failed after the removal: $out"
	printf '%s' "$out" | jq -e --arg id "$grant_id" 'any(.[]; .id == $id) | not' >/dev/null || fail "the grant $grant_id is still listed after the removal: $out"
	if out=$(as_user e2e-grantee 'qhost stack restart demo-stack --yes 2>&1'); then fail "stack restart after the removal of the grant succeeded: $out"; fi
	printf '%s' "$out" | grep -q 'only root may use the service' || fail "the refusal of stack restart after the removal is unclear: $out"
	log "scenario: grant $grant_id for e2e-grantee was planned, added, listed without sudo and removed"
}

# scenario_grant_proposal proves a proposal of a standing grant. e2e-grantee submits a request for stack.restart of
# demo-stack over qhost mcp without sudo, restarting without a grant is refused, proposal show marks the reason as text of the
# submitter and shows the backup state, sudo qhost proposal approve with the fingerprint and --confirm at a terminal
# adds the grant, and then e2e-grantee restarts demo-stack without sudo, on the command line and over qhost mcp. The grant is removed at the end.
scenario_grant_proposal() {
	gp_dir=$(as_admin 'mktemp -d') || fail 'cannot make the folder for the approval output'
	# The approval needs a person at a terminal, so it runs under a pseudo terminal with its output in a file; the
	# command must not hold a single quote.
	gp_tty() { as_admin "script -qec '$1' /dev/null"; }

	step 'without a grant e2e-grantee cannot restart demo-stack'
	if out=$(as_user e2e-grantee 'qhost stack restart demo-stack --yes 2>&1'); then fail "stack restart without a grant succeeded: $out"; fi
	printf '%s' "$out" | grep -q 'only root may use the service' || fail "the refusal of stack restart without a grant is unclear: $out"

	step 'e2e-grantee submits the request over qhost mcp without sudo and proposal show marks the reason'
	out=$(mcp_call e2e-grantee functions_act '{"name": "stack.restart", "arguments": {"stack": "demo-stack"}}') || fail "qhost mcp failed: $out"
	printf '%s' "$out" | jq -e '.result.isError and .result.structuredContent.code == "not-root"' >/dev/null || fail "functions_act restarted demo-stack without a grant: $out"
	content=$(jq -nc '{name: "proposal.submit", arguments: {kind: "grant", content: {action: "stack.restart", stack: "demo-stack", reason: "e2e: restart after the nightly import"}}}')
	out=$(mcp_call e2e-grantee functions_act "$content") || fail "qhost mcp failed: $out"
	gp_id=$(printf '%s' "$out" | jq -r 'select(.result.isError == false) | .result.content[0].text | fromjson | .result.id')
	[ -n "$gp_id" ] || fail "proposal submit printed no id: $out"
	out=$(as_user e2e-grantee "qhost proposal show $gp_id 2>&1") || fail "proposal show failed: $out"
	printf '%s' "$out" | grep -qi 'untrusted_reason' || fail "proposal show does not mark the reason as text of the submitter: $out"
	printf '%s' "$out" | grep -q 'e2e: restart after the nightly import' || fail "proposal show lacks the reason: $out"
	printf '%s' "$out" | grep -qi 'backup' || fail "proposal show lacks the backup state: $out"
	gp_fp=$(as_user e2e-grantee "qhost --output json proposal show $gp_id" | jq -r .fingerprint)
	[ -n "$gp_fp" ] && [ "$gp_fp" != null ] || fail 'proposal show gave no fingerprint'
	if out=$(as_user e2e-grantee 'qhost stack restart demo-stack --yes 2>&1'); then fail "stack restart worked while the proposal was only open: $out"; fi

	step 'approving needs sudo, a terminal and the right fingerprint'
	if out=$(as_user e2e-grantee "qhost proposal approve $gp_id --fingerprint $gp_fp --confirm 2>&1"); then fail "approve worked without sudo: $out"; fi
	if out=$(as_admin "sudo qhost proposal approve $gp_id --fingerprint $gp_fp --confirm 2>&1"); then fail "approve worked without a terminal: $out"; fi
	if out=$(gp_tty "sudo qhost proposal approve $gp_id --fingerprint wrong --confirm 2>&1"); then fail "approve took a wrong fingerprint: $out"; fi
	if out=$(as_user e2e-grantee 'qhost stack restart demo-stack --yes 2>&1'); then fail "a refused approval allowed the restart: $out"; fi

	step 'sudo qhost proposal approve with the fingerprint and --confirm adds the grant'
	gp_tty "sudo qhost --output json proposal approve $gp_id --fingerprint $gp_fp --confirm >$gp_dir/out 2>/dev/null" >/dev/null || fail 'proposal approve failed'
	out=$(as_admin "cat $gp_dir/out") || fail 'proposal approve printed no result'
	grant_id=$(printf '%s' "$out" | jq -er '.id') || fail "proposal approve printed no grant id: $out"
	printf '%s' "$out" | jq -e --arg p "$gp_id" '.proposal == $p and .user == "e2e-grantee" and .action == "stack.restart" and .stack == "demo-stack"' >/dev/null ||
		fail "the result of proposal approve is not the grant of e2e-grantee: $out"
	[ "$(prop_state "$gp_id")" = applied ] || fail "the proposal is $(prop_state "$gp_id"), want applied"
	out=$(as_user e2e-grantee 'qhost --output json grant list 2>&1') || fail "qhost grant list failed: $out"
	printf '%s' "$out" | jq -e --arg id "$grant_id" '[.[] | select(.id == $id and .user == "e2e-grantee" and .state == "valid")] | length == 1' >/dev/null ||
		fail "qhost grant list does not show the grant $grant_id: $out"

	step 'e2e-grantee restarts demo-stack without sudo'
	as_user e2e-grantee 'qhost stack restart demo-stack --yes 2>&1' >/dev/null || fail 'stack restart under the approved grant failed'
	stack_healthy demo-stack || fail 'demo-stack is not healthy after the restart under the approved grant'

	step 'over qhost mcp e2e-grantee restarts demo-stack under the grant, and the action log names the origin and the grant'
	out=$(mcp_call e2e-grantee functions_act '{"name": "stack.restart", "arguments": {"stack": "demo-stack"}}') || fail "qhost mcp failed: $out"
	printf '%s' "$out" | jq -e '.result.isError == false' >/dev/null || fail "functions_act did not restart demo-stack under the grant: $out"
	stack_healthy demo-stack || fail 'demo-stack is not healthy after the restart over qhost mcp'
	out=$(as_admin 'qhost --output json audit --service deploy --limit 50 2>&1') || fail "qhost audit --service deploy failed: $out"
	printf '%s' "$out" | jq -e --arg id "$grant_id" 'any(.[]; .command == "stack.restart" and .stack == "demo-stack" and .origin == "mcp" and .grant == $id)' >/dev/null ||
		fail "the action log does not name the origin mcp with the grant $grant_id: $out"

	step 'a removal of the grant is proposed, root approves it, and e2e-grantee needs sudo again'
	gr_id=$(prop_admin_submit grant-remove "{\"id\":\"$grant_id\"}") || fail "proposal submit --kind grant-remove failed: $gr_id"
	[ -n "$gr_id" ] || fail 'proposal submit printed no id for the grant removal'
	as_user e2e-grantee 'qhost --output json grant list 2>&1' | jq -e --arg id "$grant_id" 'any(.[]; .id == $id)' >/dev/null || fail 'submitting the removal removed the grant'
	out=$(prop_approve "$gr_id") || fail "proposal approve of the grant removal failed: $out"
	printf '%s' "$out" | jq -e --arg p "$gr_id" --arg g "$grant_id" '.proposal == $p and .id == $g and .removed == true' >/dev/null ||
		fail "the result of proposal approve is not the removal of $grant_id: $out"
	prop_is "$gr_id" applied || fail "the proposal is $(prop_state "$gr_id"), want applied"
	if as_user e2e-grantee 'qhost stack restart demo-stack --yes 2>&1'; then fail 'the restart worked after the grant was removed'; fi
	out=$(as_admin "sudo qhost --agent grant remove $grant_id --yes 2>&1 </dev/null") && fail "grant remove with --agent as root succeeded: $out"
	printf '%s' "$out" | grep -q -- '--kind grant-remove' || fail "the refusal does not name the kind grant-remove: $out"
	as_admin "rm -rf $gp_dir"
	# scenario_grants made e2e-grantee an administrator with sudo
	docker exec "$host" sh -c 'id e2e-grantee >/dev/null 2>&1 && userdel -r e2e-grantee; true'
	log "scenario: $gp_id was approved as the grant $grant_id and e2e-grantee restarted demo-stack without sudo until its removal was approved"
}

# scenario_firewall_ports proves qhost host firewall on the simulated host: it names a firewall kind (none is a valid
# answer, ufw is installed but off) and lists the port a container publishes with the origin container and its
# engine, for root and for the administrator without sudo, and the text output names the container as well. The
# container is removed before the answers are checked, so a failed check leaves nothing behind.
scenario_firewall_ports() {
	step 'host firewall names the firewall and the port a container publishes'
	image=registry.$domain/demo/app:1.0.0
	fw_ct=$prefix-fw-port fw_port=18081
	docker exec "$host" docker rm -f "$fw_ct" >/dev/null 2>&1 || true
	docker exec "$host" docker run -d --name "$fw_ct" -p "$fw_port:8080" "$image" >/dev/null || fail 'cannot start the container that publishes a port'
	root_rc=0 admin_rc=0 text_rc=0
	root_json=$(qd --output json host firewall) || root_rc=$?
	admin_json=$(as_admin 'qhost --output json host firewall 2>&1') || admin_rc=$?
	text_out=$(qd host firewall) || text_rc=$?
	docker exec "$host" docker rm -f "$fw_ct" >/dev/null 2>&1

	[ "$root_rc" -eq 0 ] || fail "host firewall as root failed: $root_json"
	[ "$admin_rc" -eq 0 ] || fail "host firewall without sudo failed: $admin_json"
	[ "$text_rc" -eq 0 ] || fail "host firewall (text) failed: $text_out"
	for json in "$root_json" "$admin_json"; do
		printf '%s' "$json" | jq -e '.kind | IN("ufw", "firewalld", "nftables", "iptables", "plesk", "none")' >/dev/null || fail "host firewall names no firewall kind: $json"
		printf '%s' "$json" | jq -e --arg c "$fw_ct" --argjson p "$fw_port" \
			'[.ports[] | select(.port == $p and .origin == "container" and .container == $c and .engine == "system")] | length >= 1' >/dev/null ||
			fail "host firewall does not list the port $fw_port of $fw_ct with the origin container: $json"
	done
	printf '%s' "$text_out" | grep -q "$fw_port/tcp .*container $fw_ct (system)" || fail "the text of host firewall does not name $fw_ct: $text_out"
	log "scenario: host firewall named $(printf '%s' "$root_json" | jq -r .kind) and listed the port $fw_port of $fw_ct as a container port, as root and as the administrator"
}

# fwp_restore puts ufw back to what the image has: off, without rules and without the backups a reset leaves, and the
# list of open ports gone.
fwp_restore() {
	docker exec "$host" sh -c 'ufw --force reset >/dev/null 2>&1; ufw --force disable >/dev/null 2>&1
		rm -f /etc/ufw/*.rules.[0-9]* /etc/qhost-deploy/firewall-ports.json'
}

# scenario_firewall_open proves the actions firewall.open and firewall.close on the simulated host with ufw turned on:
# an opening without a reason is refused, an opening with a reason makes a ufw rule whose comment shows in ufw status
# and in user.rules (hex-encoded there) and writes the list of open ports, the SSH port is not closed, a closing removes the rule and
# the port from the list, and undo of the opening takes the rule back. ufw is turned off and reset before anything is
# checked, so a failed check leaves no active firewall to the later sections.
scenario_firewall_open() {
	[ "$host_os" = debian ] || {
		fwa_open
		return 0
	}
	step 'ufw is turned on and a port is opened with a reason, closed, and the opening undone'
	fwp_port=18082 fwp_reason='e2e demo web port'
	fwp_restore
	en_rc=0 none_rc=0 open_rc=0 ssh_rc=0 close_rc=0 undo_rc=0
	docker exec "$host" ufw --force enable >/dev/null 2>&1 || en_rc=$?
	none_out=$(as_admin "sudo qhost host apply firewall.open $fwp_port tcp '' --confirm 2>&1") || none_rc=$?
	open_out=$(as_admin "sudo qhost --output json host apply firewall.open $fwp_port tcp '$fwp_reason' --confirm 2>&1") || open_rc=$?
	status_out=$(docker exec "$host" ufw status 2>&1)
	rules_out=$(docker exec "$host" cat /etc/ufw/user.rules 2>&1)
	list_open=$(docker exec "$host" cat /etc/qhost-deploy/firewall-ports.json 2>&1)
	ssh_open=$(as_admin "sudo qhost host apply firewall.open 22 tcp 'e2e ssh port' --confirm 2>&1") || ssh_rc=$?
	ssh_out=$(as_admin 'sudo qhost host apply firewall.close 22 tcp --confirm 2>&1') || ssh_rc=$?
	close_out=$(as_admin "sudo qhost --output json host apply firewall.close $fwp_port tcp --confirm 2>&1") || close_rc=$?
	status_closed=$(docker exec "$host" ufw status 2>&1)
	list_closed=$(docker exec "$host" cat /etc/qhost-deploy/firewall-ports.json 2>&1)
	fwp_close_id=$(json_value "$(printf '%s' "$close_out" | tr -d ' \n')" journal_id)
	fwp_open_id=$(json_value "$(printf '%s' "$open_out" | tr -d ' \n')" journal_id)
	undo_out=$(as_admin "sudo qhost --output json host undo $fwp_close_id --confirm 2>&1") || undo_rc=$?
	status_undo=$(docker exec "$host" ufw status 2>&1)
	list_undo=$(docker exec "$host" cat /etc/qhost-deploy/firewall-ports.json 2>&1)
	undo_open_out=$(as_admin "sudo qhost --output json host undo $fwp_open_id --confirm 2>&1") || undo_open_rc=$?
	list_after=$(docker exec "$host" cat /etc/qhost-deploy/firewall-ports.json 2>&1)
	status_after=$(docker exec "$host" ufw status 2>&1)
	fwp_restore
	ufw_state=$(docker exec "$host" sh -c 'ufw status | head -n 1')

	[ "$en_rc" -eq 0 ] || fail 'ufw could not be turned on on the simulated host'
	[ "$none_rc" -ne 0 ] && printf '%s' "$none_out" | grep -q 'reason is required' || fail "firewall.open without a reason was not refused: $none_out"
	[ "$open_rc" -eq 0 ] || fail "firewall.open failed: $open_out"
	printf '%s' "$open_out" | grep -q '"result": *"applied"' || fail "firewall.open was not applied: $open_out"
	printf '%s' "$status_out" | grep -F "$fwp_port/tcp" | grep -qF "$fwp_reason" || fail "ufw status does not show the reason as the comment: $status_out"
	# ufw keeps the comment in user.rules as hex.
	fwp_hex=$(printf '%s' "$fwp_reason" | od -An -tx1 | tr -d ' \n')
	printf '%s' "$rules_out" | grep -q "tcp $fwp_port .*comment=$fwp_hex" || fail "user.rules does not hold the reason as the comment of the rule: $rules_out"
	printf '%s' "$list_open" | jq -e --argjson p "$fwp_port" --arg r "$fwp_reason" \
		'.format == 2 and .container_firewall == false and ([.ports[] | select(.port == $p and .protocol == "tcp" and .reason == $r)] | length == 1)' >/dev/null ||
		fail "the list of open ports does not hold the port with its reason: $list_open"
	[ "$ssh_rc" -ne 0 ] && printf '%s' "$ssh_out" | grep -q 'SSH' || fail "closing the SSH port was not refused: $ssh_out"
	[ "$close_rc" -eq 0 ] || fail "firewall.close failed: $close_out"
	printf '%s' "$status_closed" | grep -qF "$fwp_port/tcp" && fail "ufw still lists $fwp_port after the closing: $status_closed"
	printf '%s' "$list_closed" | jq -e --argjson p "$fwp_port" '[.ports[] | select(.port == $p)] | length == 0' >/dev/null ||
		fail "the list still holds the closed port: $list_closed"
	[ "$undo_rc" -eq 0 ] || fail "undo of the closing failed: $undo_out"
	printf '%s' "$status_undo" | grep -F "$fwp_port/tcp" | grep -qF "$fwp_reason" || fail "undo of the closing did not bring the rule back with its reason: $status_undo"
	printf '%s' "$list_undo" | jq -e --argjson p "$fwp_port" '[.ports[] | select(.port == $p)] | length == 1' >/dev/null || fail "undo of the closing did not restore the list: $list_undo"
	[ "${undo_open_rc:-0}" -eq 0 ] || fail "undo of the opening failed: $undo_open_out"
	printf '%s' "$status_after" | grep -qF "$fwp_port/tcp" && fail "undo of the opening left the rule: $status_after"
	printf '%s' "$list_after" | jq -e --argjson p "$fwp_port" '[.ports[] | select(.port == $p)] | length == 0' >/dev/null || fail "undo of the opening left the port in the list: $list_after"
	[ "$ufw_state" = 'Status: inactive' ] || fail "ufw was not put back off: $ufw_state"
	log "scenario: firewall.open put $fwp_port in ufw with its reason as the comment and in the list, the SSH port stayed open, and the closing and the undo restored both"
}

# fwr_taken_back succeeds when the deadline reverts of both ports are done: ufw no longer lists the port $1, lists the
# port $2 again, and the orders of the changes $3 and $4 are gone.
fwr_taken_back() {
	docker exec "$host" sh -c "! ufw status | grep -qF '$1/tcp' && ufw status | grep -qF '$2/tcp' &&
		! test -e /etc/systemd/system/qhost-revert-$3.timer && ! test -e /etc/systemd/system/qhost-revert-$4.timer"
}

# scenario_firewall_revert proves that the deadline revert reaches the firewall of the host: a port opened with a
# deadline is closed again in ufw, and a port closed with a deadline is open again with its reason, with the list of
# open ports as before and the revert services ended without an error. Both deadlines run side by side, so the wait is
# one. The units, the rules and the list are put back before anything is checked.
scenario_firewall_revert() {
	[ "$host_os" = debian ] || {
		fwa_revert
		return 0
	}
	step 'ufw is on, and a port opened and a port closed with a deadline of a minute are taken back at the deadline'
	fwr_a=18085 fwr_b=18086 fwr_reason='e2e revert port'
	fwp_restore
	docker exec "$host" ufw --force enable >/dev/null 2>&1 || { fwp_restore; fail 'ufw could not be turned on on the simulated host'; }
	fwr_rc=0
	a_out=$(as_admin "sudo qhost --output json host apply firewall.open $fwr_a tcp 'e2e deadline port' --revert-after 1m --confirm 2>&1") || fwr_rc=$?
	as_admin "sudo qhost host apply firewall.open $fwr_b tcp '$fwr_reason' --confirm" >/dev/null 2>&1 || fwr_rc=$?
	b_out=$(as_admin "sudo qhost --output json host apply firewall.close $fwr_b tcp --revert-after 1m --confirm 2>&1") || fwr_rc=$?
	fwr_a_id=$(json_value "$(printf '%s' "$a_out" | tr -d ' \n')" journal_id)
	fwr_b_id=$(json_value "$(printf '%s' "$b_out" | tr -d ' \n')" journal_id)
	status_before=$(docker exec "$host" ufw status 2>&1)
	[ "$fwr_rc" -eq 0 ] && [ -n "$fwr_a_id" ] && [ -n "$fwr_b_id" ] || { fwp_restore; fail "the changes with a deadline were not made: $a_out $b_out"; }
	wait_for 'the deadline reverts to reach ufw' 90 fwr_taken_back "$fwr_a" "$fwr_b" "$fwr_a_id" "$fwr_b_id"
	status_after=$(docker exec "$host" ufw status 2>&1)
	list_after=$(docker exec "$host" cat /etc/qhost-deploy/firewall-ports.json 2>&1)
	units_a=$(docker exec "$host" journalctl -u "qhost-revert-$fwr_a_id.service" --no-pager -o cat 2>&1)
	units_b=$(docker exec "$host" journalctl -u "qhost-revert-$fwr_b_id.service" --no-pager -o cat 2>&1)
	failed=$(docker exec "$host" systemctl list-units --failed --plain --no-legend 'qhost-revert-*' 2>&1)
	# Waited for before the clean-up, which a failure must not skip, and checked after it.
	undone=yes
	for id in "$fwr_a_id" "$fwr_b_id"; do
		(wait_for "the journal to show $id as undone" 30 journal_undone "$id") || undone=''
	done
	docker exec "$host" sh -c "systemctl stop qhost-revert-$fwr_a_id.timer qhost-revert-$fwr_b_id.timer >/dev/null 2>&1
		rm -f /etc/systemd/system/qhost-revert-$fwr_a_id.* /etc/systemd/system/qhost-revert-$fwr_b_id.* \
			/etc/systemd/system/timers.target.wants/qhost-revert-$fwr_a_id.timer /etc/systemd/system/timers.target.wants/qhost-revert-$fwr_b_id.timer
		systemctl daemon-reload; systemctl reset-failed 'qhost-revert-*' >/dev/null 2>&1; true"
	fwp_restore

	printf '%s' "$status_before" | grep -qF "$fwr_a/tcp" && ! printf '%s' "$status_before" | grep -qF "$fwr_b/tcp" ||
		fail "ufw does not show the opened port and the closed port before the deadline: $status_before"
	printf '%s' "$status_after" | grep -F "$fwr_b/tcp" | grep -qF "$fwr_reason" || fail "the take-back of the closing did not bring the rule back with its reason: $status_after"
	printf '%s' "$list_after" | jq -e --argjson a "$fwr_a" --argjson b "$fwr_b" --arg r "$fwr_reason" \
		'([.ports[] | select(.port == $a)] | length == 0) and ([.ports[] | select(.port == $b and .reason == $r)] | length == 1)' >/dev/null ||
		fail "the list of open ports is not the one before the changes with a deadline: $list_after"
	for u in "$units_a" "$units_b"; do
		# The revert removes its own unit file while it runs, so systemd may not log a line of success; a failure it logs.
		! printf '%s' "$u" | grep -q 'Failed with result' || fail "a revert service failed: $u"
	done
	[ -z "$failed" ] || fail "a revert service is in the failed state: $failed"
	[ -n "$undone" ] || fail "the journal does not show $fwr_a_id and $fwr_b_id as undone"
	log "scenario: the deadline reverts closed $fwr_a in ufw and opened $fwr_b again with its reason, the list is as before, the services ended without an error"
}

# fwt_taken_back succeeds when the revert of the change $1 is done: the input chain of the other firewall is back with
# its rule for the port, and the timer of the order is gone.
fwt_taken_back() {
	docker exec "$host" sh -c "nft list chain inet qhost_e2e input | grep -qF 'tcp dport 18090' && ! test -e /etc/systemd/system/qhost-revert-$1.timer"
}

# fwt_diagnose prints what shows why a revert did not take the change $1 back: the log of its service, the state of its
# timer, the table of the test and the journal entries of the change, cut to the fields that matter.
fwt_diagnose() {
	docker exec "$host" journalctl -u "qhost-revert-$1.service" -u qhost-helper@.service --no-pager -o cat 2>&1 | tail -n 20
	docker exec "$host" systemctl status "qhost-revert-$1.timer" --no-pager 2>&1 | head -n 12
	docker exec "$host" nft list table inet qhost_e2e 2>&1
	as_admin 'sudo qhost --output json host journal 2>&1' | jq -c --arg id "$1" '[.. | objects | select(.id? == $id)] | map({id, action, result, error, check})' 2>&1 | head -c 2000
}

# fwt_restore puts the simulated host back as found: the changes of the takeover are undone, the table of the test and
# ufw are gone, nftables is removed again where the scenario installed it, and the units of the reverts are cleared.
fwt_restore() {
	for id in "${fwt_off_id:-}" "${fwt_setup_id:-}"; do
		[ -z "$id" ] || as_admin "sudo qhost host undo $id --confirm" >/dev/null 2>&1 || true
	done
	docker exec "$host" sh -c 'nft delete table inet qhost_e2e >/dev/null 2>&1
		systemctl stop "qhost-revert-*.timer" >/dev/null 2>&1; rm -f /etc/systemd/system/qhost-revert-* /etc/systemd/system/timers.target.wants/qhost-revert-*
		systemctl daemon-reload; systemctl reset-failed "qhost-revert-*" >/dev/null 2>&1; true'
	fwp_restore
	if [ -n "${fwt_installed:-}" ]; then
		docker exec "$host" env DEBIAN_FRONTEND=noninteractive apt-get purge -y -q nftables >/dev/null 2>&1 || true
		packages_reset_updates
	fi
	fwt_setup_id='' fwt_off_id='' fwt_installed=''
}

# fwt_load loads the rules of the other firewall: a table of nftables that drops all but SSH and port 18090.
fwt_load() {
	docker exec -i "$host" nft -f - <<EOF
table inet qhost_e2e {
	chain input {
		type filter hook input priority filter; policy drop;
		iif "lo" accept
		ct state established,related accept
		tcp dport 22 accept
		tcp dport 18090 accept
	}
}
EOF
}

# scenario_firewall_takeover proves the takeover of rules that nftables holds: qhost host firewall maps them to ufw, the
# first step turns ufw on with them, and the second step, made with a deadline and never confirmed, turns the other
# firewall off and is taken back at the deadline, so its chain is there again with its rule. nftables is installed from
# the local package source where the host lacks it. The host is put back as found before anything is checked.
scenario_firewall_takeover() {
	[ "$host_os" = debian ] || {
		fwa_takeover
		return 0
	}
	step 'rules of nftables are taken over into ufw, and the step that turns nftables off is taken back at its deadline'
	fwt_setup_id='' fwt_off_id='' fwt_installed=''
	fwp_restore
	if ! docker exec "$host" sh -c 'command -v nft >/dev/null'; then
		packages_provide_updates || fail 'cannot refresh the local package source'
		fwt_installed=1
		docker exec "$host" env DEBIAN_FRONTEND=noninteractive apt-get install -y -q nftables >/dev/null || { fwt_restore; fail 'cannot install nftables from the local package source'; }
	fi
	fwt_load || { fwt_restore; fail 'cannot load the nftables rules on the simulated host'; }
	report=$(as_admin 'sudo qhost --output json host firewall 2>&1') || { fwt_restore; fail "host firewall failed: $report"; }
	printf '%s' "$report" | jq -e '.takeover.ready == true and (.takeover.allows | map(.low) | sort == [22, 18090])' >/dev/null ||
		{ fwt_restore; fail "the takeover of the nftables rules is not ready with ports 22 and 18090: $report"; }
	setup_args=$(printf '%s' "$report" | jq -r '.takeover.setup_args | join(" ")')
	setup_out=$(as_admin "sudo qhost --output json host apply firewall.takeover-setup $setup_args --confirm 2>&1") || { fwt_restore; fail "step 1 of the takeover failed: $setup_out"; }
	fwt_setup_id=$(json_value "$(printf '%s' "$setup_out" | tr -d ' \n')" journal_id)
	off_out=$(as_admin 'sudo qhost --output json host apply firewall.takeover-other-off nftables --revert-after 1m --confirm 2>&1') || { fwt_restore; fail "step 2 of the takeover failed: $off_out"; }
	fwt_off_id=$(json_value "$(printf '%s' "$off_out" | tr -d ' \n')" journal_id)
	status_on=$(docker exec "$host" ufw status 2>&1)
	chain_off=$(docker exec "$host" nft list chain inet qhost_e2e input 2>&1 || true)
	if ! (wait_for 'the deadline revert to bring nftables back' 90 fwt_taken_back "$fwt_off_id"); then
		diagnosis=$(fwt_diagnose "$fwt_off_id")
		fwt_restore
		fail "the step that turned nftables off was not taken back: $diagnosis"
	fi
	status_after=$(docker exec "$host" ufw status 2>&1)
	undone=yes
	(wait_for "the journal to show $fwt_off_id as undone" 30 journal_undone "$fwt_off_id") || undone=''
	# fwt_restore clears the ids, so the checks below keep their own copy.
	off_id=$fwt_off_id
	fwt_restore

	for want in 22/tcp 18090/tcp 'taken over from nftables'; do
		printf '%s' "$status_on" | grep -qF "$want" || fail "ufw does not show $want after the takeover: $status_on"
	done
	! printf '%s' "$chain_off" | grep -qF 'tcp dport 18090' || fail "the chain of nftables still held its rule after step 2: $chain_off"
	printf '%s' "$status_after" | grep -q '^Status: active' || fail "ufw is not on after the revert of step 2, which must leave step 1 as it was: $status_after"
	[ -n "$undone" ] || fail "the journal does not show $off_id as undone"
	docker exec "$host" sh -c '! nft list table inet qhost_e2e' >/dev/null 2>&1 || fail 'the nftables table of the test is still there'
	docker exec "$host" ufw status 2>&1 | grep -q '^Status: inactive' || fail 'ufw is not off again after the scenario'
	log "scenario: the nftables rules were taken over as $setup_args, step 2 ($off_id) was taken back at its deadline"
}

# fwc_reach is true when a TCP connection to port $1 of the simulated host succeeds from the client container, a
# container of the test network outside the simulated host, so the packets pass the chains of the host like those of
# the internet.
fwc_reach() {
	docker exec "$fwc_client" timeout 4 bash -c "exec 3<>/dev/tcp/$fwc_ip/$1" 2>/dev/null
}

# fwc_restore removes the containers of scenario_firewall_containers, the block and ufw's rules, so that a failed check
# leaves nothing to the later sections.
fwc_restore() {
	docker rm -f "$fwc_client" >/dev/null 2>&1 || true
	docker exec "$host" sh -c "docker rm -f $fwc_ct_a $fwc_ct_b >/dev/null 2>&1; true"
	docker exec "$host" sh -c 'for f in /etc/ufw/after.rules /etc/ufw/after6.rules; do
			sed -i "/^# BEGIN qhost firewall for containers/,/^# END qhost firewall for containers/d" "$f"; done
		iptables -F DOCKER-USER >/dev/null 2>&1; ip6tables -F DOCKER-USER >/dev/null 2>&1; true'
	fwp_restore
}

# scenario_firewall_containers proves the action firewall.containers on the simulated host with ufw turned on: a port
# that a container publishes is reachable from a container outside the host, it stays reachable after the setup and
# has a ufw rule with the reason "published by Docker", a container started later with another port is not reachable
# until firewall.open opens it, and the undo of the setup takes the block away. The containers and the rules are
# removed before anything is checked, so a failed check leaves nothing to the later sections.
scenario_firewall_containers() {
	[ "$host_os" = debian ] || { log 'scenario: firewall.containers under firewalld is proved by the section firewalld-containers'; return 0; }
	step 'firewall.containers keeps the published port reachable, keeps a new one closed until it is opened, and the undo removes the block'
	image=registry.$domain/demo/app:1.0.0
	fwc_client=$prefix-fwc-client fwc_ct_a=$prefix-fwc-a fwc_ct_b=$prefix-fwc-b fwc_a=18083 fwc_b=18084 fwc_reason=published\ by\ Docker
	fwc_restore
	docker run -d --name "$fwc_client" --label "$label" --network "$net" "$(host_image)" sleep infinity >/dev/null || fail 'cannot start the client container'
	fwc_ip=$(docker inspect -f "{{(index .NetworkSettings.Networks \"$net\").IPAddress}}" "$host")
	[ -n "$fwc_ip" ] || { fwc_restore; fail 'the simulated host has no address in the test network'; }
	setup_rc=0 open_rc=0 undo_rc=0
	docker exec "$host" ufw --force enable >/dev/null 2>&1 || { fwc_restore; fail 'ufw could not be turned on on the simulated host'; }
	docker exec "$host" docker run -d --name "$fwc_ct_a" -p "$fwc_a:8080" "$image" >/dev/null || { fwc_restore; fail 'cannot start the container that publishes the first port'; }
	a_before=0 a_after=0 b_blocked=0 b_open=0
	fwc_reach "$fwc_a" && a_before=1
	setup_out=$(as_admin 'sudo qhost --output json host apply firewall.containers --confirm 2>&1') || setup_rc=$?
	fwc_reach "$fwc_a" && a_after=1
	status_out=$(docker exec "$host" ufw status 2>&1)
	block_v4=$(docker exec "$host" grep -c 'BEGIN qhost firewall for containers' /etc/ufw/after.rules 2>&1 || true)
	block_v6=$(docker exec "$host" grep -c 'BEGIN qhost firewall for containers' /etc/ufw/after6.rules 2>&1 || true)
	docker exec "$host" docker run -d --name "$fwc_ct_b" -p "$fwc_b:8080" "$image" >/dev/null || { fwc_restore; fail 'cannot start the container that publishes the second port'; }
	fwc_reach "$fwc_b" || b_blocked=1
	open_out=$(as_admin "sudo qhost --output json host apply firewall.open $fwc_b tcp 'e2e second container port' --confirm 2>&1") || open_rc=$?
	fwc_reach "$fwc_b" && b_open=1
	setup_id=$(json_value "$(printf '%s' "$setup_out" | tr -d ' \n')" journal_id)
	undo_out=$(as_admin "sudo qhost --output json host undo $setup_id --confirm 2>&1") || undo_rc=$?
	block_after=$(docker exec "$host" grep -c 'qhost firewall for containers' /etc/ufw/after.rules /etc/ufw/after6.rules 2>&1 || true)
	fwc_restore

	[ "$a_before" -eq 1 ] || fail "the published port $fwc_a was not reachable from outside before the setup"
	[ "$setup_rc" -eq 0 ] || fail "firewall.containers failed: $setup_out"
	printf '%s' "$setup_out" | grep -q '"result": *"applied"' || fail "firewall.containers was not applied: $setup_out"
	[ "$a_after" -eq 1 ] || fail "the published port $fwc_a is not reachable from outside after the setup"
	printf '%s' "$status_out" | grep -F "$fwc_a/tcp" | grep -qF "$fwc_reason" || fail "ufw status has no rule for $fwc_a with the reason: $status_out"
	[ "$block_v4" = 1 ] && [ "$block_v6" = 1 ] || fail "the block is not in both files of ufw (after.rules $block_v4, after6.rules $block_v6)"
	[ "$b_blocked" -eq 1 ] || fail "the port $fwc_b of a container started later was reachable without an opening"
	[ "$open_rc" -eq 0 ] || fail "firewall.open for the second port failed: $open_out"
	[ "$b_open" -eq 1 ] || fail "the port $fwc_b is not reachable after firewall.open"
	[ -n "$setup_id" ] || fail "firewall.containers reports no journal entry: $setup_out"
	[ "$undo_rc" -eq 0 ] || fail "undo of firewall.containers failed: $undo_out"
	printf '%s' "$block_after" | grep -vq ':0$' && fail "the undo left the block in the files of ufw: $block_after"
	log "scenario: firewall.containers kept $fwc_a reachable with a ufw rule, kept $fwc_b closed until firewall.open, and the undo removed the block"
}
