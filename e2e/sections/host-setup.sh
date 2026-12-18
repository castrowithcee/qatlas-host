#!/bin/sh
# Section host-setup: sudo qhost setup secures a host that has only root. The key of the administrator-to-be is the one
# key stored for root, as a provider leaves it. As root the terminal interface creates the administrator on Security >
# First setup, takes over that key, waits for a new SSH login of the administrator and shows it works; the rest runs in
# a login of the administrator through sudo, where the interface hardens SSH and locks the password of root. Then the
# key logs the administrator in, while the key as root and the password of the administrator do not, SSH offers keys
# only and the password of root is locked, and a second start as root shows every required step as done. The optional
# port is left to scenario_ssh_port. Part 2 of the setup is proven twice: skipping every optional step puts each on the
# closing list with its way, and the second start as root then runs it whole: the firewall (ufw on with SSH open, the
# login still works, a new login of the administrator confirms it), the automatic updates, fail2ban from the local
# package source, after which only the port is left open. The purpose areas are not offered, since the deploy service
# of the section install counts as their choice (the step has unit tests). The host is put back as found: the lock, the
# hardening and every step of part 2 are undone through the journal, the administrator is
# deleted with its home, and the password and keys of root are as before. The password of
# the new administrator is a pending change at its first login, which the section checks and then clears with chage,
# because the change itself is a dialog of PAM outside what this section proves.
# On the simulated Rocky Linux hosts SSH is hardened through the unit sshd, the closing list names the port and the
# firewall, and of part 2 the second start as root runs the firewall: firewalld goes on with SSH open, the login still
# works and a new login of the administrator confirms it. The rest of part 2 (apt) is left to the Debian host. The host is
# put back the same way. The take-back of firewalld at its deadline is proved in selinux-vm.sh.
# scenario_host_setup_file sets up a host that has only root from a setup file given with --file: the file holds the
# administrator with key and password, ssh.harden, the firewall with one port and its reason, the automatic updates,
# fail2ban and an entry that does not exist. The overview shows each entry, and one confirmation per login runs every
# change that login can run: as root the administrator, in its login the hardening, the lock of root and ufw, and in a
# new login that confirms ufw the rest, after which the page lists the unknown entry and the SSH port as open. It
# proves the result (key login only, root locked, ufw with the port and its reason, updates, fail2ban), that the
# password of the file is on no captured screen, in no file of /etc and /var/lib/qhost* and in no journal, and that
# qhost kept no copy of the file. The file lies in the directory of the section and goes with it; the host is put back
# as in the first scenario. The steps of the first scenario that this one repeats (port, closing list, second start)
# are not run again.
# scenario_host_setup_recipes sets up the recipes of a setup file on a second simulated host without Docker and deploy
# service: the file names Traefik, Docker and the ports 80 and 443. A file with an unknown recipe is refused and names it.
# One confirmation installs Docker, then Traefik with the deploy service, and opens both ports with their reason. ufw is
# on before, so that nothing waits for a login. The same host then proves the choice of the shipped profiles: an
# administrator with a key and a password ends the step Admin, and in its login the interface offers the base secure-base
# and the role web host with Traefik. One confirmation hardens SSH, locks root, opens the port of SSH next to the web ports
# and installs fail2ban. The host goes at the end.
# Needs install: the host service, which the changes report to. It uses the helpers of the sections docker, software and
# traefik-routes. The simulated host has an administrator of the
# scenario, which has no password and no SSH key, so root is the only account that can start the setup.
# Sourced by run.sh; defines only functions and constants.

hs_name=demo-setup-admin
hs_dir=/root/.e2e-host-setup

# hs_start runs the command $1, which must not contain a single quote, in a terminal of root with hs_rows rows (40
# unless set); the exit code stays on the screen. The helpers of tui.sh drive it as root while tui_user is root.
hs_start() {
	tui_user=root
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 140 -y "${hs_rows:-40}" "env LANG=C.UTF-8 sh -c '$1; echo qhost-exit=\$?; sleep 600'" ||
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

# hs_keys_only succeeds when the methods offered are the key and nothing that takes a password. On Debian that is
# exactly publickey; the RHEL family also offers gssapi-with-mic, which needs a Kerberos ticket and no password.
hs_keys_only() {
	hs_offered=$(hs_methods)
	if [ "$host_os" = debian ]; then [ "$hs_offered" = publickey ]; return; fi
	case ",$hs_offered," in *,password,* | *,keyboard-interactive,*) return 1 ;; *,publickey,*) return 0 ;; *) return 1 ;; esac
}

hs_dropin_gone() { ! docker exec "$host" test -e /etc/ssh/sshd_config.d/00-qhost-hardening.conf; }
hs_password_offered() { hs_methods | grep -q password; }
hs_user_gone() { ! docker exec "$host" getent passwd "$hs_name" >/dev/null; }
hs_no_processes() { ! docker exec "$host" pgrep -u "$hs_name" >/dev/null; }

# hs_admin_setup starts sudo qhost setup with the arguments $1 in a new SSH login of the administrator and answers the
# password of sudo.
hs_admin_setup() {
	hs_start "ssh -tt -i $hs_dir/key -o IdentitiesOnly=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR $hs_name@127.0.0.1 \"sudo qhost setup ${1:-}\""
	tui_wait "[sudo] password for $hs_name" 30
	tui_type "$hs_pw"
	tui_send Enter
}

# hs_skip_all skips every optional step offered, one s at a time, until the closing list shows what is still open.
hs_skip_all() {
	hs_n=0
	until tui_has 'Still open:'; do
		hs_n=$((hs_n + 1))
		[ "$hs_n" -le 20 ] || fail "the page does not end in the closing list: $(tui_screen)"
		tui_send s
		sleep 1
	done
}

# hs_offer waits for the offer of the optional step whose text is $1 and skips the steps that this run does not take:
# the port, and the firewall for containers where Docker runs.
hs_offer() {
	hs_n=0
	until tui_has "$1"; do
		hs_n=$((hs_n + 1))
		[ "$hs_n" -le 60 ] || fail "the setup does not offer '$1': $(tui_screen)"
		if tui_has 'Optional: move SSH' || tui_has 'Docker opens the ports of containers'; then
			tui_send s
			sleep 1
		fi
		sleep 0.5
	done
}

hs_ufw_active() { docker exec "$host" ufw status | head -n 1 | grep -qx 'Status: active'; }
hs_ufw_ssh_open() { docker exec "$host" ufw status | grep -Eq '^22/tcp +ALLOW'; }

# hs_fw_confirmed succeeds when the journal shows firewall.enable as confirmed by a new login.
hs_fw_confirmed() {
	qd_stdout --output json host journal | jq -e --argjson before "$hs_before" \
		'[.. | objects | select(.action? == "firewall.enable" and .result == "applied" and ([.id] | inside($before) | not))] | length == 1 and all(.[]; (.confirmed_at // "") != "")' >/dev/null
}

# hs_part_two_prepare checks that ufw is off and keeps what hs_part_two_undo puts back: the recipes file and the
# packages of fail2ban; the local package source gets the updates.
hs_part_two_prepare() {
	[ "$(docker exec "$host" ufw status | head -n 1)" = 'Status: inactive' ] || fail 'ufw is not off before part 2'
	hs_recipes_was=
	if docker exec "$host" test -e /etc/qhost/recipes.json; then hs_recipes_was=yes; fi
	f2b_known >"$work/fail2ban-packages" # the baseline that f2b_purge reads
	packages_provide_updates || fail 'cannot refresh the local package source'
}

# hs_part_two runs part 2 from the page of the second start as root, which shows the port step. The firewall runs in
# that session and a new login of the administrator confirms it; the other steps run in that login.
hs_part_two() {
	step 'part 2 as root: ufw goes on with SSH open and waits for a new login, which keeps the login of the key working'
	hs_part_two_prepare
	hs_offer 'Turn on the firewall ufw.'
	tui_send Enter
	tui_wait 'Turn on the firewall ufw?' 15
	tui_send y
	hs_done
	hs_quit
	hs_ufw_active || fail 'ufw is not active after the step'
	hs_ufw_ssh_open || fail "ufw does not let SSH in: $(docker exec "$host" ufw status)"
	out=$(hs_ssh "$hs_name") || fail "the key does not log $hs_name in with ufw on: $out"
	if hs_fw_confirmed; then fail 'the firewall is confirmed before any new login'; fi

	step 'part 2 in a new login of the administrator: the page asks to confirm the firewall, and that keeps it'
	# a login confirms only if it began after the change, and the start of a login is known to the second
	sleep 2
	hs_admin_setup
	tui_wait 'The firewall is on and SSH stays open on port' 30
	tui_send Enter
	tui_wait 'Confirm the firewall?' 10
	tui_send y
	tui_wait 'The change stays' 60
	wait_for 'the journal to show the firewall as confirmed' 30 hs_fw_confirmed
	hs_ufw_active || fail 'ufw is not active after the confirmation'

	step 'it sets up the automatic security updates'
	hs_offer 'Install security updates automatically'
	tui_send Enter
	tui_wait 'Set up automatic updates' 15
	tui_send y
	hs_done
	docker exec "$host" test -f /etc/apt/apt.conf.d/52qhost-unattended-upgrades || fail 'the step wrote no file for the automatic updates'
	[ "$(docker exec "$host" systemctl is-active apt-daily-upgrade.timer)" = active ] || fail 'the timer of the automatic updates does not run'

	step 'it installs fail2ban'
	hs_offer 'It blocks addresses that fail to log in'
	tui_send Enter
	tui_wait 'Install fail2ban?' 15
	tui_send y
	tui_wait 'Done: ' 180
	tui_send Enter
	[ "$(docker exec "$host" systemctl is-active fail2ban)" = active ] || fail 'fail2ban does not run after the step'

	step 'the closing list names only the port, which scenario_ssh_port covers, and points to backups and the VPN'
	tui_wait 'Still open:' 30
	tui_has 'SSH port: Security > SSH' || fail "the closing list does not name the port: $(tui_screen)"
	for hs_way in 'Firewall: Security' 'Automatic security updates: Host' 'Blocking of failed logins: Software'; do
		if tui_has "$hs_way"; then fail "the closing list names '$hs_way' although the step is done: $(tui_screen)"; fi
	done
	tui_has 'VPN' || fail "the closing list does not point to the VPN: $(tui_screen)"
	hs_quit
}

# hs_firewalld runs the firewall step of part 2 from the page of the second start as root on a host of the RHEL family,
# and confirms it in a new login of the administrator.
hs_firewalld() {
	step 'the firewall step as root: firewalld goes on with SSH open and waits for a new login, which keeps the login of the key working'
	hs_offer 'Turn on the firewall firewalld.'
	tui_send Enter
	tui_wait 'Turn on the firewall firewalld?' 15
	tui_has 'If Docker runs' || fail "the question does not say what happens to Docker: $(tui_screen)"
	tui_send y
	hs_done
	hs_quit
	[ "$(docker exec "$host" systemctl is-active firewalld)" = active ] || fail 'firewalld is not active after the step'
	[ "$(docker exec "$host" systemctl is-enabled firewalld)" = enabled ] || fail 'firewalld does not start at boot after the step'
	docker exec "$host" firewall-cmd --list-services | grep -qw ssh || fail "firewalld does not let SSH in: $(docker exec "$host" firewall-cmd --list-all)"
	wait_for 'Docker to run again' 60 docker exec "$host" docker info
	out=$(hs_ssh "$hs_name") || fail "the key does not log $hs_name in with firewalld on: $out"
	if hs_fw_confirmed; then fail 'the firewall is confirmed before any new login'; fi

	step 'a new login of the administrator confirms the firewall in the page'
	# a login confirms only if it began after the change, and the start of a login is known to the second
	sleep 2
	hs_admin_setup
	tui_wait 'The firewall is on and SSH stays open on port' 30
	tui_send Enter
	tui_wait 'Confirm the firewall?' 10
	tui_send y
	tui_wait 'The change stays' 60
	wait_for 'the journal to show the firewall as confirmed' 30 hs_fw_confirmed
	tui_wait 'Optional: move SSH' 30
	hs_skip_all
	if tui_has 'Firewall: Security'; then fail "the closing list names the firewall although the step is done: $(tui_screen)"; fi
	hs_quit
}

# hs_firewalld_off checks that no firewall leads the host, as the image has firewalld off, and keeps what
# hs_firewalld_undo puts back.
hs_firewalld_off() {
	fwd_save
	[ "$(docker exec "$host" systemctl is-active firewalld 2>&1 || true)" != active ] || fail 'firewalld runs before the setup'
	hs_fwd_off=yes
}

# hs_firewalld_undo takes the firewall back through the journal and puts back what hs_firewalld_off found.
hs_firewalld_undo() {
	hs_undo firewall.enable
	[ "$(docker exec "$host" systemctl is-active firewalld 2>&1 || true)" != active ] || fail 'firewalld still runs after the undo'
	[ "$(docker exec "$host" systemctl is-enabled firewalld 2>&1 || true)" = disabled ] || fail 'firewalld starts at boot after the undo'
	fwd_restore
	docker_restart || fail 'cannot restart Docker after the undo'
	wait_for 'Docker to run after the undo' 60 docker exec "$host" docker info
	hs_fwd_off=
}

# hs_part_two_undo puts the host back as part 2 left it.
hs_part_two_undo() {
	hs_undo recipe.install
	hs_undo updates.auto-setup
	hs_undo firewall.open
	hs_undo firewall.containers
	hs_undo firewall.enable
	f2b_purge || fail 'cannot purge what fail2ban left'
	[ -n "$hs_recipes_was" ] || docker exec "$host" rm -f /etc/qhost/recipes.json
	packages_reset_updates || fail 'cannot reset the package source'
	fwp_restore
	# ufw keeps its empty chains and the jumps into them when it is off; drop them so the host is as found. Chain by
	# chain, because restoring a whole table would add base chains, such as INPUT of nat, that the host did not have.
	docker exec "$host" sh -ec 'for t in iptables ip6tables; do
		"$t" -S | grep -E "^-A [A-Z]+ .*-j ufw" | sed "s/^-A/-D/" | while read -r r; do eval "\"$t\" $r"; done
		for c in $("$t" -S | awk "/^-N ufw/ { print \$2 }"); do "$t" -F "$c"; done
		for c in $("$t" -S | awk "/^-N ufw/ { print \$2 }"); do "$t" -X "$c"; done
	done' || fail 'cannot remove the chains ufw left'
	[ "$(docker exec "$host" ufw status | head -n 1)" = 'Status: inactive' ] || fail 'ufw is not off after the undo'
	if docker exec "$host" test -e /etc/apt/apt.conf.d/52qhost-unattended-upgrades; then fail 'the undo left the file of the automatic updates'; fi
	[ "$(docker exec "$host" systemctl is-active fail2ban 2>&1 || true)" != active ] || fail 'fail2ban still runs after the undo'
}

# hs_prepare puts the host in the state a setup starts from: root has a password and the key of the section, as a
# provider leaves it, and the administrator-to-be has none. It keeps what hs_restore puts back. $1 names the log of the
# captured screens.
hs_prepare() {
	tui_log=$work/tui-$1-screens.log
	: >"$tui_log"
	hs_pw=Hs-$(openssl rand -hex 10)
	hs_root_pw=Hs-$(openssl rand -hex 10)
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
}

# hs_restore puts the host back as hs_prepare found it: what part 2 and the first part did is undone through the
# journal, the administrator is deleted with its home, and the password and keys of root are as before.
hs_restore() {
	if [ "$host_os" = debian ]; then hs_part_two_undo; elif [ -n "${hs_fwd_off:-}" ]; then hs_firewalld_undo; fi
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
	unset tui_user hs_rows
}

# hs_clear_change checks that the password of the new administrator is a pending change at its first login and clears it.
hs_clear_change() {
	[ "$(docker exec "$host" getent shadow "$hs_name" | cut -d: -f3)" = 0 ] || fail 'the new password is not pending a change at the first login'
	docker exec "$host" chage -d "$(date +%F)" "$hs_name" || fail 'cannot clear the pending change of the password'
}

# hs_test_login logs the administrator in with its key, in the background of the host, after the page began to wait.
hs_test_login() {
	# the login must begin after the wait does, and the start of a login is known to the second
	sleep 2
	docker exec -d "$host" ssh -i "$hs_dir/key" -o IdentitiesOnly=yes -o BatchMode=yes -o StrictHostKeyChecking=no \
		-o UserKnownHostsFile=/dev/null -o LogLevel=ERROR "$hs_name@127.0.0.1" 'sleep 300' || fail 'cannot start the test login'
	tui_wait "The login as $hs_name works" 30
}

# hs_check_secured checks the host after the hardening: the key logs the administrator in, root and the password do
# not, only keys are offered and the password of root is locked.
hs_check_secured() {
	out=$(hs_ssh "$hs_name") || fail "the key does not log $hs_name in after the setup: $out"
	if out=$(hs_ssh root); then fail 'the key logs root in after the setup'; fi
	if out=$(hs_ssh_password); then fail 'the password logs the administrator in after the setup'; fi
	hs_keys_only || fail "the server offers $(hs_methods) after the setup, not only keys"
	docker exec "$host" sshd -T | grep -qx 'permitrootlogin no' || fail 'sshd -T does not report permitrootlogin no'
	case $(hs_root_hash | cut -d: -f1) in '!'*) ;; *) fail 'the password of root is not locked' ;; esac
}

scenario_host_setup() {
	step 'root is the only account that can start: the administrator of the scenario has no SSH key, root has a password and a key'
	hs_prepare host-setup
	[ "$host_os" = debian ] || hs_firewalld_off

	step 'sudo qhost setup as root opens the page with every required step open and offers the setup file'
	hs_start 'sudo qhost setup'
	tui_wait 'Administrator with SSH key: open' 30
	tui_has 'Password of root locked: open' || fail "the page does not show the password of root as open: $(tui_screen)"
	tui_has_action 'p setup file' || fail "the page does not offer the setup file as an action: $(tui_screen)"
	tui_has 'Or press p and paste a setup file' || fail "the page does not point to the setup file: $(tui_screen)"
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
	hs_clear_change
	hs_password_offered || fail 'the server does not offer the password before the hardening'
	out=$(hs_ssh_password) || fail "the password of $hs_name does not log in before the hardening: $out"
	hs_test_login
	hs_quit

	step 'in that login sudo qhost setup hardens SSH'
	hs_admin_setup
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

	step 'skipping every offered optional step puts each on the closing list with its way'
	tui_wait 'The first setup is done' 30
	hs_skip_all
	hs_ways="'SSH port: Security > SSH' 'Firewall: Security > Firewall'"
	if [ "$host_os" = debian ]; then
		hs_ways="$hs_ways 'Automatic security updates: Host > Updates' 'Blocking of failed logins: Software, recipe fail2ban' 'Not part of this setup'"
	fi
	eval "set -- $hs_ways"
	for hs_way in "$@"; do
		tui_has "$hs_way" || fail "the closing list lacks '$hs_way': $(tui_screen)"
	done
	tui_has 'VPN' || fail "the closing list does not point to the VPN: $(tui_screen)"
	# the install section sets up the deploy service, so the purpose areas count as chosen and are not offered
	tui_has 'Parts of qhost: chosen' || fail "the page does not show the purpose areas as chosen: $(tui_screen)"
	if tui_has 'Parts of qhost: Platform'; then fail "the closing list names the purpose areas as open: $(tui_screen)"; fi
	hs_quit

	step 'the key logs the administrator in, while root and the password do not'
	hs_check_secured

	step 'a second start as root shows every required step as done'
	hs_start 'sudo qhost setup'
	tui_wait 'The first setup is done' 30
	for hs_row in "Administrator with SSH key: $hs_name" 'Login with the key tested: done' 'SSH: keys only, no login as root: done' 'Password of root locked: done'; do
		tui_has "$hs_row" || fail "the page lacks '$hs_row': $(tui_screen)"
	done
	hs_quit
	if [ "$host_os" = debian ]; then
		hs_start 'sudo qhost setup'
		hs_part_two
	else
		hs_start 'sudo qhost setup'
		hs_firewalld
	fi
	if grep -qF "$hs_pw" "$tui_log"; then fail 'the password of the administrator is on a captured screen'; fi

	step 'the host is put back as it was found'
	hs_restore
	log "scenario: sudo qhost setup made $hs_name the administrator with a key, SSH took keys only, root has a locked password and no login, and on Debian part 2 listed skipped steps as open and ran whole with a confirmed firewall, automatic updates and fail2ban"
}

# hs_setup_file writes the setup file of the section into its directory, as a person keeps it on their computer. The
# entry hs_unknown does not exist; the key, the password and the name of that entry are made for this run.
hs_setup_file() {
	hs_file=$hs_dir/setup.yaml
	hs_unknown=e2e-unknown-$(openssl rand -hex 3)
	hs_fw_port=18443 hs_fw_reason='e2e demo web'
	hs_pub=$(docker exec "$host" cat "$hs_dir/key.pub") || fail 'cannot read the public key'
	docker exec -i "$host" sh -c "cat >'$hs_file' && chmod 600 '$hs_file'" <<EOF2 || fail 'cannot write the setup file'
format: 1
admin:
  user: $hs_name
  keys: ["$hs_pub"]
  password: "$hs_pw"
ssh:
  harden: true
firewall:
  ports:
    - port: $hs_fw_port
      proto: tcp
      reason: "$hs_fw_reason"
updates:
  automatic: true
recipes: [fail2ban]
$hs_unknown: true
EOF2
}

# hs_file_unseen fails where the password of the setup file or the name of its unknown entry is on a captured screen
# (the password only), in a file under /etc or /var/lib/qhost* that qhost could have written, or in the journal of the host.
hs_file_unseen() {
	if grep -qF "$hs_pw" "$tui_log"; then fail 'the password of the file is on a captured screen'; fi
	docker exec "$host" journalctl --no-pager -n 1 >/dev/null 2>&1 || fail 'cannot read the journal of the host'
	for hs_secret in "$hs_pw" "$hs_unknown"; do
		hs_found=$(docker exec "$host" sh -c 'grep -rIlF -e "$1" /etc /var/lib/qhost* /var/tmp /tmp 2>/dev/null; true' sh "$hs_secret")
		[ -z "$hs_found" ] || fail "the setup file left '$hs_secret' in: $hs_found"
		if docker exec "$host" sh -c 'journalctl --no-pager 2>/dev/null | grep -qF -e "$1"' sh "$hs_secret"; then
			fail "the journal of the host holds '$hs_secret' of the setup file"
		fi
	done
}

scenario_host_setup_file() {
	if [ "$host_os" != debian ]; then
		log 'scenario: the setup file is proved on Debian only, as it sets up ufw and apt'
		return
	fi
	hs_rows=60 # the closing page is long
	step 'setup file: root is the only account that can start'
	hs_prepare host-setup-file
	hs_part_two_prepare
	hs_setup_file

	step 'setup file as root: the overview shows each entry, nothing runs before the confirmation, one y creates the administrator'
	hs_start "sudo qhost setup --file $hs_file"
	tui_wait 'Set up the host from the file?' 30
	tui_has '- admin: runs' || fail "the overview does not show the administrator as running: $(tui_screen)"
	tui_has "- $hs_unknown: does not fit" || fail "the overview does not show the unknown entry as not fitting: $(tui_screen)"
	if tui_has "$hs_pw"; then fail 'the password is on the screen'; fi
	hs_user_gone || fail 'the administrator exists before the confirmation'
	tui_send y
	hs_done
	tui_wait 'Test the login now' 15
	tui_wait 'To go on with your setup file' 15

	step 'setup file: a new login of the administrator makes the page go on'
	hs_clear_change
	hs_test_login
	hs_quit

	step 'setup file in that login: one y hardens SSH, locks root and turns ufw on, which waits for a new login'
	hs_admin_setup "--file $hs_file"
	tui_wait 'Set up the host from the file?' 30
	tui_has '- admin: done already' || fail "the overview does not show the administrator as done: $(tui_screen)"
	tui_send y
	hs_done
	tui_wait 'To go on with your setup file' 20
	hs_quit
	hs_ufw_active || fail 'ufw is not active after the step'
	hs_check_secured

	step 'setup file in a new login: the file waits, the confirmation keeps ufw, and one y runs the rest'
	# a login confirms only if it began after the change, and the start of a login is known to the second
	sleep 2
	hs_admin_setup "--file $hs_file"
	tui_wait 'Your setup file waits' 30
	tui_send Enter
	tui_wait 'Confirm the firewall?' 10
	tui_send y
	tui_wait 'Set up the host from the file?' 60
	wait_for 'the journal to show the firewall as confirmed' 30 hs_fw_confirmed
	tui_send y
	tui_wait 'Done: ' 240
	tui_send Enter

	step 'setup file: the page lists the unknown entry and the SSH port as open, and every step is done'
	tui_wait 'Not done by the setup file' 30
	tui_has "Entry $hs_unknown" || fail "the list of open points lacks the unknown entry: $(tui_screen)"
	tui_has 'SSH port: Security > SSH' || fail "the list of open points lacks the SSH port: $(tui_screen)"
	hs_quit
	hs_ufw_ssh_open || fail "ufw does not let SSH in: $(docker exec "$host" ufw status)"
	docker exec "$host" ufw status | grep -F "$hs_fw_port/tcp" | grep -qF "$hs_fw_reason" ||
		fail "ufw does not hold the port $hs_fw_port with its reason: $(docker exec "$host" ufw status)"
	docker exec "$host" test -f /etc/apt/apt.conf.d/52qhost-unattended-upgrades || fail 'the step wrote no file for the automatic updates'
	[ "$(docker exec "$host" systemctl is-active apt-daily-upgrade.timer)" = active ] || fail 'the timer of the automatic updates does not run'
	[ "$(docker exec "$host" systemctl is-active fail2ban)" = active ] || fail 'fail2ban does not run after the step'

	step 'setup file: the password is on no screen, in no file of qhost and in no journal, and qhost kept no copy of the file'
	hs_file_unseen
	docker exec "$host" test -f "$hs_file" || fail 'the setup file is gone'

	step 'setup file: the host is put back as it was found'
	hs_restore
	log "scenario: sudo qhost setup --file ran the file in three logins, created $hs_name with its key, hardened SSH, locked root, turned ufw on with port $hs_fw_port and its reason, set up the automatic updates and fail2ban, listed the unknown entry and the SSH port as open, and kept neither the file nor its password"
}

# hs_recipes_diagnose logs what shows why the recipes of the setup file did not all run.
hs_recipes_diagnose() {
	log 'scenario: the recipes of the setup file did not behave as expected; their diagnosis follows'
	log "scenario: screen: $(tui_screen 2>&1)"
	log "scenario: software: $(as_admin 'qhost software list --output table 2>&1')"
	log "scenario: journal: $(as_admin 'sudo qhost host journal --output table 2>&1' | cut -c 1-200)"
	log "scenario: containers: $(docker exec "$host" docker ps -a --format '{{.Names}} {{.Image}} {{.Status}}' 2>&1)"
	log "scenario: runs: $(qd stack runs traefik)"
	for hs_run in $(qd stack runs traefik | grep -o '[0-9]\{8\}T[0-9]\{6\}Z-[0-9a-f]\{8\}' | head -n 3); do
		log "scenario: log of the run $hs_run: $(qd stack log "$hs_run" | tail -n 60)"
	done
	log "scenario: log of Traefik: $(docker exec "$host" docker logs --tail 40 traefik-traefik-1 2>&1)"
	log "scenario: ufw: $(docker exec "$host" ufw status 2>&1)"
	log "scenario: journal of the deploy service: $(docker exec "$host" journalctl -u qhost-deploy -n 40 --no-pager 2>&1)"
}

scenario_host_setup_recipes() {
	if [ "$host_os" != debian ]; then
		log 'scenario: the recipes of a setup file are proved on Debian only, as the ports need ufw'
		return
	fi
	step 'setup file with recipes: an unknown recipe is refused by its name'
	hs_main_host=$host
	docker_nodocker_start
	trap 'hs_recipes_diagnose' EXIT
	tui_log=$work/tui-host-setup-recipes-screens.log
	: >"$tui_log"
	hs_rows=90
	hs_file=/root/e2e-recipes.yaml
	if out=$(printf 'format: 1\nrecipes: [docker, nginx]\n' | docker exec -i "$host" qhost profile check --setup 2>&1); then fail "an unknown recipe was accepted: $out"; fi
	printf '%s' "$out" | grep -q 'nginx.* is not a recipe' || fail "the refusal does not name the recipe: $out"

	step 'setup file with recipes: one y installs Docker, then Traefik with the deploy service, and opens the ports 80 and 443'
	docker exec "$host" ufw --force enable >/dev/null 2>&1 || fail 'ufw could not be turned on'
	printf 'format: 1\nfirewall:\n  ports:\n    - {port: 80, reason: e2e web}\n    - {port: 443, reason: e2e web}\nrecipes: [traefik, docker]\n' |
		docker exec -i "$host" sh -c "cat >'$hs_file' && chmod 600 '$hs_file'" || fail 'cannot write the setup file'
	# The file server for download.docker.com holds port 443, which Traefik publishes: it goes once Docker is installed.
	docker exec -d "$host" sh -c 'until dpkg-query -W -f "\${Status}" docker-compose-plugin 2>/dev/null | grep -q "install ok installed"; do sleep 0.2; done
		pkill -f "e2e-fakes fil[e]s"'
	hs_start "sudo qhost setup --file $hs_file"
	tui_wait 'Set up the host from the file?' 60
	tui_has '- recipes: runs' || fail "the overview does not show the recipes as running: $(tui_screen)"
	tui_send y
	tui_wait 'Done: ' 420
	tui_send Enter
	tui_wait 'Not done by the setup file' 60
	if tui_has 'Entry recipes' || tui_has 'Software > Recipes ('; then fail "the page lists a recipe as open: $(tui_screen)"; fi
	hs_quit
	for hs_recipe in docker traefik; do
		[ "$(software_status "$hs_recipe")" = installed ] || fail "software list shows $(software_status "$hs_recipe") for $hs_recipe, want installed"
	done
	[ "$(docker exec "$host" systemctl is-active qhost-deploy)" = active ] || fail 'the deploy service does not run after the setup file'
	wait_for 'the Traefik stack to run' 180 rt_stack_running traefik
	for hs_port in 80 443; do
		docker exec "$host" ufw status | grep -E "^$hs_port/tcp " | grep -qF 'e2e web' || fail "ufw does not hold the port $hs_port with its reason: $(docker exec "$host" ufw status)"
	done

	step 'shipped profiles: the base and the role Traefik are chosen in the interface of an administrator and run after one y'
	hs_profile_pw=Hs-$(openssl rand -hex 10)
	docker exec "$host" sh -ec "useradd -m -s /bin/bash -G sudo,qhost '$hs_name' && printf '%s:%s\\n' '$hs_name' '$hs_profile_pw' | chpasswd &&
		install -d -m 700 -o '$hs_name' /home/$hs_name/.ssh &&
		ssh-keygen -q -t ed25519 -N '' -C e2e-profile -f /tmp/e2e-profile-key && install -m 600 -o '$hs_name' /tmp/e2e-profile-key.pub /home/$hs_name/.ssh/authorized_keys &&
		rm -f /tmp/e2e-profile-key /tmp/e2e-profile-key.pub" || fail 'cannot make the administrator of the profile steps'
	packages_provide_updates || fail 'cannot refresh the local package source'
	hs_start "su $hs_name -c \"sudo qhost setup\""
	tui_wait "[sudo] password for $hs_name" 30
	tui_type "$hs_profile_pw"
	tui_send Enter
	tui_wait 'P shipped profile' 60
	tui_send P
	tui_wait 'Setup from a profile of qhost' 15
	# Base secure-base is preselected; the role steps from None to Traefik.
	tui_send Tab Right
	tui_send F2
	tui_wait 'Set up the host from the profiles?' 60
	tui_has 'What the profiles ask for:' || fail "the overview does not name the profiles: $(tui_screen)"
	if tui_has 'Setup from a file' || tui_has 'the setup file'; then fail "the overview of a shipped profile speaks of a file: $(tui_screen)"; fi
	tui_send y
	tui_wait 'Done: ' 420
	tui_send Enter
	hs_quit
	docker exec "$host" test -e /etc/ssh/sshd_config.d/00-qhost-hardening.conf || fail 'the base did not harden SSH'
	docker exec "$host" passwd -S root | grep -q '^root L' || fail 'the base did not lock the password of root'
	docker exec "$host" ufw status | grep -E '^22/tcp ' | grep -qF 'SSH' || fail "ufw does not hold the port 22 with its reason: $(docker exec "$host" ufw status)"
	[ "$(docker exec "$host" systemctl is-active fail2ban)" = active ] || fail 'fail2ban does not run after the base'

	step 'setup file with recipes: the second host goes'
	trap - EXIT
	docker rm -f -v "$host" >/dev/null
	docker volume rm "$host-docker" "$host-containerd" >/dev/null
	host=$hs_main_host
	unset tui_user hs_rows
	log 'scenario: a setup file installed Docker and Traefik with the deploy service and opened the ports 80 and 443, and the shipped base and role Traefik hardened SSH, opened the port 22 and installed fail2ban'
}
