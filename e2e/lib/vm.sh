#!/bin/sh
# Virtual machines from official cloud images under KVM, for selinux-vm.sh and restore-vm.sh: the image with its
# checksum, the seed for cloud-init, the start, SSH, a restart, the releases fake and the audit log of SELinux.
# Several VMs can run at once, each under a name. The helpers talk to the VM $vm_name through the host $vm_ssh of
# $work/ssh_config, which is the VM's name unless set, and with $vm_sudo set through sudo. The files of a VM are
# $work/<name>.*. It uses release_build of lib/host.sh.
# Sourced by scripts that set $work, $root and $prefix and define fail and log; defines only functions and constants.

# The denials, also of the policy server (USER_AVC) and of invalid contexts.
avc_types=AVC,USER_AVC,SELINUX_ERR,USER_SELINUX_ERR
avc_checkpoint=/root/qhost-e2e-avc.checkpoint

# vm_line prints the command $* as the login shell of the VM gets it.
vm_line() {
	if [ -n "${vm_sudo:-}" ]; then
		printf "sudo sh -c '%s'" "$(printf '%s' "$*" | sed "s/'/'\\\\''/g")"
	else
		printf '%s' "$*"
	fi
}

vm() {
	ssh -n -F "$work/ssh_config" "${vm_ssh:-$vm_name}" "$(vm_line "$@")"
}

# vm_in runs a command in the VM like vm and hands it the standard input.
vm_in() {
	ssh -F "$work/ssh_config" "${vm_ssh:-$vm_name}" "$(vm_line "$@")"
}

# wait_vm runs the command $3 in the VM once a second until it succeeds, at most $2 times.
wait_vm() {
	i=0
	until vm "$3" >/dev/null 2>&1; do
		i=$((i + 1))
		[ "$i" -lt "$2" ] || fail "timeout waiting for $1"
		sleep 1
	done
}

# ssh_reloaded waits for SSH after a reload, within which it starts anew and answers no login for a moment.
ssh_reloaded() {
	sleep 1
	wait_vm 'SSH after its reload' 30 true
}

# pull_images pulls the images $@ in the VM and tries again after a pause, because the registry limits requests for a
# moment. The stacks name them with the pull policy missing, so that no run asks the registry again.
pull_images() {
	for ref in "$@"; do
		for pause in 5 15 30 60 120 ''; do
			if reason=$(vm "docker pull -q $ref 2>&1"); then break; fi
			[ -n "$pause" ] || fail "pulling $ref in the VM failed six times: $reason"
			log "pulling $ref in the VM failed, trying again in $pause s: $reason"
			sleep "$pause"
		done
	done
}

# vm_require stops when a tool of the VMs or of the arguments is missing, or KVM.
vm_require() {
	for tool in qemu-system-x86_64 qemu-img genisoimage go ssh scp ssh-keygen openssl curl sha256sum python3 "$@"; do
		command -v "$tool" >/dev/null 2>&1 || fail "$tool is required"
	done
	[ -r /dev/kvm ] && [ -w /dev/kvm ] || fail '/dev/kvm is missing or not usable by this user'
}

# fetch_image downloads the current cloud image of the system $1 (debian, ubuntu, rocky9 or rocky10), checks it against
# the published checksum and names it in $image.
fetch_image() {
	sums=SHA256SUMS sum=sha256sum
	case $1 in
	debian)
		url=https://cloud.debian.org/images/cloud/bookworm/latest image=debian-12-genericcloud-amd64.qcow2
		sums=SHA512SUMS sum=sha512sum
		;;
	ubuntu) url=https://cloud-images.ubuntu.com/releases/noble/release image=ubuntu-24.04-server-cloudimg-amd64.img ;;
	*) url=https://dl.rockylinux.org/pub/rocky/${1#rocky}/images/x86_64 sums=CHECKSUM ;;
	esac
	curl -fsSL --retry 3 -o "$work/$sums" "$url/$sums" || fail "cannot download $url/$sums"
	if [ "$sums" = CHECKSUM ]; then
		image=$(sed -n "s/^SHA256 (\(Rocky-${1#rocky}-GenericCloud-Base-[0-9][^)]*\.x86_64\.qcow2\)) = [0-9a-f]\{64\}\$/\1/p" \
			"$work/$sums" | sort -V | tail -n 1)
		[ -n "$image" ] || fail "$url/$sums lists no GenericCloud-Base image"
	fi
	log "downloading $image"
	curl -fsSL --retry 3 -o "$work/$image" "$url/$image" || fail "cannot download $url/$image"
	(cd "$work" && awk -v f="$image" '$2 == f || $2 == "*" f || $1 == "SHA256" && $2 == "(" f ")"' "$sums" | $sum -c --strict --quiet -) ||
		fail "$image does not match its published checksum"
}

# build_test_files builds the signed test releases $@, the releases fake, and the certificate it serves for
# github.com and api.github.com, signed by a test CA the VM trusts.
build_test_files() {
	mkdir -p "$work/keys" "$work/certs"
	log "building the test releases $*"
	for release in "$@"; do release_build "$release"; done
	(cd "$root" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOPROXY=off GOTOOLCHAIN=local \
		go build -tags e2efakes -trimpath -o "$work/fakes" ./e2e/fakes) || fail 'cannot build the fakes'
	make_certificate "$work/certs" "$work/keys" "$prefix test CA" 'DNS:github.com, DNS:api.github.com'
}

# make_certificate makes a certificate authority named $3 and a server certificate for the names $4: ca.crt, server.crt
# and server.key in $1, and the key of the authority in $2.
make_certificate() {
	openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 2 \
		-subj "/CN=$3" -keyout "$2/ca.key" -out "$1/ca.crt" 2>/dev/null
	openssl req -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -subj "/CN=$3 server" \
		-keyout "$1/server.key" -out "$2/server.csr" 2>/dev/null
	printf 'subjectAltName = %s\nextendedKeyUsage = serverAuth\n' "$4" >"$2/server.ext"
	openssl x509 -req -in "$2/server.csr" -CA "$1/ca.crt" -CAkey "$2/ca.key" -CAcreateserial \
		-days 2 -extfile "$2/server.ext" -out "$1/server.crt" 2>/dev/null || fail 'cannot make the certificates'
}

# make_seed writes the NoCloud seed of the VM $1: root logs in with a key made for this run, allowed by the drop-in $2 of
# sshd, and the host key is fixed in advance, so SSH checks it. The name of the VM in the instance ID makes cloud-init
# treat each as a server of its own.
make_seed() {
	[ -f "$work/keys/login" ] || ssh-keygen -q -t ed25519 -N '' -C "$prefix" -f "$work/keys/login"
	ssh-keygen -q -t ed25519 -N '' -C "$prefix-host" -f "$work/keys/$1-host"
	printf '%s %s\n' "$prefix-$1" "$(cut -d ' ' -f 1,2 "$work/keys/$1-host.pub")" >>"$work/known_hosts"
	mkdir "$work/$1.seed"
	printf 'instance-id: %s\nlocal-hostname: %s\npublic-keys:\n  - %s\n' \
		"$prefix-$1" "$prefix-$1" "$(cat "$work/keys/login.pub")" >"$work/$1.seed/meta-data"
	{
		printf '#cloud-config\ndisable_root: false\nssh_pwauth: false\nssh_keys:\n  ed25519_private: |\n'
		sed 's/^/    /' "$work/keys/$1-host"
		printf '  ed25519_public: %s\n' "$(cat "$work/keys/$1-host.pub")"
		printf 'write_files:\n  - path: /etc/ssh/sshd_config.d/%s\n    content: |\n      PermitRootLogin prohibit-password\n' "$2"
	} >"$work/$1.seed/user-data"
	genisoimage -quiet -output "$work/$1.iso" -volid cidata -joliet -rock "$work/$1.seed/user-data" "$work/$1.seed/meta-data" ||
		fail 'cannot write the seed image'
}

free_port() {
	python3 -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])'
}

# ssh_host adds the host $1 to $work/ssh_config: the login as $2 with the key $3 on the port $port, where SSH has to show
# the host key of $4 in the known hosts.
ssh_host() {
	cat >>"$work/ssh_config" <<EOF
Host $1
	HostName 127.0.0.1
	Port $port
	User $2
	IdentityFile $3
	IdentitiesOnly yes
	BatchMode yes
	ConnectTimeout 5
	HostKeyAlias $4
	HostKeyAlgorithms ssh-ed25519
	UserKnownHostsFile $work/known_hosts
	# A master connection is used while it stands, so a check can keep a login when SSH is closed.
	ControlPath $work/ssh-master-%n
	StrictHostKeyChecking yes
	LogLevel ERROR
EOF
}

# boot starts the VM $1 from $image and its seed with $2 MiB of memory and waits for cloud-init. SSH of it is on the port
# $port of this machine, $3 holds further forwards of the network of QEMU, and the other arguments go to QEMU as they are.
boot() {
	vm_name=$1 memory=$2 forwards=$3
	shift 3
	ssh_host "$vm_name" root "$work/keys/login" "$prefix-$vm_name"
	qemu-img create -q -f qcow2 -F qcow2 -b "$work/$image" "$work/$vm_name.qcow2" 20G || fail 'cannot create the disk'
	# -cpu host: Rocky Linux 10 needs x86-64-v3. bootindex: the firmware tries only one disk, which can be a further one.
	qemu-system-x86_64 -name "$prefix-$vm_name" -machine q35,accel=kvm -cpu host -smp 2 -m "$memory" \
		-drive "file=$work/$vm_name.qcow2,if=none,id=system,format=qcow2" -device virtio-blk-pci,drive=system,bootindex=1 \
		-drive "file=$work/$vm_name.iso,if=virtio,format=raw,readonly=on" \
		-netdev "user,id=net0,hostfwd=tcp:127.0.0.1:$port-:22${forwards:+,$forwards}" -device "virtio-net-pci,netdev=net0${vm_mac:+,mac=$vm_mac}" \
		-display none -serial "file:$work/$vm_name.console" -daemonize -pidfile "$work/$vm_name.pid" "$@" || fail 'cannot start the VM'
	log "VM $vm_name started, SSH on 127.0.0.1:$port"
	# slirp accepts the connection before the guest listens, so a try can hang in the banner exchange.
	deadline=$(($(date +%s) + 300))
	until timeout 15 ssh -n -F "$work/ssh_config" "$vm_name" true 2>/dev/null; do
		if [ "$(date +%s)" -ge "$deadline" ]; then
			tail -n 40 "$work/$vm_name.console" >&2 || true
			fail 'timeout waiting for SSH in the VM'
		fi
		sleep 1
	done
	ssh_ready=1
	log "cloud-init: $(vm 'cloud-init status --wait 2>&1 | tail -n 1')"
	log "VM: $(vm '. /etc/os-release; echo "$PRETTY_NAME"; uname -r' | tr '\n' ' ')"
}

# reboot_vm restarts the VM and waits until SSH answers from the new boot.
reboot_vm() {
	boot_id=$(vm 'cat /proc/sys/kernel/random/boot_id')
	vm 'systemctl reboot' 2>/dev/null || true
	deadline=$(($(date +%s) + 300))
	until [ "$(timeout 15 ssh -n -F "$work/ssh_config" "${vm_ssh:-$vm_name}" 'cat /proc/sys/kernel/random/boot_id' 2>/dev/null)" != "$boot_id" ] &&
		timeout 120 ssh -n -F "$work/ssh_config" "${vm_ssh:-$vm_name}" 'systemctl is-system-running --wait >/dev/null; true' 2>/dev/null; do
		[ "$(date +%s)" -lt "$deadline" ] || fail 'timeout waiting for the VM after the reboot'
		sleep 2
	done
	log "VM rebooted: $(vm 'uname -r')"
}

# stop_vms ends every VM that runs.
stop_vms() {
	for pidfile in "$work"/*.pid; do
		[ -f "$pidfile" ] || continue
		qpid=$(cat "$pidfile")
		kill "$qpid" 2>/dev/null || true
		i=0
		while kill -0 "$qpid" 2>/dev/null && [ "$i" -lt 20 ]; do
			sleep 0.5
			i=$((i + 1))
		done
	done
}

# publish copies the test release $1 into the releases fake in the VM.
publish() {
	scp -q -r -F "$work/ssh_config" "$work/releases/$1" "$vm_name:/srv/releases/" || fail "cannot publish the test release $1"
}

# serve_releases starts the releases fake in the VM and points github.com and api.github.com at it. $1 is the folder of the
# own authorities of the system and $2 the command that makes them count.
serve_releases() {
	vm 'mkdir -p /certs /srv/releases' || fail 'cannot prepare the releases fake'
	scp -q -F "$work/ssh_config" "$work/certs/server.crt" "$work/certs/server.key" "$vm_name:/certs/" &&
		scp -q -F "$work/ssh_config" "$work/certs/ca.crt" "$vm_name:$1/qhost-e2e-ca.crt" &&
		scp -q -F "$work/ssh_config" "$work/fakes" "$vm_name:/usr/local/sbin/qhost-e2e-fakes" || fail 'cannot copy the releases fake'
	vm "$2"' && printf "127.0.0.1 github.com api.github.com\n" >>/etc/hosts &&
		systemd-run --quiet --unit=qhost-e2e-releases /usr/local/sbin/qhost-e2e-fakes releases' ||
		fail 'cannot start the releases fake'
	wait_vm 'the releases fake' 30 'curl -fsS https://api.github.com/repos/castrowithcee/qatlas-host/releases'
}

# avc_new prints the SELinux records of the audit log after the last one it printed, on its first call all since the
# boot.
# ausearch reads standard input instead of the log when that is not a terminal, as over ssh -n; --input-logs prevents it.
avc_new() {
	out=$(vm "ausearch --input-logs -m $avc_types -i ${avc_since:-} --checkpoint $avc_checkpoint 2>&1; echo rc=\$?") ||
		fail 'cannot read the audit log'
	rc=${out##*rc=}
	out=${out%rc=*}
	case $rc in
	0) printf '%s\n' "$out" ;;
	1) printf '%s' "$out" | grep -q '<no matches>' || fail "ausearch: $out" ;;
	*) fail "ausearch failed with the code $rc: $out" ;;
	esac
}

# avc_not_provoked passes the records on that check_avc_detection did not provoke.
avc_not_provoked() {
	awk 'BEGIN { RS = "----" } NF && !/proctitle=runcon system_u:system_r:httpd_t:s0/'
}

# check_avc_detection provokes one denial and requires the audit check to see it, so a clean result means something.
# The record can reach the log a moment later, so the check reads until it is there. Records of the window that runcon
# did not cause are violations as well.
check_avc_detection() {
	avc_new >>"$work/violations"
	if vm 'runcon system_u:system_r:httpd_t:s0 /usr/bin/true' 2>/dev/null; then
		fail 'runcon entered httpd_t with the entry point /usr/bin/true, so SELinux does not enforce'
	fi
	: >"$work/provoked"
	i=0
	until grep -q 'proctitle=runcon system_u:system_r:httpd_t:s0' "$work/provoked"; do
		i=$((i + 1))
		[ "$i" -le 10 ] || fail "the audit log does not show the denial provoked with runcon: $(cat "$work/provoked")"
		[ "$i" -eq 1 ] || sleep 1
		avc_new >>"$work/provoked"
	done
	avc_not_provoked <"$work/provoked" >>"$work/violations"
	log 'the audit check sees a provoked denial'
}
