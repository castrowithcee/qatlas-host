#!/bin/sh
# The regular backup of selinux-vm.sh: under SELinux its unit and that of the weekly check run without a denial.
# Sourced by selinux-vm.sh; defines only functions and constants.

# The folder on the host that takes the backups, outside everything the backup saves.
backup_repo=/var/qhost-selinux-backup

# check_regular_backup installs restic with its recipe, which takes it from EPEL, switches the regular backup on to a
# folder of the host, runs it and the weekly check through their units, and requires the package list and the
# description of the host, with its packages and firewall, in the snapshot. The backup is switched off again; a denial
# of any of these steps fails the run in check_avc.
check_regular_backup() {
	log 'installing the recipe restic in the VM'
	out=$(vm 'qhost --output json software install restic --confirm 2>&1') || fail "software install restic failed: $out"
	# The key of the target is shown once and confirmed by its last group at a terminal.
	out=$(printf 'Type the last group of the key\t@last-group\n' | (umask 077 && python3 "$here/lib/answer.py" 240 \
		ssh -tt -F "$work/ssh_config" vm "qhost backup target add e2e-selinux local path=$backup_repo --confirm" 2>&1)) ||
		fail "backup target add failed: $out"
	key=$(printf '%s\n' "$out" | tr -d '\r' | sed -n 's/^ \{4\}\([a-z0-9]\{4\}\(-[a-z0-9]\{4\}\)*\)$/\1/p' | head -n 1)
	[ -n "$key" ] || fail 'backup target add shows no key'
	out=$(vm 'qhost backup enable e2e-selinux --confirm 2>&1') || fail "backup enable failed: $out"

	# Both units are oneshot, so the start returns when the run ended.
	vm 'systemctl start qhost-backup.service' ||
		fail "the regular backup failed: $(vm 'journalctl --no-pager -n 60 -u qhost-backup.service' 2>&1)"
	out=$(vm 'qhost --output json backup status 2>&1') || fail "backup status failed: $out"
	{ printf '%s' "$out" | grep -q '"last_result": *"ok"' && printf '%s' "$out" | grep -q '"last_dumps_failed": *""'; } ||
		fail "the regular backup did not end well: $out
$(vm 'journalctl --no-pager -n 60 -u qhost-backup.service' 2>&1)"
	saved=/var/cache/qhost-backup/host
	for f in packages.txt host.json; do
		printf '%s' "$key" | vm_in "RESTIC_PASSWORD=\$(cat) restic --no-cache -r $backup_repo dump latest $saved/$f" >"$work/$f" ||
			fail "the snapshot holds no $f"
	done
	grep -q '^bash-' "$work/packages.txt" || fail "the package list in the snapshot does not name bash: $(head -n 5 "$work/packages.txt")"
	python3 -c '
import json, sys
d = json.load(open(sys.argv[1]))
firewall = d["network"].get("firewall") or {}
if not d["software"].get("chosen_packages") or firewall.get("tool") != "firewalld" or not firewall.get("rules"):
    sys.exit("packages or firewall missing: " + json.dumps([d["software"].get("chosen_packages"), firewall, d["unavailable"]]))
' "$work/host.json" || fail 'host.json in the snapshot lacks the packages or the firewall'

	vm 'systemctl start qhost-backup-check.service' ||
		fail "the weekly check failed: $(vm 'journalctl --no-pager -n 60 -u qhost-backup-check.service' 2>&1)"
	out=$(vm 'qhost --output json backup status 2>&1') || fail "backup status failed: $out"
	printf '%s' "$out" | grep -q '"check_result": *"ok"' ||
		fail "the weekly check did not end well: $out
$(vm 'journalctl --no-pager -n 60 -u qhost-backup-check.service' 2>&1)"
	out=$(vm 'qhost backup disable --confirm 2>&1') || fail "backup disable failed: $out"
	log 'the regular backup and its weekly check ran, and the snapshot holds the package list and the description'
}
