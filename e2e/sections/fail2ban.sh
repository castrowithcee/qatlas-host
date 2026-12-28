#!/bin/sh
# Section fail2ban: the recipe fail2ban with the packages of the local package source (see base.Dockerfile). A
# fail2ban installed by hand is foreign: software list and show name it so, software bans reads it, and software
# install refuses it and leaves /etc/fail2ban as it was. Installed with sudo, fail2ban runs with the file of qhost,
# and failed SSH logins from a second container of the test network get its address banned in the nftables table of
# fail2ban and in no other rule; a login from the host itself would never count (ignoreip and ignoreself). qhost
# software bans lists the ban without sudo; sudo qhost software unban fail2ban changes nothing without --confirm, lifts the
# ban with it as a journal entry, and the undo bans the address again. The assessment names bans.none while no tool
# runs and the number of bans while fail2ban does; a channel of the host with the daily security report gets the
# ban in the line of its jail once the schedule puts the start of the updates of the host a minute behind. The
# interface without sudo lists a new ban on Security > Firewall > Blocked addresses and lifts it with u and y through
# sudo (a password prompt is answered when sudo asks one): fail2ban no longer bans the address and the list is empty.
# With a short first block set with software configure, the second ban of the same address lasts twice as long.
# A login from another client container after many wrong passwords is a suspected break-in: its proposals, run together on
# Security > Unusual activity in an SSH login of the administrator, end that session, lock the account and block the
# address in the jail qhost-block; the block is then taken back.
# The automatic reaction is off until then. Switched on, it ends the suspicious session alone and blocks the address
# for a minute by itself; the block ends by itself, and a second one is taken back before.
# Removing the recipe ends the section, and what the packages leave is purged, so the host has the packages it had before.
# On the Rocky Linux hosts the jail bans through the own action of qhost, and the packages come from the copy of EPEL that
# the section epel serves: the recipe sets EPEL up and installs fail2ban-server without fail2ban-firewalld, so that firewalld stays out of every jail.
# Needs install: the host service, the release and the journal of the host changes. The root helper, which alone
# reads the bans, comes with an update only; the section sets it up with the repair of the doctor. It uses the
# helpers of the sections software and epel.
# Sourced by run.sh; defines only functions and constants.

# f2b_known prints the packages that the host knows, on Debian also those with configuration files left, sorted.
f2b_known() {
	case $host_os in
	rocky*) docker exec "$host" rpm -qa --queryformat '%{NAME}\n' | grep -vx gpg-pubkey | sort -u ;;
	*) docker exec "$host" dpkg-query -W -f '${db:Status-Abbrev} ${Package}\n' | awk '$1 != "un" { print $2 }' | sort ;;
	esac
}

# f2b_source makes the packages of fail2ban available: the local package source on Debian, the copy of EPEL on Rocky.
f2b_source() {
	case $host_os in rocky*) epel_serve ;; *) packages_provide_updates ;; esac
}

# f2b_source_reset undoes f2b_source.
f2b_source_reset() {
	case $host_os in rocky*) epel_unserve ;; *) packages_reset_updates ;; esac
}

# f2b_by_hand installs fail2ban without qhost.
f2b_by_hand() {
	case $host_os in
	rocky*)
		docker exec "$host" sh -ec 'dnf install -y -q --nogpgcheck --repofrompath="byhand,file://$(echo /srv/e2e-epel/pub/epel/*/Everything/*)" fail2ban-server
			rm -rf /var/cache/dnf/byhand*' ;;
	*) docker exec "$host" env DEBIAN_FRONTEND=noninteractive apt-get install -y -q fail2ban python3-systemd nftables ;;
	esac
}

# f2b_purge purges every package that the host knows now but did not at the start of the section, and the files of
# fail2ban that no package owns.
f2b_purge() {
	f2b_extra=$(f2b_known | comm -13 "$work/fail2ban-packages" -)
	if [ -n "$f2b_extra" ]; then
		# The names go unquoted on purpose: one argument per package.
		case $host_os in
		rocky*) docker exec "$host" rpm -e $f2b_extra >/dev/null || return 1 ;;
		*) docker exec "$host" env DEBIAN_FRONTEND=noninteractive apt-get purge -y -q $f2b_extra >/dev/null || return 1 ;;
		esac
	fi
	docker exec "$host" rm -rf /etc/fail2ban /var/lib/fail2ban
}

# f2b_etc_sum prints one checksum over the names, modes and contents of everything in /etc/fail2ban.
f2b_etc_sum() {
	docker exec "$host" sh -c 'cd /etc/fail2ban && find . -printf "%p %m\n" | sort && find . -type f -exec sha256sum {} + | sort' |
		sha256sum | cut -d ' ' -f 1
}

# f2b_failed_login makes one SSH login from the client container fail: an unknown user without a key, which sshd
# logs as "Invalid user ... from <address>", a line the filter sshd of fail2ban counts.
# timeout runs in the container: ConnectTimeout does not end a login whose open connection a ban cuts off.
f2b_failed_login() {
	docker exec "$f2b_client" timeout 8 ssh -o BatchMode=yes -o PubkeyAuthentication=no -o StrictHostKeyChecking=no \
		-o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o ConnectTimeout=5 "e2e-f2b-nobody@$host" true >/dev/null 2>&1 || true
}

# f2b_banned succeeds when fail2ban itself bans the address $1 in the jail sshd.
f2b_banned() {
	docker exec "$host" fail2ban-client get sshd banip | grep -qFw "$1"
}

# f2b_ban_lasts succeeds when fail2ban bans the address $1 in the jail sshd for $2 seconds in total.
f2b_ban_lasts() {
	docker exec "$host" fail2ban-client get sshd banip --with-time | grep -F "$1" | grep -qF " + $2 = "
}

# f2b_free succeeds when fail2ban does not ban the address $1 in the jail sshd.
f2b_free() {
	! f2b_banned "$1"
}

# f2b_bans prints the bans that qhost software bans reads without sudo, as JSON with every space and line break removed.
f2b_bans() {
	out=$(as_admin 'qhost --output json software bans 2>&1') || fail "qhost software bans failed: $out"
	printf '%s' "$out" | tr -d ' \n'
}

# f2b_lists succeeds when the bans $1, as f2b_bans prints them, hold the address $2 as a ban of fail2ban in the jail
# sshd. The bans are read by the caller, so that a failed read ends the section and never passes as no ban.
f2b_lists() {
	printf '%s' "$1" | grep -qF "\"tool\":\"fail2ban\",\"jail\":\"sshd\",\"address\":\"$2\""
}

# f2b_assess prints the assessment as JSON, read without sudo.
f2b_assess() {
	out=$(as_admin 'qhost --output json security assess 2>&1') || fail "qhost security assess failed: $out"
	printf '%s' "$out"
}

# f2b_clock prints the time of day on the host, $1 minutes ago, as HH:MM in the clock the schedule uses (local).
f2b_clock() { docker exec "$host" date -d "$1 minutes ago" +%H:%M; }

# f2b_report_has succeeds when the webhook receiver recorded a daily security report with the ban in the jail sshd
# and the address $1 as one of the blocked addresses; a webhook gets the report as JSON.
f2b_report_has() {
	hook_has /notify security-report '\"jails\":[{\"name\":\"sshd\",\"count\":1}]' "\\\"addresses\\\":[\\\"$1\\\"]"
}

# f2b_report makes the host service send the daily report, which comes at the start of the updates of the host: the
# schedule is moved so that this start was two minutes ago, which is later than the one the service has noted for the
# last report. The channel and the schedule are put back as they were found.
f2b_report() {
	f2b_sched=$(qd --output json schedule show) || fail "schedule show failed: $f2b_sched"
	f2b_anchor=$(printf '%s' "$f2b_sched" | jq -r '.[] | select(.place == "backup") | .start')
	f2b_gap=$(printf '%s' "$f2b_sched" | jq -r '.[] | select(.place == "backup") | .gap')
	f2b_file=0
	if docker exec "$host" test -e /etc/qhost/schedule.json; then f2b_file=1; fi
	out=$(qd_in "$hook_url
$hook_signing_value
" notify add f2b-report --type webhook --events backup-done --report daily) || fail "notify add f2b-report failed: $out"
	# The start of the updates is the anchor plus two gaps, and the gap is kept.
	gap_minutes=$(printf '%s' "$f2b_gap" | awk '/h/ { split($0, p, "h"); m = p[1] * 60; sub(/^[0-9]+h/, "", $0); sub(/m$/, "", $0); print m + $0; next } { sub(/m$/, "", $0); print $0 }')
	out=$(qd schedule set --anchor "$(f2b_clock $((2 + 2 * gap_minutes)))") || fail "schedule set failed: $out"
	if ! (wait_for 'the daily security report with the ban' 180 f2b_report_has "$f2b_ip"); then
		fail "the webhook receiver got no security report with the ban of $f2b_ip: $(docker exec "$prefix-hooks" cat /data/requests.jsonl 2>&1 | tail -n 5)"
	fi
	out=$(qd notify remove f2b-report --yes) || fail "notify remove f2b-report failed: $out"
	out=$(qd schedule set --anchor "$f2b_anchor") || fail "schedule set cannot put the anchor back: $out"
	if [ "$f2b_file" = 0 ]; then docker exec "$host" rm -f /etc/qhost/schedule.json; fi
}

# f2b_tui_lift bans $f2b_ip again with failed logins and lifts that ban in the interface without sudo, on Security >
# Firewall > Blocked addresses, with u and y. The password of $admin is set for sudo and put back as found, and the
# tmux server of the interface ends.
f2b_tui_lift() {
	tui_log=$work/fail2ban-tui-screens.log
	: >"$tui_log"
	f2b_pw=E2e-f2b-Login-5531
	f2b_hash=$(docker exec "$host" getent shadow "$admin" | cut -d: -f2)
	printf '%s:%s\n' "$admin" "$f2b_pw" | docker exec -i "$host" chpasswd || fail "cannot give $admin a password"
	for _ in 1 2 3; do f2b_failed_login; done
	if ! (wait_for "the ban of $f2b_ip" 30 f2b_banned "$f2b_ip"); then fail "fail2ban did not ban $f2b_ip again"; fi
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area security
	tui_subtab_click Firewall sub-tab
	tui_wait 'Blocked addresses' 10
	# The page moves while it still loads, so that a click can miss.
	tui_wait 'Ports that can be reached' 30
	sleep 1
	tui_click 'Blocked addresses'
	tui_wait "$f2b_ip" 30
	tui_send Down
	tui_cursor_shown
	tui_excerpt "$f2b_ip" 3
	tui_send u
	tui_wait "Lift the ban of $f2b_ip in the fail2ban jail sshd" 10
	tui_send y
	tui_wait 'sudo prompt or result' 60 f2b_tui_sudo_or_done
	if tui_has "[sudo] password for $admin"; then
		tui_type "$f2b_pw"
		tui_send Enter
	fi
	tui_wait 'Done: Lift the ban of' 60
	tui_send Enter
	tui_wait 'No address is blocked right now.' 30
	if f2b_banned "$f2b_ip"; then fail "fail2ban still bans $f2b_ip after the lift in the interface"; fi
	flat=$(f2b_bans)
	if f2b_lists "$flat" "$f2b_ip"; then fail "qhost software bans still lists $f2b_ip after the lift in the interface: $flat"; fi
	if grep -qF -- "$f2b_pw" "$tui_log"; then fail 'the password typed for sudo shows on a captured screen'; fi
	tui_tmux kill-server >/dev/null 2>&1 || true
	docker exec "$host" usermod -p "$f2b_hash" "$admin" || fail "cannot put the password of $admin back"
}

# f2b_tui_sudo_or_done succeeds when the interface asks for the sudo password or reports the lift as done; the text
# argument of tui_wait is not used.
f2b_tui_sudo_or_done() {
	tui_has "[sudo] password for $admin" || tui_has 'Done: Lift the ban of'
}

# f2b_blocked succeeds when the jail qhost-block bans the address $1.
f2b_blocked() {
	docker exec "$host" fail2ban-client get qhost-block banip 2>/dev/null | grep -qFw "$1"
}

# f2b_tui_measures runs all proposals of the suspicion of $f2b_ip on Security > Unusual activity under one question, in an
# interface that runs in an SSH login of the administrator. The password of $admin is set for sudo and put back.
f2b_tui_measures() {
	tui_log=$work/fail2ban-measures-screens.log
	: >"$tui_log"
	f2b_pw=E2e-f2b-Login-5531
	f2b_hash=$(docker exec "$host" getent shadow "$admin" | cut -d: -f2)
	printf '%s:%s\n' "$admin" "$f2b_pw" | docker exec -i "$host" chpasswd || fail "cannot give $admin a password"
	sus_admin_login
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c '$(sus_ssh_admin) env LANG=C.UTF-8 qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area security/anomalies
	tui_wait 'BREAK-IN SUSPECTED' 15
	tui_send Home
	tui_cursor_shown
	tui_wait_action 'run all proposals' 15
	tui_excerpt 'BREAK-IN SUSPECTED' 6
	tui_send y
	tui_wait 'Qatlas Host itself' 30
	tui_send y
	tui_wait 'sudo prompt or result' 60 f2b_tui_sudo_or_result
	if tui_has "[sudo] password for $admin"; then
		tui_type "$f2b_pw"
		tui_send Enter
	fi
	tui_wait 'The sequence has ended.' 180
	tui_has '3 done, 0 failed' || fail "not every proposal was carried out: $(tui_screen)"
	if grep -qF -- "$f2b_pw" "$tui_log"; then fail 'the password typed for sudo shows on a captured screen'; fi
	tui_tmux kill-server >/dev/null 2>&1 || true
	docker exec "$host" usermod -p "$f2b_hash" "$admin" || fail "cannot put the password of $admin back"
	sus_admin_logout
}

f2b_tui_sudo_or_result() {
	tui_has "[sudo] password for $admin" || tui_has 'The sequence has ended.'
}

# f2b_measures breaks in from a client container of its own, because fail2ban keeps the bans of an address over a restart and
# bans a known one after fewer failures, and lets the interface end the session, lock the account and block
# the address; the block is then taken back and the host left without the jail qhost-block.
f2b_measures() {
	f2b_intruder=$prefix-fail2ban-intruder
	sus_client "$f2b_intruder"
	software_apply configure fail2ban maxretry=30 bantime=5m findtime=10m >/dev/null
	wait_for 'the jail sshd' 30 docker exec "$host" fail2ban-client status sshd
	sus_break_in "$f2b_intruder"
	sus_wait_proposals "$sus_ip" session.end address.block user.lock
	sus_br_off_check "$sus_ip" f2b_blocked
	f2b_tui_measures
	wait_for "the end of the session of $sus_user" 30 sus_logged_out
	f2b_blocked "$sus_ip" || fail "the jail qhost-block does not ban $sus_ip"
	docker exec "$host" nft list table inet qhost-block | grep -qFw "$sus_ip" || fail "the nftables table qhost-block does not hold $sus_ip"
	[ "$(docker exec "$host" getent shadow "$sus_user" | cut -d: -f8)" = 1 ] || fail "the account $sus_user is not locked"
	f2b_block=$(as_admin 'sudo qhost --output json host journal' |
		jq -r '[.. | objects | select(.action? == "address.block" and .result? == "applied") | .id] | first // empty')
	[ -n "$f2b_block" ] || fail 'the journal lacks the block of the address'
	out=$(as_admin "sudo qhost --output json host undo $f2b_block --confirm 2>&1") || fail "undo of the block failed: $out"
	if f2b_blocked "$sus_ip"; then fail "$sus_ip is still blocked after the undo"; fi
	f2b_jail_remove
	sus_cleanup "$sus_ip"
}

# f2b_jail_remove leaves the host without the jail qhost-block.
f2b_jail_remove() {
	docker exec "$host" sh -c 'fail2ban-client stop qhost-block; rm -f /etc/fail2ban/jail.d/qhost-block.local /etc/fail2ban/action.d/qhost-block.conf
		nft delete table inet qhost-block' >/dev/null 2>&1 || true
	if docker exec "$host" nft list table inet qhost-block >/dev/null 2>&1; then fail 'the nftables table qhost-block is left'; fi
}

f2b_unblocked() { ! f2b_blocked "$1"; }

# f2b_reaction breaks in twice from a client of its own with the automatic reaction on: the first block ends by itself, the
# second is taken back before its end. The clients before it stay, so it has another address.
f2b_reaction() {
	f2b_second=$prefix-fail2ban-reaction
	sus_client "$f2b_second"
	sus_br_on
	sus_other_session
	sus_fail_logins "$f2b_second"
	sus_open_session "$f2b_second"
	sus_br_expect "$sus_ip" f2b_blocked
	if ! (wait_for "the end of the block of $sus_ip" 150 f2b_unblocked "$sus_ip"); then fail "the block of $sus_ip does not end: $(sus_br_log)"; fi
	sus_cleanup "$sus_ip"
	# The failed logins of the day still count, so one login is a suspicion again.
	sus_other_session
	sus_open_session "$f2b_second"
	sus_br_expect "$sus_ip" f2b_blocked
	out=$(as_admin "sudo qhost --output json host undo $sus_br_id --confirm 2>&1") || fail "undo of the reaction failed: $out"
	f2b_unblocked "$sus_ip" || fail "$sus_ip is still blocked after the undo"
	sus_cleanup "$sus_ip"
	sus_br_off
	f2b_jail_remove
	docker rm -f "$f2b_second" >/dev/null || fail 'cannot remove the second client container'
}

# scenario_fail2ban runs the section; see its head.
scenario_fail2ban() {
	f2b_client=$prefix-fail2ban-client
	case $host_os in rocky*) f2b_sshd=sshd f2b_package=fail2ban-server ;; *) f2b_sshd=ssh f2b_package=fail2ban ;; esac
	step 'the root helper is set up the way an update sets it up, and sshd runs'
	out=$(as_admin 'sudo qhost doctor helper-unit.content --confirm 2>&1') || true
	[ "$(docker exec "$host" systemctl is-active qhost-helper.socket)" = active ] || fail "the doctor did not set up the root helper: $out"
	wait_for 'sshd to run' 30 docker exec "$host" systemctl is-active --quiet "$f2b_sshd"
	f2b_known >"$work/fail2ban-packages"
	step 'no tool bans yet: the assessment names bans.none with the recipe fail2ban as its fix'
	printf '%s' "$(f2b_assess)" | jq -e '[.findings[] | select(.id == "bans.none")] | length == 1 and .[0].fix.action == "recipe.install" and .[0].fix.args == ["fail2ban"]' >/dev/null ||
		fail "the assessment lacks bans.none with its fix: $(f2b_assess)"
	f2b_source || fail 'cannot provide the package source of fail2ban'

	step 'a fail2ban installed by hand is foreign: list and show name it so, bans reads it, install refuses it and changes nothing'
	f2b_by_hand >/dev/null || fail 'cannot install fail2ban by hand from the package source'
	f2b_sum=$(f2b_etc_sum)
	[ "$(software_status fail2ban)" = foreign ] || fail "software list shows $(software_status fail2ban) for a fail2ban that qhost did not install, want foreign"
	out=$(as_admin 'qhost --output json software show fail2ban 2>&1') || fail "qhost software show fail2ban failed: $out"
	[ "$(json_value "$(printf '%s' "$out" | tr -d ' \n')" status)" = foreign ] || fail "software show does not name fail2ban foreign: $out"
	out=$(as_admin 'qhost --output json software bans 2>&1') || fail "qhost software bans failed with a foreign fail2ban: $out"
	if out=$(as_admin 'sudo qhost software install fail2ban --confirm 2>&1'); then fail "software install took over a foreign fail2ban: $out"; fi
	printf '%s' "$out" | grep -q 'take it over' || fail "the refused software install does not point to take-over: $out"
	[ "$(f2b_etc_sum)" = "$f2b_sum" ] || fail 'the refused software install changed /etc/fail2ban'
	docker exec "$host" test ! -e /etc/qhost/recipes.json || fail 'the refused software install wrote the state file'

	step 'software take-over leads the fail2ban that is there and changes nothing of it; ending the lead keeps it'
	software_apply take-over fail2ban >/dev/null
	[ "$(software_status fail2ban)" = taken-over ] || fail "software list shows $(software_status fail2ban) after the take-over, want taken-over"
	software_apply remove fail2ban >/dev/null
	[ -n "$(package_version "$f2b_package")" ] || fail 'software remove of a taken-over fail2ban removed its package'
	[ "$(f2b_etc_sum)" = "$f2b_sum" ] || fail 'the take-over or its end changed /etc/fail2ban'
	docker exec "$host" rm -f /etc/qhost/recipes.json
	f2b_purge || fail 'cannot purge the fail2ban installed by hand'

	step 'sudo qhost software install runs fail2ban with the file of qhost: the nftables action and the journal of the system'
	flat=$(software_apply install fail2ban maxretry=3 bantime=5m)
	[ -n "$(json_value "$flat" journal_id)" ] || fail "software install reports no journal entry: $flat"
	[ "$(docker exec "$host" systemctl is-active fail2ban)" = active ] || fail 'fail2ban does not run after software install'
	case $host_os in
	rocky*)
		docker exec "$host" test -e "$epel_repo" || fail 'software install fail2ban did not set EPEL up'
		[ -z "$(package_version fail2ban-firewalld)" ] || fail 'software install fail2ban brought fail2ban-firewalld'
		;;
	esac
	# On the RHEL family the jail bans through the own action of qhost, which has no grep -P.
	case $host_os in rocky*) f2b_action=qhost-nftables ;; *) f2b_action=nftables-multiport ;; esac
	conf=$(docker exec "$host" cat /etc/fail2ban/jail.d/qhost.local) || fail 'software install did not write jail.d/qhost.local'
	for want in '[sshd]' 'enabled = true' "banaction = $f2b_action" 'backend = systemd' 'bantime = 5m' 'bantime.increment = true' 'maxretry = 3' \
		'ignoreip = 127.0.0.1/8 ::1'; do
		printf '%s\n' "$conf" | grep -qxF "$want" || fail "jail.d/qhost.local lacks the line '$want': $conf"
	done
	[ "$(software_status fail2ban)" = installed ] || fail "software list shows $(software_status fail2ban) after software install, want installed"
	wait_for 'the jail sshd' 30 docker exec "$host" fail2ban-client status sshd
	out=$(docker exec "$host" fail2ban-client get sshd actions 2>&1)
	printf '%s\n' "$out" | grep -qx "$f2b_action" || fail "the jail sshd does not ban with $f2b_action: $out"
	[ "$(docker exec "$host" fail2ban-client get sshd maxretry)" = 3 ] || fail 'the jail sshd does not take maxretry from the file of qhost'

	step 'failed SSH logins from another container of the test network get its address banned'
	docker run -d --name "$f2b_client" --label "$label" --network "$net" "$(host_image)" sleep infinity >/dev/null ||
		fail 'cannot start the client container'
	f2b_ip=$(docker inspect -f "{{(index .NetworkSettings.Networks \"$net\").IPAddress}}" "$f2b_client")
	[ -n "$f2b_ip" ] || fail 'the client container has no address in the test network'
	for _ in 1 2 3; do f2b_failed_login; done
	if ! (wait_for "the ban of $f2b_ip" 30 f2b_banned "$f2b_ip"); then
		fail "fail2ban did not ban $f2b_ip: $(docker exec "$host" sh -c 'fail2ban-client status sshd; journalctl _COMM=sshd -n 10 --no-pager -o cat' 2>&1)"
	fi

	step 'qhost software bans lists the ban without sudo, and it stands in the nftables table of fail2ban only'
	flat=$(f2b_bans)
	f2b_lists "$flat" "$f2b_ip" || fail "qhost software bans does not list $f2b_ip in the jail sshd: $flat"
	rules=$(docker exec "$host" nft list ruleset) || fail 'cannot read the nftables rules'
	printf '%s\n' "$rules" | awk '/^table inet f2b-table /,/^}/' | grep -qFw "$f2b_ip" ||
		fail "the nftables table f2b-table does not hold $f2b_ip: $rules"
	if printf '%s\n' "$rules" | awk '/^table inet f2b-table /{ skip = 1 } !skip; /^}/{ skip = 0 }' | grep -qFw "$f2b_ip"; then
		fail "an nftables rule outside the table f2b-table names $f2b_ip: $rules"
	fi
	if docker exec "$host" iptables-save 2>/dev/null | grep -qFw "$f2b_ip"; then fail "an iptables rule names $f2b_ip"; fi

	step 'the assessment drops bans.none and names the number of bans, and the daily security report lists the ban per jail'
	printf '%s' "$(f2b_assess)" | jq -e '([.findings[] | select(.id == "bans.none")] | length == 0) and ([.checks[] | select(.id == "ban-tool")][0] | .state == "ok" and (.note | test("^[1-9][0-9]* address(es)? (is|are) banned now$")))' >/dev/null ||
		fail "the assessment does not name the bans of fail2ban: $(f2b_assess)"
	f2b_report

	step 'sudo qhost software unban fail2ban changes nothing without --confirm, lifts the ban with it, and the undo bans the address again'
	if out=$(as_admin "sudo qhost software unban fail2ban sshd $f2b_ip 2>&1"); then
		fail "software unban without --confirm succeeded: $out"
	else
		rc=$?
		[ "$rc" -eq 2 ] || fail "software unban without --confirm ended with the code $rc, want 2: $out"
	fi
	f2b_banned "$f2b_ip" || fail 'software unban without --confirm lifted the ban'
	flat=$(software_apply unban fail2ban sshd "$f2b_ip")
	unban_id=$(json_value "$flat" journal_id)
	[ -n "$unban_id" ] || fail "software unban reports no journal entry: $flat"
	software_journal_has "$unban_id" fail2ban.unban
	flat=$(f2b_bans)
	if f2b_lists "$flat" "$f2b_ip"; then fail "qhost software bans still lists $f2b_ip after the unban: $flat"; fi
	out=$(as_admin "sudo qhost --output json host undo $unban_id --confirm 2>&1") || fail "undo of software unban failed: $out"
	flat=$(f2b_bans)
	f2b_lists "$flat" "$f2b_ip" || fail "the undo of software unban did not ban $f2b_ip again: $flat"
	software_apply unban fail2ban sshd "$f2b_ip" >/dev/null
	if f2b_banned "$f2b_ip"; then fail "$f2b_ip is still banned after the second unban"; fi

	step 'the interface without sudo lists a ban on Security > Firewall > Blocked addresses and lifts it with u and y through sudo'
	f2b_tui_lift

	step 'an address that comes back after its ban is banned twice as long'
	software_apply configure fail2ban maxretry=3 bantime=20s findtime=30s >/dev/null
	[ "$(docker exec "$host" fail2ban-client get dbpurgeage | tr -dc 0-9)" = 1209600 ] ||
		fail "fail2ban does not remember bans for two weeks: $(docker exec "$host" fail2ban-client get dbpurgeage 2>&1)"
	wait_for 'the jail sshd' 30 docker exec "$host" fail2ban-client status sshd
	for lasts in 20 40; do
		wait_for "the end of the ban of $f2b_ip" 60 f2b_free "$f2b_ip"
		for _ in 1 2 3; do f2b_failed_login; done
		if ! (wait_for "a ban of $f2b_ip for $lasts seconds" 20 f2b_ban_lasts "$f2b_ip" "$lasts"); then
			fail "fail2ban does not ban $f2b_ip for $lasts seconds: $(docker exec "$host" sh -c 'fail2ban-client get sshd banip --with-time; tail -n 20 /var/log/fail2ban.log' 2>&1)"
		fi
	done

	step 'a break-in from another client container is answered with proposals, which the interface runs under one question'
	f2b_measures

	step 'with the automatic reaction on a break-in ends that session alone and blocks its address for a while'
	f2b_reaction

	step 'sudo qhost software remove removes the packages qhost installed'
	software_apply remove fail2ban >/dev/null
	for pkg in "$f2b_package" python3-systemd nftables; do
		grep -qx "$pkg" "$work/fail2ban-packages" || [ -z "$(package_version "$pkg")" ] || fail "$pkg is still installed after software remove"
	done
	docker rm -f "$f2b_client" "$f2b_intruder" >/dev/null || fail 'cannot remove the client containers'
	f2b_purge || fail 'cannot purge what the packages of fail2ban left'
	docker exec "$host" rm -f /etc/qhost/recipes.json
	f2b_source_reset || fail 'cannot reset the package source'
	log "scenario: fail2ban banned $f2b_ip after failed SSH logins; the unban $unban_id and its undo are journaled"
}
