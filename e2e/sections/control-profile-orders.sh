#!/bin/sh
# Part of scenario_control_software: the station sends a profile that mixes direct changes with ones that need an
# approval. Without the group profiles the first host keeps the whole profile as a proposal. With it the automatic
# updates and the package recipe run at once, and the administrator account and the firewall port only wait: the rest
# is a proposal of its own, whose preview names only those, and it is rejected. The host is left as it was found, and
# the group profiles stays with the station, which the section removes. Sourced by run.sh; defines only functions.

# po_send sends the profile of this part for the role with --confirm and sets $out to the row of the host.
po_send() {
	out=$(order_station "propose profile role --file /tmp/e2e-profile-orders.yaml --confirm" sudo) ||
		fail "the profile was not sent: $out $(cat "$work/order.err")"
	out=$(printf '%s' "$out" | jq -c '.hosts[0]')
}

# po_rest_kept succeeds when the order $po_number names the proposal of the changes that wait, and sets $cp_fid to it.
po_rest_kept() {
	out=$(order_station "order $po_number") || return 1
	cp_fid=$(printf '%s' "$out" | jq -r '.proposal // empty')
	[ -n "$cp_fid" ]
}

scenario_control_profile_orders() {
	po_user=e2e-profile-admin cp_seen=/tmp/e2e-profile-orders-preview
	case $host_os in
	rocky*) po_conf=/etc/dnf/qhost-automatic.conf ;;
	*) po_conf=/etc/apt/apt.conf.d/52qhost-unattended-upgrades ;;
	esac
	docker exec "$host" test ! -e "$po_conf" || fail "$po_conf exists before this part"
	pf_prepare
	pf_keep_state
	po_key=$(docker exec "$cp_station" sh -ec "rm -f /tmp/e2e-profile-key*; ssh-keygen -q -t ed25519 -N '' -C e2e-profile-orders -f /tmp/e2e-profile-key; cat /tmp/e2e-profile-key.pub; rm -f /tmp/e2e-profile-key*") ||
		fail 'cannot make the invented key'
	po_text=$(printf 'format: 1\nupdates:\n  automatic: true\nrecipes:\n  - %s\nadmin:\n  user: %s\n  keys:\n    - %s\nfirewall:\n  ports:\n    - port: 8088\n      proto: tcp\n      reason: e2e\n' "$sw_tool" "$po_user" "$po_key")
	printf '%s\n' "$po_text" | docker exec -i -u "$admin" "$cp_station" sh -c 'cat >/tmp/e2e-profile-orders.yaml' || fail 'cannot write the invented profile'

	step 'without the group profiles the whole profile becomes a proposal and nothing changes'
	po_send
	printf '%s' "$out" | jq -e '.way == "proposal" and .state == "submitted"' >/dev/null || fail "not a proposal: $out"
	cp_fid=$(printf '%s' "$out" | jq -r .id)
	[ "$(station_listed "$cp_fid" rest)" != true ] || fail 'the whole proposal is marked as a rest'
	profile_preview
	printf '%s' "$out" | jq -e '[.changes[].action] | contains(["updates.auto-setup", "recipe.install", "user.create"])' >/dev/null ||
		fail "the proposal does not hold the whole profile: $out"
	docker exec -t -u "$admin" "$host" sudo qhost proposal reject "$cp_fid" --reason 'e2e: not now' >"$work/order.err" 2>&1 ||
		fail "the first host could not reject $cp_fid: $(cat "$work/order.err")"
	docker exec "$host" test ! -e "$po_conf" || fail 'the proposal set the updates up'

	step 'with the group profiles the updates and the recipe run directly, the administrator and the firewall wait'
	out=$(as_admin "sudo qhost control permission add $sw_id profiles --key '$sw_key' --confirm 2>&1") || fail "permission add profiles failed: $out"
	po_send
	printf '%s' "$out" | jq -e '.way == "direct" and .state == "done" and .aligned == 2 and .waiting >= 2' >/dev/null ||
		fail "the profile did not run directly: $out $(cat "$work/order.err")"
	po_number=$(printf '%s' "$out" | jq -r .number)
	docker exec "$host" test -f "$po_conf" || fail 'the automatic updates were not set up'
	[ -n "$(package_version "$sw_tool")" ] || fail "$sw_tool is not installed"
	if docker exec "$host" id "$po_user" >/dev/null 2>&1; then fail 'the administrator was created without an approval'; fi
	[ "$(sw_firewall)" = "$sw_firewall_before" ] || fail "the firewall changed: $(sw_firewall)"

	step 'the rest is a proposal that holds only what waits'
	# The host service stores the rest at its next look at the order, up to 30 s after the station sees the end.
	wait_for 'the proposal of the changes that wait' 45 po_rest_kept
	[ "$(station_listed "$cp_fid" rest)" = true ] || fail "the proposal $cp_fid is not marked as a rest"
	profile_preview
	printf '%s' "$out" | jq -e '[.changes[].action] | contains(["user.create"]) and any(.[]; startswith("firewall.")) and
		(any(.[]; . == "updates.auto-setup" or . == "recipe.install") | not)' >/dev/null || fail "the rest is not what waits: $out"
	docker exec -t -u "$admin" "$host" sudo qhost proposal reject "$cp_fid" --reason 'e2e: not now' >"$work/order.err" 2>&1 ||
		fail "the first host could not reject $cp_fid: $(cat "$work/order.err")"

	pf_undo
	software_apply remove "$sw_tool" >/dev/null
	docker exec "$host" rm -f "$cp_seen.json" "$cp_seen.err"
	docker exec -u "$admin" "$cp_station" rm -f /tmp/e2e-profile-orders.yaml
	pf_restore
}
