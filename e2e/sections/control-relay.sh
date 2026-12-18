#!/bin/sh
# Part of section control: a host that the second host does not reach directly is coupled and reached over qrelay. A stand-in
# program qrelay on the second host takes the call of the real one, qrelay --output json connect SERVICE PERSON MACHINE, and
# passes standard input and output to the sshd of the first host; any other name it refuses in the form of qrelay, with the
# code not-found and the next step. The host service of the second host redeems a token with --relay-only, so it keeps no
# address: the list shows the first host by the machine and the person, with the way relay, and the host proposes the
# restart of a service and withdraws it, which the first host sees. A direct address that answers is taken first, and an
# address that does not answer leads to qrelay in the same query. A wrong machine gives the reason relay-not-found with what
# the program said, and a host key that is not the one of the pairing is checked on both ways by the unit tests. At the end
# the second host has its program, its pairings and the area control as before, and the first host has no station of this part.
# Called by scenario_control_pairing while both hosts run the current qhost.
# Sourced by run.sh; defines only functions and constants.

relay_person=e2e-person
relay_machine=e2e-machine
relay_pairings=/var/lib/qhost/control-pairings.json

# relay_stand_in prints the program that stands in for qrelay. The image has python3 (unattended-upgrades needs it) and
# its bash has no way to pass both directions with one process, which leaves no process behind when qhost ends the call.
relay_stand_in() {
	cat <<'PROGRAM'
#!/usr/bin/python3
import os, select, socket, sys

def refuse(code, message, step):
    sys.stderr.write("qrelay: %s: %s\n%s\n" % (code, message, step))
    sys.exit(1)

if len(sys.argv) != 7 or sys.argv[1:4] != ["--output", "json", "connect"]:
    refuse("usage", "this stand-in takes only: --output json connect SERVICE PERSON MACHINE", "Run it in that form.")
if tuple(sys.argv[4:]) != ("ssh", "@PERSON@", "@MACHINE@"):
    refuse("not-found", "no such service, person or machine in qrelay", "Check them with 'qrelay right list'.")
try:
    peer = socket.create_connection(("@TARGET@", 22), timeout=10)
except OSError:
    refuse("unreachable", "the machine does not answer", "Check that it is on.")
peer.settimeout(None)
while True:
    ready = select.select([0, peer], [], [])[0]
    if 0 in ready:
        data = os.read(0, 65536)
        if not data:
            break
        peer.sendall(data)
    if peer in ready:
        data = peer.recv(65536)
        if not data:
            break
        os.write(1, data)
PROGRAM
}

# relay_hosts prints the list of the second host, which asks the hosts now; relay_field prints the field $1 of its first host.
relay_hosts() {
	docker exec -u "$admin" "$cp_station" sh -c 'qhost control hosts --refresh --output json 2>/dev/null'
}
relay_field() {
	relay_hosts | jq -r "[.. | objects | select(has(\"state\"))] | first | .$1"
}

# relay_is succeeds when the field $1 of the host is $2.
relay_is() {
	[ "$(relay_field "$1")" = "$2" ]
}

# relay_route runs sudo qhost control route $1 on the second host with the arguments after it and prints what it answered.
relay_route() {
	docker exec -u "$admin" "$cp_station" sudo qhost control route "$@" --output json 2>"$work/invite.err"
}

scenario_control_relay() {
	cr_id=e2e-relay cr_address=192.0.2.1
	cr_area_was=$(docker exec -u "$admin" "$cp_station" sh -c 'qhost control hosts --output json' | jq -r '.area_control? // "on"')

	step 'the second host gets a stand-in for qrelay that passes the call to the sshd of the first host'
	if docker exec "$cp_station" sh -c 'command -v qrelay' >/dev/null 2>&1; then fail 'the second host has a qrelay of its own'; fi
	docker exec "$cp_station" sh -c 'command -v python3' >/dev/null || fail 'the image has no python3 for the stand-in of qrelay'
	docker exec "$cp_station" cp -p "$relay_pairings" "$relay_pairings.e2e-relay" || fail 'cannot keep the pairings of the second host'
	relay_stand_in | sed -e "s/@PERSON@/$relay_person/" -e "s/@MACHINE@/$relay_machine/" -e "s/@TARGET@/$host/" |
		docker exec -i "$cp_station" sh -c 'cat >/usr/local/bin/qrelay && chmod 755 /usr/local/bin/qrelay' || fail 'cannot install the stand-in of qrelay'
	docker exec -u "$admin" "$cp_station" sudo qhost area on control >/dev/null || fail 'cannot turn on the area control on the second host'

	step 'the second host redeems a token with --relay-only, so that it keeps no address and reaches the first host over qrelay'
	token=$(station_invite --id "$cr_id" --role propose) || fail "the invitation failed: $(cat "$work/invite.err")"
	[ -n "$token" ] || fail "the invitation printed no token: $(cat "$work/invite.err")"
	printf '%s\n' "$token" >>"$work/control-secrets"
	out=$(printf '%s\n' "$token" | docker exec -i -u "$admin" "$cp_station" sudo qhost control redeem --stdin --output json \
		--relay-person "$relay_person" --relay-machine "$relay_machine" --relay-only 2>"$work/invite.err") ||
		fail "redeem over qrelay failed: $out $(cat "$work/invite.err")"
	printf '%s' "$out" | jq -e --arg id "$cr_id" --arg r "$relay_person/$relay_machine/ssh" '.id == $id and .address == "" and .relay == $r' >/dev/null ||
		fail "redeem names no way over qrelay only: $out"
	[ "$(relay_hosts | jq '[.. | objects | select(has("state"))] | length')" = 1 ] || fail "the second host does not list exactly one host: $(relay_hosts)"
	wait_for 'the first host to be listed as reachable over qrelay' 60 relay_is route relay
	cr_name=$(relay_field name)
	[ "$cr_name" = "$relay_machine ($relay_person)" ] || fail "the list names the host '$cr_name', want '$relay_machine ($relay_person)'"
	[ "$(relay_field state)" = reachable ] || fail "the first host is not reachable over qrelay: $(relay_hosts)"
	[ "$(relay_field relay)" = "$relay_person/$relay_machine/ssh" ] || fail "the list shows another way over qrelay: '$(relay_field relay)'"

	step 'the second host proposes the restart of a service over qrelay, the first host lists it, and the second withdraws it'
	out=$(docker exec -u "$admin" "$cp_station" sh -c "qhost control propose restart-service e2e-harmless.service --host '$cr_name' --reason 'e2e: harmless change' --output json" 2>"$work/invite.err") ||
		fail "the second host could not propose over qrelay: $out $(cat "$work/invite.err")"
	cr_pid=$(printf '%s' "$out" | jq -r '[.. | objects | select(has("id"))] | first | .id // empty')
	{ [ -n "$cr_pid" ] && [ "$(prop_state "$cr_pid")" = open ]; } || fail "the proposal is not open on the first host: $out"
	docker exec -u "$admin" "$cp_station" sh -c "qhost control withdraw '$cr_pid' --host '$cr_name' --output json" >"$work/invite.err" 2>&1 ||
		fail "the second host could not withdraw $cr_pid over qrelay: $(cat "$work/invite.err")"
	[ "$(prop_state "$cr_pid")" = withdrawn ] || fail "the proposal $cr_pid is $(prop_state "$cr_pid") on the first host, want withdrawn"

	step 'a direct address that answers is taken first, and one that does not answer leads to qrelay in the same query'
	out=$(relay_route set --host "$cr_name" --address "$host") || fail "cannot set the direct address: $out $(cat "$work/invite.err")"
	wait_for 'the first host to be reached directly' 60 relay_is route direct
	out=$(relay_route set --host "$host" --address "$cr_address") || fail "cannot set the address that does not answer: $out $(cat "$work/invite.err")"
	wait_for 'the first host to be reached over qrelay after the direct way failed' 90 relay_is route relay
	[ "$(relay_field state)" = reachable ] || fail "the first host is not reachable over qrelay: $(relay_hosts)"
	[ "$(relay_field name)" = "$cr_address" ] || fail "the list names the host '$(relay_field name)', want $cr_address"

	step 'a wrong machine in qrelay gives the reason relay-not-found with what the program said, and the next step'
	out=$(relay_route set --host "$cr_address" --relay-person "$relay_person" --relay-machine e2e-wrong --relay-only) ||
		fail "cannot set the wrong machine: $out $(cat "$work/invite.err")"
	wait_for 'the host to be listed as unreachable' 60 relay_is state unreachable
	relay_field reason | grep -q 'qrelay knows no such service' || fail "the list does not say that qrelay knows no such service: '$(relay_field reason)'"
	relay_field reason | grep -q 'no such service, person or machine in qrelay' || fail "the list does not give what the program said: '$(relay_field reason)'"
	out=$(docker exec -u "$admin" "$cp_station" sh -c 'qhost control hosts --refresh --output json 2>&1 >/dev/null') || true
	printf '%s' "$out" | grep -q "qrelay right list" || fail "the next step does not name qrelay right list: $out"

	step 'the stand-in, the pairings and the area control of the second host and the station of the first host are as before'
	if [ "$cr_area_was" = off ]; then
		docker exec -u "$admin" "$cp_station" sudo qhost area off control >/dev/null || fail 'cannot turn the area control off on the second host'
	fi
	docker exec "$cp_station" systemctl stop qhost || fail 'cannot stop the host service of the second host'
	docker exec "$cp_station" sh -c "mv -f '$relay_pairings.e2e-relay' '$relay_pairings' && rm -f /usr/local/bin/qrelay" || fail 'cannot restore the pairings of the second host'
	docker exec "$cp_station" systemctl start qhost || fail 'cannot start the host service of the second host'
	wait_for 'the host service of the second host to serve again' 30 docker exec "$cp_station" sh -c 'qhost --output json status | grep -q "\"host_service\": *\"running\""'
	out=$(as_admin "sudo qhost control remove $cr_id --confirm 2>&1") || fail "remove failed: $out"
	for c in "$cp_station" "$host"; do
		if station_leak "$c"; then fail "the log or the journal of $c holds a token or a key of the way over qrelay"; fi
	done
	log "scenario: the second host coupled the first over qrelay only, read it with the way relay, proposed $cr_pid and withdrew it, changed from an address that did not answer to qrelay, and named a wrong machine"
}
