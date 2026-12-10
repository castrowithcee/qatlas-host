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
# The other way round, the first host is the control station: the second host invites, the first redeems the token,
# lists nothing while the purpose area control is off, turns it on and lists the second host as reachable with its
# version, none for the alerts it has no kills for, and the readings it has no question for as not available. Then
# the second host becomes an older host: its qhost is replaced by a build of the sources whose list of questions of
# a control station lacks the alerts question, and the list shows it as reachable with the alerts as not available:
# an older host without the question is no error.
# After the second host removed the station, the list shows it as unreachable with the reason that its key is rejected.
# Needs selfupdate: the host was updated, so the root helper and the account of the control stations exist, and the
# last test release is the one the second host installs. It starts the host service the section left stopped.
# The second host runs only for this section, without the volumes of the first host.
# Sourced by run.sh; defines only functions and constants.

# station_ssh runs ssh on the second host with the permanent key of its instance, or the key file $station_key, to
# the first host, and reads the question from standard input.
station_ssh() {
	docker exec -i "$cp_station" ssh -i "${station_key:-/tmp/e2e-instance-key}" -o BatchMode=yes -o IdentitiesOnly=yes \
		-o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o ConnectTimeout=10 "qhost-control@$host" "$@"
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

# station_make_older replaces the qhost of the second host by a build of the sources that does not know the alerts
# question of a control station, and restarts its host service. The build stays offline like release_make.
station_make_older() {
	dir=$work/olderbuild
	mkdir -p "$dir"
	sed 's/^var stationQuestions = .*/var stationQuestions = []string{StatusCommand, HostUsageCommand}/' "$root/internal/control/station.go" >"$dir/station.go"
	grep -q '^var stationQuestions = \[\]string{StatusCommand, HostUsageCommand}$' "$dir/station.go" || fail 'cannot drop the alerts question from the build of the older host'
	printf '{"Replace":{"%s":"%s"}}' "$root/internal/control/station.go" "$dir/station.go" >"$dir/overlay.json"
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

	step 'the list of the first host shows the second as reachable with its version and not available for the rest'
	wait_for 'the second host to be listed as reachable' 60 hosts_reachable
	v=$(hosts_field version)
	{ [ -n "$v" ] && [ "$v" != null ] && [ "$v" != 'not available' ]; } || fail "the list shows no version of the second host: '$v'"
	[ "$(hosts_field alerts)" = none ] || fail "the list does not show the alerts of the second host as none: '$(hosts_field alerts)'"
	for f in last_backup open_updates; do
		[ "$(hosts_field $f)" = 'not available' ] || fail "the list does not show $f of the second host as not available: '$(hosts_field $f)'"
	done

	step 'the second host runs an older qhost without the alerts question and the list still shows it as reachable'
	station_make_older
	wait_for 'the older second host to be listed as reachable' 60 hosts_reachable
	wait_for 'the alerts of the older second host to be listed as not available' 60 hosts_alerts_unavailable

	step 'the second host removes the first as its station and the list shows the second as unreachable, key rejected'
	docker exec -u "$admin" "$cp_station" sudo qhost control remove "$cs_id" --confirm >"$work/invite.err" 2>&1 ||
		fail "remove failed on the second host: $(cat "$work/invite.err")"
	wait_for 'the second host to be listed as unreachable' 60 hosts_unreachable
	hosts_field reason | grep -q 'does not accept the key' || fail "the list does not give the rejected key as the reason: $(hosts_field reason)"
	as_admin 'sudo qhost area off control' >/dev/null || fail 'cannot turn off the area control on the first host'
	for c in "$cp_station" "$host"; do
		if station_leak "$c"; then fail "the log or the journal of $c holds a token or a key of the second invitation"; fi
	done

	step 'the second host is removed again and the station line goes with sudo qhost control remove'
	docker rm -f -v "$cp_station" >/dev/null || fail 'cannot remove the second host'
	out=$(as_admin "sudo qhost control remove $cp_id --confirm 2>&1") || fail "remove failed: $out"
	rm -f "$work/control-secrets" "$work/invite.err"
	docker exec "$host" systemctl stop qhost
	log "scenario: the station $cp_id paired once by token, asked over SSH, swapped its key, a second and an expired token failed, the sweep cleared the expired line"
}
