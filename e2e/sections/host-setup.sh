#!/bin/sh
# Section host-setup: sudo qhost setup secures a host that has only root. The key of the administrator-to-be is the one
# key stored for root, as a provider leaves it. As root the terminal interface creates the administrator on Security >
# First setup, takes over that key, waits for a new SSH login of the administrator and shows it works; the rest runs in
# a login of the administrator through sudo, where the interface hardens SSH and locks the password of root. Then the
# key logs the administrator in, while the key as root and the password of the administrator do not, SSH offers keys
# only and the password of root is locked, and a second start as root shows every required step as done. The optional
# port is left to scenario_ssh_port. The host is put back as found: the lock and the hardening are undone through the
# journal, the administrator is deleted with its home, and the password and keys of root are as before. The password of
# the new administrator is a pending change at its first login, which the section checks and then clears with chage,
# because the change itself is a dialog of PAM outside what this section proves.
# Needs install: the host service, which the changes report to. The simulated host has an administrator of the
# scenario, which has no password and no SSH key, so root is the only account that can start the setup.
# Sourced by run.sh; defines only functions and constants.

hs_name=demo-setup-admin
hs_dir=/root/.e2e-host-setup

# hs_start runs the command $1, which must not contain a single quote, in a terminal of root; the exit code stays on the
# screen. The helpers of tui.sh drive it as root while tui_user is root.
hs_start() {
	tui_user=root
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 140 -y 40 "env LANG=C.UTF-8 sh -c '$1; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux as root'
}

# hs_quit leaves the interface with q and checks it ended well.
hs_quit() {
	tui_send q
	tui_wait 'qhost-exit=0' 15
	tui_tmux kill-server >/dev/null 2>&1 || true
}

# hs_done closes the result of a change, which every step ends with.
hs_done() {
	tui_wait 'Done: ' 90
	tui_send Enter
}

# hs_ssh runs true as the user $1 through the key of the section; more options of ssh follow.
hs_ssh() {
	hs_user=$1
	shift
	docker exec "$host" ssh -i "$hs_dir/key" -o IdentitiesOnly=yes -o BatchMode=yes -o StrictHostKeyChecking=no \
		-o UserKnownHostsFile=/dev/null -o LogLevel=ERROR "$@" "$hs_user@127.0.0.1" true </dev/null 2>&1
}

# hs_ssh_password logs the administrator in with its password, which an askpass script of the section answers.
hs_ssh_password() {
	docker exec -e SSH_ASKPASS="$hs_dir/askpass" -e SSH_ASKPASS_REQUIRE=force -e HS_PW="$hs_pw" "$host" ssh \
		-o PreferredAuthentications=password -o PubkeyAuthentication=no -o NumberOfPasswordPrompts=1 -o StrictHostKeyChecking=no \
		-o UserKnownHostsFile=/dev/null -o LogLevel=ERROR "$hs_name@127.0.0.1" true </dev/null 2>&1
}

# hs_methods prints the login methods the SSH server offers before any is tried.
hs_methods() {
	docker exec "$host" ssh -o PreferredAuthentications=none -o BatchMode=yes -o StrictHostKeyChecking=no \
		-o UserKnownHostsFile=/dev/null -o LogLevel=DEBUG1 "$hs_name@127.0.0.1" true 2>&1 </dev/null |
		sed -n 's/.*Authentications that can continue: //p' | head -n 1 | tr -d '\r '
}

# hs_root_hash prints the password field and the day of the last change of root, as the shadow file holds them.
hs_root_hash() { docker exec "$host" getent shadow root | cut -d: -f2,3; }

# hs_journal_ids prints the IDs of the entries of the journal.
hs_journal_ids() { qd_stdout --output json host journal | jq -c '[.. | objects | select(has("action")) | .id]'; }

# hs_undo undoes the applied entries of the action $1 made since hs_before, newest first.
hs_undo() {
	for hs_id in $(qd_stdout --output json host journal | jq -r --argjson before "$hs_before" --arg a "$1" \
		'[.. | objects | select(.action? == $a and .result == "applied" and ((.undone_by // "") == "") and ((.undo_of // "") == "") and ([.id] | inside($before) | not))] | reverse | .[].id'); do
		out=$(qd host undo "$hs_id" --confirm) || fail "host undo $hs_id of $1 failed: $out"
	done
}

hs_dropin_gone() { ! docker exec "$host" test -e /etc/ssh/sshd_config.d/00-qhost-hardening.conf; }
hs_password_offered() { hs_methods | grep -q password; }
hs_user_gone() { ! docker exec "$host" getent passwd "$hs_name" >/dev/null; }
hs_no_processes() { ! docker exec "$host" pgrep -u "$hs_name" >/dev/null; }

scenario_host_setup() {
	tui_log=$work/tui-host-setup-screens.log
	: >"$tui_log"
	hs_pw=Hs-$(openssl rand -hex 10)
	hs_root_pw=Hs-$(openssl rand -hex 10)

	step 'root is the only account that can start: the administrator of the scenario has no SSH key, root has a password and a key'
	if docker exec "$host" test -s "/home/$admin/.ssh/authorized_keys"; then fail "$admin has an SSH key, so the host is not a new one"; fi
	hs_before=$(hs_journal_ids) || fail 'cannot read the journal'
	hs_root_was=$(hs_root_hash)
	docker exec "$host" sh -c "rm -rf '$hs_dir' && mkdir -m 700 '$hs_dir' && ssh-keygen -q -t ed25519 -N '' -C e2e-host-setup -f '$hs_dir/key'" ||
		fail 'cannot make the login key'
	docker exec -i "$host" sh -c "cat >'$hs_dir/askpass' && chmod 700 '$hs_dir/askpass'" <<'EOF2' || fail 'cannot write the askpass script'
#!/bin/sh
printf '%s\n' "$HS_PW"
EOF2
	hs_keys_was=
	if docker exec "$host" test -e /root/.ssh/authorized_keys; then
		hs_keys_was=yes
		docker exec "$host" cp -p /root/.ssh/authorized_keys "$hs_dir/authorized_keys.was" || fail 'cannot keep the keys of root'
	fi
	docker exec "$host" sh -c "mkdir -p -m 700 /root/.ssh && cat '$hs_dir/key.pub' >/root/.ssh/authorized_keys && chmod 600 /root/.ssh/authorized_keys" ||
		fail 'cannot store the key for root'
	printf 'root:%s\n' "$hs_root_pw" | docker exec -i "$host" chpasswd || fail 'cannot give root a password'
	out=$(hs_ssh root) || fail "the key of root does not log in as root before the setup: $out"

	step 'sudo qhost setup as root opens the page with every required step open'
	hs_start 'sudo qhost setup'
	tui_wait 'Administrator with SSH key: open' 30
	tui_has 'Password of root locked: open' || fail "the page does not show the password of root as open: $(tui_screen)"
	tui_send Enter
	tui_wait 'Keys of root' 10

	step 'the form creates the administrator and takes over the key of root'
	tui_type "$hs_name"
	tui_send Down
	tui_type "$hs_pw"
	tui_send Down
	tui_type "$hs_pw"
	tui_send Down
	tui_send Space
	tui_send F2
	tui_wait "Create the user $hs_name?" 10
	tui_has 'Store the SSH key' || fail "the question does not store the key of root: $(tui_screen)"
	tui_has "$hs_pw" && fail 'the password is on the screen'
	tui_send y
	hs_done
	tui_wait 'Test the login now' 15

	step 'a new login of the administrator makes the page go on'
	[ "$(docker exec "$host" getent shadow "$hs_name" | cut -d: -f3)" = 0 ] || fail 'the new password is not pending a change at the first login'
	docker exec "$host" chage -d "$(date +%F)" "$hs_name" || fail 'cannot clear the pending change of the password'
	hs_password_offered || fail 'the server does not offer the password before the hardening'
	out=$(hs_ssh_password) || fail "the password of $hs_name does not log in before the hardening: $out"
	# the login must begin after the wait does, and the start of a login is known to the second
	sleep 2
	docker exec -d "$host" ssh -i "$hs_dir/key" -o IdentitiesOnly=yes -o BatchMode=yes -o StrictHostKeyChecking=no \
		-o UserKnownHostsFile=/dev/null -o LogLevel=ERROR "$hs_name@127.0.0.1" 'sleep 300' || fail 'cannot start the test login'
	tui_wait "The login as $hs_name works" 30
	hs_quit

	step 'in that login sudo qhost setup hardens SSH'
	hs_start "ssh -tt -i $hs_dir/key -o IdentitiesOnly=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR $hs_name@127.0.0.1 \"sudo qhost setup\""
	tui_wait "[sudo] password for $hs_name" 30
	tui_type "$hs_pw"
	tui_send Enter
	tui_wait 'Allow SSH logins with a key only' 30
	tui_send Enter
	tui_wait 'Harden SSH: keys only, no login as root?' 10
	tui_send y
	hs_done

	step 'it locks the password of root after a red question'
	tui_wait 'Lock the password of root.' 30
	tui_send Enter
	tui_wait 'Lock the password of root?' 10
	tui_has 'cron jobs of root' || fail "the question does not say what keeps working: $(tui_screen)"
	tui_send y
	hs_done
	tui_wait 'The first setup is done' 30
	hs_quit

	step 'the key logs the administrator in, while root and the password do not'
	out=$(hs_ssh "$hs_name") || fail "the key does not log $hs_name in after the setup: $out"
	if out=$(hs_ssh root); then fail 'the key logs root in after the setup'; fi
	if out=$(hs_ssh_password); then fail 'the password logs the administrator in after the setup'; fi
	[ "$(hs_methods)" = publickey ] || fail "the server offers $(hs_methods) after the setup, not only publickey"
	docker exec "$host" sshd -T | grep -qx 'permitrootlogin no' || fail 'sshd -T does not report permitrootlogin no'
	case $(hs_root_hash | cut -d: -f1) in '!'*) ;; *) fail 'the password of root is not locked' ;; esac

	step 'a second start as root shows every required step as done'
	hs_start 'sudo qhost setup'
	tui_wait 'The first setup is done' 30
	for hs_row in "Administrator with SSH key: $hs_name" 'Login with the key tested: done' 'SSH: keys only, no login as root: done' 'Password of root locked: done'; do
		tui_has "$hs_row" || fail "the page lacks '$hs_row': $(tui_screen)"
	done
	hs_quit
	if grep -qF "$hs_pw" "$tui_log"; then fail 'the password of the administrator is on a captured screen'; fi

	step 'the host is put back as it was found'
	hs_undo user.lock
	hs_undo ssh.harden
	docker exec "$host" pkill -u "$hs_name" || true
	wait_for "the processes of $hs_name to end" 30 hs_no_processes
	docker exec "$host" userdel -rf "$hs_name" || fail "cannot delete $hs_name"
	hs_user_gone || fail "$hs_name still exists"
	if docker exec "$host" test -e "/home/$hs_name"; then fail "the home of $hs_name is still there"; fi
	docker exec "$host" usermod -p "${hs_root_was%%:*}" root || fail 'cannot put the password of root back'
	docker exec "$host" chage -d "${hs_root_was#*:}" root || fail 'cannot put the day of the last change of root back'
	if [ -n "$hs_keys_was" ]; then
		docker exec "$host" cp -p "$hs_dir/authorized_keys.was" /root/.ssh/authorized_keys || fail 'cannot put the keys of root back'
	else
		docker exec "$host" sh -c 'rm -f /root/.ssh/authorized_keys; rmdir /root/.ssh 2>/dev/null; true'
	fi
	docker exec "$host" rm -rf "$hs_dir"
	[ "$(hs_root_hash)" = "$hs_root_was" ] || fail 'the password of root is not as it was found'
	wait_for 'the hardening to be gone' 30 hs_dropin_gone
	wait_for 'the server to offer the password again' 30 hs_password_offered
	unset tui_user
	log "scenario: sudo qhost setup made $hs_name the administrator with a key, SSH took keys only, root has a locked password and no login, and a second run showed every step as done"
}
