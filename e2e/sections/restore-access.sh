#!/bin/sh
# Section restore-access: the open ports, SSH and the control station of one server come back on a second one from a
# snapshot of the regular backup. The first host has its firewall on with a port and a range of ports open, a rule for
# one sender only, two SSH settings of its own, a coupled control station that only reads and an open invitation. It
# saves them to an SFTP target on the git platform and is put back as it was. The second host has an administrator with
# a key, its firewall on, SSH hardened and SSH keys of its own. The control station is also the computer of the
# administrator and knows the first host by a name, which leads to the second one from then on, as when a server moves.
# There restore-firewall, restore-ssh and restore-stations each preview with the exit code 2 and change nothing.
# restore-firewall and restore-ssh first run with a deadline of one minute that nobody confirms, both at once: at its end
# the rules, reasons, files of /etc/ssh and served keys are the ones of before, an open session goes on and a new login
# works. In a second run the open session cannot confirm them and a new login does. The ports then let others in with
# their reasons, the rule for one sender did not come, the hardening and the SSH port are as before, the second host shows
# the fingerprints of the first, and its previous keys are gone. No private key is in an output, a journal or a file of
# qhost. After restore-stations the station reads the second host with the pairing it has, and the invitation did not
# come. A last run of each step applies nothing, and the administrator is as before.
# firewalld keeps no reason for a range, so on Rocky Linux only the port has one.
# Needs backups: restic and the regular backup of the first host. It uses the helpers of the sections backups (bt_*),
# restore-host (rs_*), stack-move (the second host), stack-handover (sh_on and the station), control (station_*),
# firewalld (fwd_*) and access (fwp_restore). It runs on Debian and on the Rocky Linux hosts.
# Sourced by run.sh; defines only functions and constants.

ra_port=18443
ra_range=18500:18510
ra_in_range=18505
ra_limited=18600
ra_reason='e2e web shop'
ra_range_reason='e2e file transfer'
ra_conf=/etc/ssh/sshd_config.d/40-e2e-access.conf
ra_hardening=/etc/ssh/sshd_config.d/00-qhost-hardening.conf
ra_station_id=e2e-ra-station
ra_open_id=e2e-ra-open
ra_station_keys=/var/lib/qhost-control/.ssh/authorized_keys
ra_station_kept=/var/lib/qhost-e2e/ra-station-keys
ra_kept_keys=/var/lib/qhost-host/replaced/ssh-keys

# ra_action applies the action $1 with its arguments on the host and sets ra_id to its journal entry.
ra_action() {
	out=$(as_admin "sudo qhost --output json host apply $* --confirm 2>&1") || fail "host apply $1 failed: $out"
	ra_id=$(json_value "$(printf '%s' "$out" | tr -d ' \n')" journal_id)
	[ -n "$ra_id" ] || fail "host apply $1 reports no journal entry: $out"
}

# ra_point leads the name of the first host on the station to the container $1. The restart makes the host service of the
# station read the name anew.
ra_point() {
	ra_ip=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$1")
	[ -n "$ra_ip" ] || fail "no address of $1"
	# Docker mounts /etc/hosts into the container, so it is written in place.
	docker exec "$sh_station" sh -ec "sed '/ $ra_name\$/d' /etc/hosts >/tmp/e2e-hosts; echo '$ra_ip $ra_name' >>/tmp/e2e-hosts
		cat /tmp/e2e-hosts >/etc/hosts; systemctl restart qhost" || fail "cannot lead $ra_name to $1"
	sh_on "$sh_station" wait_for 'the host service of the station to serve' 30 host_serving
}

# ra_client makes the SSH key of the administrator on the station, which ra_login uses, and sets ra_pub to its public half.
ra_client() {
	ra_pub=$(printf 'Host e2e-server\n\tHostName %s\n\tUser %s\n\tIdentityFile ~/.ssh/e2e-ra\n\tIdentitiesOnly yes\n\tBatchMode yes\n\tStrictHostKeyChecking yes\n\tUserKnownHostsFile ~/.ssh/e2e-known\n\tUpdateHostKeys no\n\tConnectTimeout 10\n\tLogLevel ERROR\n' "$ra_name" "$admin" |
		docker exec -i -u "$admin" "$sh_station" sh -ec 'umask 077; mkdir -p ~/.ssh; cat >~/.ssh/config
			ssh-keygen -q -t ed25519 -N "" -C e2e-ra-login -f ~/.ssh/e2e-ra; cat ~/.ssh/e2e-ra.pub') || fail 'cannot make the login key'
}

# ra_know lets the station know the SSH keys the host has now as those of $1.
ra_know() {
	docker exec "$host" sh -c 'cat /etc/ssh/ssh_host_*_key.pub' | awk -v name="$1" '{ print name, $1, $2 }' |
		docker exec -i -u "$admin" "$sh_station" sh -c 'umask 077; cat >>~/.ssh/e2e-known' || fail "cannot keep the SSH keys of $1"
}

# ra_login runs $2 with a terminal in a new login of the administrator from the station. The server has to show an SSH key
# that ra_know kept for $1.
ra_login() {
	docker exec -u "$admin" "$sh_station" ssh -tt -o "HostKeyAlias=$1" e2e-server "$2" </dev/null 2>&1
}

ra_clock_past() { [ "$(docker exec "$host" date +%s)" -ge "$1" ]; }

# ra_confirm confirms the changes $2... in one new login to the server known as $1.
ra_confirm() {
	ra_known=$1
	shift
	# The start of a login is known to the second.
	ra_from=$(($(docker exec "$host" date +%s) + 3))
	wait_for 'the time of the change to pass' 10 ra_clock_past "$ra_from"
	ra_commands=true
	for ra_waiting in "$@"; do ra_commands="$ra_commands && sudo qhost host confirm $ra_waiting"; done
	out=$(ra_login "$ra_known" "$ra_commands") || fail "a new login could not confirm $*: $out"
}

# ra_open_session opens a login on the station that stays open. It keeps no history in the home.
ra_open_session() {
	sh_on "$sh_station" tui_tmux new-session -d -s qdtui -x 200 -y 50 "env LANG=C.UTF-8 sh -c 'ssh -tt -o HostKeyAlias=$1 e2e-server \"echo session-up; exec env HISTFILE=/dev/null sh\"; echo session-exit=\$?; sleep 1800'" ||
		fail 'cannot start tmux for the open session'
	sh_on "$sh_station" tui_wait session-up 30
}

ra_shown() { tui_screen | grep -qE -- "$1"; }

# ra_say types $1 in the open session and waits for a line that matches $2.
ra_say() {
	sh_on "$sh_station" tui_type "$1"
	sh_on "$sh_station" tui_send Enter
	sh_on "$sh_station" tui_wait "$2" 60 ra_shown
}

# ra_session_answers fails unless the open session still runs commands; $1 is a number not used before. The answer
# differs from what is typed.
ra_session_answers() { ra_say "echo open-\$(($1))" "^open-$1\$"; }

# ra_prints prints the fingerprints of the SSH keys of the host.
ra_prints() {
	docker exec "$host" sh -c 'for k in /etc/ssh/ssh_host_*_key.pub; do ssh-keygen -lf "$k"; done' | awk '{ print $2, $NF }' | sort
}

# ra_secrets prints lines of the private SSH keys of the host as they would look in an output, in JSON and in a file, and
# as part of the encoded file. A private key also holds its public half, whose lines are left out.
ra_secrets() {
	docker exec "$host" sh -ec 'for k in /etc/ssh/ssh_host_*_key; do
		sed "1,3d;\$d" "$k" | sed "\$d" | while read -r l; do grep -qF -- "$l" "$k.pub" || echo "$l"; done
		base64 -w0 "$k" | cut -c 241-320
	done' || fail 'cannot read the private SSH keys'
}

# ra_state prints what the steps may change: the rules of the firewall, /etc/ssh with owners, permissions and
# checksums, the settings of SSH in force, the lists of the ports and the key files of the stations.
ra_state() {
	case $host_os in
	rocky*) docker exec "$host" sh -ec 'firewall-cmd --list-all; firewall-cmd --permanent --list-all' ;;
	*) docker exec "$host" sh -ec 'ufw status verbose; grep "^### tuple" /etc/ufw/user.rules /etc/ufw/user6.rules' ;;
	esac || fail 'cannot read the rules of the firewall'
	docker exec "$host" sh -ec 'find /etc/ssh -printf "%p %y %l %U:%G %m\n" | sort
		find /etc/ssh -type f -exec sha256sum {} + | sort -k 2
		for f in /etc/qhost/port-reasons.json /etc/qhost-deploy/firewall-ports.json /var/lib/qhost-control/.ssh/authorized_keys \
			/var/lib/qhost-control-propose/.ssh/authorized_keys; do
			if test -e $f; then stat -c "%n %U:%G %a" $f; sha256sum $f; else echo "$f is missing"; fi
		done
		sshd -T | sort' || fail 'cannot read the state of SSH'
}

# ra_keep keeps the state the host has now, and ra_unchanged fails when it differs from it; $1 says after what.
ra_keep() { ra_state >"$work/restore-access-state"; }
ra_unchanged() {
	ra_state >"$work/restore-access-now"
	cmp -s "$work/restore-access-state" "$work/restore-access-now" ||
		fail "$1 the host is not as before: $(diff "$work/restore-access-state" "$work/restore-access-now")"
}

ra_connects() { docker exec "$sh_station" timeout 3 bash -c "exec 3<>/dev/tcp/$ra_name/$1" 2>/dev/null; }

# ra_reach fails unless the station reaches the port and the range $1 (yes or no). It never reaches the port that the old
# server had open for one sender.
ra_reach() {
	for ra_p in $ra_port $ra_in_range; do
		if ra_connects "$ra_p"; then ra_got=yes; else ra_got=no; fi
		[ "$ra_got" = "$1" ] || fail "the station reaches port $ra_p: $ra_got, want $1. $(ra_state | head -n 40)"
	done
	if ra_connects "$ra_limited"; then fail "the station reaches port $ra_limited, which was open for one sender only"; fi
}

ra_no_orders() { ! docker exec "$host" sh -c 'ls /etc/systemd/system/qhost-revert-*' >/dev/null 2>&1; }

ra_no_kept_keys() { [ -z "$(docker exec "$host" sh -c "ls -A $ra_kept_keys 2>/dev/null")" ]; }

# ra_change runs the step $1 with the deadline $2 and sets ra_id to its journal entry, which the notice names.
ra_change() {
	rs_apply "$1" "$rs_target" "$rs_snap" --revert-after "$2"
	ra_id=$(printf '%s\n' "$rs_err" | sed -n "s/.*sudo qhost host confirm \([^ ']*\)'.*/\1/p" | head -n 1)
	[ -n "$ra_id" ] || fail "$1 names no journal entry to confirm: $rs_err"
	docker exec "$host" test -f "/etc/systemd/system/qhost-revert-$ra_id.timer" || fail "$1 has no timer for its deadline"
}

# ra_both runs restore-firewall and restore-ssh with the deadline $1 and sets ra_fw and ra_ssh to their entries.
ra_both() {
	ra_change restore-firewall "$1"
	ra_fw=$ra_id
	rs_entry "$ra_port/tcp" '.status == "applied"'
	rs_entry "$ra_range/tcp" '.status == "applied"'
	ra_reach yes
	ra_change restore-ssh "$1"
	ra_ssh=$ra_id
	rs_entry host-keys '.status == "applied"'
	rs_entry setting:MaxSessions '.status == "applied"'
	[ "$(ra_prints)" = "$ra_old_prints" ] || fail 'the host does not have the SSH keys of the old server'
}

# ra_first_setup gives the first host its firewall, its SSH settings and its control stations.
ra_first_setup() {
	case $host_os in
	rocky*)
		fwd_save
		docker exec "$host" systemctl start firewalld || fail 'cannot start firewalld'
		wait_for 'firewalld to run' 30 docker exec "$host" firewall-cmd --state
		docker exec "$host" sh -ec "for l in '' --permanent; do
			firewall-cmd \$l --add-port=$(echo "$ra_range" | tr : -)/tcp
			firewall-cmd \$l --add-rich-rule='rule family=ipv4 source address=203.0.113.7 port port=$ra_limited protocol=tcp accept'
		done" >/dev/null || fail 'cannot open the ports in firewalld'
		;;
	*)
		fwp_restore
		docker exec "$host" sh -ec "ufw allow 22/tcp comment 'SSH server'; ufw allow $ra_range/tcp comment '$ra_range_reason'
			ufw allow from 203.0.113.7 to any port $ra_limited proto tcp; ufw --force enable" >/dev/null || fail 'cannot turn on ufw'
		;;
	esac
	ra_action firewall.open "$ra_port" tcp "'$ra_reason'"
	printf 'MaxSessions 12\nPermitRootLogin yes\n' | docker exec -i "$host" sh -c "cat >$ra_conf && sshd -t && systemctl reload $(ssh_unit)" ||
		fail 'cannot write the SSH settings of the first host'

	docker exec "$host" cp -p "$ra_station_keys" "$ra_station_kept" || fail 'cannot keep the key file of the stations'
	# Without the backup keys the pairing changes only the key file.
	ra_token=$(station_invite --id "$ra_station_id" --keep-backup-keys=false --address "$ra_name") && [ -n "$ra_token" ] ||
		fail "the invitation failed: $(cat "$work/invite.err")"
	out=$(station_redeem "$ra_token") || fail "the station could not redeem the token: $out"
	ra_token=$(station_invite --id "$ra_open_id" --keep-backup-keys=false --address "$ra_name") && [ -n "$ra_token" ] ||
		fail "the second invitation failed: $(cat "$work/invite.err")"
	station_lines | grep -q "control serve $ra_station_id\"" || fail 'the first host has no line of the station'
	station_lines | grep -q "control pair $ra_open_id\"" || fail 'the first host has no open invitation'
	sh_on "$sh_station" wait_for 'the station to read the first host' 60 hosts_reachable
	ra_pairings=$(ra_pairing)
}

# ra_pairing prints what the station keeps about the host it is coupled with.
ra_pairing() {
	docker exec "$sh_station" cat /var/lib/qhost/control-pairings.json |
		jq -cS '[.. | objects | select(has("host_key_fingerprint")) | {id, address, port, host_key_fingerprint}]'
}

# ra_first_reset puts the first host back as ra_first_setup found it.
ra_first_reset() {
	case $host_os in
	rocky*)
		fwd_restore
		docker exec "$host" rm -rf "$fwd_dir"
		;;
	*) fwp_restore ;;
	esac
	docker exec "$host" sh -ec "rm -f $ra_conf; systemctl reload $(ssh_unit)
		cat $ra_station_kept >$ra_station_keys; rm -f $ra_station_kept" || fail 'cannot put SSH and the stations of the first host back'
}

# ra_second_setup starts the second host with the target attached, the firewall on and SSH hardened, and listeners on the
# ports of the first host. Another section sets ra_attach to what it does in place of attaching the target.
ra_second_setup() {
	sm_second_host
	# On Debian every host starts with the SSH keys of the image.
	if [ "$(ra_prints)" = "$ra_old_prints" ]; then
		docker exec "$host" sh -ec "rm -f /etc/ssh/ssh_host_*; ssh-keygen -A >/dev/null; systemctl restart $(ssh_unit)" || fail 'cannot renew the SSH keys of the second host'
	fi
	ra_own_prints=$(ra_prints)
	for ra_print in $(printf '%s\n' "$ra_own_prints" | cut -d ' ' -f 1); do
		case $ra_old_prints in *"$ra_print"*) fail 'both hosts have the same SSH key' ;; esac
	done
	ra_know e2e-own
	ra_secrets >>"$work/restore-access-secrets"
	ra_point "$host"
	rs_second_admin 4301
	rs_authorize "$admin" "$ra_pub"
	${ra_attach:-rs_attach}
	ra_action firewall.enable
	ra_fw=$ra_id
	wait_for 'Docker to run with the firewall on' 60 docker exec "$host" docker info
	ra_action ssh.harden # it has no deadline, so only the firewall waits for a confirmation
	ra_confirm e2e-own "$ra_fw"
	ra_no_orders || fail 'a change of the setup of the second host still waits for its confirmation'

	ra_listen
	ra_reach no
}

# ra_listen starts listeners on the ports of the first host, which a restart ends.
ra_listen() {
	docker exec "$host" systemd-run --quiet --unit=e2e-ra-listen systemd-socket-activate \
		-l "0.0.0.0:$ra_port" -l "0.0.0.0:$ra_in_range" -l "0.0.0.0:$ra_limited" sleep infinity || fail 'cannot start the listeners'
	for ra_p in $ra_port $ra_in_range $ra_limited; do
		wait_for "the listener on port $ra_p" 15 docker exec "$host" bash -c "exec 3<>/dev/tcp/127.0.0.1/$ra_p"
	done
}

# ra_previews runs each step without --confirm.
ra_previews() {
	rs_preview restore-firewall "$rs_target" "$rs_snap"
	rs_entry "$ra_port/tcp" ".state == \"new\" and .selected == \"yes\" and .name == \"$ra_reason\""
	rs_entry "$ra_range/tcp" '.state == "new" and .selected == "yes"'
	case $host_os in
	rocky*) rs_entry "$ra_range/tcp" '.reason | contains("firewalld keeps no reason for a range")' ;;
	*) rs_entry "$ra_range/tcp" ".name == \"$ra_range_reason\"" ;;
	esac
	printf '%s' "$rs_json" | jq -es --arg p "$ra_limited" '[.. | objects | select((.name? // "" | tostring | contains($p)) or (.id? // "" | tostring | contains($p)))] |
		length == 1 and .[0].state == "unusable" and (.[0].reason | contains("some senders"))' >/dev/null || fail "the rule for one sender is not left out: $rs_json"

	rs_preview restore-ssh "$rs_target" "$rs_snap"
	rs_entry host-keys '.state == "new" and .selected == "yes"'
	rs_entry setting:MaxSessions '.state == "new" and .selected == "yes" and .name == "MaxSessions 12"'
	rs_entry setting:PermitRootLogin '.state == "unusable"'

	rs_preview restore-stations "$rs_target" "$rs_snap"
	rs_entry "station:$ra_station_id" '.state == "new" and .selected == "yes"'
	printf '%s' "$rs_json" | jq -es --arg id "$ra_open_id" '[.. | objects | select(.name? == "open invitation of " + $id)][0].state == "unusable"' >/dev/null ||
		fail "the open invitation is not left out: $rs_json"

	ra_unchanged 'after the previews'
	ra_no_orders && ra_no_kept_keys || fail 'a preview left an order or kept keys'
}

# ra_deadline lets both changes run out at the same time.
ra_deadline() {
	ra_both 1m
	# The server shows the keys of the first host already.
	wait_for 'a new login before the deadline' 10 ra_login e2e-old true
	ra_session_answers 2

	wait_for "the journal to show $ra_fw as undone" 150 journal_undone "$ra_fw"
	wait_for "the journal to show $ra_ssh as undone" 150 journal_undone "$ra_ssh"
	wait_for 'the orders of both changes to go' 30 ra_no_orders
	wait_for 'the kept SSH keys to go' 30 ra_no_kept_keys
	ra_unchanged 'after the deadline'
	ra_reach no
	ra_failed=$(docker exec "$host" systemctl list-units --failed --plain --no-legend 'qhost-revert-*' 2>&1)
	[ -z "$ra_failed" ] || fail "taking a change back failed: $ra_failed"
	# The login fails when the server shows another key than before.
	wait_for 'a new login after the deadline' 10 ra_login e2e-own true
	ra_session_answers 3
}

# ra_confirmed runs both changes again and confirms them.
ra_confirmed() {
	ra_hardened=$(docker exec "$host" sha256sum "$ra_hardening") || fail 'the hardening of the second host is missing'
	ra_both 5m
	for ra_waiting in $ra_fw $ra_ssh; do
		ra_say "sudo qhost host confirm $ra_waiting; echo refused-$ra_waiting=\$?" "^refused-$ra_waiting=[0-9]"
		if sh_on "$sh_station" ra_shown "^refused-$ra_waiting=0"; then fail "the open session confirmed $ra_waiting"; fi
		sh_on "$sh_station" tui_has began || fail "the refusal does not name the time of the login: $(sh_on "$sh_station" tui_screen)"
		docker exec "$host" test -f "/etc/systemd/system/qhost-revert-$ra_waiting.timer" || fail "the refused confirmation ended the deadline of $ra_waiting"
	done
	ra_confirm e2e-old "$ra_fw" "$ra_ssh"
	ra_no_orders || fail 'a confirmed change still has its timer'
	ra_no_kept_keys || fail 'the previous SSH keys are still there after the confirmation'

	ra_reach yes
	as_admin 'sudo qhost --output json host firewall 2>/dev/null' | jq -e --argjson p "$ra_port" --arg r "$ra_reason" \
		'[.ports[] | select(.port == $p and .reason == $r)] | length > 0' >/dev/null || fail "host firewall does not show port $ra_port with its reason"
	case $host_os in
	rocky*)
		for ra_layer in '' --permanent; do
			docker exec "$host" firewall-cmd $ra_layer --query-port="$(echo "$ra_range" | tr : -)/tcp" >/dev/null || fail "the range is not open in firewalld ($ra_layer)"
		done
		;;
	*) docker exec "$host" ufw status | grep -Eq "^$ra_range/tcp +ALLOW .*# $ra_range_reason\$" || fail "ufw does not show the range with its reason: $(docker exec "$host" ufw status)" ;;
	esac
	if ra_state | grep -q "$ra_limited"; then fail "the rule for port $ra_limited came along"; fi

	[ "$(docker exec "$host" sha256sum "$ra_hardening")" = "$ra_hardened" ] || fail 'the hardening of SSH changed'
	for ra_line in 'port 22' 'passwordauthentication no' 'permitrootlogin no' 'maxsessions 12'; do
		docker exec "$host" sshd -T | grep -qx "$ra_line" || fail "SSH does not run with $ra_line"
	done
	[ "$(ra_prints)" = "$ra_old_prints" ] || fail 'the second host does not show the fingerprints of the first'
	out=$(ra_login e2e-old true) || fail "a client that knows the first host does not log in to the second: $out"
	ra_session_answers 4
}

# ra_no_private_keys fails when a part of a private SSH key of either host is in an output, a journal or a file of qhost.
ra_no_private_keys() {
	rs_no_secrets
	# qhost writes a key with shorter lines than ssh-keygen, so the keys are looked for in both forms.
	ra_secrets >>"$work/restore-access-secrets"
	docker exec "$host" cat /etc/ssh/ssh_host_ed25519_key | grep -qFf "$work/restore-access-secrets" || fail 'the search would not find a private key'
	if grep -qFf "$work/restore-access-secrets" "$work/restore-host-journals.log"; then fail 'a private SSH key is in an output or a journal'; fi
	ra_rc=0
	docker exec -i "$host" grep -rlaFf - /var/lib/qhost-host /var/lib/qhost /var/log /tmp <"$work/restore-access-secrets" >"$work/restore-access-now" 2>&1 || ra_rc=$?
	[ "$ra_rc" = 1 ] || fail "a private SSH key is in a file, or the search failed ($ra_rc): $(cat "$work/restore-access-now")"
}

# ra_stations couples the station of the first host with the second one.
ra_stations() {
	sh_on "$sh_station" hosts_field reason | grep -q 'does not accept the key' ||
		fail "the station is not turned away before restore-stations: $(sh_on "$sh_station" hosts_field reason)"
	rs_apply restore-stations "$rs_target" "$rs_snap"
	rs_entry "station:$ra_station_id" '.status == "applied"'
	station_lines | grep -q "control serve $ra_station_id\"" || fail 'the key file has no line of the station'
	if station_lines | grep -q 'control pair'; then fail 'the open invitation came along'; fi
	sh_on "$sh_station" wait_for 'the station to read the second host' 60 hosts_reachable
	[ "$(ra_pairing)" = "$ra_pairings" ] || fail 'the station has another pairing than before'
	as_admin 'qhost --output json audit --action alerts.read --limit 100' | tr -d ' \n' | grep -q "\"station\":\"$ra_station_id\"" ||
		fail 'the log of the second host does not name the station that read'
}

# ra_twice runs each step once more.
ra_twice() {
	ra_keep
	for ra_step in restore-firewall restore-ssh restore-stations; do
		rs_apply "$ra_step" "$rs_target" "$rs_snap"
		rs_nothing_applied "$ra_step"
		case $ra_step in
		restore-firewall) ra_ids="$ra_port/tcp $ra_range/tcp" ;;
		restore-ssh) ra_ids='host-keys setting:MaxSessions' ;;
		*) ra_ids=station:$ra_station_id ;;
		esac
		for ra_entry in $ra_ids; do rs_entry "$ra_entry" '.status == "present"'; done
	done
	ra_unchanged 'after the second run'
	ra_no_orders || fail 'a second run ordered a deadline'
}

# ra_diagnose logs what shows why the second host did not behave.
ra_diagnose() {
	log 'scenario: the restore of the access did not behave as expected; its diagnosis follows'
	for ra_box in "$rs_first" "$prefix-move"; do
		log "scenario: $ra_box: failed units: $(docker exec "$ra_box" systemctl list-units --failed --no-legend --no-pager 2>&1)"
		log "scenario: $ra_box: journal of SSH: $(docker exec "$ra_box" journalctl -u "$(ssh_unit)" -n 40 --no-pager -o short-precise 2>&1)"
	done
	log "scenario: journal of the deadlines: $(docker exec "$prefix-move" journalctl -u 'qhost-revert-*' -n 40 --no-pager -o short-precise 2>&1)"
	log "scenario: changes: $(docker exec "$prefix-move" qhost host journal 2>&1 | tail -n 40)"
	log "scenario: journal of the station: $(docker exec "$sh_station" journalctl -u qhost -n 25 --no-pager -o cat 2>&1)"
}

scenario_restore_access() {
	rs_first=$host
	sh_station=$prefix-control-station
	cp_station=$sh_station
	ra_name=old-server.$domain
	: >"$work/restore-host-output.log"
	(umask 077 && : >"$work/restore-access-secrets")
	trap 'ra_diagnose' EXIT

	step 'the first host turns its firewall on, sets SSH, is coupled with a control station and saves all of it to an SFTP target'
	sh_start_station
	ra_client
	ra_point "$rs_first"
	ra_first_setup
	ra_old_prints=$(ra_prints)
	ra_know e2e-old
	ra_secrets >>"$work/restore-access-secrets"
	rs_backup

	step 'the first host is put back as it was'
	ra_first_reset
	rs_backup_reset

	step 'a second host with an administrator, a firewall and a hardened SSH of its own takes the address of the first'
	ra_second_setup
	rs_hashes=$(rs_hash "$admin")
	rs_admin_before=$(rs_admin)
	ra_keep
	[ "$(sh_on "$sh_station" hosts_field state)" = unreachable ] || fail 'the station reads the second host before the restore'
	sh_on "$sh_station" hosts_field reason | grep -q 'host key' || fail "the station does not refuse the SSH key of the second host: $(sh_on "$sh_station" hosts_field reason)"

	step 'each step previews its entries and changes nothing'
	ra_previews

	step 'nobody confirms the ports and SSH: at the deadline all is as before, and an open session goes on'
	ra_open_session e2e-own
	ra_session_answers 1
	ra_deadline

	step 'the open session cannot confirm the second run, a new login can, and the ports, SSH settings and SSH keys stay'
	ra_confirmed
	step 'no private SSH key is in an output, a journal or a file of qhost'
	ra_no_private_keys

	step 'restore-stations lets the control station of the first host read the second one without a new pairing'
	ra_stations
	step 'a last run of each step applies nothing, and the administrator is as before'
	ra_twice
	[ "$(rs_admin)" = "$rs_admin_before" ] || fail 'the restore changed the administrator of the first setup'

	step 'the second host and the station go'
	trap - EXIT
	docker rm -f -v "$host" "$sh_station" >/dev/null
	docker volume rm "$host-docker" "$host-containerd" >/dev/null
	host=$rs_first
	bt_sftp_key_drop
	rm -f "$work/restore-host-journals.log" "$work/restore-host-output.log" "$work/restore-access-secrets" "$work/restore-access-state" "$work/restore-access-now"
	log 'scenario: the open ports, SSH and the control station of the first host came back on a second one, only after a new login confirmed them'
}
