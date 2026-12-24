#!/bin/sh
# Section control-software: the updates and recipes a control station runs without an approval. A second container of
# the same image, installed with the release installer, is the station; it couples with the role propose. Without a
# permission a refresh of the package list and a package recipe become proposals, and security updates, which have no
# proposal, send nothing. Once an administrator of the first host permits the groups updates and recipes for the key
# the station shows, the refresh, the security updates and all updates run at once through the station runner with
# network, from the local package source (lib/packages.sh), and so do a package recipe and the container recipe Caddy,
# whose answer names the ports. The firewall is the same before and after. A configure with a setting runs directly, and
# one after a file of Caddy was changed by hand fails with changed-by-hand and leaves the file. It runs on Debian and on
# the Rocky Linux hosts. A profile sent directly follows in control-profile-orders.sh.
# Needs install: the host and deploy service, the release with the recipes; the helpers of the sections control,
# control-orders, profiles and software.
# Leaves the host as before: no station, permission, proposal left open, recipe, stack or source of the section.
# Sourced by run.sh; defines only functions and constants.

sw_id=e2e-soft

# sw_station_start starts the second host with the installed qhost, couples it with the role propose and sets $cp_name
# to the name it has for the first host.
sw_station_start() {
	cp_station=$prefix-software-station
	docker run -d --name "$cp_station" --label "$label" --hostname qhost-e2e-station --network "$net" \
		--privileged --cgroupns=private --tmpfs /run --tmpfs /run/lock $(host_limits) "$(host_image)" >/dev/null ||
		fail 'cannot start the second host'
	wait_for 'the second host to boot' 90 docker exec "$cp_station" sh -c 'systemctl is-system-running | grep -qE "^(running|degraded)$"'
	docker exec "$cp_station" systemctl stop docker.socket docker containerd >/dev/null 2>&1 || true
	docker cp "$work/ctx/certs/ca.crt" "$cp_station:$ca_dir/$prefix-ca.crt" && docker exec "$cp_station" $ca_update >/dev/null ||
		fail 'cannot trust the test CA on the second host'
	docker exec -u "$admin" "$cp_station" sh -ec 'curl -fsSL -o /tmp/install.sh https://github.com/castrowithcee/qatlas-host/releases/latest/download/install.sh &&
		sudo sh /tmp/install.sh && rm -f /tmp/install.sh' >/dev/null 2>&1 || fail 'the installer failed on the second host'
	wait_for 'the host service of the second host to serve' 30 docker exec "$cp_station" sh -c 'qhost --output json status | grep -q "\"host_service\": *\"running\""'
	sw_token=$(station_invite --id "$sw_id" --role propose) || fail "the invitation failed: $(cat "$work/invite.err")"
	[ -n "$sw_token" ] || fail "the invitation printed no token: $(cat "$work/invite.err")"
	out=$(station_redeem "$sw_token") || fail "redeem failed: $out"
	docker exec -u "$admin" "$cp_station" sudo qhost area on control >/dev/null || fail 'cannot turn on the area control on the second host'
	cp_name=$(docker exec -u "$admin" "$cp_station" sh -c 'qhost control hosts --output json' | jq -r '[.. | objects | select(has("name"))] | first | .name')
	{ [ -n "$cp_name" ] && [ "$cp_name" != null ]; } || fail 'the second host lists no coupled host'
}

# sw_firewall prints the configuration of the firewall of the first host, whether it is on or not.
sw_firewall() {
	case $host_os in
	rocky*) docker exec "$host" sh -c 'firewall-cmd --state 2>&1; cat /etc/firewalld/zones/*.xml 2>/dev/null; true' ;;
	*) docker exec "$host" sh -c 'ufw status 2>&1; cat /etc/ufw/user.rules /etc/ufw/user6.rules 2>/dev/null; true' ;;
	esac
}

# sw_proposed checks that the answer $1 is an open proposal and rejects it on the first host.
sw_proposed() {
	[ "$(printf '%s' "$1" | jq -r .run)" = proposal ] && [ "$(printf '%s' "$1" | jq -r .state)" = open ] ||
		fail "not an open proposal: $1 $(cat "$work/order.err")"
	docker exec -t -u "$admin" "$host" sudo qhost proposal reject "$(printf '%s' "$1" | jq -r .id)" --reason 'e2e: not now' >"$work/order.err" 2>&1 ||
		fail "the first host could not reject the proposal: $(cat "$work/order.err")"
}

# sw_direct runs "qhost control propose $1" on the station with --confirm and sets $out to the answer of a done order.
sw_direct() {
	out=$(order_station "propose $1 --confirm" sudo) || fail "propose $1 failed: $out $(cat "$work/order.err")"
	printf '%s' "$out" | jq -e '.run == "direct" and .state == "done"' >/dev/null || fail "propose $1 did not run directly: $out $(cat "$work/order.err")"
}

scenario_control_software() {
	sw_dropin=/etc/systemd/system/qhost-deploy.service.d/10-stack-folders.conf
	sw_dropin_saved=$work/control-software-stack-folders.conf
	rm -f "$sw_dropin_saved"
	if docker exec "$host" test -e "$sw_dropin"; then docker exec "$host" cat "$sw_dropin" >"$sw_dropin_saved" || fail 'cannot keep the stack folders drop-in'; fi
	docker exec "$host" test ! -e /srv/qhost || fail '/srv/qhost exists before the section'
	case $host_os in rocky*) sw_tool=mc ;; *) sw_tool=fzf ;; esac
	packages_provide_updates || fail 'cannot refresh the local package source'

	step 'a second host couples with the role propose as the control station'
	sw_station_start
	sw_firewall_before=$(sw_firewall)

	step 'without a permission the updates and a recipe are proposals, and security updates send nothing'
	out=$(order_station "propose updates --refresh --confirm" sudo) || fail "the refresh failed: $out $(cat "$work/order.err")"
	sw_key=$(printf '%s' "$out" | jq -r '.station_key // empty')
	sw_proposed "$out"
	[ -n "$sw_key" ] || fail 'the output shows no key of the station'
	out=$(order_station "propose recipe $sw_tool --confirm" sudo) || fail "the recipe failed: $out $(cat "$work/order.err")"
	sw_proposed "$out"
	sw_count=$(as_admin 'qhost --output json proposal list' | jq length)
	if out=$(order_station "propose updates --security --confirm" sudo); then fail "security updates were sent without a permission: $out"; fi
	grep -q 'nothing was sent' "$work/order.err" || fail "the refusal does not say that nothing was sent: $(cat "$work/order.err")"
	[ "$(as_admin 'qhost --output json proposal list' | jq length)" = "$sw_count" ] || fail 'the security updates left a proposal'
	[ "$(package_version qhost-e2e-security)" = 1.0 ] || fail 'something was updated without a permission'

	step 'the administrator permits the groups updates and recipes'
	for sw_group in updates recipes; do
		out=$(as_admin "sudo qhost control permission add $sw_id $sw_group --key '$sw_key' --confirm 2>&1") || fail "permission add $sw_group failed: $out"
	done

	step 'the refresh, the security updates and all updates run directly'
	sw_direct 'updates --refresh'
	[ "$(package_version qhost-e2e-security)" = 1.0 ] || fail 'the refresh installed something'
	sw_direct 'updates --security'
	[ "$(package_version qhost-e2e-security)" = 1.1 ] || fail 'the security update was not installed'
	[ "$(package_version qhost-e2e-regular)" = 1.0 ] || fail 'the security updates installed an ordinary update'
	sw_direct updates
	[ "$(package_version qhost-e2e-regular)" = 1.1 ] || fail 'the ordinary update was not installed'

	step "the package recipe $sw_tool runs directly and installs its package"
	sw_direct "recipe $sw_tool"
	[ -n "$(package_version "$sw_tool")" ] || fail "$sw_tool is not installed"

	step 'the container recipe Caddy runs directly, names its ports and runs'
	sw_direct 'recipe caddy'
	printf '%s' "$out" | jq -e '.ports | tostring | contains("80/tcp") and contains("443/tcp")' >/dev/null || fail "the answer does not name the ports: $out"
	wait_for 'the Caddy stack to run' 180 rt_stack_running caddy

	step 'a configure that names every setting runs directly'
	sw_mail=ops$(printf @)example.com
	sw_direct "recipe caddy acme-email=$sw_mail --configure"
	sw_file=/srv/qhost/stacks/caddy/Caddyfile
	docker exec "$host" grep -qF "$sw_mail" "$sw_file" || fail "$sw_file lacks the setting"

	step 'a file changed by hand is never replaced'
	docker exec "$host" cp -p "$sw_file" /root/e2e-caddyfile || fail 'cannot keep the file'
	docker exec "$host" sh -c "printf '# changed by hand\n' >>$sw_file" || fail 'cannot change the file'
	sw_sum=$(docker exec "$host" sha256sum "$sw_file")
	if out=$(order_station "propose recipe caddy acme-email= --configure --confirm" sudo); then fail "the configure replaced a changed file: $out"; fi
	printf '%s' "$out" | jq -e '.state == "failed" and .reason == "changed-by-hand"' >/dev/null || fail "not changed-by-hand: $out $(cat "$work/order.err")"
	[ "$(docker exec "$host" sha256sum "$sw_file")" = "$sw_sum" ] || fail 'the changed file was touched'

	step 'the firewall is as before'
	[ "$(sw_firewall)" = "$sw_firewall_before" ] || fail "the firewall changed: $(sw_firewall)"

	docker exec "$host" mv /root/e2e-caddyfile "$sw_file" || fail 'cannot put the file back'
	software_apply remove caddy >/dev/null
	software_apply remove "$sw_tool" >/dev/null

	scenario_control_profile_orders

	docker exec "$host" docker compose -p caddy down --remove-orphans >/dev/null 2>&1 || true
	docker exec "$host" docker network rm qhost-proxy-caddy >/dev/null 2>&1 || true
	qd --output json source remove /srv/qhost/stacks --yes >/dev/null 2>&1 || true
	docker exec "$host" rm -rf /srv/qhost /etc/qhost/recipes.json
	if [ -e "$sw_dropin_saved" ]; then
		docker exec -i "$host" sh -c "cat >'$sw_dropin'" <"$sw_dropin_saved" || fail 'cannot put the stack folders drop-in back'
	else
		docker exec "$host" rm -f "$sw_dropin" || fail 'cannot remove the stack folders drop-in'
	fi
	docker exec "$host" systemctl daemon-reload || fail 'systemctl daemon-reload failed'
	out=$(as_admin "sudo qhost control remove $sw_id --confirm 2>&1") || fail "remove failed: $out"
	docker rm -f -v "$cp_station" >/dev/null
	packages_reset_updates || fail 'cannot reset the package source'
	rm -f "$work/order.err"
	log 'scenario: updates, a package recipe and Caddy ran from the control station without an approval, and the firewall stayed'
}
