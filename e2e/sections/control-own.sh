#!/bin/sh
# Part of section control: a user of the second host without root, without sudo and outside the group qhost has a control
# station of their own. qhost control redeem makes it with a passphrase typed at a terminal and shows the recovery key
# once, then couples it to the first host with the role propose. The user asks the host, proposes the restart of a service
# and withdraws it, each time with the passphrase. The files of the station are for the user alone and hold no key, no
# passphrase and no address in plain text, a wrong passphrase opens nothing, and the host service of the second host
# learns nothing of it. Called by scenario_control_pairing while both hosts run the current qhost.
# Sourced by run.sh; defines only functions and constants.

own_user=e2e-own

# own_exec runs the shell line $1 as the user of the own station.
own_exec() {
	docker exec -i -u "$own_user" -w "/home/$own_user" -e "HOME=/home/$own_user" "$cp_station" sh -c "$1"
}

# own_tmux is tmux of that user, which gives the passphrase a terminal.
own_tmux() {
	docker exec -u "$own_user" -w "/home/$own_user" -e "HOME=/home/$own_user" "$cp_station" tmux -L e2eown "$@"
}

own_screen() {
	own_tmux capture-pane -p -J -t own
}

# own_asks succeeds when the last line of the terminal that is not empty starts with the prompt $1.
own_asks() {
	own_screen | grep -v '^ *$' | tail -n 1 | grep -q "^$1"
}

# own_start runs qhost $1 in the terminal; its standard output goes to the file out and its exit status to the file code.
own_start() {
	own_tmux kill-server >/dev/null 2>&1 || true
	own_exec 'rm -f out code'
	own_tmux new-session -d -s own -x 200 -y 50 "sh -c 'qhost $1 >out; echo \$? >code; sleep 600'" || fail 'cannot start tmux for the own control station'
	# tmux 3.2 of Rocky Linux 9 gives a detached session 80 columns, see tui_tmux.
	own_tmux resize-window -t own -x 200 -y 50 || fail 'cannot size the tmux window of the own control station'
}

# own_type waits for the prompt $1 and types $2.
own_type() {
	wait_for "the prompt $1" 30 own_asks "$1"
	own_tmux send-keys -t own -l "$2"
	own_tmux send-keys -t own Enter
}

# own_run runs qhost $1 with the passphrase $2, the one of the station by default, and prints its standard output. It keeps
# the exit status.
own_run() {
	own_start "$1"
	own_type 'Passphrase of your control station' "${2:-$own_pass}"
	wait_for "the end of qhost $1" 60 own_exec 'test -s code'
	own_exec 'cat out; exit "$(cat code)"'
}

scenario_control_own() {
	own_id=e2e-own-station
	own_pass=e2e-$(od -An -N12 -tx1 /dev/urandom | tr -d ' \n')

	step 'a user without root, sudo and the group qhost makes an own control station and couples it to the first host'
	docker exec "$cp_station" useradd -m -s /bin/bash "$own_user" || fail 'cannot make the user of the own control station'
	own_token=$(station_invite --id "$own_id" --role propose) || fail "the invitation failed: $(cat "$work/invite.err")"
	[ -n "$own_token" ] || fail "the invitation printed no token: $(cat "$work/invite.err")"
	printf '%s\n' "$own_token" "$own_pass" >>"$work/control-secrets"
	printf '%s\n' "$own_token" | own_exec 'umask 077; cat >token'
	own_start 'control redeem --stdin --output json <token'
	own_type 'New passphrase' "$own_pass"
	own_type 'Repeat it' "$own_pass"
	wait_for 'the end of the redeem' 60 own_exec 'test -s code'
	own_exec 'rm -f token'
	[ "$(own_exec 'cat code')" = 0 ] || fail 'the own control station could not redeem the token'
	own_exec 'cat out' | jq -e --arg id "$own_id" '.id == $id and .role == "propose"' >/dev/null || fail "redeem does not name the pairing: $(own_exec 'cat out')"
	own_recovery=$(own_screen | sed -n 's/^Recovery key: *//p' | tr -d ' ')
	[ -n "$own_recovery" ] || fail 'the first redeem shows no recovery key'
	printf '%s\n' "$own_recovery" >>"$work/control-secrets"
	as_admin 'qhost --output json control list' | jq -e --arg id "$own_id" '.[] | select(.id == $id) | .role == "propose"' >/dev/null ||
		fail 'the first host does not list the own control station'

	step 'the user asks the host with the passphrase, and a wrong one opens nothing'
	out=$(own_run 'control hosts --output json') || fail "the own control station cannot list its host: $out"
	own_name=$(printf '%s' "$out" | jq -r '.[0].name')
	[ "$(printf '%s' "$out" | jq -r '.[0].state')" = reachable ] || fail "the own control station does not reach the first host: $out"
	own_screen | grep -q 'Your own control station answers' || fail 'qhost does not say that the own control station answers'
	if out=$(own_run 'control hosts --output json' wrong-passphrase); then fail "a wrong passphrase opened the station: $out"; fi
	[ -z "$out" ] || fail "a wrong passphrase showed something: $out"

	step 'the user proposes the restart of a service, which the first host lists, and withdraws it'
	out=$(own_run "control propose restart-service e2e-harmless.service --host $own_name --output json") || fail "the own control station could not propose: $out"
	own_pid=$(printf '%s' "$out" | jq -r '[.. | objects | select(has("id"))] | first | .id // empty')
	[ -n "$own_pid" ] && [ "$(prop_state "$own_pid")" = open ] || fail "the proposal is not open on the first host: $out"
	out=$(own_run "control withdraw $own_pid --host $own_name --output json") || fail "the own control station could not withdraw: $out"
	[ "$(prop_state "$own_pid")" = withdrawn ] || fail "the proposal $own_pid is $(prop_state "$own_pid"), want withdrawn"

	step 'the files of the station are for the user alone and hold nothing in plain text, and the host service knows nothing of it'
	own_dir=/home/$own_user/.qatlas/qhost/control
	docker exec "$cp_station" test -s "$own_dir/document" || fail "the own control station has no vault in $own_dir"
	out=$(docker exec "$cp_station" find "$own_dir" '(' '!' -user "$own_user" -o -perm /077 ')')
	[ -z "$out" ] || fail "others may reach: $out"
	if { printf '%s\n' "$own_id" "$own_name" 'PRIVATE KEY' 'AGE-SECRET-KEY'; cat "$work/control-secrets"; } |
		docker exec -i "$cp_station" grep -rqF -f - "$own_dir"; then fail 'a file of the own control station holds a secret or a name in plain text'; fi
	if docker exec "$cp_station" grep -q "$own_id" /var/lib/qhost/control-pairings.json; then fail 'the host service of the second host holds the pairing of the user'; fi

	step 'the own control station and its user are removed again'
	own_tmux kill-server >/dev/null 2>&1 || true
	out=$(as_admin "sudo qhost control remove $own_id --confirm 2>&1") || fail "remove failed: $out"
	docker exec "$cp_station" userdel -r "$own_user" >/dev/null 2>&1 || true
	for c in "$cp_station" "$host"; do
		if station_leak "$c"; then fail "the log or the journal of $c holds a secret of the own control station"; fi
	done
	log "scenario: the own control station $own_id of a user without root coupled, asked, proposed $own_pid and withdrew it"
}
