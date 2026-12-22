#!/bin/sh
# Helpers of restore-vm.sh: commands that have to succeed, checks that are counted, the SFTP target and the control
# station on this machine, the preparation of either server and what shows why a run failed.
# Sourced by restore-vm.sh, which sets the names of the scenario; defines only functions and constants.

# mask takes the secrets of the run out of its standard input.
mask() {
	awk -v file="$work/secrets" 'BEGIN { while ((getline line <file) > 0) if (line != "") secret[++n] = line }
		{ for (i = 1; i <= n; i++) while (p = index($0, secret[i])) $0 = substr($0, 1, p - 1) "(hidden)" substr($0, p + length(secret[i])); print }'
}

keep_secret() { printf '%s\n' "$1" >>"$work/secrets"; }

new_secret() { printf 'e2e-%s\n' "$(openssl rand -hex 12)"; }

# need runs the command $2 in the VM, which has to succeed, and sets $out to its standard output; $1 says what it does.
# The standard input goes to the command when there is a third argument.
need() {
	if [ -n "${3:-}" ]; then
		out=$(vm_in "$2" 2>"$work/err") && return 0
	else
		out=$(vm "$2" 2>"$work/err") && return 0
	fi
	fail "$1 failed in the VM $vm_name: $2
$out
$(tail -n 60 "$work/err")"
}

# check runs a command and counts it when it fails, so that one run shows every check that does.
check() {
	what=$1
	shift
	if ("$@") >"$work/check.out" 2>&1; then
		log "right: $what"
	else
		wrong=$((wrong + 1))
		log "WRONG: $what: $(tail -n 30 "$work/check.out" | mask)"
	fi
}

# soon runs the command $2 in the VM until it succeeds, at most $1 seconds.
soon() {
	soon_end=$(($(date +%s) + $1))
	until vm "$2"; do
		[ "$(date +%s)" -lt "$soon_end" ] || return 1
		sleep 2
	done
}

# is fails unless the command $2 in the VM prints $1.
is() {
	is_got=$(vm "$2" 2>&1) || true
	[ "$is_got" = "$1" ] || {
		printf 'got %s, want %s\n' "$is_got" "$1"
		return 1
	}
}

# change applies the action $* of qhost and sets $change_id to its journal entry.
change() {
	need "the change $1" "qhost --output json host apply $* --confirm"
	change_id=$(printf '%s' "$out" | tr -d ' \n' | sed -n 's/.*"journal_id":"\([^"]*\)".*/\1/p')
	[ -n "$change_id" ] || fail "the change $1 names no journal entry: $out"
}

# confirm confirms the change $1 in a new login with a terminal, which the confirmation asks for.
confirm() {
	# The start of a login is known to the second.
	sleep 3
	out=$(ssh -tt -F "$work/ssh_config" "${vm_ssh:-$vm_name}" "$(vm_line "qhost host confirm $1")" </dev/null 2>&1) ||
		fail "a new login cannot confirm the change $1: $out"
}

# answered runs a command on this machine in a terminal and answers its questions from the standard input, see
# answer.py. What the terminal showed is in $work/terminal, which can hold a secret that is shown once.
answered() {
	(umask 077 && python3 "$here/lib/answer.py" 240 "$@" >"$work/terminal" 2>&1)
}

# ssh_reloaded waits for SSH after a reload, within which it starts anew and answers no login for a moment.
ssh_reloaded() {
	sleep 1
	wait_vm 'SSH after its reload' 30 true
}

# asked runs the command $1, which asks for a secret of the vault, at a terminal of the VM and answers with $2, which
# holds the questions with their answers. $out is its standard output, which never reaches the terminal.
asked() {
	printf '%s\n' "$2" | answered ssh -tt -F "$work/ssh_config" "${vm_ssh:-$vm_name}" "$(vm_line "umask 077; $1 >/root/e2e-asked")" ||
		fail "$1 failed: $(shown)"
	need "the result of $1" 'cat /root/e2e-asked && rm /root/e2e-asked'
}

shown() { tr -d '\r' <"$work/terminal"; }

# start_target starts the SFTP server of the backups on this machine, as the user of the run and for that user only. A VM
# reaches it at 10.0.2.2, the address of this machine in the network of QEMU.
start_target() {
	target_dir=$work/target target_port=$(free_port)
	mkdir -m 700 "$target_dir"
	ssh-keygen -q -t ed25519 -N '' -C e2e-target -f "$target_dir/host"
	ssh-keygen -q -t ed25519 -N '' -C e2e-backup -f "$target_dir/login"
	cat >"$target_dir/sshd_config" <<EOF
Port $target_port
ListenAddress 127.0.0.1
HostKey $target_dir/host
PidFile $target_dir/sshd.pid
AuthorizedKeysFile $target_dir/login.pub
StrictModes no
UsePAM no
PasswordAuthentication no
KbdInteractiveAuthentication no
Subsystem sftp internal-sftp
ForceCommand internal-sftp
EOF
	sshd=$(command -v sshd || echo /usr/sbin/sshd)
	"$sshd" -f "$target_dir/sshd_config" -E "$target_dir/log" || fail "cannot start the SFTP server: $(cat "$target_dir/log")"
}

stop_target() {
	[ -f "$work/target/sshd.pid" ] || return 0
	kill "$(cat "$work/target/sshd.pid")" 2>/dev/null || true
}

# add_target connects the target in the VM with the further options $1; $2 holds the questions with their answers.
add_target() {
	need 'bringing the SSH key of the target' 'umask 077; cat >/root/e2e-target-key' stdin <"$target_dir/login"
	if printf '%s\n' "$2" | answered ssh -tt -F "$work/ssh_config" "${vm_ssh:-$vm_name}" "$(vm_line "qhost backup target add $target sftp \
		host=10.0.2.2 port=$target_port user=$(id -un) auth=key path=$target_dir/repository --ssh-key-file /root/e2e-target-key $1 --confirm")"; then
		need 'removing the SSH key of the target' 'rm /root/e2e-target-key'
		return 0
	fi
	shown_key
	fail "backup target add failed: $(shown)
the SFTP server: $(tail -n 20 "$target_dir/log")"
}

# shown_key keeps the key that backup target add showed.
shown_key() {
	repository_key=$(shown | sed -n 's/^ \{4\}\([a-z0-9]\{4\}\(-[a-z0-9]\{4\}\)*\)$/\1/p' | head -n 1)
	[ -z "$repository_key" ] || keep_secret "$repository_key"
}

# station runs qhost $1 on this machine as the control station of a person, which keeps its state in $work/station.
# The standard input answers the questions.
station() {
	answered env HOME="$work/station" sh -c "'$work/qhost' $1"
}

# couple_station couples that station with the VM. The token names port 22 of the VM; this machine reaches it through the
# forward of QEMU, as behind a router, so the port in the token is replaced.
couple_station() {
	(cd "$root" && CGO_ENABLED=0 GOPROXY=off GOTOOLCHAIN=local go build -trimpath -o "$work/qhost" .) || fail 'cannot build qhost for the control station'
	mkdir -m 700 "$work/station"
	station_pass=$(new_secret)
	keep_secret "$station_pass"
	need 'the invitation of the control station' "qhost control invite --id $station_id --keep-backup-keys=false --address 127.0.0.1 --confirm --output json"
	token=$(printf '%s' "$out" | jq -r '.token // empty')
	[ -n "$token" ] || fail 'the invitation shows no token'
	keep_secret "$token"
	(umask 077 && printf '%s\n' "$token" | python3 -c '
import base64, json, sys
prefix = "qhost-pair-"
body = sys.stdin.read().strip().removeprefix(prefix)
token = json.loads(base64.urlsafe_b64decode(body + "=" * (-len(body) % 4)))
token["port"] = int(sys.argv[1])
print(prefix + base64.urlsafe_b64encode(json.dumps(token).encode()).decode().rstrip("="))
' "$port" >"$work/station/token")
	keep_secret "$(cat "$work/station/token")"
	coupled=yes
	printf 'New passphrase\t%s\nRepeat it\t%s\n' "$station_pass" "$station_pass" |
		station "control redeem --stdin <'$work/station/token'" || coupled=no
	keep_secret "$(shown | sed -n 's/^Recovery key: *//p')"
	[ "$coupled" = yes ] || fail "the control station cannot redeem the token: $(shown)"
	station_reads || fail "the control station does not read the server: $(shown)"
}

# station_reads succeeds when the control station reaches the server it is coupled with and reads it.
station_reads() {
	printf 'Passphrase of your control station\t%s\n' "$station_pass" |
		station "control hosts --output json >'$work/station/hosts.json'" || { shown; return 1; }
	cat "$work/station/hosts.json"
	jq -e 'length == 1 and .[0].state == "reachable"' "$work/station/hosts.json" >/dev/null
}

# prepare_server makes a VM as its owner has it before qhost comes: the package lists are loaded, and on Rocky Linux the
# modules that Docker needs are there for the running kernel.
prepare_server() {
	case $os in
	rocky*)
		is Enforcing getenforce || fail "SELinux is not enforcing in the VM $vm_name"
		is active 'systemctl is-active auditd' || fail 'the audit daemon does not run in the VM'
		check_avc_detection
		need 'installing the kernel modules' 'dnf -y -q install kernel-modules-extra'
		need 'reading the newest kernel' "rpm -q --qf '%{VERSION}-%{RELEASE}.%{ARCH}\n' kernel-core | sort -V | tail -n 1"
		[ "$out" = "$(vm uname -r)" ] || reboot_vm
		;;
	*)
		# A fresh server loads and installs updates by itself, which locks the package manager.
		need 'waiting for the package manager' 'systemctl stop apt-daily.timer apt-daily-upgrade.timer 2>/dev/null || true
			for unit in apt-daily apt-daily-upgrade; do
				until systemctl show -p ActiveState --value $unit.service | grep -qE "^(inactive|failed)$"; do sleep 2; done
			done'
		need 'loading the package lists' 'apt-get update -q && DEBIAN_FRONTEND=noninteractive apt-get install -y -q curl ca-certificates'
		;;
	esac
}

# install_qhost installs qhost with the installer of the test release. The releases fake goes again with its authority and
# its line in /etc/hosts, so that no backup holds them.
install_qhost() {
	serve_releases "$ca_folder" "$ca_update"
	publish v0.1.0
	need 'the installer' 'curl -fsSL -o /root/install.sh https://github.com/castrowithcee/qatlas-host/releases/latest/download/install.sh &&
		sh /root/install.sh && rm -f /root/install.sh'
	wait_vm 'the host service' 60 'qhost --output json status 2>&1 | grep -q "\"host_service\": *\"running\""'
	need 'taking the releases fake away' "systemctl stop qhost-e2e-releases
		rm -rf /certs /srv/releases /usr/local/sbin/qhost-e2e-fakes $ca_folder/qhost-e2e-ca.crt &&
		grep -v ' api.github.com$' /etc/hosts >/root/hosts.e2e && cat /root/hosts.e2e >/etc/hosts && rm /root/hosts.e2e && $ca_update"
}

# run_backup runs the regular backup through its unit and waits for its result, which has to be good.
run_backup() {
	backup_before=$(backup_field last_finished)
	need 'starting the regular backup' 'qhost backup run --confirm'
	backup_end=$(($(date +%s) + 480))
	until backup_now=$(backup_field last_finished) && [ -n "$backup_now" ] && [ "$backup_now" != "$backup_before" ]; do
		[ "$(date +%s)" -lt "$backup_end" ] || fail "the regular backup does not end: $(vm 'journalctl --no-pager -n 60 -u qhost-backup.service' 2>&1)"
		sleep 3
	done
	[ "$(backup_field last_result)" = ok ] && [ -z "$(backup_field last_dumps_failed)" ] ||
		fail "the regular backup failed: $(vm 'qhost backup status; journalctl --no-pager -n 80 -u qhost-backup.service' 2>&1)"
}

backup_field() {
	vm 'qhost --output json backup status 2>/dev/null' |
		jq -r --arg f "$1" '[.. | objects | select(has("last_result"))][0] // {} | .[$f] // empty'
}

vault_open() { soon 60 "qhost --output json vault status 2>/dev/null | grep -q '\"state\": *\"open\"'"; }

# own_outside asks the own service from this machine, through the firewall of the VM.
own_outside() {
	curl -fsS --max-time 15 --cacert "$work/own/ca.crt" --connect-to "$own_name:$own_port:127.0.0.1:$own_forward" \
		"https://$own_name:$own_port/" | grep -x "$own_page"
}

# read_denials adds every denial of the audit log since the first start of the VM to the violations, but the one that
# check_avc_detection provoked, and shows them at once. The run goes on, so that it shows those of both servers.
read_denials() {
	case $os in rocky*) ;; *) return 0 ;; esac
	is Enforcing getenforce || fail "SELinux left the enforcing mode in the VM $vm_name"
	need 'reading the audit log from its start' "rm -f $avc_checkpoint"
	avc_new >"$work/denials"
	avc_not_provoked <"$work/denials" >"$work/denials.$vm_name"
	if [ -s "$work/denials.$vm_name" ]; then
		log "SELinux denied these operations in the VM $vm_name: $(cat "$work/denials.$vm_name")"
		cat "$work/denials.$vm_name" >>"$work/violations"
	else
		log "no SELinux denial in the audit log of the VM $vm_name since its first start"
	fi
}

# diagnose shows what the VM says about a failure. After the SSH keys changed, another host of ssh_config leads to it.
diagnose() {
	[ -n "${vm_name:-}" ] && [ -f "$work/$vm_name.console" ] || return 0
	log "diagnosis of the VM $vm_name; the end of its console:"
	tail -n 40 "$work/$vm_name.console"
	for host in "${vm_ssh:-$vm_name}" new-restored new-setup; do
		if grep -qx "Host $host" "$work/ssh_config" && timeout 15 ssh -n -F "$work/ssh_config" "$host" true 2>/dev/null; then
			vm_ssh=$host
			timeout 120 ssh -n -F "$work/ssh_config" "$host" "$(vm_line 'systemctl list-units --failed --no-legend --no-pager
				qhost backup restore-host 2>&1 | tail -n 40
				for unit in qhost qhost-deploy qhost-backup docker fail2ban e2e-own ssh sshd cloud-init "qhost-revert-*" "qhost-helper@*"; do
					echo "--- journal of $unit"; journalctl --no-pager -q -n 25 -u "$unit"
				done
				docker ps -a 2>&1; qhost stack runs '"$stack"' 2>&1 | head -n 5
				qhost host journal 2>&1 | cut -c 1-200 | head -n 30')" 2>&1 || true
			case $os in rocky*) vm "ausearch --input-logs -m $avc_types -i 2>&1 | tail -n 80" || true ;; esac
			return 0
		fi
	done
	log 'no login to the VM works'
}
