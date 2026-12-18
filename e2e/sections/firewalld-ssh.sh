#!/bin/sh
# Part of section firewalld: SSH moves to another port on the simulated Rocky Linux host, where sshd.service runs it and
# firewalld leads with the service ssh of the zone open. firewall.open lets the new port in, ssh.port with a deadline of
# one minute lets SSH listen on both ports, and nobody confirms, so the root helper takes it back. A second change is
# confirmed from a login on the new port and finished there, after which firewall.close 22 removes the service ssh from
# both configurations of the zone and the key still logs in on the new port. SELinux does not run in the container; the
# SELinux part is proved in selinux-vm.sh. Puts SSH, firewalld and the key back. Uses the helpers of the section firewalld
# (fwd_*) and of scenario_ssh_port (ssh_port_*). It runs on the Rocky Linux hosts only.
# Sourced by run.sh; defines only functions and constants.

fws_conf=/etc/ssh/sshd_config.d/00-qhost-port.conf

# fws_services prints the services of the default zone in the running configuration, or with the argument permanent in
# the permanent one.
fws_services() { docker exec "$host" sh -c "firewall-cmd ${1:+--$1} --list-services"; }

# fws_apply applies the action $1 with its arguments and prints its answer.
fws_apply() { as_admin "sudo qhost --output json host apply $* --confirm 2>&1"; }

scenario_firewalld_ssh() {
	[ "${host_os:-debian}" != debian ] || { log 'scenario: firewalld runs on the Rocky Linux hosts only'; return 0; }
	fws_dir=/home/$admin/.e2e-ssh-port
	as_admin "rm -rf '$fws_dir' && mkdir '$fws_dir' && ssh-keygen -q -t ed25519 -N '' -C e2e-ssh-port -f '$fws_dir/key' &&
		mkdir -p -m 700 ~/.ssh && cat '$fws_dir/key.pub' >>~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys" || fail 'cannot make the login key'
	fwd_save
	trap 'fws_back' EXIT
	docker exec "$host" systemctl start firewalld >/dev/null 2>&1 || fail 'firewalld could not be started on the simulated host'
	wait_for 'firewalld to run' 30 docker exec "$host" firewall-cmd --state
	fws_services | grep -qw ssh || fail "the zone of firewalld does not open SSH: $(fws_services)"

	step 'with firewalld leading, ssh.port waits for the opening of the port, then SSH listens on both ports'
	out=$(as_admin 'sudo qhost --output json host ssh 2>/dev/null') || fail "host ssh failed: $out"
	printf '%s' "$out" | jq -e '.ports == ["22"] and .firewall_leads == "firewalld"' >/dev/null || fail "host ssh does not report firewalld as led: $out"
	fws_port=$(printf '%s' "$out" | jq -r .suggested_port)
	if out=$(fws_apply ssh.port "$fws_port"); then fail "ssh.port ran although firewalld keeps the port closed: $out"; fi
	printf '%s' "$out" | grep -q 'firewall.open' || fail "the refusal does not name the way: $out"
	out=$(fws_apply firewall.open "$fws_port" tcp "'SSH server'") || fail "firewall.open $fws_port failed: $out"
	out=$(fws_apply ssh.port "$fws_port" --revert-after 1m) || fail "ssh.port failed: $out"
	fws_id=$(json_value "$(printf '%s' "$out" | tr -d ' \n')" journal_id)
	wait_for "SSH to listen on port $fws_port" 10 ssh_port_listens "$fws_port"
	ssh_port_listens 22 || fail 'SSH no longer listens on port 22 during the trial'

	step 'nobody confirms: the root helper takes the change back at the deadline'
	wait_for 'the change of the port to be taken back' 150 ssh_port_closed "$fws_port"
	wait_for "the journal to show $fws_id as undone" 30 ssh_port_undone "$fws_id"
	if docker exec "$host" test -e "$fws_conf"; then fail "the take-back left $fws_conf"; fi

	step "a login on port $fws_port confirms a second change and finishes it, and firewall.close 22 removes the service ssh"
	out=$(fws_apply ssh.port "$fws_port" --revert-after 5m) || fail "the second ssh.port failed: $out"
	fws_id=$(json_value "$(printf '%s' "$out" | tr -d ' \n')" journal_id)
	wait_for "SSH to listen on port $fws_port" 10 ssh_port_listens "$fws_port"
	# The start of a login is known to the second.
	sleep 2
	out=$(ssh_port_login "$fws_dir/key" "$fws_port" "sudo qhost host confirm $fws_id && sudo qhost host apply ssh.port-finish $fws_port --confirm") ||
		fail "the confirmation and ssh.port-finish in a login on port $fws_port failed: $out"
	wait_for 'SSH to leave port 22' 10 ssh_port_closed 22
	out=$(fws_apply firewall.close 22 tcp) || fail "firewall.close 22 failed: $out"
	if { fws_services; fws_services permanent; } | grep -qw ssh; then fail "firewalld still has the service ssh: $(fws_services), $(fws_services permanent)"; fi
	out=$(ssh_port_login "$fws_dir/key" "$fws_port" true) || fail "the key does not log in on port $fws_port: $out"

	step 'SSH, firewalld and the key are put back'
	trap - EXIT
	fws_back
	wait_for 'SSH to listen on port 22 again' 10 ssh_port_listens 22
	log "scenario: SSH moved to port $fws_port under firewalld after a login there confirmed it, the first change was taken back at its deadline, and the service ssh left the zone"
}

# fws_back puts back what the scenario changed, also after a failed check.
fws_back() {
	fws_rc=$?
	docker exec "$host" sh -c "rm -f '$fws_conf' && systemctl reload sshd" || true
	fwd_restore
	as_admin "sed -i '/e2e-ssh-port/d' ~/.ssh/authorized_keys; [ -s ~/.ssh/authorized_keys ] || rm -f ~/.ssh/authorized_keys; rm -rf '$fws_dir'" || true
	return "$fws_rc"
}
