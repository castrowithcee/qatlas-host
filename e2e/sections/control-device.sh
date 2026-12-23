#!/bin/sh
# Section control-device: a control station that is coupled already brings a new device to its hosts. Three hosts are led:
# the host of the scenario and a second host with the role propose, and a third one with the role read. The third host also
# holds the two devices: device one is the control station of its host service, coupled with a token for each host, and
# device two is the own control station of a user there without root, whose keys lie in a vault. Device two makes its text
# with qhost control device request. A look with device propose sends nothing. With --confirm it proposes the device to
# the two hosts of the role propose and names a token as the way for the third. The texts hold public keys, addresses and
# states only. After the import device two waits on both hosts, and no key file holds it. The administrator of the first
# host compares the fingerprint and applies the proposal, the one of the second rejects it: device two then reaches the
# first host with its own key and not the second. A second run of propose and import sends nothing again and shows the
# rejection. A token of its own brings device two to the third host. Removing device one from the first host shuts out
# device one only.
# That a host of an earlier release takes no device is covered by the tests of internal/ownstation.
# Needs install: the host service, the account of the control stations and the release; the helpers of the sections
# control and control-own.
# Leaves the host as before: no station, open proposal, user or container of the section.
# Sourced by run.sh; defines only functions and constants.

cd_one=e2e-one
cd_two=e2e-two

# cd_admin runs the shell line $2 as the administrator of the host $1.
cd_admin() {
	docker exec -i -u "$admin" "$1" sh -ec "$2"
}

cd_serving() {
	docker exec "$1" sh -c 'qhost --output json status | grep -q "\"host_service\": *\"running\""'
}

# cd_host_start starts a host of the image under the container name $1 with the installed qhost and the account of the
# control stations.
cd_host_start() {
	docker run -d --name "$1" --label "$label" --hostname "${1##"$prefix"-}" --network "$net" \
		--privileged --cgroupns=private --tmpfs /run --tmpfs /run/lock $(host_limits) "$(host_image)" >/dev/null ||
		fail "cannot start the host $1"
	wait_for "the host $1 to boot" 90 docker exec "$1" sh -c 'systemctl is-system-running | grep -qE "^(running|degraded)$"'
	docker exec "$1" systemctl stop docker.socket docker containerd >/dev/null 2>&1 || true
	# The hosts may start from one image, and a station tells its hosts apart by their SSH host keys.
	docker exec "$1" sh -ec "rm -f /etc/ssh/ssh_host_* && ssh-keygen -A >/dev/null && systemctl restart $(ssh_unit)" ||
		fail "cannot renew the host keys of $1"
	docker cp "$work/ctx/certs/ca.crt" "$1:$ca_dir/$prefix-ca.crt" && docker exec "$1" $ca_update >/dev/null ||
		fail "cannot trust the test CA on $1"
	cd_admin "$1" 'curl -fsSL -o /tmp/install.sh https://github.com/castrowithcee/qatlas-host/releases/latest/download/install.sh
		sudo sh /tmp/install.sh && rm -f /tmp/install.sh' >/dev/null 2>&1 || fail "the installer failed on $1"
	# The transitions of the release make the root helper and the account of the control stations, see section control.
	out=$(cd_admin "$1" 'sudo qhost update migrate 2>&1') || fail "the transitions failed on $1: $out"
	docker exec "$1" systemctl restart qhost || fail "cannot restart the host service of $1"
	wait_for "the host service of $1 to serve" 60 cd_serving "$1"
}

# cd_invite sets $cd_token to the token of an invitation of the host $1; the further arguments are those of control invite.
cd_invite() {
	cd_on=$1
	shift
	cd_token=$(docker exec -u "$admin" "$cd_on" sudo qhost control invite --confirm --output json --address "$cd_on" "$@" 2>"$work/invite.err" |
		jq -r '.token // empty')
	[ -n "$cd_token" ] || fail "the invitation of $cd_on failed: $(cat "$work/invite.err")"
	printf '%s\n' "$cd_token" >>"$work/control-secrets"
}

# cd_keys prints both key files of the control stations on the host $1.
cd_keys() {
	docker exec "$1" sh -c 'cat /var/lib/qhost-control/.ssh/authorized_keys /var/lib/qhost-control-propose/.ssh/authorized_keys 2>/dev/null; true'
}

# cd_two_admitted succeeds when a key file of the host $1 lets device two in.
cd_two_admitted() {
	cd_keys "$1" | grep -q "control serve $cd_two\""
}

# cd_content prints what the text in the file $1 holds, as JSON.
cd_content() {
	tr -d ' \n' <"$1" | sed 's/^qhost-[a-z]*-//; s/\.$//' | tr '_-' '/+' | jq -R '@base64d | fromjson'
}

# cd_propose runs the second step on device one with the further arguments $1 and prints its answer; the text of device two
# is its standard input.
cd_propose() {
	docker exec -i -u "$admin" "$cp_station" sh -c "sudo qhost control device propose --role propose --stdin --output json $1" \
		<"$work/device-request" 2>"$work/device.err"
}

# cd_state prints the field $2 of the host $1 in the answer $3 of a command about hosts.
cd_state() {
	printf '%s' "$3" | jq -r --arg name "$1" --arg field "$2" '[.. | objects | select(.name? == $name)] | first | .[$field]'
}

# cd_import hands the list of the answer $1 to device two and sets $out to what the import prints.
cd_import() {
	printf '%s' "$1" | jq -r '.text // empty' >"$work/device-list"
	[ -s "$work/device-list" ] || fail "the answer holds no list: $(cat "$work/device.err")"
	own_exec 'cat >list' <"$work/device-list" || fail 'cannot hand the list to device two'
	out=$(own_run 'control device import --stdin --confirm --output json <list') || fail "the import failed: $out"
}

# cd_hosts sets $out to the hosts device two lists, which asks them now.
cd_hosts() {
	out=$(own_run 'control hosts --output json') || fail "device two cannot list its hosts: $out"
}

# cd_reaches succeeds when device two lists the host $1 as reachable, and leaves the list in $work/device-hosts.
cd_reaches() {
	own_run 'control hosts --output json' >"$work/device-hosts" && [ "$(cd_state "$1" state "$(cat "$work/device-hosts")")" = reachable ]
}

# cd_reach waits until device two reaches the host $1. It counts itself: wait_for cannot hold another wait_for, and the
# command of device two waits for its prompts.
cd_reach() {
	cd_try=0
	until cd_reaches "$1"; do
		cd_try=$((cd_try + 1))
		[ "$cd_try" -lt 8 ] || fail "device two does not reach $1: $(cat "$work/device-hosts") $(own_screen | grep -v '^ *$')"
		sleep 1
	done
}

# cd_proposals prints the proposals of a device on the host $1 as JSON.
cd_proposals() {
	cd_admin "$1" 'qhost --output json proposal list' | jq '[.[] | select(.kind == "station-device")]'
}

# cd_open sets $cd_pid to the one open proposal of a device on the host $1 and checks that it shows the key of device two.
cd_open() {
	cd_pid=$(cd_proposals "$1" | jq -r '[.[] | select(.state == "open")] | if length == 1 then .[0].id else empty end')
	[ -n "$cd_pid" ] || fail "$1 has not one open proposal of a device: $(cd_proposals "$1")"
	out=$(cd_admin "$1" "qhost --output json proposal show $cd_pid 2>&1") || fail "proposal show failed: $out"
	printf '%s' "$out" | grep -qF "$cd_print" || fail "the proposal does not show the key $cd_print: $out"
	printf '%s' "$out" | grep -qF "$cd_two" || fail "the proposal does not name $cd_two: $out"
}

# cd_devices_start couples device one, the control station of the third host, with all three hosts, and makes the text of
# device two in $work/device-request and its fingerprint in $cd_print. $cd_first is the name of the first host in the lists.
cd_devices_start() {
	step 'the control station of the third host couples with three hosts, one of them with the role read'
	cd_invite "$host" --id "$cd_one" --role propose
	out=$(station_redeem "$cd_token") || fail "redeem failed: $out"
	cd_invite "$cd_second" --id "$cd_one" --role propose
	out=$(station_redeem "$cd_token") || fail "redeem failed: $out"
	cd_invite "$cp_station" --id "$cd_one" --role read
	out=$(station_redeem "$cd_token") || fail "redeem failed: $out"
	out=$(cd_admin "$cp_station" 'sudo qhost area on control 2>&1') || fail "cannot turn on the area control on the third host: $out"
	# The name ends with the port where the SSH server of the scenario's host does not listen on 22.
	cd_first=$(cd_admin "$cp_station" 'qhost control hosts --output json' |
		jq -r --arg host "$host" '[.. | objects | .name? // empty | select(. == $host or startswith($host + ":"))] | first // empty')
	[ -n "$cd_first" ] || fail 'the control station does not list the first host'
	out=$(cd_admin "$cp_station" "sudo qhost control group set Family --host '$cd_first' 2>&1") || fail "cannot set the group: $out"

	step 'a user without root makes the text of device two, which holds its name and public keys only'
	docker exec "$cp_station" useradd -m -s /bin/bash "$own_user" || fail 'cannot make the user of device two'
	own_start "control device request --output json $cd_two"
	own_type 'New passphrase' "$own_pass"
	own_type 'Repeat it' "$own_pass"
	wait_for 'the end of the request' 60 own_exec 'test -s code'
	[ "$(own_exec 'cat code')" = 0 ] || fail "device two could not make its text: $(own_screen)"
	own_exec 'cat out' | jq -r .text >"$work/device-request"
	cd_print=$(own_exec 'cat out' | jq -r .fingerprint)
	case $cd_print in SHA256:*) ;; *) fail "the request names no fingerprint: $cd_print" ;; esac
	cd_content "$work/device-request" | jq -e --arg name "$cd_two" \
		'keys == ["escrow", "key", "name", "v"] and .name == $name and (.key | startswith("AAAAC3NzaC1lZDI1NTE5")) and (.escrow | startswith("age1"))' >/dev/null ||
		fail 'the text of device two holds something else than its name and public keys'
}

scenario_control_device() {
	cp_station=$prefix-device-station
	cd_second=$prefix-device-second
	own_pass=e2e-$(od -An -N12 -tx1 /dev/urandom | tr -d ' \n')
	(umask 077 && printf '%s\n' "$own_pass" 'PRIVATE KEY' >"$work/control-secrets")
	step 'two more hosts join the network with only the installed qhost'
	cd_host_start "$cp_station"
	cd_host_start "$cd_second"
	cd_devices_start

	step 'a look says where a proposal would go and where only a token helps, and sends nothing'
	if out=$(cd_propose ''); then fail "a look without --confirm ended with success: $out"; fi
	[ "$(cd_state "$cd_first" state "$out")" = not-proposed ] && [ "$(cd_state "$cd_second" state "$out")" = not-proposed ] &&
		[ "$(cd_state "$cp_station" state "$out")" = token-only ] || fail "the look shows other states: $out $(cat "$work/device.err")"
	for c in "$host" "$cd_second"; do
		[ "$(cd_proposals "$c" | jq '[.[] | select(.state == "open")] | length')" = 0 ] || fail "the look left a proposal on $c"
	done

	step 'the coupled control station proposes the device, and the list for it holds no secret'
	out=$(cd_propose --confirm) || fail "propose failed: $out $(cat "$work/device.err")"
	[ "$(cd_state "$cd_first" state "$out")" = open ] && [ "$(cd_state "$cd_second" state "$out")" = open ] || fail "a proposal is not open: $out"
	cd_state "$cp_station" next_step "$out" | grep -qF 'control invite' || fail "the host of the role read names no token: $out"
	cd_import "$out"
	cd_content "$work/device-list" | jq -e '(keys == ["device", "hosts", "v"]) and (.hosts | length == 3) and
		all(.hosts[]; keys - ["address", "port", "relay", "host_key_type", "host_key_fingerprint", "group", "id", "role", "state"] == [])' >/dev/null ||
		fail 'the list holds something else than the hosts and how the device stands there'
	for c in request list; do
		if cd_content "$work/device-$c" | grep -qE 'PRIVATE|SECRET'; then fail "the text device-$c holds a private key"; fi
	done

	step 'without an approval device two waits on both hosts, and no key file holds it'
	[ "$(cd_state "$cd_first" outcome "$out")" = new ] && [ "$(cd_state "$cp_station" outcome "$out")" = skipped ] || fail "the import took other hosts: $out"
	cd_hosts
	[ "$(cd_state "$cd_first" state "$out")" = waiting ] && [ "$(cd_state "$cd_second" state "$out")" = waiting ] || fail "a host does not wait: $out"
	[ "$(cd_state "$cd_first" group "$out")" = Family ] || fail "the group did not come along: $out"
	for c in "$host" "$cd_second" "$cp_station"; do
		if cd_two_admitted "$c"; then fail "$c lets device two in without an approval"; fi
	done

	step 'the first host applies the proposal for the key it shows, the second one rejects it'
	cd_open "$host"
	cd_applied=$cd_pid
	cd_reviewed=$(printf '%s' "$out" | jq -r .fingerprint)
	out=$(timeout 120 docker exec -t -u "$admin" "$host" sudo qhost host apply --proposal "$cd_applied" --fingerprint "$cd_reviewed" --confirm 2>&1) || fail "the first host could not apply the proposal: $out"
	cd_open "$cd_second"
	timeout 60 docker exec -t -u "$admin" "$cd_second" sudo qhost proposal reject "$cd_pid" --reason 'e2e: not known here' >"$work/device.err" 2>&1 ||
		fail "the second host could not reject the proposal: $(cat "$work/device.err")"
	cd_reach "$cd_first"
	out=$(cat "$work/device-hosts")
	[ "$(cd_state "$cd_second" state "$out")" = waiting ] || fail "device two does not wait on the host that rejected it: $out"
	as_admin 'qhost --output json control list' | jq -e --arg id "$cd_two" --arg fp "$cd_print" '.[] | select(.id == $id) | .fingerprint == $fp' >/dev/null ||
		fail 'the first host does not list device two with its own key'
	if cd_two_admitted "$cd_second"; then fail 'the host that rejected device two lets it in'; fi

	step 'a second run sends nothing again, and its list shows the rejection on device two'
	cd_count=$(cd_proposals "$host" | jq length)
	out=$(cd_propose --confirm) || fail "the second propose failed: $out $(cat "$work/device.err")"
	[ "$(cd_state "$cd_first" state "$out")" = applied ] && [ "$(cd_state "$cd_second" state "$out")" = rejected ] || fail "the second run shows other states: $out"
	[ "$(cd_proposals "$host" | jq length)" = "$cd_count" ] && [ "$(cd_proposals "$cd_second" | jq '[.[] | select(.state == "open")] | length')" = 0 ] ||
		fail 'the second run sent a proposal again'
	cd_import "$out"
	[ "$(cd_state "$cd_first" outcome "$out")" = kept ] && [ "$(cd_state "$cd_second" state "$out")" = rejected ] || fail "the second import shows other states: $out"

	step 'a token of its own brings device two to the host of the role read'
	cd_invite "$cp_station" --id "$cd_two" --role read
	printf '%s\n' "$cd_token" | own_exec 'umask 077; cat >token'
	out=$(own_run 'control redeem --stdin --output json <token') || fail "device two could not redeem the token: $out"
	own_exec 'rm -f token'

	step 'removing device one from the first host leaves device two its access'
	out=$(as_admin "sudo qhost control remove $cd_one --confirm 2>&1") || fail "remove failed: $out"
	out=$(cd_admin "$cp_station" 'qhost control hosts --refresh --output json') || fail "device one cannot list its hosts: $out"
	[ "$(cd_state "$cd_first" state "$out")" = unreachable ] || fail "the first host still answers device one: $out"
	cd_reach "$cd_first"
	cd_reach "$cp_station"

	step 'device two and the two hosts are removed again'
	own_tmux kill-server >/dev/null 2>&1 || true
	out=$(as_admin "sudo qhost control remove $cd_two --confirm 2>&1") || fail "remove failed: $out"
	if cd_keys "$host" | grep -qE "$cd_one|$cd_two"; then fail 'a key file of the first host still holds a device'; fi
	for c in "$cp_station" "$cd_second" "$host"; do
		if station_leak "$c"; then fail "the log or the journal of $c holds a secret"; fi
	done
	docker rm -f -v "$cp_station" "$cd_second" >/dev/null
	rm -f "$work/control-secrets" "$work/device-request" "$work/device-list" "$work/device-hosts" "$work/device.err" "$work/invite.err"
	log "scenario: $cd_one brought $cd_two to its hosts, which let it in with $cd_applied, rejected it or took a token, and it stayed when $cd_one went"
}
