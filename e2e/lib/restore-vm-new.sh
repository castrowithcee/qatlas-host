#!/bin/sh
# The new server of restore-vm.sh: its first setup, the restore over the command line in the order of
# 'sudo qhost backup restore-host --help', the restart and what has to hold after it.
# Sourced by restore-vm.sh; defines only functions and constants.

# new_first_setup makes the new server what the first setup of qhost leaves: an administrator with a key and a password,
# who takes over from root, SSH with keys only and a firewall, each with the action that the page of the setup runs.
new_first_setup() {
	install_qhost
	ssh-keygen -q -t ed25519 -N '' -C "$admin" -f "$work/keys/admin"
	admin_pass=$(new_secret)
	keep_secret "$admin_pass"
	jq -nc --arg p "$admin_pass" --arg k "$(cat "$work/keys/admin.pub")" '{password: $p, keys: [$k]}' |
		need 'the administrator' "qhost --output json host apply user.create $admin admin --confirm" stdin
	# The first login asks for a new password in a dialog, and sudo for the password: a person answers both.
	need 'the first login of the administrator' "chage -d \$(date +%F) $admin && echo '$admin ALL=(ALL) NOPASSWD: ALL' >/etc/sudoers.d/91-$admin &&
		chmod 440 /etc/sudoers.d/91-$admin && id -u $admin"
	[ "$out" = "$own_number" ] || fail "the administrator has the number $out, not that of the old account $own_user"
	ssh_host new-setup "$admin" "$work/keys/admin" "$prefix-new"
	ssh_host new-restored "$admin" "$work/keys/admin" "$prefix-old"
	ssh_host new-shop "$own_user" "$work/keys/shop" "$prefix-old"
	vm_ssh=new-setup vm_sudo=1
	change ssh.harden
	ssh_reloaded
	need 'reading the state of root' 'passwd -S root'
	case $out in 'root L'*) ;; *) change user.lock root ;; esac
	if ssh -n -F "$work/ssh_config" new true 2>/dev/null; then fail 'root still logs in after the first setup'; fi
	change firewall.enable
	confirm "$change_id"
	# What SELinux does belongs to a server, so its administrator sets it, not the restore.
	case $os in rocky*) need 'the SELinux support of Docker' "mkdir -p /etc/docker && echo '{\"selinux-enabled\": true}' >/etc/docker/daemon.json" ;; esac
	log 'the new server has its administrator, SSH with keys only and a firewall'
}

# new_state prints what the restore must leave as it is: the identity, the disks, the network, the name and what
# cloud-init wrote.
new_state() {
	vm 'find /etc/machine-id /etc/fstab /etc/hostname /etc/cloud /etc/netplan /etc/network /etc/systemd/network \
		/etc/NetworkManager/system-connections /etc/sysconfig/network-scripts /etc/ssh/sshd_config.d/50-cloud-init.conf \
		/etc/ssh/sshd_config.d/00-qhost-hardening.conf /etc/sudoers.d/90-cloud-init-users -type f -exec sha256sum {} + 2>/dev/null | sort -k 2; uname -n'
}

new_failed() { vm 'systemctl list-units --failed --plain --no-legend --no-pager | cut -d " " -f 1 | sort'; }

# labels prints what of the restored places has another SELinux type than the policy sets for it. restorecon also names, as
# "not reset", files with a type for containers and another user than the rule; new_confined checks those of the stacks.
labels() {
	vm "for p in /home /srv /usr/local /etc/cron.d /etc/sysctl.d /etc/systemd/system /etc/hosts /etc/ssh /etc/pki/ca-trust /etc/fail2ban /etc/docker \
		/etc/qhost /etc/qhost-deploy /etc/yum.repos.d /etc/pki/rpm-gpg /var/spool/cron /var/lib/qhost /var/lib/qhost-deploy \
		/var/lib/qhost-control /var/lib/qhost-control-propose; do [ ! -e \$p ] || restorecon -n -v -R \$p; done 2>&1 | grep -v '^$stacks.* not reset as customized by admin to ' | sort"
}

new_baseline() {
	new_state >"$work/state"
	[ "$(wc -l <"$work/state")" -gt 4 ] || fail "the state of the new server cannot be read: $(cat "$work/state")"
	log "of the new server stays: $(awk 'NF > 1 { print $2 }' "$work/state" | tr '\n' ' ')"
	new_machine_id=$(vm 'cat /etc/machine-id')
	[ "$new_machine_id" != "$old_machine_id" ] || fail 'both servers have the same machine ID'
	new_failed >"$work/failed"
	# What the deploy service makes in its own folder has the types that it has on the old server, which was never restored.
	case $os in rocky*) { labels && grep -E '^Would relabel /var/lib/qhost-deploy/' "$work/old-labels"; true; } >"$work/labels" ;; esac
	if vm 'command -v tree' >/dev/null; then fail 'the own package is on the new server before the restore'; fi
	if own_outside >/dev/null 2>&1; then fail 'the own service answers before the restore'; fi
}

# new_target connects the target of the old server with its key and starts the guided restore from its snapshot.
new_target() {
	need 'installing restic' 'qhost --output json software install restic --confirm'
	add_target --existing "$(printf 'Key of the backups in the repository\t%s' "$repository_key")"
	need 'the snapshots of the target' "qhost --output json backup target snapshots $target --confirm"
	snapshot=$(printf '%s' "$out" | jq -r '.snapshots[0].id // empty')
	[ -n "$snapshot" ] || fail "the target shows no snapshot: $out"
	need 'starting the restore' "qhost backup restore-host start $target $snapshot"
	need 'the comparison' "qhost --output json backup compare $target $snapshot"
	log "possible conflicts: $(printf '%s' "$out" | jq -c '[.. | objects | select(.level? == "possible-conflict") | .text]')"
	need 'marking the steps without a change' 'qhost backup restore-host done compare old-server-off'
}

# restore lists the entries of the step $1 and runs it with the further options $2; $3 answers the question that it asks at a terminal.
# $out holds the result of each entry then and $change_id the change that waits for a confirmation.
restore() {
	step=$1
	log "restore-$step"
	need "the list of restore-$step" "qhost --output json backup restore-$step $target $snapshot --list ${2:-}"
	planned=$(printf '%s' "$out" | jq -r '[.[] | select(.selected == "yes") | .id] | join(" ")')
	if [ -n "${3:-}" ]; then
		asked "qhost --output json backup restore-$step $target $snapshot ${2:-} --confirm" "$3"
	else
		need "restore-$step" "qhost --output json backup restore-$step $target $snapshot ${2:-} --confirm"
	fi
	change_id=$(sed -n "s/.*sudo qhost host confirm \([^ ']*\)'.*/\1/p" "$work/err" | head -n 1)
	missed=$(printf '%s' "$out" | jq -r --arg planned "$planned" '[.[] | select(.status == "skipped") | select(.id as $id | $planned | split(" ") | index($id)) | .id + ": " + .reason] | join(" | ")')
	log "restore-$step: $(printf '%s' "$out" | jq -c 'group_by(.status) | map({(.[0].status): length}) | add')${missed:+, not brought although chosen: $(printf '%s' "$missed" | mask)}"
}

# brought fails unless each entry $@ of the last step came back or was there.
brought() {
	for entry in "$@"; do
		printf '%s' "$out" | jq -e --arg id "$entry" '[.[] | select(.id == $id)][0].status | . == "applied" or . == "present"' >/dev/null ||
			fail "restore-$step did not bring $entry back: $(printf '%s' "$out" | jq -c --arg id "$entry" '[.[] | select(.id == $id)]')"
	done
}

new_restore() {
	restore packages
	case $os in rocky*) brought package:tree package:git-core ;; *) brought package:tree package:git ;; esac
	restore recipes
	brought recipe:docker docker:daemon.json recipe:fail2ban recipe:restic
	pull_images "$db_image" "$app_image"
	restore accounts "--add keys:$own_user"
	brought "user:$own_user" "keys:$own_user"
	restore data
	brought "/home/$own_user" /srv/e2e-own "$stacks" /usr/local/bin
	restore services "--add $ca_folder/e2e-own-ca.crt"
	brought /etc/systemd/system/e2e-own.service /etc/cron.d/e2e-own /etc/sysctl.d/90-e2e-own.conf /etc/hosts "$ca_folder/e2e-own-ca.crt"
	restore qhost '' "$(printf 'Passphrase of the vault of the old server\t%s' "$vault_pass")"
	brought /var/lib/qhost /var/lib/qhost/vault
	restore deploy
	brought engine:system "source:system:$stacks"
	restore stacks
	brought "stack:system/$stack"

	restore firewall
	brought "$own_port/tcp"
	[ -n "$change_id" ] || fail "restore-firewall names no change to confirm: $(cat "$work/err")"
	confirm "$change_id"
	restore ssh
	brought host-keys setting:MaxSessions
	[ -n "$change_id" ] || fail "restore-ssh names no change to confirm: $(cat "$work/err")"
	# From here on the server has to show the SSH key of the old one.
	vm_ssh=new-restored
	confirm "$change_id"
	restore stations
	brought "station:$station_id"
	need 'switching the regular backup on' "qhost backup enable $target --confirm"
	check 'the doctor reports no error before the restart' doctor_clean
	need 'marking the doctor as run' 'qhost backup restore-host done doctor'
}

doctor_clean() {
	vm 'qhost --output json doctor 2>/dev/null; true' >"$work/doctor.json"
	jq -c '[.[] | select(.severity == "error" or .severity == "warning") | {id, severity, subject, cause}]' "$work/doctor.json"
	jq -e 'length > 0 and all(.[]; .severity != "error")' "$work/doctor.json" >/dev/null
}

new_boots() {
	vm 'systemctl is-system-running; systemctl is-active emergency.target rescue.target; systemctl get-default' || true
	! vm 'systemctl is-active -q emergency.target || systemctl is-active -q rescue.target' &&
		vm 'case $(systemctl is-system-running) in running | degraded) ;; *) exit 1 ;; esac'
}

new_nothing_failed() {
	new_failed >"$work/failed.now"
	! grep -vxF -f "$work/failed" "$work/failed.now"
}

new_unchanged() {
	new_state >"$work/state.now"
	diff "$work/state" "$work/state.now"
}

new_network() {
	vm "grep -hx '$mac_new' /sys/class/net/*/address && ip -4 route show default | grep . && getent hosts download.docker.com"
}

# new_trusts fails unless the bundle of the system holds the own authority. A line of its body stands for it.
new_trusts() { vm "grep -xF '$(sed -n 3p "$work/own/ca.crt")' $ca_bundle"; }

new_owner() {
	vm "[ \"\$(stat -c '%U:%G %a' /home/$own_user/notes.txt /srv/e2e-own/tls/server.key | sort -u)\" = '$own_user:$own_user 600' ] && grep -x notes /home/$own_user/notes.txt &&
		[ \$(id -u $own_user) != $own_number ] && [ \$(stat -c %u /srv/e2e-own/www) = \$(id -u $own_user) ]"
}

# new_stack fails unless the stack runs with what the old server had in its database and its folder and writes both.
new_stack() {
	soon 180 "[ \$(docker ps -q --filter label=com.docker.compose.project=$stack --filter health=healthy | wc -l) = 1 ]" &&
		sql 'select note from ledger' | grep -x 'kept in the database' &&
		vm "grep -x 'kept in the folder' $stacks/$stack/data/note.txt" &&
		sql "insert into ledger values ('written on the new server'); select count(*) from ledger where note like 'written%'" &&
		new_since=$(vm 'date +%s') && soon 60 "[ \$(cat $stacks/$stack/data/beat) -gt $new_since ]"
}

new_cron() {
	new_since=$(vm 'date +%s') && soon 130 "[ \$(cat /srv/e2e-own/tick) -ge $new_since ]"
}

new_ssh() {
	vm 'sshd -T' >"$work/sshd"
	for line in 'maxsessions 12' 'permitrootlogin no' 'passwordauthentication no' 'port 22'; do
		grep -x "$line" "$work/sshd" || return 1
	done
}

new_complete() {
	vm 'qhost --output json backup restore-host 2>/dev/null' >"$work/progress.json"
	jq -c '[.steps[] | {id, state, counts}]' "$work/progress.json"
	jq -e 'all(.steps[]; .state == "done")' "$work/progress.json" >/dev/null
}

new_same_labels() {
	labels >"$work/labels.now"
	! grep -vxF -f "$work/labels" "$work/labels.now"
}

# new_confined fails unless Docker runs with its SELinux support and both containers of the stack as container_t, in a
# folder that a permanent rule labels for containers.
new_confined() {
	vm 'docker info --format "{{.SecurityOptions}}"' | grep selinux &&
		vm "docker inspect --format '{{.ProcessLabel}}' \$(docker ps -q --filter label=com.docker.compose.project=$stack)" >"$work/confined" &&
		[ "$(grep -c ':container_t:' "$work/confined")" = 2 ] &&
		vm 'semanage fcontext -l -C' | grep -F "$stacks(/.*)?" | grep container_file_t &&
		vm "stat -c %C $stacks $stacks/$stack/data/beat" >"$work/confined" &&
		[ "$(grep -c ':container_file_t:' "$work/confined")" = 2 ]
}

# new_checks are what has to hold after the restart, which nobody touched since.
new_checks() {
	check 'the server starts without the emergency mode' new_boots
	check 'no unit failed that did not fail before the restore' new_nothing_failed
	check 'the administrator of the new server logs in with the new key' vm true
	check 'the account of the old server logs in with the old key' env ssh -n -F "$work/ssh_config" new-shop true
	check 'the network is that of the new server' new_network
	check 'the machine ID, the disks, the name, the network and cloud-init are those of the new server' new_unchanged
	check 'the disk of the old server is not in /etc/fstab' vm "! grep -F '$own_uuid' /etc/fstab"
	check 'SSH keeps its hardening and has the setting of the old server' new_ssh
	check 'the own package is there' vm 'command -v tree'
	check 'the kernel value is that of the old server' is "$own_ttl" 'cat /proc/sys/net/ipv4/ip_default_ttl'
	check 'the files belong to the account by its name' new_owner
	check 'the bundle of the system holds the own authority' new_trusts
	check 'the own service answers over HTTPS with the own authority and the own line in /etc/hosts' \
		soon 60 "curl -fsS https://$own_name:$own_port/ | grep -x '$own_page'"
	check 'the port of the own service is open' own_outside
	check 'the job of cron runs' new_cron
	check 'fail2ban runs with the setting of the old server' vm 'grep -x "maxretry = 7" /etc/fail2ban/jail.d/qhost.local && fail2ban-client status sshd'
	check 'the vault opens by itself' vault_open
	check 'the channel is there' vm "qhost notify list | grep '^$channel '"
	check 'the stack runs with its data and writes again' new_stack
	check 'the control station reads the server' station_reads
	check 'the doctor reports no error' doctor_clean
	case $os in
	rocky*)
		check 'SELinux enforces' is Enforcing getenforce
		check 'Docker and the stack run confined' new_confined
		check 'the restored files have the types of their places' new_same_labels
		;;
	esac
}

scenario_new() {
	port=$ssh_port vm_mac=$mac_new
	boot new 4096 "hostfwd=tcp:127.0.0.1:$own_forward-:$own_port"
	prepare_server
	new_first_setup
	new_baseline
	new_target
	new_restore
	reboot_vm
	new_checks
	run_backup
	check 'the restore is complete' new_complete
	check 'no unit failed after the backup' new_nothing_failed
	read_denials
}
