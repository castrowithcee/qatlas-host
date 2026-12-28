#!/bin/sh
# Helpers of a suspected break-in: a login from another container after many failed ones, the proposals that qhost makes
# for it and an SSH login of the administrator, which the actions of the proposals need.
# Sourced by run.sh; defines only functions and constants.

sus_user=e2e-suspect
sus_password=E2e-suspect-Login-7719
sus_opts='-o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o ConnectTimeout=10 -o PubkeyAuthentication=no -o PreferredAuthentications=password -o NumberOfPasswordPrompts=5'

# sus_user_ready creates the account $sus_user with its password.
sus_user_ready() {
	ensure_user "$sus_user"
	printf '%s:%s\n' "$sus_user" "$sus_password" | docker exec -i "${host:-}" chpasswd || fail "cannot give $sus_user a password"
}

# sus_askpass writes the askpass helpers of the logins into the container $1.
sus_askpass() {
	docker exec "$1" sh -ec "printf '#!/bin/sh\necho wrong\n' >/tmp/sus-wrong
		printf '#!/bin/sh\necho $sus_password\n' >/tmp/sus-right
		chmod 755 /tmp/sus-wrong /tmp/sus-right" || fail 'cannot write the askpass helpers'
}

# sus_fail_logins gives ten wrong passwords for $sus_user from the container $1. Two connections with five tries each
# stay below the penalty with which a newer sshd refuses an address.
sus_fail_logins() {
	sus_user_ready
	sus_askpass "$1"
	for _ in 1 2; do
		if docker exec -e SSH_ASKPASS=/tmp/sus-wrong -e SSH_ASKPASS_REQUIRE=force "$1" timeout 30 ssh $sus_opts "$sus_user@${host:-}" true >/dev/null 2>&1; then
			fail 'a login with a wrong password succeeded'
		fi
	done
}

# sus_session logs in to $sus_user from the container $1 at the address $2 and leaves a session that runs "sleep $3".
sus_session() {
	docker exec -d -e SSH_ASKPASS=/tmp/sus-right -e SSH_ASKPASS_REQUIRE=force "$1" \
		sh -c "ssh $sus_opts $sus_user@$2 sleep $3 2>/tmp/sus-error" || fail 'cannot start the login'
	if ! (wait_for "a session of $sus_user" 30 sus_runs "$3"); then
		fail "$sus_user has no session: $(docker exec "$1" cat /tmp/sus-error 2>&1); $(docker exec "${host:-}" sh -c 'loginctl list-sessions
			journalctl -n 40 --no-pager -o short _COMM=sshd + _COMM=sshd-session + _COMM=systemd-logind; nft list ruleset | grep -A8 "f2b\|crowdsec"' 2>&1)"
	fi
}

# sus_runs succeeds while a session of $sus_user runs "sleep $1". Rocky Linux runs it through the one program of coreutils,
# so only the end of the command line is the same everywhere.
sus_runs() {
	docker exec "${host:-}" pgrep -u "$sus_user" -f "sleep $1\$" >/dev/null
}

sus_ended() { ! sus_runs "$1"; }

# sus_open_session is the successful login from the container $1, of which a session stays open.
sus_open_session() {
	sus_session "$1" "${host:-}" 900
}

# sus_other_session opens a session of $sus_user from the host itself, which is no suspicion.
sus_other_session() {
	sus_user_ready
	sus_askpass "${host:-}"
	sus_session "${host:-}" 127.0.0.1 901
}

# sus_break_in logs in to the account $sus_user from the container $1, after ten wrong passwords, and leaves a session
# of it open.
sus_break_in() {
	sus_fail_logins "$1"
	sus_open_session "$1"
}

# sus_client starts the client container $1 and sets sus_ip to its address in the test network.
sus_client() {
	docker run -d --name "$1" --label "${label:-}" --network "${net:-}" "$(host_image)" sleep infinity >/dev/null ||
		fail 'cannot start the client container'
	sus_ip=$(docker inspect -f "{{(index .NetworkSettings.Networks \"${net:-}\").IPAddress}}" "$1")
	[ -n "$sus_ip" ] || fail 'the client container has no address in the test network'
}

# sus_logged_in succeeds while logind holds a session of $sus_user.
sus_logged_in() {
	docker exec "${host:-}" loginctl list-sessions --no-legend | awk -v u="$sus_user" '$3 == u { found = 1 } END { exit !found }'
}

sus_logged_out() { ! sus_logged_in; }

# sus_rows prints the rows of the suspicion of the address $1 as JSON objects, one per line.
sus_rows() {
	as_admin 'qhost --output json host security show' |
		jq -c --arg u "$sus_user" --arg a "$1" '.[] | select(.user == $u and .address == $a)'
}

# sus_proposal prints the id of the open proposal of the action $2 for the suspicion of the address $1, empty without one.
sus_proposal() {
	sus_rows "$1" | jq -r --arg w "open: $2 " 'select(.kind == "countermeasure" and (.detail | contains($w))) | .detail | split(" ")[1] | rtrimstr(",")' |
		head -n 1
}

sus_proposed() {
	[ -n "$(sus_proposal "$1" "$2")" ]
}

# sus_wait_proposals waits until the suspicion of the address $1 has an open proposal for each further argument.
sus_wait_proposals() {
	sus_from=$1
	shift
	for sus_action in "$@"; do
		if ! (wait_for "the proposal $sus_action" 180 sus_proposed "$sus_from" "$sus_action"); then
			fail "qhost proposed no $sus_action for the login from $sus_from: $(as_admin 'qhost --output json host security show 2>&1')"
		fi
	done
}

# sus_ssh_admin prints the command of an SSH login of the administrator from the host itself, whose own session and
# address qhost can tell for certain.
sus_ssh_admin() {
	printf 'ssh -tt -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o IdentitiesOnly=yes -i /home/%s/.ssh/id_ed25519 %s@127.0.0.1' "${admin:-}" "${admin:-}"
}

# sus_admin_login lets the administrator log in over SSH with the own key; sus_admin_logout puts the file back.
sus_admin_login() {
	docker exec "${host:-}" sh -ec "f=/home/${admin:-}/.ssh/authorized_keys
		[ ! -e \$f ] || cp -p \$f /root/sus-authorized_keys
		ssh-keygen -y -f /home/${admin:-}/.ssh/id_ed25519 >>\$f
		chown ${admin:-}: \$f
		chmod 600 \$f" || fail "cannot let ${admin:-} log in over SSH"
}

sus_admin_logout() {
	docker exec "${host:-}" sh -ec "f=/home/${admin:-}/.ssh/authorized_keys
		if [ -e /root/sus-authorized_keys ]; then mv /root/sus-authorized_keys \$f; else rm -f \$f; fi" ||
		fail "cannot put authorized_keys of ${admin:-} back"
}

# sus_cleanup clears the suspicion of the address $1, which takes back what is still open, and removes $sus_user.
sus_cleanup() {
	sus_id=$(sus_rows "$1" | jq -r 'select(.kind == "break-in-suspicion") | .id' | head -n 1)
	[ -z "$sus_id" ] || as_admin "sudo qhost host security clear $sus_id 'e2e test' 2>&1" >/dev/null ||
		fail "cannot clear the suspicion $sus_id"
	docker exec "${host:-}" sh -c "loginctl terminate-user $sus_user; pkill -KILL -u $sus_user" >/dev/null 2>&1 || true
	wait_for "the end of the sessions of $sus_user" 30 sus_logged_out
	wait_for "$sus_user to be removed" 30 docker exec "${host:-}" userdel -r "$sus_user"
}

# The automatic reaction to a suspicion, which the channel br-reaction of the webhook receiver is told about.
sus_br_unit=qhost-break-in-reaction

sus_br_state() {
	as_admin 'qhost --output json host security reaction show' | jq -r '.reaction'
}

# sus_br_log prints what tells why a reaction did not happen as expected.
sus_br_log() {
	docker exec "${host:-}" sh -c "journalctl --no-pager -n 40 -o short -u '$sus_br_unit@*'; journalctl --no-pager -n 20 -o cat -u qhost" 2>&1
	as_admin 'qhost --output json host security show 2>&1'
}

# sus_br_rows prints the reaction rows of the suspicion of the address $1.
sus_br_rows() {
	sus_rows "$1" | jq -r 'select(.kind == "reaction") | .detail'
}

# sus_br_off_check requires that the reaction is off and left the suspicion of the address $1 alone: the session is
# still open and $2 does not find the address blocked.
sus_br_off_check() {
	[ "$(sus_br_state)" = off ] || fail "the automatic reaction is not off: $(sus_br_state)"
	sus_runs 900 || fail 'the suspicious session ended with the reaction off'
	if "$2" "$1"; then fail "$1 is blocked with the reaction off"; fi
	[ -z "$(sus_br_rows "$1")" ] || fail "qhost reacted with the reaction off: $(sus_br_log)"
}

# sus_br_on switches the reaction on for blocks of one minute and adds the channel that hears of it.
sus_br_on() {
	out=$(qd_in "$hook_url
$hook_signing_value
" notify add br-reaction --type webhook --events break-in-reaction) || fail "notify add br-reaction failed: $out"
	out=$(as_admin 'sudo qhost host security reaction on --duration 1m --confirm 2>&1') || fail "reaction on failed: $out"
	[ "$(sus_br_state)" = on ] || fail "the automatic reaction is not on: $out"
}

# sus_br_off switches the reaction off and leaves the host without the channel and the files of the reaction.
sus_br_off() {
	out=$(as_admin 'sudo qhost host security reaction off --confirm 2>&1') || fail "reaction off failed: $out"
	[ "$(sus_br_state)" = off ] || fail "the automatic reaction is not off: $out"
	out=$(qd notify remove br-reaction --yes) || fail "notify remove br-reaction failed: $out"
	docker exec "${host:-}" rm -rf /etc/qhost/break-in-reaction.json /var/lib/qhost-host/break-in-reactions /tmp/sus-right /tmp/sus-wrong /tmp/sus-error
}

sus_br_both() {
	[ "$(sus_br_rows "$1" | wc -l)" -eq 2 ]
}

# sus_br_expect waits for the reaction to the suspicious login from the address $1, which $2 finds blocked, and sets
# sus_br_id to the journal entry of the block: only the suspicious session ended, the channel heard of it and the
# proposals for the account still wait.
sus_br_expect() {
	if ! (wait_for "the reaction to the login from $1" 240 sus_br_both "$1"); then
		fail "qhost did not react to the login from $1: $(sus_br_log)"
	fi
	sus_br_done=$(sus_br_rows "$1")
	printf '%s\n' "$sus_br_done" | grep -qF "done by itself: address.block $1 60s, until " &&
		printf '%s\n' "$sus_br_done" | grep -qF 'done by itself: session.end ' || fail "unexpected reaction: $sus_br_done; $(sus_br_log)"
	sus_br_id=$(printf '%s\n' "$sus_br_done" | sed -n 's/.*sudo qhost host undo \([^ ]*\) .*/\1/p' | head -n 1)
	[ -n "$sus_br_id" ] || fail "the reaction names no change that lifts the block: $sus_br_done"
	if ! (wait_for 'the message of the reaction' 60 hook_has /notify break-in-reaction "\\\"address\\\":\\\"$1\\\"" '\"block\":\"done\"' \
		'\"session\":\"done\"' '\"until\":\"' "\\\"block_journal_id\\\":\\\"$sus_br_id\\\""); then
		fail "the webhook receiver got no message of the reaction: $(docker exec "${prefix:-}-hooks" cat /data/requests.jsonl 2>&1 | tail -n 5); $(sus_br_log)"
	fi
	if ! (wait_for 'the end of the suspicious session' 30 sus_ended 900); then fail "the suspicious session still runs: $(sus_br_log)"; fi
	sus_runs 901 || fail "the reaction ended the other session too: $(sus_br_log)"
	"$2" "$1" || fail "$1 is not blocked: $(sus_br_log)"
	as_admin 'sudo qhost --output json host journal' | jq -e --arg id "$sus_br_id" '[.. | objects | select(.id? == $id)][0].automatic == true' >/dev/null ||
		fail "the journal does not mark $sus_br_id as automatic"
	sus_proposed "$1" user.lock || fail "the proposal to lock the account is not open: $(sus_br_log)"
	if sus_proposed "$1" address.block || sus_proposed "$1" session.end; then
		fail "a proposal for what was done is still open: $(sus_br_log)"
	fi
}
