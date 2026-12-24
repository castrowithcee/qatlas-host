#!/bin/sh
# Part of section profiles: a profile wants SSH hardened and on a random port. Without sudo qhost profile compare only
# says that root is needed; with sudo it names both differences with the port it suggests, the same one in every call, and
# Platform > Profiles shows them after its own comparison with sudo. Without an administrator who has a password and a key
# there is no step. sudo qhost profile apply shows that port and changes nothing without --confirm; with it, SSH takes keys
# only and listens on the port next to port 22, and the run says how to confirm. While that waits, the comparison
# plans no step. Nobody logs in on the port, so the root helper takes it back at the deadline, port 22 is the only one again and the
# hardening stands until its undo. The section puts the password field and the key of the administrator, the files of SSH
# and the profile folder back. Uses the helpers of the section profiles (pf_*) and of scenario_ssh_port (ssh_*).
# Sourced by run.sh; defines only functions and constants.

pfs_conf=/etc/ssh/sshd_config.d/00-qhost-port.conf pfs_hard=/etc/ssh/sshd_config.d/00-qhost-hardening.conf

# pfs_ssh prints the row of the block ssh, compared as root.
pfs_ssh() {
	as_admin 'sudo qhost --output json profile compare 2>/dev/null' | jq -c '.[] | select(.block == "ssh")'
}

# pfs_back puts back what the scenario changed, also after a failed check.
pfs_back() {
	pfs_rc=$?
	tui_tmux kill-server >/dev/null 2>&1 || true
	docker exec "$host" sh -c "rm -f '$pfs_conf' '$pfs_hard' && systemctl reload $(ssh_unit)" || true
	docker exec "$host" usermod -p "$pfs_shadow" "$admin" || true
	as_admin "sed -i '/e2e-profile-ssh/d' ~/.ssh/authorized_keys; [ -s ~/.ssh/authorized_keys ] || rm -f ~/.ssh/authorized_keys" || true
	pf_restore
	return "$pfs_rc"
}

scenario_profile_ssh() {
	ssh_dropin_gone || fail "$pfs_hard exists before the scenario"
	docker exec "$host" test ! -e "$pfs_conf" || fail "$pfs_conf exists before the scenario"
	pfs_shadow=$(docker exec "$host" getent shadow "$admin" | cut -d : -f 2)
	[ -n "$pfs_shadow" ] || fail "cannot read the password field of $admin"
	pf_restore
	pf_prepare
	trap 'pfs_back' EXIT
	as_admin "printf 'format: 1\nssh:\n  harden: true\n  port: random\n' >~/e2e-profile-ssh.yaml" || fail 'cannot write the invented profile'
	out=$(as_admin 'sudo qhost profile assign base ~/e2e-profile-ssh.yaml --confirm 2>&1') || fail "profile assign failed: $out"

	step 'SSH is compared as root only, and without an administrator with a password and a key there is no step'
	docker exec "$host" usermod -p '!' "$admin" || fail "cannot lock the password of $admin"
	[ "$(pf_status ssh)" = needs-root ] || fail "ssh is '$(pf_status ssh)' without sudo, want needs-root"
	out=$(pfs_ssh)
	printf '%s' "$out" | jq -e '.status == "differs" and (.steps // []) == [] and (.message | contains("hardened"))' >/dev/null ||
		fail "the comparison plans SSH without an administrator who can log in: $out"

	step 'with such an administrator the comparison plans the hardening and then a port, the same one in every call'
	# No password fits this field, but the account counts as one with a password.
	docker exec "$host" usermod -p '$6$e2e$e2e' "$admin" || fail "cannot give $admin a password field"
	as_admin "rm -rf ~/.e2e-profile-ssh && mkdir ~/.e2e-profile-ssh && ssh-keygen -q -t ed25519 -N '' -C e2e-profile-ssh -f ~/.e2e-profile-ssh/key &&
		mkdir -p -m 700 ~/.ssh && cat ~/.e2e-profile-ssh/key.pub >>~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys && rm -rf ~/.e2e-profile-ssh" ||
		fail 'cannot make the login key'
	out=$(pfs_ssh)
	printf '%s' "$out" | jq -e '.status == "differs" and [.steps[].action] == ["ssh.harden", "ssh.port"]' >/dev/null ||
		fail "the comparison does not plan the hardening and the port: $out"
	pfs_port=$(printf '%s' "$out" | jq -r '.steps[1].args[0]')
	[ "$pfs_port" -ge 10000 ] && [ "$pfs_port" -le 32767 ] || fail "the comparison suggests no port between 10000 and 32767: $out"
	[ "$(pfs_ssh)" = "$out" ] || fail "a second comparison differs: $(pfs_ssh), first $out"

	step 'Platform > Profiles shows the differences of SSH after its comparison with sudo'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'qhost tui; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait "$tui_icon_overview Overview" 30
	tui_area platform/profiles
	tui_wait 'Only root can read this' 20
	tui_send v
	tui_wait 'SSH is not hardened' 30
	tui_has "$pfs_port" || fail "the Profiles page does not show the port $pfs_port: $(tui_screen)"
	tui_send q
	tui_wait 'qhost-exit=0' 10
	tui_tmux kill-server >/dev/null 2>&1 || true

	step "profile apply shows port $pfs_port and changes nothing without --confirm"
	if out=$(as_admin 'sudo qhost profile apply ssh --revert-after 1m 2>&1'); then fail "profile apply without --confirm succeeded: $out"; fi
	printf '%s' "$out" | grep -q "listen on port $pfs_port" || fail "profile apply does not show the port $pfs_port: $out"
	ssh_dropin_gone || fail 'profile apply without --confirm hardened SSH'
	ssh_port_closed "$pfs_port" || fail 'profile apply without --confirm moved SSH'

	step "with --confirm SSH takes keys only and listens on port $pfs_port next to port 22"
	out=$(as_admin 'sudo qhost --output json profile apply ssh --revert-after 1m --confirm 2>&1') || fail "profile apply failed: $out"
	printf '%s' "$out" | grep -q 'host confirm' || fail "profile apply does not say how to confirm the port: $out"
	docker exec "$host" sshd -T | grep -qx 'passwordauthentication no' || fail 'sshd -T still reports the login with a password'
	wait_for "SSH to listen on port $pfs_port" 10 ssh_port_listens "$pfs_port"
	ssh_port_listens 22 || fail 'SSH no longer listens on port 22 during the trial'
	pfs_ssh | jq -e '.status == "differs" and (.steps // []) == []' >/dev/null || fail "a step is planned beside the port that waits: $(pfs_ssh)"
	out=$(as_admin 'sudo qhost profile apply --confirm 2>&1') || fail "profile apply beside the port that waits failed: $out"
	printf '%s' "$out" | grep -q "waiting for a new login that confirms the SSH port: $pfs_port" || fail "profile apply does not name the port that waits: $out"
	pfs_id=$(as_admin 'sudo qhost --output json host journal 2>/dev/null' |
		jq -r '[.. | objects | select(.action? == "ssh.port" and .result? == "applied")][0].id')

	step 'nobody logs in on the new port: the root helper takes it back, and the hardening stands'
	wait_for 'the change of the port to be taken back' 150 ssh_port_closed "$pfs_port"
	wait_for "the journal to show $pfs_id as undone" 30 journal_undone "$pfs_id"
	ssh_port_listens 22 || fail 'SSH does not listen on port 22 after the take-back'
	if docker exec "$host" test -e "$pfs_conf"; then fail "the take-back left $pfs_conf"; fi
	if ssh_dropin_gone; then fail 'the take-back of the port took the hardening along'; fi
	pfs_ssh | jq -e '[.steps[].action] == ["ssh.port"]' >/dev/null || fail "the port is not planned again: $(pfs_ssh)"

	pf_undo ssh.harden
	ssh_dropin_gone || fail "the undo left $pfs_hard"
	trap - EXIT
	pfs_back
	[ "$(docker exec "$host" getent shadow "$admin" | cut -d : -f 2)" = "$pfs_shadow" ] || fail "the password field of $admin is not back"
	log "scenario: a profile hardened SSH and moved it to port $pfs_port, which came back at its deadline without a new login"
}
