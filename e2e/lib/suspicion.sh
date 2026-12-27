#!/bin/sh
# Helpers of a suspected break-in: a login from another container after many failed ones, the proposals that qhost makes
# for it and an SSH login of the administrator, which the actions of the proposals need.
# Sourced by run.sh; defines only functions and constants.

sus_user=e2e-suspect
sus_password=E2e-suspect-Login-7719
sus_opts='-o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o ConnectTimeout=10 -o PubkeyAuthentication=no -o PreferredAuthentications=password -o NumberOfPasswordPrompts=5'

# sus_break_in logs in to the account $sus_user from the container $1, after ten wrong passwords, and leaves a session
# of it open. Two connections with five tries each stay below the penalty with which a newer sshd refuses an address.
sus_break_in() {
	ensure_user "$sus_user"
	printf '%s:%s\n' "$sus_user" "$sus_password" | docker exec -i "${host:-}" chpasswd || fail "cannot give $sus_user a password"
	docker exec "$1" sh -ec "printf '#!/bin/sh\necho wrong\n' >/tmp/sus-wrong
		printf '#!/bin/sh\necho $sus_password\n' >/tmp/sus-right
		chmod 755 /tmp/sus-wrong /tmp/sus-right" || fail 'cannot write the askpass helpers'
	for _ in 1 2; do
		if docker exec -e SSH_ASKPASS=/tmp/sus-wrong -e SSH_ASKPASS_REQUIRE=force "$1" timeout 30 ssh $sus_opts "$sus_user@${host:-}" true >/dev/null 2>&1; then
			fail 'a login with a wrong password succeeded'
		fi
	done
	docker exec -d -e SSH_ASKPASS=/tmp/sus-right -e SSH_ASKPASS_REQUIRE=force "$1" \
		sh -c "ssh $sus_opts $sus_user@${host:-} sleep 900 2>/tmp/sus-error" || fail 'cannot start the login'
	if ! (wait_for "a session of $sus_user" 30 sus_logged_in); then
		fail "$sus_user has no session: $(docker exec "$1" cat /tmp/sus-error 2>&1); $(docker exec "${host:-}" sh -c 'loginctl list-sessions
			journalctl -n 40 --no-pager -o short _COMM=sshd + _COMM=sshd-session + _COMM=systemd-logind; nft list ruleset | grep -A8 "f2b\|crowdsec"' 2>&1)"
	fi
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
