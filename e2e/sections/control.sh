#!/bin/sh
# Section control: two simulated hosts couple with a token. The host of the scenario is the host that is led: sudo
# qhost control invite makes a token and a single-use line in the key file of the account of the control stations.
# A second container of the same image, installed with the release installer, is the control station: sudo qhost
# control redeem --stdin trades the token for a pairing, after which the first host lists the station in place of
# the invitation and answers a question the station asks over SSH with its permanent key. The same token a second
# time and a token past its end fail with a clear message and add no pairing. After a restart of the host service
# the expired invitation is gone from the key file, written by the root helper in the sandbox of its unit. Both
# action logs name the id, and neither they nor the journals ever hold the token or a key.
# The station swaps its key with sudo qhost control rekey: the first host reports it swapped, rejects the old key,
# answers with the new one, and both action logs name the id without a key.
# The station reads the alerts of the first host over SSH: the answer holds per entry time, program and service and
# nothing else, and the action log of the first host names the station. No alert is made for it.
# The station also keeps the backup keys of the first host: a target set up there has its key encrypted for the station in
# the same change, keep-keys does it for a target without a copy, the station shows the key that show-key shows, also
# after the swap of its SSH key and after the target is gone, and no log, journal or file of either host holds it. A
# restic that is missing is installed for this part and removed again.
# The other way round, the first host is the control station: the second host invites, the first redeems the token,
# lists nothing while the purpose area control is off, turns it on and lists the second host as reachable with its
# version, none for the alerts it has no kills for, off for the last backup, which is not set up, and the count of its
# open updates. Then the second host becomes an older host: its qhost is replaced by a build of the sources whose list
# of questions of a control station lacks the alerts, backup, updates, backup keys and stacks questions, and the list shows
# it as reachable with these five as not available: an older host without the questions is no error.
# Before that the first host puts the second into a group with sudo qhost control group set: the list shows the group
# and filters by it, the group is renamed and cleared again, and the rename of a group that does not exist fails.
# After the second host removed the station, the list shows it as unreachable with the reason that its key is rejected.
# Needs selfupdate: the host was updated, so the root helper and the account of the control stations exist, and the
# last test release is the one the second host installs. It starts the host service the section left stopped.
# The station then takes the role propose: the first host removes it and invites it again with --role propose, so the
# line moves to the key file of the account qhost-control-propose and the station logs in as that account. A station
# of the role read asked a proposal before and was refused as not-allowed, and the log names it. The station submits a
# proposal that creates a group over SSH, the first host lists it with the origin "control station <id>", a free
# command and host.reboot are refused, and the administrator approves the proposal in the interface with sudo, which
# creates the group. The station lists it as applied, and the action log and the proposal name the id. The group and
# the station go again at the end of that part.
# Then the second host turns on the area control and proposes with qhost control propose restart-service to the first
# host by name; qhost control proposals lists it as open, the first host rejects it with a reason, and the list shows
# it as rejected with that reason. A proposal for the updates is withdrawn with qhost control withdraw, the first host
# shows it as withdrawn and nothing applied it. The area control of the second host goes back to what it was.
# It restarts a service there, as a proposal or at once where permitted; see control-orders.sh.
# It sends a profile for a layer with qhost control propose profile, which without --confirm sends nothing; a station of
# the role read may not. The administrator sees every change without an effect and approves with one change left out: the
# profile is assigned with the station as its origin, the other change stands on the host, the left out one stays a
# difference of qhost profile compare and the station reads the state and both numbers. A shipped profile is approved with
# every change left out, and qhost control proposals counts them all as open. A third one is rejected and changes nothing.
# The station also sees the stacks of the first host and proposes changes to them; see control-stacks.sh. Where the
# first host grants it, it acts on them at once; see control-stack-orders.sh.
# Then a user of the second host without root couples an own control station; see control-own.sh.
# Then the second host couples the first over a stand-in for qrelay and reaches it by that way; see control-relay.sh.
# The second host runs only for this section, without the volumes of the first host.
# Sourced by run.sh; defines only functions and constants.

# station_ssh runs ssh on the second host with the permanent key of its instance, or the key file $station_key, as the
# account $station_user (qhost-control by default) to the first host, and reads the question from standard input.
station_ssh() {
	docker exec -i "$cp_station" ssh -i "${station_key:-/tmp/e2e-instance-key}" -o BatchMode=yes -o IdentitiesOnly=yes \
		-o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o ConnectTimeout=10 "${station_user:-qhost-control}@$host" "$@"
}

# station_runs succeeds when the first host answers the question $1 of the second host with ok.
station_runs() {
	printf '{"v":1,"question":"%s"}\n' "$1" | station_ssh 2>&1 | tr -d ' \n' | grep -q '"ok":true'
}

# station_redeem prints the answer of sudo qhost control redeem on the second host to the token $1, standard error
# included, and keeps its exit status.
station_redeem() {
	printf '%s\n' "$1" | docker exec -i -u "$admin" "$cp_station" sh -c 'sudo qhost control redeem --stdin --output json 2>&1'
}

# station_invite prints the token of a new invitation on the first host; the arguments are those of control invite.
# The token is a secret: only standard output is kept, and nothing here prints it.
station_invite() {
	docker exec -u "$admin" "$host" sudo qhost control invite --confirm --output json --address "$host" "$@" 2>"$work/invite.err" |
		jq -r '.token // empty'
}

# station_propose_line prints the request of a proposal of the action $1 with the argument $2.
station_propose_line() {
	printf '{"v":1,"question":"station.propose","args":{"action":"%s","args":["%s"],"reason":"e2e: harmless change"}}\n' "$1" "$2"
}

# station_profile_line prints the request of a proposal of the profile $2 for the layer $1.
station_profile_line() {
	jq -cn --arg layer "$1" --arg profile "$2" \
		'{v: 1, question: "station.propose-profile", args: {layer: $layer, profile: $profile, reason: "e2e: harmless profile"}}'
}

# station_answer prints the answer of the first host to the request line $1 of the second host, compact.
station_answer() {
	printf '%s\n' "$1" | station_ssh 2>&1 | jq -c . 2>/dev/null
}

# station_lines prints the lines of the key file of the first host.
station_lines() {
	docker exec "$host" cat /var/lib/qhost-control/.ssh/authorized_keys
}

# station_leak succeeds when the action log or the journal of the host service in the container $1 holds a line of
# the file of secrets.
station_leak() {
	docker exec "$1" sh -c 'qhost --output json audit --limit 100; journalctl -u qhost --no-pager -o cat' | grep -qF -f "$work/control-secrets"
}

# station_alert_answer prints the answer of the first host to the question alerts.read of the second host, compact.
station_alert_answer() {
	printf '{"v":1,"question":"alerts.read"}\n' | station_ssh 2>&1 | jq -c . 2>/dev/null
}

# station_reads_alerts succeeds when that answer holds the list of alerts, each entry with the fields time, program
# and service only, and no other field in the answer.
station_reads_alerts() {
	station_alert_answer | jq -e '.ok and (.result | keys == ["oom"]) and (.result.oom | type == "array") and
		all(.result.oom[]; keys == ["program", "service", "time"])' >/dev/null
}

# hosts_field prints the field $1 of the one host in the list of qhost control hosts of the first host, which asks
# the hosts now. The list has one host in this section.
hosts_field() {
	docker exec -u "$admin" "$host" sh -c 'qhost control hosts --refresh --output json' |
		jq -r "[.. | objects | select(has(\"state\"))] | first | .$1"
}

# hosts_reachable succeeds when the first host lists the second as reachable.
hosts_reachable() {
	[ "$(hosts_field state)" = reachable ]
}

# hosts_unreachable succeeds when the first host lists the second as unreachable.
hosts_unreachable() {
	[ "$(hosts_field state)" = unreachable ]
}

# station_make_older replaces the qhost of the second host by a build of the sources that does not know the alerts,
# backup, updates, backup keys and stacks questions of a control station, and restarts its host service. The build stays offline
# like release_make.
station_make_older() {
	dir=$work/olderbuild
	mkdir -p "$dir"
	sed 's/^var stationQuestions = .*/var stationQuestions = []string{StatusCommand, HostUsageCommand}/' "$root/internal/control/station.go" >"$dir/station.go"
	grep -q '^var stationQuestions = \[\]string{StatusCommand, HostUsageCommand}$' "$dir/station.go" || fail 'cannot drop the alerts question from the build of the older host'
	sed 's/^const StationBackupKeysCommand = .*/const StationBackupKeysCommand = "station.none"/' "$root/internal/control/station_backupkeys.go" >"$dir/keys.go"
	grep -q '^const StationBackupKeysCommand = "station.none"$' "$dir/keys.go" || fail 'cannot drop the backup keys question from the build of the older host'
	sed 's/^const StationStacksCommand = .*/const StationStacksCommand = "station.no-stacks"/' "$root/internal/control/station_stacks.go" >"$dir/stacks.go"
	grep -q '^const StationStacksCommand = "station.no-stacks"$' "$dir/stacks.go" || fail 'cannot drop the stacks question from the build of the older host'
	printf '{"Replace":{"%s":"%s","%s":"%s","%s":"%s"}}' "$root/internal/control/station.go" "$dir/station.go" \
		"$root/internal/control/station_backupkeys.go" "$dir/keys.go" "$root/internal/control/station_stacks.go" "$dir/stacks.go" >"$dir/overlay.json"
	(cd "$root" && GOOS=linux GOARCH=$(host_arch) CGO_ENABLED=0 GOPROXY=off GOTOOLCHAIN=local GOFLAGS="${GOFLAGS:+$GOFLAGS }-overlay=$dir/overlay.json" \
		go build -o "$dir/qhost" .) || fail 'cannot build the older host'
	docker cp "$dir/qhost" "$cp_station:/usr/local/bin/qhost.new" && docker exec "$cp_station" sh -c 'chmod 755 /usr/local/bin/qhost.new && mv /usr/local/bin/qhost.new /usr/local/bin/qhost' ||
		fail 'cannot replace qhost on the second host'
	docker exec "$cp_station" systemctl restart qhost || fail 'cannot restart the host service of the second host'
	wait_for 'the host service of the second host to serve again' 30 docker exec "$cp_station" sh -c 'qhost --output json status | grep -q "\"host_service\": *\"running\""'
	rm -rf "$dir"
}

# hosts_alerts_unavailable succeeds when the first host lists the alerts of the second as not available.
hosts_alerts_unavailable() {
	[ "$(hosts_field alerts)" = 'not available' ]
}

# hosts_updates_counted succeeds when the first host lists the open updates of the second as a count or as unsupported;
# the first reading of the package manager may take longer than a question waits.
hosts_updates_counted() {
	hosts_field open_updates | grep -Eq '^([0-9]+ open, [0-9]+ security.*|unsupported)$'
}

scenario_control_pairing() {
	cp_station=$prefix-control-station
	cp_id=e2e-lead cp_late=e2e-late
	step 'the first host serves again and a second host of the same image joins the network with only the installed qhost'
	docker exec "$host" systemctl start qhost || fail 'cannot start the host service'
	wait_for 'the host service of the first host' 30 host_serving
	docker run -d --name "$cp_station" --label "$label" --hostname qhost-e2e-station --network "$net" \
		--privileged --cgroupns=private --tmpfs /run --tmpfs /run/lock $(host_limits) "$(host_image)" >/dev/null ||
		fail 'cannot start the second host'
	wait_for 'the second host to boot' 90 docker exec "$cp_station" sh -c 'systemctl is-system-running | grep -qE "^(running|degraded)$"'
	# The second host needs no engine; the installer and the service do not use it.
	docker exec "$cp_station" systemctl stop docker.socket docker containerd >/dev/null 2>&1 || true
	docker cp "$work/ctx/certs/ca.crt" "$cp_station:$ca_dir/$prefix-ca.crt" && docker exec "$cp_station" $ca_update >/dev/null ||
		fail 'cannot trust the test CA on the second host'
	docker exec -u "$admin" "$cp_station" sh -ec 'curl -fsSL -o /tmp/install.sh https://github.com/castrowithcee/qatlas-host/releases/latest/download/install.sh &&
		sudo sh /tmp/install.sh && rm -f /tmp/install.sh' >/dev/null 2>&1 || fail 'the installer failed on the second host'
	wait_for 'the host service of the second host' 30 docker exec "$cp_station" sh -c 'ls /run/qhost | grep -q sock'
	wait_for 'the host service of the second host to serve' 30 docker exec "$cp_station" sh -c 'qhost --output json status | grep -q "\"host_service\": *\"running\""'
	# dnf counts updates only from a source it has read once, which the fresh host cannot do without the internet.
	case $host_os in rocky*) (host=$cp_station && packages_provide_updates) || fail 'cannot set the local package source up on the second host' ;; esac

	step 'an invitation on the first host adds one single-use line to the key file and no station'
	token=$(station_invite --id "$cp_id") || fail "the invitation failed: $(cat "$work/invite.err")"
	[ -n "$token" ] || fail "the invitation printed no token: $(cat "$work/invite.err")"
	(umask 077 && printf '%s\n' "$token" 'PRIVATE KEY' >"$work/control-secrets")
	station_lines | grep -q "expiry-time=.*control pair $cp_id\" ssh-ed25519 " || fail 'the key file has no invitation line'
	if station_lines | grep -q "control serve $cp_id"; then fail 'the invitation line is a control station'; fi
	if as_admin 'qhost --output json control list' | grep -q "\"id\": *\"$cp_id\""; then fail 'the list shows the invitation as a station'; fi

	step 'the second host redeems the token and gets the pairing with the id and the host key of the first'
	out=$(station_redeem "$token") || fail "redeem failed: $out"
	printf '%s' "$out" | tr -d ' \n' | grep -q "\"id\":\"$cp_id\"" || fail "redeem does not name the id: $out"
	fp=$(json_value "$(printf '%s' "$out" | tr -d ' \n')" host_key_fingerprint)
	docker exec "$host" sh -c 'for k in /etc/ssh/ssh_host_*_key.pub; do ssh-keygen -lf "$k"; done' | grep -qF "$fp" || fail "the fingerprint $fp is no host key of the first host"
	docker exec "$cp_station" sh -c 'cat /var/lib/qhost/control-pairings.json' | tr -d ' \n' | grep -q "\"id\":\"$cp_id\"" ||
		fail 'the second host kept no pairing'

	step 'the first host replaced the invitation by the line of the station, which control list shows with its fingerprint'
	station_lines | grep -q "control serve $cp_id\" ssh-ed25519 " || fail 'the key file has no line of the station'
	if station_lines | grep -q "control pair $cp_id"; then fail 'the invitation line is left after the pairing'; fi
	docker exec "$cp_station" cat /var/lib/qhost/control-key.json | jq -r .private_key |
		docker exec -i "$cp_station" sh -ec 'umask 077; cat >/tmp/e2e-instance-key' || fail 'cannot read the key of the second host'
	station_fp=$(docker exec "$cp_station" ssh-keygen -yf /tmp/e2e-instance-key | docker exec -i "$cp_station" ssh-keygen -lf - | cut -d ' ' -f 2)
	out=$(as_admin 'qhost --output json control list' | tr -d ' \n')
	printf '%s' "$out" | grep -q "\"id\":\"$cp_id\"" || fail "the list lacks the station: $out"
	printf '%s' "$out" | grep -qF "\"fingerprint\":\"$station_fp\"" || fail "the list lacks the fingerprint $station_fp of the second host: $out"
	as_admin 'qhost --output json audit --action control.pair --limit 100' | tr -d ' \n' | grep -q "\"station\":\"$cp_id\"" ||
		fail 'the action log of the first host does not name the pairing'

	step 'the second host asks the first a question over SSH with its permanent key, and the single-use key is no station'
	wait_for 'the first host to answer the second' 20 station_runs status
	station_pub=$(docker exec "$cp_station" ssh-keygen -yf /tmp/e2e-instance-key | cut -d ' ' -f 2)
	printf '%s\n' "$station_pub" >>"$work/control-secrets"

	step 'the second host reads the alerts of the first over SSH with time, program and service only, and the log names it'
	station_reads_alerts || fail "the first host does not answer the alerts to the second as time, program and service: $(station_alert_answer)"
	as_admin 'qhost --output json audit --action alerts.read --limit 100' | tr -d ' \n' | grep -q "\"station\":\"$cp_id\"" ||
		fail 'the action log of the first host does not name the station that read the alerts'

	scenario_control_keys

	step 'the same token a second time fails with a clear message and adds no pairing'
	if out=$(station_redeem "$token"); then fail "a used token was redeemed again: $out"; fi
	printf '%s' "$out" | grep -qE 'used already|taken back' || fail "the second redeem does not say that the token was used: $out"
	[ "$(docker exec "$cp_station" cat /var/lib/qhost/control-pairings.json | jq '.pairings | length')" = 1 ] || fail 'the second host holds more than one pairing'

	step 'a token past its end fails, and the restart of the host service removes its line and logs the sweep'
	late=$(station_invite --id "$cp_late" --expires 2s) || fail "the short invitation failed: $(cat "$work/invite.err")"
	[ -n "$late" ] || fail 'the short invitation printed no token'
	printf '%s\n' "$late" >>"$work/control-secrets"
	station_lines | grep -q "control pair $cp_late\"" || fail 'the key file has no line of the short invitation'
	sleep 3
	if out=$(station_redeem "$late"); then fail "an expired token was redeemed: $out"; fi
	printf '%s' "$out" | grep -qE 'ended|expired' || fail "the redeem of the expired token does not say that it ended: $out"
	[ "$(docker exec "$cp_station" cat /var/lib/qhost/control-pairings.json | jq '.pairings | length')" = 1 ] || fail 'an expired token added a pairing'
	docker exec "$host" systemctl restart qhost || fail 'cannot restart the host service'
	wait_for 'the host service of the first host' 30 host_serving
	wait_for 'the expired invitation to leave the key file' 30 sh -c "! docker exec $host grep -q 'control pair $cp_late' /var/lib/qhost-control/.ssh/authorized_keys"
	wait_for 'the sweep in the action log' 20 sh -c "docker exec -u $admin $host qhost --output json audit --action helper.station-sweep --limit 100 | tr -d ' \n' | grep -q '\"station\":\"$cp_late\"'"
	station_lines | grep -q "control serve $cp_id\"" || fail 'the sweep removed the line of the station'

	step 'the second host logs the redemptions with their results, and no log or journal holds a token or a key'
	log_out=$(docker exec "$cp_station" qhost --output json audit --action control.redeem --limit 100 | tr -d ' \n')
	printf '%s' "$log_out" | grep -q "\"station\":\"$cp_id\".*\"result\":\"success\"\|\"result\":\"success\".*\"station\":\"$cp_id\"" ||
		fail "the action log of the second host lacks the successful redeem: $log_out"
	printf '%s' "$log_out" | grep -q '"result":"failure"' || fail 'the action log of the second host lacks the failed redeems'
	for c in "$cp_station" "$host"; do
		if station_leak "$c"; then fail "the log or the journal of $c holds a token or a key"; fi
	done

	step 'the second host swaps its key: the first host is swapped, rejects the old key and answers with the new one'
	docker exec "$cp_station" cp -p /tmp/e2e-instance-key /tmp/e2e-old-key || fail 'cannot keep the old key of the second host'
	out=$(docker exec -u "$admin" "$cp_station" sh -c 'sudo qhost control rekey --confirm --output json 2>"$0"' "/tmp/e2e-rekey.err") ||
		fail "the key swap failed: $out $(docker exec "$cp_station" cat /tmp/e2e-rekey.err)"
	[ "$(printf '%s' "$out" | jq -r --arg id "$cp_id" '[.. | objects | select(.station? == $id)] | first | .result')" = swapped ] ||
		fail "the key swap does not report the first host as swapped: $out"
	out=$(printf '{"v":1,"question":"status"}\n' | (station_key=/tmp/e2e-old-key; station_ssh) 2>&1) && fail "the first host accepted the old key: $out"
	printf '%s' "$out" | grep -q 'Permission denied' || fail "the first host did not reject the old key: $out"
	docker exec "$cp_station" cat /var/lib/qhost/control-key.json | jq -r .private_key |
		docker exec -i "$cp_station" sh -ec 'umask 077; cat >/tmp/e2e-instance-key' || fail 'cannot read the new key of the second host'
	new_pub=$(docker exec "$cp_station" ssh-keygen -yf /tmp/e2e-instance-key | cut -d ' ' -f 2)
	[ -n "$new_pub" ] && [ "$new_pub" != "$station_pub" ] || fail 'the second host kept its key'
	printf '%s\n' "$new_pub" >>"$work/control-secrets"
	wait_for 'the first host to answer the second with the new key' 20 station_runs status
	station_lines | grep -qF "control serve $cp_id\" ssh-ed25519 $new_pub" || fail 'the line of the station lacks the new key'
	if station_lines | grep -qF "$station_pub"; then fail 'the key file still holds the old key'; fi
	station_fp=$(docker exec "$cp_station" ssh-keygen -yf /tmp/e2e-instance-key | docker exec -i "$cp_station" ssh-keygen -lf - | cut -d ' ' -f 2)
	out=$(as_admin 'qhost --output json control list' | tr -d ' \n')
	printf '%s' "$out" | grep -qF "\"fingerprint\":\"$station_fp\"" || fail "the list lacks the new fingerprint $station_fp: $out"
	as_admin 'qhost --output json audit --action control.rekey --limit 100' | tr -d ' \n' | grep -q "\"station\":\"$cp_id\"" ||
		fail 'the action log of the first host does not name the key swap'
	docker exec "$cp_station" qhost --output json audit --action control.rekey --limit 100 | tr -d ' \n' | grep -q "\"station\":\"$cp_id\"" ||
		fail 'the action log of the second host does not name the key swap'
	for c in "$cp_station" "$host"; do
		if station_leak "$c"; then fail "the log or the journal of $c holds a key after the swap"; fi
	done

	scenario_control_keys_end
	scenario_control_propose
	scenario_control_own
	scenario_control_relay

	step 'with the area control off the first host lists nothing, the second host invites and the first redeems the token'
	cs_id=e2e-hosts
	out=$(docker exec -u "$admin" "$host" sh -c 'qhost control hosts --output json 2>&1') || fail "control hosts failed: $out"
	printf '%s' "$out" | tr -d ' \n' | grep -q '"area_control":"off"' || fail "the list does not say that the area control is off: $out"
	# The installer sets up neither the root helper nor the account of the control stations; the transitions of
	# the release do, and the host service opens the channel of the account at its next start.
	out=$(docker exec -u "$admin" "$cp_station" sh -c 'sudo qhost update migrate 2>&1') || fail "the transitions failed on the second host: $out"
	docker exec "$cp_station" systemctl restart qhost || fail 'cannot restart the host service of the second host'
	wait_for 'the host service of the second host to serve again' 30 docker exec "$cp_station" sh -c 'qhost --output json status | grep -q "\"host_service\": *\"running\""'
	cs_token=$(docker exec -u "$admin" "$cp_station" sudo qhost control invite --confirm --output json --address "$cp_station" --id "$cs_id" \
		2>"$work/invite.err" | jq -r '.token // empty') || fail "the invitation of the second host failed: $(cat "$work/invite.err")"
	[ -n "$cs_token" ] || fail "the invitation of the second host printed no token: $(cat "$work/invite.err")"
	printf '%s\n' "$cs_token" >>"$work/control-secrets"
	out=$(printf '%s\n' "$cs_token" | docker exec -i -u "$admin" "$host" sh -c 'sudo qhost control redeem --stdin --output json 2>&1') ||
		fail "the first host could not redeem the token of the second: $out"
	as_admin 'sudo qhost area on control' >/dev/null || fail 'cannot turn on the area control on the first host'

	step 'the list of the first host shows the second as reachable with its version, alerts, last backup and open updates'
	wait_for 'the second host to be listed as reachable' 60 hosts_reachable
	v=$(hosts_field version)
	{ [ -n "$v" ] && [ "$v" != null ] && [ "$v" != 'not available' ]; } || fail "the list shows no version of the second host: '$v'"
	[ "$(hosts_field alerts)" = none ] || fail "the list does not show the alerts of the second host as none: '$(hosts_field alerts)'"
	[ "$(hosts_field last_backup)" = off ] || fail "the list does not show the last backup of the second host as off: '$(hosts_field last_backup)'"
	wait_for 'the open updates of the second host to be listed' 120 hosts_updates_counted
	[ "$(hosts_field stacks)" = '0, 0 failing' ] || fail "the list does not show the second host without stacks: '$(hosts_field stacks)'"
	[ "$(hosts_field backup_keys)" = 'no target' ] || fail "the list does not say that the second host has no backup target: '$(hosts_field backup_keys)'"

	step 'the first host puts the second into a group, the list shows and filters by it, and the group is renamed'
	n=$(hosts_field name)
	as_admin "sudo qhost control group set Family --host '$n'" >/dev/null 2>"$work/invite.err" || fail "cannot set the group: $(cat "$work/invite.err")"
	[ "$(hosts_field group)" = Family ] || fail "the list does not show the group Family: '$(hosts_field group)'"
	[ "$(as_admin 'qhost control hosts --group Family --output json' | jq 'length')" = 1 ] || fail 'the filter by the group Family does not show the host'
	[ "$(as_admin 'qhost control hosts --group "" --output json' | jq 'length')" = 0 ] || fail 'the filter for hosts without a group shows the host'
	as_admin 'sudo qhost control group rename Family Friends' >/dev/null 2>"$work/invite.err" || fail "cannot rename the group: $(cat "$work/invite.err")"
	[ "$(hosts_field group)" = Friends ] || fail "the list does not show the renamed group: '$(hosts_field group)'"
	as_admin 'sudo qhost control group rename Family Other' >/dev/null 2>&1 && fail 'a group that does not exist was renamed'
	as_admin "sudo qhost control group clear --host '$n'" >/dev/null 2>"$work/invite.err" || fail "cannot clear the group: $(cat "$work/invite.err")"
	[ -z "$(hosts_field group)" ] || [ "$(hosts_field group)" = null ] || fail "the group is still shown: '$(hosts_field group)'"

	step 'the second host runs an older qhost without the alerts, backup, updates, backup keys and stacks questions and the list still shows it as reachable'
	station_make_older
	wait_for 'the older second host to be listed as reachable' 60 hosts_reachable
	wait_for 'the alerts of the older second host to be listed as not available' 60 hosts_alerts_unavailable
	for f in last_backup open_updates backup_keys stacks; do
		[ "$(hosts_field $f)" = 'not available' ] || fail "the list does not show $f of the older second host as not available: '$(hosts_field $f)'"
	done

	step 'the second host removes the first as its station and the list shows the second as unreachable, key rejected'
	docker exec -u "$admin" "$cp_station" sudo qhost control remove "$cs_id" --confirm >"$work/invite.err" 2>&1 ||
		fail "remove failed on the second host: $(cat "$work/invite.err")"
	wait_for 'the second host to be listed as unreachable' 60 hosts_unreachable
	hosts_field reason | grep -q 'does not accept the key' || fail "the list does not give the rejected key as the reason: $(hosts_field reason)"
	as_admin 'sudo qhost area off control' >/dev/null || fail 'cannot turn off the area control on the first host'
	for c in "$cp_station" "$host"; do
		if station_leak "$c"; then fail "the log or the journal of $c holds a token or a key of the second invitation"; fi
	done

	step 'the second host is removed again'
	docker rm -f -v "$cp_station" >/dev/null || fail 'cannot remove the second host'
	rm -f "$work/control-secrets" "$work/invite.err"
	docker exec "$host" systemctl stop qhost
	log "scenario: the station $cp_id paired once by token, asked over SSH, swapped its key, a second and an expired token failed, the sweep cleared the expired line"
}

# station_listed prints the field $2 of the proposal $1 in the list of qhost control proposals of the second host, for the
# first host it is coupled to (cp_name).
station_listed() {
	docker exec -u "$admin" "$cp_station" sh -c "qhost control proposals --host '$cp_name' --output json" |
		jq -r --arg id "$1" "[.. | objects | select(.id? == \$id)] | first | .$2 // empty"
}

# scenario_control_propose is the part of scenario_control_pairing in which the second host proposes as a station of
# the role propose; see the head of the file. It leaves no station on the first host and no group.
scenario_control_propose() {
	cp_prop=e2e-prop cp_group=e2e-station-group
	docker exec "$host" sh -c "getent group $cp_group >/dev/null && groupdel $cp_group; true"
	step 'a station of the role read is refused a proposal as not-allowed, and the log names it'
	out=$(station_answer "$(station_propose_line group.create "$cp_group")")
	printf '%s' "$out" | jq -e '.ok == false and .error.code == "not-allowed"' >/dev/null || fail "the station of the role read was not refused: $out"
	as_admin 'qhost --output json audit --action control.refuse --limit 100' | tr -d ' \n' | grep -q "\"station\":\"$cp_id\"" ||
		fail 'the action log does not name the station that was refused'
	out=$(station_answer "$(station_profile_line role 'format: 1')")
	printf '%s' "$out" | jq -e '.ok == false and .error.code == "not-allowed"' >/dev/null || fail "the station of the role read proposed a profile: $out"

	scenario_control_stacks_read

	step 'the first host invites the second with the role propose, in the key file of its own account'
	out=$(as_admin "sudo qhost control remove $cp_id --confirm 2>&1") || fail "remove failed: $out"
	token=$(station_invite --id "$cp_prop" --role propose) || fail "the invitation failed: $(cat "$work/invite.err")"
	[ -n "$token" ] || fail "the invitation printed no token: $(cat "$work/invite.err")"
	printf '%s\n' "$token" >>"$work/control-secrets"
	propose_keys=/var/lib/qhost-control-propose/.ssh/authorized_keys
	docker exec "$host" cat "$propose_keys" | grep -q "control pair $cp_prop\" ssh-ed25519 " || fail 'the key file of the role propose has no invitation line'
	out=$(station_redeem "$token") || fail "redeem failed: $out"
	printf '%s' "$out" | grep -q '"role": *"propose"' || fail "redeem does not name the role propose: $out"
	docker exec "$host" cat "$propose_keys" | grep -q "control serve $cp_prop\" ssh-ed25519 " || fail 'the key file of the role propose has no line of the station'
	if station_lines | grep -q "$cp_prop"; then fail 'the key file of the role read holds the station of the role propose'; fi
	as_admin 'qhost --output json control list' | jq -e --arg id "$cp_prop" '.[] | select(.id == $id) | .role == "propose"' >/dev/null ||
		fail "the list does not show the station with the role propose: $(as_admin 'qhost --output json control list')"
	station_user=qhost-control-propose
	wait_for 'the first host to answer the station of the role propose' 20 station_runs status

	step 'the station submits a proposal over SSH, and the proposal and the log name its id'
	out=$(station_answer "$(station_propose_line group.create "$cp_group")")
	cp_pid=$(printf '%s' "$out" | jq -r 'select(.ok) | .result.id // empty')
	[ -n "$cp_pid" ] && [ "$(printf '%s' "$out" | jq -r .result.state)" = open ] || fail "the station could not submit a proposal: $out"
	if docker exec "$host" getent group "$cp_group" >/dev/null; then fail 'the proposal created the group before the approval'; fi
	out=$(as_admin "qhost proposal show $cp_pid 2>&1") || fail "proposal show failed: $out"
	printf '%s' "$out" | grep -qF "control station $cp_prop" || fail "the proposal does not name the station: $out"
	as_admin 'qhost --output json audit --action proposal.submit --limit 100' | tr -d ' \n' | grep -q "\"station\":\"$cp_prop\"" ||
		fail 'the action log does not name the station that proposed'

	cp_count=$(as_admin 'qhost --output json proposal list' | jq length)
	step 'host.reboot and a question that is no proposal are refused, and nothing is stored'
	out=$(station_answer "$(station_propose_line host.reboot now)")
	printf '%s' "$out" | jq -e '.ok == false' >/dev/null || fail "host.reboot was not refused: $out"
	out=$(station_answer '{"v":1,"question":"proposal.submit","args":{"action":"group.create","args":["x"]}}')
	printf '%s' "$out" | jq -e '.ok == false' >/dev/null || fail "a free question was answered: $out"
	[ "$(as_admin 'qhost --output json proposal list' | jq length)" = "$cp_count" ] ||
		fail "a refused question stored a proposal: $(as_admin 'qhost --output json proposal list')"

	step 'the administrator approves the proposal in the interface with sudo, and the group exists'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'sudo qhost; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area host/proposals
	tui_wait "$cp_pid" 15
	tui_send Enter
	tui_wait "Proposal $cp_pid from" 10
	tui_has "$cp_prop" || fail "the view does not name the station: $(tui_screen)"
	tui_send y
	tui_wait "Apply proposal $cp_pid to the host" 10
	tui_send y
	tui_wait "Done: Apply proposal $cp_pid" 60
	tui_send Enter
	tui_tmux kill-server >/dev/null 2>&1 || true
	docker exec "$host" getent group "$cp_group" >/dev/null || fail "the group $cp_group does not exist after the approval"
	[ "$(prop_state "$cp_pid")" = applied ] || fail "the proposal $cp_pid is $(prop_state "$cp_pid"), want applied"

	step 'the station lists the proposal as applied, without a path, a user ID or a message of the host'
	out=$(station_answer '{"v":1,"question":"station.proposals"}')
	printf '%s' "$out" | jq -e --arg id "$cp_pid" '.ok and ([.result.proposals[] | select(.id == $id)] | length == 1) and
		(.result.proposals[] | select(.id == $id) | .state == "applied" and (keys - ["id","state","action","args","reason","submitted","expires","decided"] | length == 0))' >/dev/null ||
		fail "the station does not see the proposal as applied: $out"

	step 'the second host turns on the area control and proposes the restart of a service to the first host by name'
	cp_area_was=$(docker exec -u "$admin" "$cp_station" sh -c 'qhost control hosts --output json' | jq -r '.area_control? // "on"')
	docker exec -u "$admin" "$cp_station" sudo qhost area on control >/dev/null || fail 'cannot turn on the area control on the second host'
	cp_name=$(docker exec -u "$admin" "$cp_station" sh -c 'qhost control hosts --output json' | jq -r '[.. | objects | select(has("name"))] | first | .name')
	{ [ -n "$cp_name" ] && [ "$cp_name" != null ]; } || fail 'the second host lists no coupled host'
	# The unit is invented: the first host rejects the proposal, so nothing restarts there.
	out=$(docker exec -u "$admin" "$cp_station" sh -c "qhost control propose restart-service e2e-harmless.service --host '$cp_name' --reason 'e2e: harmless change' --output json" 2>"$work/invite.err") ||
		fail "the second host could not propose the restart: $out $(cat "$work/invite.err")"
	cp_rid=$(printf '%s' "$out" | jq -r '[.. | objects | select(has("id"))] | first | .id // empty')
	[ -n "$cp_rid" ] && [ "$(printf '%s' "$out" | jq -r '[.. | objects | select(has("state"))] | first | .state')" = open ] ||
		fail "the proposal of the restart is not open: $out"
	[ "$(station_listed "$cp_rid" state)" = open ] || fail "the list of the second host does not show $cp_rid as open"

	step 'the first host rejects it with a reason and the list of the second host shows the state and the reason'
	docker exec -t -u "$admin" "$host" sudo qhost proposal reject "$cp_rid" --reason 'e2e: not now' >"$work/invite.err" 2>&1 ||
		fail "the first host could not reject $cp_rid: $(cat "$work/invite.err")"
	[ "$(station_listed "$cp_rid" state)" = rejected ] || fail "the list of the second host does not show $cp_rid as rejected"
	[ "$(station_listed "$cp_rid" message)" = 'e2e: not now' ] || fail 'the list of the second host does not show the reason of the administrator'

	step 'a second proposal, for the updates, is withdrawn by the second host and is never applied'
	out=$(docker exec -u "$admin" "$cp_station" sh -c "qhost control propose updates --host '$cp_name' --output json" 2>"$work/invite.err") ||
		fail "the second host could not propose the updates: $out $(cat "$work/invite.err")"
	cp_wid=$(printf '%s' "$out" | jq -r '[.. | objects | select(has("id"))] | first | .id // empty')
	[ -n "$cp_wid" ] || fail "the proposal of the updates has no id: $out"
	docker exec -u "$admin" "$cp_station" sh -c "qhost control withdraw '$cp_wid' --host '$cp_name' --output json" >"$work/invite.err" 2>&1 ||
		fail "the second host could not withdraw $cp_wid: $(cat "$work/invite.err")"
	[ "$(station_listed "$cp_wid" state)" = withdrawn ] || fail "the list of the second host does not show $cp_wid as withdrawn"
	[ "$(prop_state "$cp_wid")" = withdrawn ] || fail "the proposal $cp_wid is $(prop_state "$cp_wid") on the first host, want withdrawn"
	scenario_control_profile
	scenario_control_own_server
	scenario_control_orders
	scenario_control_stacks
	scenario_control_stack_orders
	if [ "$cp_area_was" = off ]; then
		docker exec -u "$admin" "$cp_station" sudo qhost area off control >/dev/null || fail 'cannot turn the area control off on the second host'
	fi

	step 'the group and the station are removed again'
	docker exec "$host" groupdel "$cp_group" || fail "cannot remove the group $cp_group"
	control_open_session
	out=$(as_admin "sudo qhost control remove $cp_prop --confirm 2>&1") || fail "remove failed: $out"
	control_session_ended
	station_user=
	as_admin 'sudo qhost --output json control permission list' | jq -e --arg id "$cp_prop" 'all(.[]; .id != $id)' >/dev/null ||
		fail 'the removed station still holds a permission'
	if docker exec "$host" grep -q "$cp_prop" "$propose_keys"; then fail 'the key file of the role propose still holds the station'; fi
	for c in "$cp_station" "$host"; do
		if station_leak "$c"; then fail "the log or the journal of $c holds a token or a key of the station that proposes"; fi
	done
	log "scenario: the station $cp_prop of the role propose proposed $cp_group as $cp_pid, the interface applied it, host.reboot and the role read were refused"
}

# profile_journal prints the number of changes in the journal of the first host.
profile_journal() {
	as_admin 'sudo qhost --output json host journal 2>/dev/null' | jq '[.. | objects | select(has("action"))] | length'
}

# profile_propose runs qhost control propose profile on the second host for the layer $1 with the options $2; $3 is its
# standard input.
profile_propose() {
	printf '%s' "${3:-}" | docker exec -i -u "$admin" "$cp_station" sh -c \
		"qhost control propose profile $1 --host '$cp_name' --reason 'e2e: harmless profile' --output json $2" 2>"$work/invite.err"
}

# profile_submit sends a profile for the layer $1 from the place $2, an option of that command, with the standard input $3,
# and sets $cp_fid to the id of the open proposal.
profile_submit() {
	out=$(profile_propose "$1" "$2 --confirm" "${3:-}") || fail "the station could not propose a profile: $out $(cat "$work/invite.err")"
	cp_fid=$(printf '%s' "$out" | jq -r '.hosts[] | select(.state == "submitted") | .id // empty')
	[ -n "$cp_fid" ] || fail "no host has the proposal of the profile: $out"
	[ "$(station_listed "$cp_fid" state)" = open ] || fail "the list of the second host does not show the profile $cp_fid as open"
}

# profile_preview reads what the approval of $cp_fid would do and sets $out to it.
profile_preview() {
	# The command needs a terminal, at which it would ask without --plan, and the preview is the only JSON on its standard output.
	rc=0
	timeout 120 docker exec -t -u "$admin" "$host" sh -c \
		"sudo qhost host apply --proposal $cp_fid --plan --output json >$cp_seen.json 2>$cp_seen.err" || rc=$?
	out=$(docker exec "$host" cat "$cp_seen.json")
	[ "$rc" -eq 2 ] || fail "the preview ended with the code $rc, want 2: $out $(docker exec "$host" cat "$cp_seen.err")"
	out=$(printf '%s' "$out" | jq -c 'select(.effect? != null)')
}

# profile_seen succeeds when the station reads the proposal $1 as the jq filter $2 says.
profile_seen() {
	out=$(station_answer '{"v":1,"question":"station.proposals"}')
	printf '%s' "$out" | jq -e --arg id "$1" ".ok and .result.profile_format >= 1 and (.result.proposals[] | select(.id == \$id) | $2)" >/dev/null
}

# scenario_control_profile is the part of scenario_control_propose about a proposed profile; see the head of the file.
# Both building blocks of the profile are cheap on every host: the area deploy, switched off for this part, and the
# recipe tmux, which the image has without qhost. It puts the profile folder, the areas and the recipes back.
scenario_control_profile() {
	cp_text=$(printf 'format: 1\nareas:\n  - deploy\nrecipes:\n  - tmux')
	cp_seen=/tmp/e2e-profile-preview
	pf_prepare
	pf_keep_state
	as_admin 'sudo qhost area off deploy' >/dev/null || fail 'cannot turn the area deploy off'
	cp_before=$(profile_journal)

	step 'without --confirm the second host shows that the first takes the profile and sends nothing'
	cp_count=$(as_admin 'qhost --output json proposal list' | jq length)
	rc=0
	out=$(profile_propose role '--file -' "$cp_text") || rc=$?
	[ "$rc" -eq 2 ] || fail "the look at the profile ended with the code $rc, want 2: $out $(cat "$work/invite.err")"
	printf '%s' "$out" | jq -e --arg text "$cp_text" 'select(.hosts?) | .profile == $text and [.hosts[].state] == ["ready"]' >/dev/null ||
		fail "the second host does not show the profile and the state of the first: $out"
	[ "$(as_admin 'qhost --output json proposal list' | jq length)" = "$cp_count" ] || fail 'the look at the profile stored a proposal'

	step 'the station proposes a profile for the role, and the administrator sees every change, which changes nothing'
	profile_submit role '--file -' "$cp_text"
	profile_preview
	printf '%s' "$out" | jq -e --arg id "$cp_prop" --arg text "$cp_text" '.station == $id and .layer == "role" and .profile == $text and
		([.changes[] | .action] | sort == ["area.on", "recipe.take-over"]) and all(.changes[]; .sentence != "" and has("commands"))' >/dev/null ||
		fail "the preview does not show the profile and its two changes: $out"
	cp_effect=$(printf '%s' "$out" | jq -r .effect)
	cp_left=$(printf '%s' "$out" | jq -r '.changes[] | select(.action == "recipe.take-over") | .number')
	docker exec "$host" test ! -e "$pf_dir" || fail 'the preview assigned the profile'
	docker exec "$host" grep -q '"deploy": *false' /etc/qhost/areas.json || fail 'the preview switched the area deploy on'
	[ "$(profile_journal)" = "$cp_before" ] || fail 'the preview wrote into the journal'

	step 'the approval without the take-over assigns the profile with its origin and switches the area on'
	out=$(timeout 180 docker exec -t -u "$admin" "$host" sudo qhost host apply --proposal "$cp_fid" --expect-effect "$cp_effect" \
		--without "$cp_left" --confirm 2>&1) || fail "the approval failed: $out"
	[ "$(docker exec "$host" cat "$pf_dir/role.yaml")" = "$cp_text" ] || fail 'the role does not hold the proposed profile'
	docker exec "$host" cat "$pf_dir/role.origin.json" | jq -e --arg id "$cp_prop" '.station == $id' >/dev/null ||
		fail 'the origin of the profile does not name the station'
	docker exec "$host" grep -q '"deploy": *true' /etc/qhost/areas.json || fail 'the approval did not switch the area deploy on'
	[ "$(pf_status areas)" = fits ] || fail "areas are '$(pf_status areas)' after the approval, want fits"
	[ "$(pf_status recipes)" = differs ] || fail "recipes are '$(pf_status recipes)' after the approval without the take-over, want differs"
	profile_seen "$cp_fid" '.state == "applied" and .profile == {"layer": "role", "result": {"aligned": 1, "open": 1}}' ||
		fail "the station does not read the state and the numbers: $out"

	step 'a shipped profile is approved with every change left out, and the second host counts them all as open'
	profile_submit base '--shipped secure-base'
	profile_preview
	printf '%s' "$out" | jq -e '.layer == "base" and (.profile | startswith("format: 1")) and (.changes | length) > 0' >/dev/null ||
		fail "the preview does not show the shipped profile and its changes: $out"
	cp_effect=$(printf '%s' "$out" | jq -r .effect)
	cp_left=$(printf '%s' "$out" | jq -r '[.changes[].number] | join(",")')
	cp_open=$(printf '%s' "$out" | jq '(.changes | length) + (.open | length)')
	out=$(timeout 180 docker exec -t -u "$admin" "$host" sudo qhost host apply --proposal "$cp_fid" --expect-effect "$cp_effect" \
		--without "$cp_left" --confirm 2>&1) || fail "the approval of the shipped profile failed: $out"
	docker exec "$host" test -e "$pf_dir/base.yaml" || fail 'the approval did not assign the shipped profile'
	[ "$(station_listed "$cp_fid" outcome) $(station_listed "$cp_fid" open_differences)" = "partly-aligned $cp_open" ] ||
		fail "the list of the second host does not show $cp_open open differences: $(station_listed "$cp_fid" outcome) $(station_listed "$cp_fid" open_differences)"

	step 'another profile is rejected and changes nothing'
	cp_before=$(profile_journal)
	cp_files="find $pf_dir $pf_files -type f -exec sha256sum {} + 2>/dev/null | sort"
	cp_sums=$(docker exec "$host" sh -c "$cp_files")
	profile_submit base '--file -' "$(printf 'format: 1\nupdates:\n  automatic: true')"
	out=$(timeout 60 docker exec -t -u "$admin" "$host" sudo qhost proposal reject "$cp_fid" --reason 'e2e: not this profile' 2>&1) ||
		fail "the first host could not reject $cp_fid: $out"
	[ "$(docker exec "$host" sh -c "$cp_files")" = "$cp_sums" ] || fail 'the rejected profile changed a file'
	[ "$(profile_journal)" = "$cp_before" ] || fail 'the rejected profile wrote into the journal'
	profile_seen "$cp_fid" '.state == "rejected" and .profile == {"layer": "base"}' || fail "the station does not read the rejection: $out"

	docker exec "$host" rm -f "$cp_seen.json" "$cp_seen.err"
	pf_restore
	log "scenario: the station $cp_prop sent three profiles, the administrator applied one of two changes, a shipped one without a change and rejected the third"
}

# keys_cell prints what the second host keeps of the backup keys of the first, which it asks now.
keys_cell() {
	docker exec -u "$admin" "$cp_station" sh -c 'qhost control hosts --refresh --output json' |
		jq -r '[.. | objects | select(has("backup_keys"))] | first | .backup_keys'
}

# keys_open succeeds when the second host lists the key of $ck_target as open, keys_kept when it keeps it. The first host
# may have further targets of earlier sections.
keys_open() {
	keys_cell | grep -Eq "open \\(([a-z0-9-]+, )*$ck_target[,)]"
}
keys_kept() {
	ck_cell=$(keys_cell)
	case $ck_cell in *"$ck_target"*) return 1 ;; [1-9]*' kept'*) return 0 ;; esac
	return 1
}

# keys_shown prints the key of $ck_target that the second host shows root.
keys_shown() {
	docker exec -u "$admin" "$cp_station" sh -c 'sudo qhost control backup-keys --output json' |
		jq -r --arg t "$ck_target" '[.. | objects | select(.target? == $t)] | first | .key // empty'
}

# keys_absent fails when the key of $ck_target stands in plain text in a file or the system journal of either host.
keys_absent() {
	for c in "$cp_station" "$host"; do
		if printf '%s\n' "$ck_key" | docker exec -i "$c" sh -c 'grep -rqF -f - /etc/qhost /etc/credstore.encrypted /var/log /var/lib/qhost /var/lib/qhost-host 2>/dev/null'; then
			fail "a file of $c holds the backup key in plain text"
		fi
		if docker exec "$c" sh -c 'journalctl --no-pager -q 2>/dev/null' | grep -qF -- "$ck_key"; then fail "the system journal of $c holds the backup key"; fi
	done
}

# scenario_control_keys is the part of scenario_control_pairing about the backup keys; see the head of the file. It
# leaves the target and the area control of the second host for scenario_control_keys_end.
scenario_control_keys() {
	ck_target=e2e-keep ck_repo=/srv/e2e-keep-keys ck_file=/etc/qhost/backup-keys.json
	ck_restic='' ck_list='' ck_creds=''
	docker exec "$host" sh -c 'command -v restic' >/dev/null || ck_restic=1
	docker exec "$host" test -e /etc/qhost/backup.json || ck_list=1
	docker exec "$host" test -e /etc/credstore.encrypted || ck_creds=1
	if [ -n "$ck_restic" ]; then
		# On Rocky the package of the copy of EPEL, without the source, whose key is not imported.
		case $host_os in
		rocky*) ck_install='rpm -i --nosignature /srv/e2e-epel/pub/epel/*/Everything/*/restic-*.rpm' ;;
		*) ck_install='dpkg -i /srv/e2e-apt/pool/updates/restic_*.deb' ;;
		esac
		docker exec "$host" sh -c "$ck_install" >/dev/null || fail 'cannot install restic on the first host'
	fi

	step 'a backup target set up on the first host has its key encrypted for the station, which the sentence names'
	station_lines | grep -q "control serve $cp_id\" ssh-ed25519 .* escrow=age1" || fail 'the line of the station does not say that it keeps the backup keys'
	ck_tail=$(od -An -N4 -tx1 /dev/urandom | tr -d ' \n')
	ck_key=e2e-$(od -An -N12 -tx1 /dev/urandom | tr -d ' \n')-$ck_tail
	printf '%s\n' "$ck_key" >>"$work/control-secrets"
	out=$(printf '{"key":"%s","confirm":"%s"}' "$ck_key" "$ck_tail" |
		docker exec -i -u "$admin" "$host" sudo qhost --output json host apply backup.add-target "$ck_target" local "path=$ck_repo" --confirm 2>"$work/invite.err") ||
		fail "the target could not be set up: $out $(cat "$work/invite.err")"
	printf '%s' "$out" | jq -e --arg id "$cp_id" '.warning == "" and (.sentence | contains($id))' >/dev/null || fail "the sentence does not name the station: $out"
	docker exec "$host" cat "$ck_file" | jq -e --arg t "$ck_target" '.format == 1 and (.targets[$t] | length == 1)' >/dev/null ||
		fail "$ck_file does not hold the key of $ck_target for the station"
	[ "$(docker exec "$host" stat -c '%U:%G %a' "$ck_file")" = 'root:qhost 640' ] || fail "$ck_file is $(docker exec "$host" stat -c '%U:%G %a' "$ck_file")"

	step 'a target without a copy is listed as open on the station, and keep-keys on the first host lets the station keep it'
	docker exec "$host" rm -f "$ck_file" || fail "cannot remove $ck_file"
	ck_area_was=$(docker exec -u "$admin" "$cp_station" sh -c 'qhost control hosts --output json' | jq -r '.area_control? // "on"' 2>/dev/null || echo on)
	docker exec -u "$admin" "$cp_station" sudo qhost area on control >/dev/null || fail 'cannot turn on the area control on the second host'
	wait_for 'the key to be listed as open' 60 keys_open
	out=$(as_admin 'sudo qhost --output json backup target keep-keys --confirm 2>&1') || fail "keep-keys failed: $out"
	wait_for 'the second host to keep the key' 60 keys_kept

	step 'with sudo the station shows the key that show-key shows on the first host, and no file or log of either holds it'
	out=$(as_admin "sudo qhost --output json backup target show-key $ck_target --confirm 2>/dev/null" | jq -r .key)
	[ "$out" = "$ck_key" ] || fail 'show-key does not show the key of the setup'
	[ "$(keys_shown)" = "$out" ] || fail 'the station does not show the key of the first host'
	if out=$(docker exec -u "$admin" "$cp_station" sh -c 'qhost control backup-keys --output json 2>&1'); then fail "the station shows its kept keys without sudo: $out"; fi
	as_admin 'qhost --output json audit --action backup.keys-read --limit 100' | tr -d ' \n' | grep -q "\"station\":\"$cp_id\"" ||
		fail 'the action log of the first host does not name the station that read the backup keys'
	docker exec "$cp_station" qhost --output json audit --action control.backup-keys --limit 100 | tr -d ' \n' | grep -q '"action":"control.backup-keys"' ||
		fail 'the action log of the second host does not name the display of the kept keys'
	keys_absent
}

# scenario_control_keys_end runs after the swap of the SSH key of the second host and puts both hosts back.
scenario_control_keys_end() {
	step 'after the swap of its SSH key the station still reads and keeps the backup key, and also once the target is gone'
	wait_for 'the second host to keep the key after the swap' 60 keys_kept
	[ "$(keys_shown)" = "$ck_key" ] || fail 'after the swap the station does not show the key'
	out=$(as_admin "sudo qhost --output json backup target remove $ck_target --confirm 2>&1") || fail "the target could not be removed: $out"
	docker exec "$host" cat "$ck_file" | jq -e --arg t "$ck_target" '.targets | has($t) | not' >/dev/null || fail "$ck_file still holds the key of the removed target"
	keys_cell >/dev/null
	[ "$(keys_shown)" = "$ck_key" ] || fail 'the station dropped the key of a target that is gone'
	keys_absent
	if [ "$ck_area_was" = off ]; then
		docker exec -u "$admin" "$cp_station" sudo qhost area off control >/dev/null || fail 'cannot turn the area control off on the second host'
	fi
	docker exec "$host" rm -rf "$ck_repo" "$ck_file" || fail 'cannot remove the repository of the target'
	if [ -n "$ck_list" ]; then docker exec "$host" rm -f /etc/qhost/backup.json; fi
	if [ -n "$ck_creds" ]; then docker exec "$host" rmdir /etc/credstore.encrypted || fail 'the folder of the credentials is not empty'; fi
	if [ -n "$ck_restic" ]; then
		case $host_os in rocky*) ck_remove='rpm -e restic' ;; *) ck_remove='dpkg -P restic' ;; esac
		docker exec "$host" sh -c "$ck_remove" >/dev/null || fail 'cannot remove restic from the first host'
	fi
	log "scenario: the station $cp_id kept the key of $ck_target, showed it after the swap of its SSH key and after the target was gone"
}
