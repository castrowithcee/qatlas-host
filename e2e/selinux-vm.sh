#!/bin/sh
# SELinux check of qhost in a virtual machine: boots the official Rocky Linux cloud image (GenericCloud) of the release
# $1 (9 or 10) with SELinux enforcing under KVM, installs qhost from a signed test release with its installer, checks
# that the host service and the deploy service start, turns firewalld on, binds a stack folder whose stack writes into a
# bound folder from a container that SELinux confines, updates both services with the self-update to a second signed test release, checks
# the SELinux rules and labels of the key folder of the control stations and of the stack folder, the SELinux findings
# of 'qhost doctor' and a login of a control station over SSH, restarts a service on an order of a control station through
# the station runner, moves SSH to another port and back, makes the VM the hub of the own VPN and removes it, takes over a
# WireGuard set up by hand, closes SSH to the outside of that hub and lets the deadline open it again, restores the data of a
# stack from its local backup by hand and in the rollback of a failed run and from an archive file without labels, moves a stack with a folder, a volume and a
# database through an encrypted archive into a folder of its own and into the source it came from, sets up the
# firewall for containers under firewalld and requires its table loaded after a restart, installs fail2ban from EPEL with
# its recipe and requires a ban in its own nftables table, sets up the collection Web host with Caddy, then Traefik, gets
# an answer through each and removes them and fail2ban, installs CrowdSec with its recipe and requires a decision in the nftables
# table of its bouncer, also after a reload of firewalld, installs NetBird without a setup key (the checks of the proxies
# and of NetBird are in e2e/lib/selinux-web.sh), and fails on every SELinux denial of the audit log since the first boot.
# The VM runs the GitHub releases fake of e2e/fakes itself and resolves github.com and api.github.com to it; Docker CE
# comes from its RHEL repository, as on a real host, with its SELinux support switched on, so that containers run
# confined (container_t); git comes from the distribution. semanage is not installed by the job: the run shows whether
# the image with Docker CE has it.
# Everything runs as root over SSH, so no check depends on the admin group of the distribution.
#
#   e2e/selinux-vm.sh 9|10
#
# Needs the internet for the cloud image with its checksum and for Docker CE, EPEL, CrowdSec and the images of the
# recipes in the VM, a usable /dev/kvm,
# qemu-system-x86_64, qemu-img, genisoimage, go with the module cache filled (go mod download), ssh, scp, ssh-keygen,
# openssl, curl, sha256sum, python3.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/.." && pwd)
# The denials, also of the policy server (USER_AVC) and of invalid contexts.
avc_types=AVC,USER_AVC,SELINUX_ERR,USER_SELINUX_ERR
# Names the test release key that lib/host.sh makes.
prefix=qhost-selinux-vm
# The stack folder of the run with its stack web, whose container writes into its bound data folder. The image comes
# from the public mirror of the Docker library on ECR, whose anonymous pulls are not limited like those of Docker Hub.
stacks=/srv/stacks
# The port SSH moves to in the VM.
ssh_new=24680
stack_image=public.ecr.aws/docker/library/busybox:1.36
db_image=public.ecr.aws/docker/library/postgres:17.6-alpine

fail() {
	printf 'selinux-vm: %s\n' "$*" >&2
	exit 1
}

log() {
	printf 'selinux-vm: %s\n' "$*"
}

# host_arch is the architecture the test releases are built for; release_build of lib/host.sh asks for it.
host_arch() {
	echo amd64
}

. "$here/lib/host.sh"
. "$here/lib/selinux-web.sh"

vm() {
	ssh -n -F "$work/ssh_config" vm "$@"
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

# publish copies the test release $1 into the releases fake in the VM.
publish() {
	scp -q -r -F "$work/ssh_config" "$work/releases/$1" vm:/srv/releases/ || fail "cannot publish the test release $1"
}

# fetch_image downloads the newest GenericCloud image of the release and checks it against the published checksum.
fetch_image() {
	url=https://dl.rockylinux.org/pub/rocky/$rocky/images/x86_64
	curl -fsSL --retry 3 -o "$work/CHECKSUM" "$url/CHECKSUM" || fail "cannot download $url/CHECKSUM"
	image=$(sed -n "s/^SHA256 (\(Rocky-$rocky-GenericCloud-Base-[0-9][^)]*\.x86_64\.qcow2\)) = [0-9a-f]\{64\}\$/\1/p" \
		"$work/CHECKSUM" | sort -V | tail -n 1)
	[ -n "$image" ] || fail "$url/CHECKSUM lists no GenericCloud-Base image"
	log "downloading $image"
	curl -fsSL --retry 3 -o "$work/$image" "$url/$image" || fail "cannot download $url/$image"
	(cd "$work" && grep -F "SHA256 ($image) = " CHECKSUM | sha256sum -c --strict --quiet -) ||
		fail "$image does not match its published checksum"
}

# build_test_files builds the two signed test releases, the releases fake, and the certificate it serves for
# github.com and api.github.com, signed by a test CA the VM trusts.
build_test_files() {
	mkdir -p "$work/keys" "$work/certs"
	log 'building the test releases v0.1.0 and v0.2.0'
	release_build v0.1.0
	release_build v0.2.0
	(cd "$root" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOPROXY=off GOTOOLCHAIN=local \
		go build -tags e2efakes -trimpath -o "$work/fakes" ./e2e/fakes) || fail 'cannot build the fakes'
	openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 2 \
		-subj '/CN=qhost selinux-vm test CA' -keyout "$work/keys/ca.key" -out "$work/certs/ca.crt" 2>/dev/null
	openssl req -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -subj '/CN=qhost selinux-vm releases fake' \
		-keyout "$work/certs/server.key" -out "$work/keys/server.csr" 2>/dev/null
	printf 'subjectAltName = DNS:github.com, DNS:api.github.com\nextendedKeyUsage = serverAuth\n' >"$work/keys/server.ext"
	openssl x509 -req -in "$work/keys/server.csr" -CA "$work/certs/ca.crt" -CAkey "$work/keys/ca.key" -CAcreateserial \
		-days 2 -extfile "$work/keys/server.ext" -out "$work/certs/server.crt" 2>/dev/null || fail 'cannot make the certificates'
}

# make_seed writes the NoCloud seed: root logs in with a key made for this run, and the host key is fixed in advance,
# so SSH checks it.
make_seed() {
	ssh-keygen -q -t ed25519 -N '' -C qhost-selinux-vm -f "$work/keys/login"
	ssh-keygen -q -t ed25519 -N '' -C qhost-selinux-vm-host -f "$work/keys/host"
	printf 'qhost-selinux-vm %s\n' "$(cut -d ' ' -f 1,2 "$work/keys/host.pub")" >"$work/known_hosts"
	mkdir "$work/seed"
	printf 'instance-id: qhost-selinux-vm\nlocal-hostname: qhost-selinux-vm\npublic-keys:\n  - %s\n' \
		"$(cat "$work/keys/login.pub")" >"$work/seed/meta-data"
	{
		printf '#cloud-config\ndisable_root: false\nssh_pwauth: false\nssh_keys:\n  ed25519_private: |\n'
		sed 's/^/    /' "$work/keys/host"
		printf '  ed25519_public: %s\n' "$(cat "$work/keys/host.pub")"
		printf 'write_files:\n  - path: /etc/ssh/sshd_config.d/00-qhost-e2e.conf\n    content: |\n      PermitRootLogin prohibit-password\n'
	} >"$work/seed/user-data"
	genisoimage -quiet -output "$work/seed.iso" -volid cidata -joliet -rock "$work/seed/user-data" "$work/seed/meta-data" ||
		fail 'cannot write the seed image'
}

free_port() {
	python3 -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])'
}

boot() {
	port=$(free_port)
	new_port=$(free_port)
	cat >"$work/ssh_config" <<EOF
Host vm
	HostName 127.0.0.1
	Port $port
	User root
	IdentityFile $work/keys/login
	IdentitiesOnly yes
	BatchMode yes
	ConnectTimeout 5
	HostKeyAlias qhost-selinux-vm
	HostKeyAlgorithms ssh-ed25519
	UserKnownHostsFile $work/known_hosts
	# A master connection of check_vpn is used while it stands, so the check keeps a login when SSH is closed.
	ControlPath $work/ssh-master
	StrictHostKeyChecking yes
	LogLevel ERROR
EOF
	qemu-img create -q -f qcow2 -F qcow2 -b "$work/$image" "$work/disk.qcow2" 20G || fail 'cannot create the disk'
	# -cpu host: Rocky Linux 10 needs x86-64-v3.
	qemu-system-x86_64 -name qhost-selinux-vm -machine q35,accel=kvm -cpu host -smp 2 -m 3072 \
		-drive "file=$work/disk.qcow2,if=virtio,format=qcow2" \
		-drive "file=$work/seed.iso,if=virtio,format=raw,readonly=on" \
		-netdev "user,id=net0,hostfwd=tcp:127.0.0.1:$port-:22,hostfwd=tcp:127.0.0.1:$new_port-:$ssh_new" -device virtio-net-pci,netdev=net0 \
		-display none -serial "file:$work/console.log" -daemonize -pidfile "$work/qemu.pid" || fail 'cannot start the VM'
	log "VM started, SSH on 127.0.0.1:$port"
	# slirp accepts the connection before the guest listens, so a try can hang in the banner exchange.
	deadline=$(($(date +%s) + 300))
	until timeout 15 ssh -n -F "$work/ssh_config" vm true 2>/dev/null; do
		if [ "$(date +%s)" -ge "$deadline" ]; then
			tail -n 40 "$work/console.log" >&2 || true
			fail 'timeout waiting for SSH in the VM'
		fi
		sleep 1
	done
	ssh_ready=1
	log "cloud-init: $(vm 'cloud-init status --wait 2>&1 | tail -n 1')"
	log "VM: $(vm 'cat /etc/rocky-release; uname -r' | tr '\n' ' ')"
}

# prepare_vm checks that SELinux enforces and the audit daemon records, then starts the releases fake and points
# github.com and api.github.com at it.
# reboot_vm restarts the VM and waits until SSH answers from the new boot.
reboot_vm() {
	boot_id=$(vm 'cat /proc/sys/kernel/random/boot_id')
	vm 'systemctl reboot' 2>/dev/null || true
	deadline=$(($(date +%s) + 300))
	until [ "$(timeout 15 ssh -n -F "$work/ssh_config" vm 'cat /proc/sys/kernel/random/boot_id' 2>/dev/null)" != "$boot_id" ] &&
		timeout 120 ssh -n -F "$work/ssh_config" vm 'systemctl is-system-running --wait >/dev/null; true' 2>/dev/null; do
		[ "$(date +%s)" -lt "$deadline" ] || fail 'timeout waiting for the VM after the reboot'
		sleep 2
	done
	log "VM rebooted: $(vm 'uname -r')"
}

prepare_vm() {
	[ "$(vm getenforce)" = Enforcing ] || fail "SELinux is not enforcing in the VM: $(vm getenforce)"
	[ "$(vm systemctl is-active auditd)" = active ] || fail 'the audit daemon does not run in the VM'
	log 'installing Docker CE in the VM'
	vm 'curl -fsSL -o /etc/yum.repos.d/docker-ce.repo https://download.docker.com/linux/rhel/docker-ce.repo &&
		dnf -y -q install docker-ce docker-ce-cli containerd.io git-core &&
		mkdir -p /etc/docker && printf "{\"selinux-enabled\": true}\n" >/etc/docker/daemon.json && systemctl enable docker' ||
		fail 'cannot install Docker CE in the VM'
	if ! vm 'systemctl start docker' 2>/dev/null; then
		# Docker CE can pull in a newer kernel with the modules it needs, which the running kernel then lacks.
		log 'Docker does not start on the running kernel; rebooting into the installed one'
		reboot_vm
		vm 'systemctl start docker' || fail "Docker does not start in the VM: $(vm 'journalctl --no-pager -n 30 -u docker' 2>&1)"
	fi
	vm 'docker info --format "{{.SecurityOptions}}"' | grep -q selinux || fail "Docker runs without its SELinux support: $(vm 'docker info --format "{{.SecurityOptions}}"' 2>&1)"
	if vm 'command -v semanage' >/dev/null 2>&1; then
		log "semanage is on the image: $(vm 'rpm -qf "$(command -v semanage)"' 2>&1)"
	else
		log 'semanage is not on the image with Docker CE (package policycoreutils-python-utils is not installed)'
	fi
	vm 'mkdir -p /certs /srv/releases' || fail 'cannot prepare the releases fake'
	scp -q -F "$work/ssh_config" "$work/certs/server.crt" "$work/certs/server.key" vm:/certs/ &&
		scp -q -F "$work/ssh_config" "$work/certs/ca.crt" vm:/etc/pki/ca-trust/source/anchors/qhost-e2e-ca.crt &&
		scp -q -F "$work/ssh_config" "$work/fakes" vm:/usr/local/sbin/qhost-e2e-fakes || fail 'cannot copy the releases fake'
	vm 'update-ca-trust && printf "127.0.0.1 github.com api.github.com\n" >>/etc/hosts &&
		systemd-run --quiet --unit=qhost-e2e-releases /usr/local/sbin/qhost-e2e-fakes releases' ||
		fail 'cannot start the releases fake'
	wait_vm 'the releases fake' 30 'curl -fsS https://api.github.com/repos/castrowithcee/qatlas-host/releases'
}

# avc_new prints the SELinux records of the audit log after the last one it printed, on its first call all since the
# boot.
# ausearch reads standard input instead of the log when that is not a terminal, as over ssh -n; --input-logs prevents it.
avc_new() {
	out=$(vm "ausearch --input-logs -m $avc_types -i ${avc_since:-} --checkpoint /root/qhost-e2e-avc.checkpoint 2>&1; echo rc=\$?") ||
		fail 'cannot read the audit log'
	rc=${out##*rc=}
	out=${out%rc=*}
	case $rc in
	0) printf '%s\n' "$out" ;;
	1) printf '%s' "$out" | grep -q '<no matches>' || fail "ausearch: $out" ;;
	*) fail "ausearch failed with the code $rc: $out" ;;
	esac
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
	awk 'BEGIN { RS = "----" } NF && !/proctitle=runcon system_u:system_r:httpd_t:s0/' "$work/provoked" >>"$work/violations"
	log 'the audit check sees a provoked denial'
}

status_json() {
	vm 'qhost --output json status 2>&1'
}

install_qhost() {
	publish v0.1.0
	log 'installing qhost v0.1.0 with the installer of the release'
	vm 'curl -fsSL -o /root/install.sh https://github.com/castrowithcee/qatlas-host/releases/latest/download/install.sh &&
		sh /root/install.sh && rm -f /root/install.sh' || fail 'the installer failed'
	wait_vm 'the host service channel' 30 'ls /run/qhost | grep -q sock'
	[ "$(vm systemctl is-active qhost)" = active ] || fail 'the host service is not active'
	pid=$(vm systemctl show -p MainPID --value qhost)
	[ "$(vm "ps -o user= -p $pid")" = qhost ] || fail "the host service does not run as qhost: $(vm "ps -o user= -p $pid")"
	out=$(status_json) || fail "qhost status failed: $out"
	printf '%s' "$out" | grep -q '"host_service": *"running"' || fail "qhost status does not show the host service running: $out"
	printf '%s' "$out" | grep -q '"host_version": *"v0.1.0"' || fail "qhost status does not show the version v0.1.0: $out"

	out=$(vm 'qhost --output json deploy-service setup --confirm --yes 2>&1') || fail "the setup of the deploy service failed: $out"
	# The installer has installed the policy module already, so the setup only finds it.
	vm 'semodule -l' | grep -qx qhost || fail "the policy module qhost is missing after the setup of the deploy service: $out"
	printf '%s' "$out" | grep -q '"changed": *true' || fail "the setup of the deploy service reported no change: $out"
	wait_vm 'the deploy service channel' 30 'ls /run/qhost-deploy | grep -q sock'
	[ "$(vm systemctl is-active qhost-deploy)" = active ] || fail 'the deploy service is not active'
	wait_vm 'the deploy service to answer' 30 'qhost --output json status 2>&1 | grep -q "\"deploy_service\": *\"running\""'
	log "both services run; labels: $(vm 'ls -Z /usr/local/bin/qhost /usr/local/lib/systemd/system/qhost.service; ps -o label=,args= -C qhost' | tr '\n' ';')"
}

self_update() {
	publish v0.2.0
	out=$(vm 'qhost --output json update status 2>&1') || fail "qhost update status failed: $out"
	printf '%s' "$out" | grep -q '"latest": *"v0.2.0"' || fail "qhost update status does not offer v0.2.0: $out"
	hpid=$(vm systemctl show -p MainPID --value qhost)
	dpid=$(vm systemctl show -p MainPID --value qhost-deploy)
	log 'updating qhost to v0.2.0 with the self-update'
	# An earlier release made no link for sudo, so the update has to.
	vm 'rm /usr/bin/qhost' || fail 'the installation made no link /usr/bin/qhost'
	out=$(vm 'qhost update --yes --confirm 2>&1') || fail "qhost update failed: $out"
	wait_vm 'the updated services' 60 'systemctl is-active -q qhost && systemctl is-active -q qhost-deploy &&
		qhost --output json status 2>&1 | grep -q "\"deploy_service\": *\"running\""'
	vm 'qhost version' | grep -q v0.2.0 || fail "the installed version is not v0.2.0: $(vm 'qhost version 2>&1')"
	out=$(status_json) || fail "qhost status failed after the update: $out"
	printf '%s' "$out" | grep -q '"host_version": *"v0.2.0"' || fail "the host service does not run v0.2.0: $out"
	[ "$(vm systemctl show -p MainPID --value qhost)" != "$hpid" ] || fail 'the update did not restart the host service'
	[ "$(vm systemctl show -p MainPID --value qhost-deploy)" != "$dpid" ] || fail 'the update did not restart the deploy service'
	out=$(vm 'sudo qhost status 2>&1') || fail "sudo does not find qhost after the update: $out"
	log 'both services run v0.2.0 after the self-update, and sudo finds qhost'
}

# label_type prints the SELinux type of the path $1 in the VM.
label_type() {
	vm "stat -c %C '$1'" | cut -d: -f3
}

# bind_stack binds the stack folder with qhost source add, as an administrator does with sudo: a folder of files with
# the stack web, whose container writes into its data folder. Under SELinux the preview names the label and the add
# sets it, so the container, which Docker runs confined, may write there.
bind_stack() {
	vm "mkdir -p $stacks/web/data && printf '%s\n' 'services:' '  web:' '    image: $stack_image' \
		'    command: [\"sh\", \"-c\", \"echo written >/data/written && exec sleep 2147483647\"]' \
		'    volumes:' '      - ./data:/data' >$stacks/web/compose.yaml" || fail 'cannot write the stack folder'
	log "stack folder before the add: $(vm "ls -Zd $stacks $stacks/web/data" | tr '\n' ';')"
	out=$(vm "qhost --output json source add $stacks --yes 2>&1") || fail "source add failed: $out"
	printf '%s' "$out" | grep -q 'SELinux is enforcing' || fail "the preview of source add does not name SELinux: $out"
	printf '%s' "$out" | grep -q 'Set the SELinux label of the stack folder: semanage fcontext' ||
		fail "source add did not set the SELinux label of the stack folder: $out"
	wait_vm 'the stack to write into its bound folder' 240 "test -s $stacks/web/data/written"
	label=$(vm 'docker inspect --format "{{.ProcessLabel}}" $(docker ps -q --filter label=com.docker.compose.service=web)') ||
		fail 'cannot read the label of the container of web'
	case $label in *:container_t:*) ;; *) fail "the container of web does not run confined as container_t: $label" ;; esac
	log "the stack web writes into its bound folder from a container labelled $label"
}

# check_labels requires the policy module qhost, which lets the deploy services start the docker client under
# NoNewPrivileges, and the permanent rules and the types of the key folder of the control stations, which the update
# made, and of the stack folder after the update, the files the container made included.
check_labels() {
	vm 'command -v semanage' >/dev/null 2>&1 ||
		fail 'semanage is missing on the image with Docker CE (package policycoreutils-python-utils), so no permanent rule can be set'
	modules=$(vm 'semodule -l 2>&1') || fail "cannot list the policy modules: $modules"
	printf '%s\n' "$modules" | grep -qx 'qhost' || fail "the policy module qhost is not loaded: $modules"
	rules=$(vm 'semanage fcontext -l -C 2>&1') || fail "cannot list the local rules: $rules"
	for a in qhost-control qhost-control-propose; do
		printf '%s\n' "$rules" | grep -F "/var/lib/$a/\.ssh(/.*)?" | grep -q ssh_home_t ||
			fail "the rule of the key folder of $a is missing: $rules"
	done
	printf '%s\n' "$rules" | grep -F "$stacks(/.*)?" | grep -q container_file_t || fail "the rule of the stack folder is missing: $rules"
	for p in /var/lib/qhost-control/.ssh /var/lib/qhost-control/.ssh/authorized_keys \
		/var/lib/qhost-control-propose/.ssh /var/lib/qhost-control-propose/.ssh/authorized_keys; do
		[ "$(label_type "$p")" = ssh_home_t ] || fail "$p is not ssh_home_t: $(vm "ls -Zd $p")"
	done
	for p in $stacks $stacks/.git $stacks/web $stacks/web/compose.yaml $stacks/web/data $stacks/web/data/written; do
		[ "$(label_type "$p")" = container_file_t ] || fail "$p is not container_file_t: $(vm "ls -Zd $p")"
	done
	log "rules after the update: $(printf '%s\n' "$rules" | grep -e qhost-control -e "$stacks" | tr -s ' ' | tr '\n' ';')"
}

# check_doctor requires the mode enforcing and no SELinux finding other than ok or info in qhost doctor, for the
# qhost paths and for the stack folders.
check_doctor() {
	vm 'qhost --output json doctor 2>/dev/null; true' >"$work/doctor.json" || fail 'cannot run qhost doctor'
	python3 -c '
import json, sys
rows = json.load(open(sys.argv[1]))
mine = [r for r in rows if "selinux" in r["id"]]
bad = [r for r in mine if r["severity"] not in ("ok", "info")]
mode = [r for r in mine if r["id"] == "selinux.mode" and "enforcing" in (r.get("cause") or "")]
if bad or not mode or not any(r["id"].startswith("folders-") for r in mine):
    sys.exit("SELinux findings of qhost doctor: " + json.dumps(mine))
' "$work/doctor.json" || fail 'qhost doctor does not show SELinux enforcing without findings'
	log 'qhost doctor shows SELinux enforcing and no SELinux finding'
}

# check_station_login adds a control station of each role by hand, as long as there is no pairing, and requires that
# it logs in over SSH as the account of its role and reads the status, so sshd reads its key from the key folder of
# the account under SELinux.
check_station_login() {
	for a in qhost-control qhost-control-propose; do
		wait_vm "the channel of $a" 30 "ls /run/$a | grep -q sock"
		vm "rm -f /root/station /root/station.pub && ssh-keygen -q -t ed25519 -N '' -C qhost-selinux-vm-station -f /root/station &&
			printf 'restrict,command=\"/usr/local/bin/qhost control serve selinux-vm-${a##*-}\" %s\n' \"\$(cut -d ' ' -f 1,2 /root/station.pub)\" \
			>>/var/lib/$a/.ssh/authorized_keys" || fail "cannot add the station of $a"
		out=$(vm "printf '{\"v\":1,\"question\":\"status\"}\n' | ssh -i /root/station -o BatchMode=yes -o IdentitiesOnly=yes \
			-o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o ConnectTimeout=10 $a@127.0.0.1 2>&1") ||
			fail "the station cannot log in over SSH as $a: $out"
		printf '%s' "$out" | tr -d ' \n' | grep -q '"ok":true' || fail "the station does not read the status over SSH as $a: $out"
		log "a control station logs in over SSH as $a and reads the status"
	done
}

# check_station_runner couples the host service of the VM with the VM itself as a control station of the role propose,
# permits it the group services and requires that its order restarts a harmless service, which runs the station runner
# and its unit under SELinux. The station, the area control and the service are removed again.
check_station_runner() {
	id=selinux-vm-order unit=e2e-restart.service
	vm 'systemctl is-active -q qhost-station-runner.socket' || fail 'the socket of the station runner is not active'
	vm "printf '[Service]\nExecStart=/bin/sleep infinity\n' >/etc/systemd/system/$unit && systemctl daemon-reload && systemctl start $unit" ||
		fail "cannot start $unit"
	first=$(vm systemctl show -p MainPID --value $unit)
	token=$(vm "qhost control invite --confirm --output json --address 127.0.0.1 --id $id --role propose 2>/dev/null" |
		sed -n 's/.*"token": *"\([^"]*\)".*/\1/p')
	[ -n "$token" ] || fail 'the invitation of the VM printed no token'
	out=$(printf '%s\n' "$token" | ssh -F "$work/ssh_config" vm 'qhost control redeem --stdin --output json 2>&1') ||
		fail "the VM cannot redeem its own token: $out"
	vm 'qhost area on control' >/dev/null || fail 'cannot turn on the area control'
	name=$(vm 'qhost --output json control hosts' | sed -n 's/.*"name": *"\([^"]*\)".*/\1/p' | head -n 1)
	[ -n "$name" ] || fail 'the VM lists no coupled host'
	key=$(vm "qhost --output json control allowed --host '$name'" | sed -n 's/.*"station_key": *"\([^"]*\)".*/\1/p')
	[ -n "$key" ] || fail 'the VM shows no key of its station'
	out=$(vm "qhost control permission add $id services --key '$key' --confirm 2>&1") || fail "permission add failed: $out"
	out=$(vm "qhost --output json control propose restart-service $unit --host '$name' --confirm 2>&1") ||
		fail "the order did not restart $unit: $out
$(vm "journalctl --no-pager -n 30 -u 'qhost-station-runner@*'" 2>&1)"
	printf '%s' "$out" | tr -d ' \n' | grep -q '"state":"done"' || fail "the order is not done: $out"
	[ "$(vm systemctl show -p MainPID --value $unit)" != "$first" ] || fail "$unit was not restarted"
	vm "qhost control remove $id --confirm >/dev/null && qhost area off control >/dev/null &&
		systemctl stop $unit && rm -f /etc/systemd/system/$unit && systemctl daemon-reload" || fail 'cannot remove the station and the service again'
	log 'a control station restarts a service through the station runner under SELinux'
}

# vm_new runs a command in a new login on the new port of SSH, from outside the VM and through firewalld.
vm_new() {
	ssh -n -F "$work/ssh_config" -p "$new_port" vm "$@"
}

# vm_confirm confirms the change $1 in a new login with a terminal, which the confirmation asks for; more options of ssh
# follow.
vm_confirm() {
	change=$1
	shift
	ssh -tt -F "$work/ssh_config" "$@" vm "qhost host confirm $change" </dev/null 2>&1
}

ssh_labelled() {
	vm 'semanage port -l -C' | grep -E '^ssh_port_t +tcp ' | grep -qw "$ssh_new"
}

# ssh_taken_back succeeds when SSH left the new port and the port lost the SELinux type of SSH.
ssh_taken_back() {
	! vm "ss -Hltn 'sport = :$ssh_new' | grep -q ." && ! ssh_labelled
}

# ssh_change applies the action $1 with its arguments through $ssh_via and prints the id of its journal entry.
ssh_change() {
	out=$($ssh_via "qhost --output json host apply $* --confirm 2>&1") || fail "host apply $* failed: $out"
	printf '%s' "$out" | tr -d ' \n' | sed -n 's/.*"journal_id":"\([^"]*\)".*/\1/p'
}

# check_ssh_port moves SSH to another port while SELinux enforces and firewalld runs: the new port gets the type of SSH
# and can be reached from outside, and without a confirmation the revert service of the root helper takes back the port
# and its type. A second change is confirmed and finished from a login on the new port, the closing of port 22 removes
# the service ssh from firewalld, and undoing the three changes brings port 22 back and removes the type.
check_ssh_port() {
	ssh_via=vm
	ssh_change firewall.open "$ssh_new" tcp "'SSH server'" >/dev/null
	id=$(ssh_change ssh.port "$ssh_new" --revert-after 1m)
	ssh_labelled || fail "port $ssh_new did not get the SELinux type of SSH: $(vm 'semanage port -l -C' 2>&1)"
	vm_new true || fail "SSH does not answer on port $ssh_new"
	i=0
	until ssh_taken_back; do
		i=$((i + 1))
		[ "$i" -lt 150 ] || fail "the change of the SSH port was not taken back: $(vm "semanage port -l -C; ss -Hltn; journalctl --no-pager -o cat -u qhost-revert-$id.service" 2>&1)"
		sleep 1
	done
	log 'the SSH port and its SELinux type were taken back at the deadline'

	id=$(ssh_change ssh.port "$ssh_new" --revert-after 10m)
	# The start of a login is known to the second.
	sleep 2
	out=$(vm_confirm "$id" -p "$new_port") || fail "a login on port $ssh_new cannot confirm the change: $out"
	ssh_via=vm_new
	finish=$(ssh_change ssh.port-finish "$ssh_new")
	if vm true 2>/dev/null; then fail 'SSH still answers on port 22 after the move'; fi
	close=$(ssh_change firewall.close 22 tcp)
	if vm_new 'firewall-cmd --list-services; firewall-cmd --permanent --list-services' | grep -qw ssh; then fail 'firewalld still has the service ssh'; fi
	for id in "$close" "$finish" "$id"; do
		out=$(vm_new "qhost host undo $id --confirm 2>&1") || fail "the undo of $id failed: $out"
	done
	wait_vm 'SSH on port 22 again' 30 true
	ssh_taken_back || fail "the undo left the new port or its SELinux type: $(vm 'semanage port -l -C; ss -Hltn' 2>&1)"
	log "SSH moved to port $ssh_new and back under SELinux and firewalld"
}

# vpn_port_open succeeds when the default zone of firewalld has the port $1 (udp) in the running firewall and in the
# permanent configuration, and vpn_policy_there when both have the policy of the hub.
vpn_port_open() {
	vm "firewall-cmd --list-ports | grep -qw '$1/udp' && firewall-cmd --permanent --list-ports | grep -qw '$1/udp'"
}

vpn_policy_there() {
	vm 'firewall-cmd --get-policies | grep -qw qhost-vpn && firewall-cmd --permanent --get-policies | grep -qw qhost-vpn'
}

# vpn_remove removes the hub with the port $1 and requires that nothing of it is left.
vpn_remove() {
	out=$(vm 'qhost vpn hub remove --confirm 2>&1') || fail "vpn hub remove failed: $out"
	if vm 'ip link show qhost0' >/dev/null 2>&1; then fail 'qhost0 is still there after the removal of the hub'; fi
	if vpn_policy_there || vpn_port_open "$1"; then fail "firewalld still has the policy or the port $1 of the hub"; fi
}

# vpn_close_ssh closes SSH of the hub to the outside and lets the deadline open it again. A new login from outside is
# refused while it is closed, so a master connection opened before stays the way in.
vpn_close_ssh() {
	ssh -F "$work/ssh_config" -M -N -f vm || fail 'cannot open the connection that stays while SSH is closed'
	out=$(vm 'qhost vpn ssh close --revert-after 1m --confirm 2>&1') || fail "vpn ssh close failed: $out"
	vm 'firewall-cmd --list-rich-rules | grep -qF "source address=\"10.77.0.0/24\" port port=\"22\"" && ! firewall-cmd --list-services | grep -qw ssh' ||
		fail "firewalld does not let only the VPN reach SSH: $(vm 'firewall-cmd --list-all' 2>&1)"
	vm 'qhost --output json host ssh' | grep -q '"ssh_external": *"vpn"' || fail "qhost host ssh does not say vpn: $(vm 'qhost --output json host ssh' 2>&1)"
	if timeout 20 ssh -n -F "$work/ssh_config" -o ControlPath=none vm true 2>/dev/null; then
		fail 'a new login from outside the VPN works while SSH is closed to the outside'
	fi
	ssh -F "$work/ssh_config" -O exit vm 2>/dev/null || fail 'the connection that stayed while SSH was closed is gone'
	deadline=$(($(date +%s) + 180))
	until timeout 15 ssh -n -F "$work/ssh_config" vm true 2>/dev/null; do
		[ "$(date +%s)" -lt "$deadline" ] || fail 'the closing of SSH was not taken back at its deadline'
		sleep 2
	done
	wait_vm 'the service ssh in both configurations of firewalld' 30 'firewall-cmd --list-services | grep -qw ssh && firewall-cmd --permanent --list-services | grep -qw ssh'
	wait_vm 'the rule of the VPN to be gone' 30 '! firewall-cmd --list-rich-rules | grep -qF 10.77.0.0/24 && ! firewall-cmd --permanent --list-rich-rules | grep -qF 10.77.0.0/24'
}

# check_vpn runs the hub of the own VPN under SELinux and firewalld: setup and removal, the takeover of a WireGuard set
# up by hand, closing SSH to the outside of that hub until the deadline, and the removal again.
check_vpn() {
	out=$(vm 'qhost vpn hub setup vpn.example.org --network 10.99.0.0/24 --port 51820 --confirm 2>&1') || fail "vpn hub setup failed: $out"
	[ "$(vm systemctl is-active wg-quick@qhost0)" = active ] || fail "wg-quick@qhost0 does not run: $(vm 'journalctl --no-pager -n 20 -u wg-quick@qhost0' 2>&1)"
	{ vpn_port_open 51820 && vpn_policy_there; } || fail "firewalld lacks the port or the policy of the hub: $(vm 'firewall-cmd --list-all; firewall-cmd --get-policies' 2>&1)"
	vpn_remove 51820
	log 'the hub was set up and removed under SELinux and firewalld'

	vm 'umask 077 && mkdir -p /etc/wireguard && key=$(wg genkey) && peer=$(wg genkey | wg pubkey) &&
		printf "[Interface]\nAddress = 10.77.0.1/24\nListenPort = 51830\nPrivateKey = %s\n\n[Peer]\nPublicKey = %s\nAllowedIPs = 10.77.0.2/32\n" "$key" "$peer" >/etc/wireguard/wg0.conf &&
		systemctl enable --now wg-quick@wg0' || fail "cannot set wg0 up by hand: $(vm 'journalctl --no-pager -n 20 -u wg-quick@wg0' 2>&1)"
	out=$(vm 'qhost vpn take-over wg0 --dns-name vpn.example.org --confirm 2>&1') || fail "vpn take-over of wg0 failed: $out"
	[ "$(vm systemctl is-active wg-quick@qhost0)" = active ] || fail 'wg-quick@qhost0 does not run after the takeover'
	if vm 'ip link show wg0' >/dev/null 2>&1; then fail 'wg0 is still there after the takeover'; fi
	{ vpn_port_open 51830 && vpn_policy_there; } || fail "firewalld lacks the port or the policy of the taken over hub: $(vm 'firewall-cmd --list-all; firewall-cmd --get-policies' 2>&1)"
	vpn_close_ssh
	vpn_remove 51830
	log 'wg0 was taken over, SSH closed to the VPN and opened again at the deadline, and the hub removed'
}

# check_firewall_enable turns firewalld on with firewall.enable, as the first setup does on a host without a firewall: the
# package comes, SSH stays open and Docker is restarted into it. Nobody confirms the first change, so the revert service
# of the root helper turns firewalld off and removes the package again. A new login confirms the second one, and
# firewalld stays for the checks after this one.
check_firewall_enable() {
	ssh_via=vm
	if vm 'rpm -q firewalld' >/dev/null 2>&1; then fail 'firewalld is on the image, so the check would not prove its installation'; fi
	id=$(ssh_change firewall.enable --revert-after 1m)
	[ "$(vm firewall-cmd --state)" = running ] || fail 'firewalld does not run after firewall.enable'
	vm 'docker info' >/dev/null || fail 'Docker does not run after firewall.enable'
	i=0
	while vm 'systemctl is-active -q firewalld || rpm -q firewalld >/dev/null'; do
		i=$((i + 1))
		[ "$i" -lt 180 ] || fail "firewalld was not taken back: $(vm "journalctl --no-pager -o cat -u qhost-revert-$id.service" 2>&1)"
		sleep 1
	done
	wait_vm 'Docker after the take-back' 60 'docker info'
	log 'firewalld and its package were taken back at the deadline'

	id=$(ssh_change firewall.enable)
	# The start of a login is known to the second.
	sleep 2
	out=$(vm_confirm "$id") || fail "a new login cannot confirm the firewall: $out"
	[ "$(vm 'systemctl is-active firewalld; systemctl is-enabled firewalld' | tr '\n' ' ')" = 'active enabled ' ] || fail 'firewalld does not run or does not start at boot'
	log 'firewalld is on with SSH open, confirmed from a new login'
}

# vault_runs prints how many finished runs of the stack vault have the result $1.
vault_runs() {
	vm "qhost stack runs vault 2>/dev/null | grep -c ' $1'" || true
}

# vault_commit commits everything in the stack folder as root and has the deploy service look at it at once.
vault_commit() {
	vm "cd $stacks && git add -A && git -c user.name='E2E Root' -c user.email=root.qhoste2e.test commit -q -m '$1' &&
		systemctl restart qhost-deploy" || fail "cannot commit in the stack folder: $1"
}

# vault_data prints the state of both data places of the stack vault: the marker and every state it started in.
vault_data() {
	vm "cd $stacks/vault/data && cat marker log && cd \"\$(docker volume inspect -f '{{.Mountpoint}}' vault_keep)\" && cat marker log" |
		sort | uniq | tr '\n' ' '
}

# check_archive brings the data of the running stack vault and a file of /etc back from a tar file, which carries no
# labels: the container must read and write its folder and its volume again, and each file has the type of its place.
check_archive() {
	vault_keep=$(vm "docker volume inspect -f '{{.Mountpoint}}' vault_keep") || fail 'vault has no volume'
	vm "echo archived >/etc/e2e-archived.conf && tar -C / -cf /root/vault.tar ${stacks#/}/vault/data ${vault_keep#/} etc/e2e-archived.conf" ||
		fail 'cannot make the archive of vault'
	archive_folder=$(label_type $stacks/vault/data/marker) archive_volume=$(label_type "$vault_keep/marker") archive_etc=$(label_type /etc/e2e-archived.conf)
	vm "echo after | tee $stacks/vault/data/marker >'$vault_keep/marker'; rm /etc/e2e-archived.conf" || fail 'cannot change the data of vault'
	out=$(vm 'qhost backup import-stack /root/vault.tar vault --confirm 2>&1') || fail "import-stack of vault failed: $out"
	[ "$(vault_data)" = 'before good ' ] || fail "import-stack did not bring the data of vault back: $(vault_data)"
	wait_vm 'vault to run on the data of the archive' 30 'docker ps --filter label=com.docker.compose.project=vault --filter health=healthy | grep -q vault'
	out=$(vm 'docker exec $(docker ps -q --filter label=com.docker.compose.project=vault) sh -c "cat /data/marker /keep/marker && touch /data/log /keep/log" 2>&1') ||
		fail "the container of vault cannot use the data of the archive: $out; labels: $(vm "ls -Z $stacks/vault/data '$vault_keep'")"
	out=$(vm "qhost backup import /root/vault.tar /etc/e2e-archived.conf $stacks/vault/data/marker '$vault_keep/marker' --confirm 2>&1") || fail "backup import failed: $out"
	for f in "$stacks/vault/data/marker $archive_folder" "$vault_keep/marker $archive_volume" "/etc/e2e-archived.conf $archive_etc"; do
		[ "$(label_type "${f% *}")" = "${f##* }" ] || fail "${f% *} has the type $(label_type "${f% *}") after the import, want ${f##* }"
	done
	vm 'rm /root/vault.tar /etc/e2e-archived.conf' || fail 'cannot remove the archive of vault'
	log "an archive file brings a stack and single files back with the types $archive_folder, $archive_volume and $archive_etc of their places"
}

# check_restore adds the stack vault, which keeps data in a bound folder and in a volume, and requires that a restore of
# its local backup and the rollback of a failed run bring both back. At each start its container appends to a file in both
# places, so it must be able to read and write what the restore made.
check_restore() {
	mkdir "$work/vault"
	cat >"$work/vault/compose.yaml" <<EOF
services:
  vault:
    image: $stack_image
    command: ["sh", "-c", "echo \$\$VAULT_STATE >>/data/log && echo \$\$VAULT_STATE >>/keep/log && exec sleep 2147483647"]
    stop_grace_period: 1s
    environment:
      VAULT_STATE: \${VAULT_STATE}
    healthcheck:
      test: ["CMD-SHELL", "test \$\$VAULT_STATE = good"]
      interval: 2s
      retries: 2
    volumes:
      - ./data:/data
      - keep:/keep
volumes:
  keep: {}
EOF
	echo VAULT_STATE=good >"$work/vault/.env"
	echo data/ >"$work/vault/.gitignore"
	printf 'version: 1\nbackup:\n  paths:\n    - data\n  volumes:\n    - keep\n' >"$work/vault.yaml"
	vm "mkdir -p $stacks/vault/data $stacks/.qatlas/qhost" &&
		scp -q -F "$work/ssh_config" "$work/vault/compose.yaml" "$work/vault/.env" "$work/vault/.gitignore" "vm:$stacks/vault/" ||
		fail 'cannot write the stack vault'
	vault_commit 'Add the stack vault'
	wait_vm 'the first run of vault' 240 "qhost stack runs vault | grep -q ' succeeded'"
	# The rules come after the first run, which would look for the volume before it exists.
	scp -q -F "$work/ssh_config" "$work/vault.yaml" "vm:$stacks/.qatlas/qhost/vault.yaml" || fail 'cannot write the settings of vault'
	vault_commit 'Back the stack vault up'
	wait_vm 'the deploy service to know vault' 60 'qhost stack check vault'

	vm "echo before | tee $stacks/vault/data/marker >\"\$(docker volume inspect -f '{{.Mountpoint}}' vault_keep)/marker\"" ||
		fail 'cannot write the data of vault'
	out=$(vm 'qhost --output json stack backup create vault 2>&1') || fail "stack backup create failed: $out"
	id=$(printf '%s\n' "$out" | sed -n 's/.*"backup": *"\([^"]*\)".*/\1/p')
	printf '%s' "$out" | grep -q '"items": *2' || fail "the backup does not hold the folder and the volume: $out"
	vm "echo after | tee $stacks/vault/data/marker >\"\$(docker volume inspect -f '{{.Mountpoint}}' vault_keep)/marker\"" ||
		fail 'cannot change the data of vault'
	out=$(vm "qhost stack backup restore vault $id --yes 2>&1") || fail "stack backup restore failed: $out"
	[ "$(vault_data)" = 'before good ' ] || fail "the restore did not bring the data of vault back: $(vault_data)"
	wait_vm 'vault to run on the restored data' 30 'docker ps --filter label=com.docker.compose.project=vault --filter health=healthy | grep -q vault'
	log 'stack backup restore brings the folder and the volume of a stack back'
	check_archive

	[ "$(vault_runs rolled-back)" = 0 ] || fail "vault was rolled back before its failure: $(vm 'qhost stack runs vault 2>&1')"
	vm "echo VAULT_STATE=bad >$stacks/vault/.env" || fail 'cannot break vault'
	vault_commit 'Break the stack vault'
	i=0
	until [ "$(vault_runs rolled-back)" = 1 ]; do
		i=$((i + 1))
		[ "$i" -lt 240 ] || fail "timeout waiting for the rollback of vault: $(vm 'qhost stack runs vault 2>&1')"
		sleep 1
	done
	[ "$(vault_data)" = 'before good ' ] || fail "the rollback did not bring the data of vault back: $(vault_data)"
	wait_vm 'vault to run after the rollback' 30 'docker ps --filter label=com.docker.compose.project=vault --filter health=healthy | grep -q vault'
	log 'the rollback of a failed run brings the folder and the volume of a stack back'
}

# mover_sql runs the SQL statement $1 in the database of the stack mover and prints the plain result.
mover_sql() {
	vm "docker exec \$(docker ps -q --filter label=com.docker.compose.project=mover --filter label=com.docker.compose.service=db) psql -h 127.0.0.1 -U postgres -tAc \"$1\""
}

# mover_remove removes the stack mover with its containers and volumes, so that only the archive has its data.
mover_remove() {
	out=$(vm 'qhost stack remove mover --confirm-stack mover 2>&1') || fail "stack remove of mover failed: $out"
	out=$(vm "docker ps -aq --filter label=com.docker.compose.project=mover; docker volume ls -q | grep '^mover_'; ls -d $stacks/mover 2>/dev/null; true")
	[ -z "$out" ] || fail "the removal left parts of mover: $out"
}

# mover_import imports the archive with the further arguments $2 and requires the stack in the folder $1 with its data,
# confined containers that can write there, and the labels any other stack folder has.
mover_import() {
	dir=$1
	out=$(vm "printf '%s\n' '$mover_pass' | qhost --output json stack import /root/mover.tar.age --passphrase-stdin $2 --confirm --yes 2>&1") ||
		fail "stack import $2 failed: $out"
	wait_vm 'the app of mover to write after its import' 60 "test \$(grep -c start $dir/data/log) = 2"
	wait_vm 'the database of mover' 60 "docker ps --filter label=com.docker.compose.project=mover --filter health=healthy | grep -q db"
	[ "$(mover_sql 'select note from move')" = 'kept in the database' ] || fail 'the import did not bring the row of the database'
	out=$(vm "cat $dir/data/marker; cat \"\$(docker volume inspect -f '{{.Mountpoint}}' mover_keep)/marker\"; grep -c start \"\$(docker volume inspect -f '{{.Mountpoint}}' mover_keep)/log\"" | tr '\n' ' ')
	[ "$out" = 'in the folder in the volume 2 ' ] || fail "the import did not bring the folder and the volume: $out"
	for p in $dir $dir/compose.yaml $dir/secrets.env $dir/data $dir/data/marker $dir/data/log; do
		[ "$(label_type "$p")" = container_file_t ] || fail "$p is not container_file_t after the import: $(vm "ls -Zd $p")"
	done
	labels=$(vm 'docker inspect --format "{{.ProcessLabel}}" $(docker ps -q --filter label=com.docker.compose.project=mover)') || fail 'cannot read the labels of mover'
	if printf '%s\n' "$labels" | grep -v ':container_t:'; then fail "a container of mover does not run confined: $labels"; fi
}

# check_move moves the stack mover, which has a bound folder, a volume and a database, through an archive: it is exported
# and removed, then imported into a new folder of its own, removed again and imported into the source it came from.
check_move() {
	mkdir "$work/mover"
	mover_pass=$(LC_ALL=C tr -dc 'a-z2-7' </dev/urandom | head -c 32 | sed 's/..../&-/g; s/-$//')
	cat >"$work/mover/compose.yaml" <<EOF
services:
  db:
    image: $db_image
    environment:
      POSTGRES_PASSWORD: \${PG_PASSWORD}
    volumes:
      - pgdata:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -h 127.0.0.1 -U postgres"]
      interval: 2s
      retries: 60
  app:
    image: $stack_image
    command: ["sh", "-c", "echo start >>/data/log && echo start >>/keep/log && exec sleep 2147483647"]
    stop_grace_period: 1s
    volumes:
      - ./data:/data
      - keep:/keep
volumes:
  pgdata: {}
  keep: {}
EOF
	printf 'data/\nsecrets.env\n' >"$work/mover/.gitignore"
	(umask 077 && printf 'PG_PASSWORD=%s\n' "$(openssl rand -hex 16)" >"$work/mover/secrets.env")
	vm "mkdir -p $stacks/mover/data" &&
		scp -q -F "$work/ssh_config" "$work/mover/compose.yaml" "$work/mover/.gitignore" "$work/mover/secrets.env" "vm:$stacks/mover/" ||
		fail 'cannot write the stack mover'
	vault_commit 'Add the stack mover'
	wait_vm 'the first run of mover' 240 "qhost stack runs mover | grep -q ' succeeded'"
	mover_sql "create table move (note text); insert into move values ('kept in the database')" >/dev/null || fail 'cannot write the row of mover'
	vm "echo in the folder >$stacks/mover/data/marker && echo in the volume >\"\$(docker volume inspect -f '{{.Mountpoint}}' mover_keep)/marker\"" ||
		fail 'cannot write the data of mover'

	out=$(vm "printf '{\"passphrase\":\"%s\",\"confirm\":\"%s\"}' '$mover_pass' '${mover_pass##*-}' |
		qhost --output json host apply stack.export mover /root/mover.tar.age --confirm 2>&1") || fail "the export of mover failed: $out"
	mover_remove
	mover_import /srv/mover ''
	log 'a stack with a folder, a volume and a database moves into a folder of its own'

	mover_remove
	out=$(vm 'qhost source remove /srv/mover --yes 2>&1') || fail "source remove of /srv/mover failed: $out"
	vm 'rm -rf /srv/mover' || fail 'cannot remove /srv/mover'
	mover_import $stacks/mover "--into $stacks"
	log 'the same archive goes into a source that exists'
}

# check_fail2ban installs the recipe fail2ban, which sets EPEL up, next to the running firewalld and requires that it bans
# an address in its own nftables table, without a change to the rules of firewalld.
check_fail2ban() {
	log 'installing the recipe fail2ban in the VM'
	before=$(vm 'firewall-cmd --list-all-zones 2>&1') || fail "cannot read the rules of firewalld: $before"
	out=$(vm 'qhost --output json software install fail2ban --confirm 2>&1') || fail "software install fail2ban failed: $out"
	wait_vm 'the jail sshd' 30 'fail2ban-client status sshd'
	vm 'rpm -q fail2ban-firewalld' >/dev/null 2>&1 && fail 'the recipe fail2ban brought fail2ban-firewalld'
	vm 'rpm -q fail2ban-selinux' >/dev/null || fail 'fail2ban came without its SELinux policy'
	[ "$(vm 'ps -o label= -C fail2ban-server' | cut -d: -f3)" = fail2ban_t ] || fail "fail2ban does not run confined: $(vm 'ps -o label=,args= -C fail2ban-server' 2>&1)"
	vm 'fail2ban-client set sshd banip 192.0.2.77' >/dev/null || fail 'fail2ban cannot ban an address'
	wait_vm 'the ban in the nftables table of fail2ban' 15 'nft list table inet f2b-table | grep -qF 192.0.2.77'
	[ "$(vm 'firewall-cmd --list-all-zones 2>&1')" = "$before" ] || fail 'fail2ban changed the rules of firewalld'
	log 'fail2ban runs confined and bans in its own nftables table next to firewalld'
}

# check_crowdsec installs the recipe CrowdSec next to the running firewalld and requires that its bouncer blocks an address
# in its own nftables table, which a reload of firewalld leaves as it is. An empty login for the central API of CrowdSec
# keeps the package from registering this VM there.
check_crowdsec() {
	log 'installing the recipe crowdsec in the VM'
	vm 'mkdir -p /etc/crowdsec && install -m 600 /dev/null /etc/crowdsec/online_api_credentials.yaml' || fail 'cannot prepare CrowdSec in the VM'
	out=$(vm 'qhost --output json software install crowdsec --confirm 2>&1') || fail "software install crowdsec failed: $out"
	for unit in crowdsec crowdsec-firewall-bouncer; do
		[ "$(vm systemctl is-active $unit)" = active ] || fail "$unit does not run: $(vm "journalctl --no-pager -n 30 -u $unit" 2>&1)"
	done
	vm 'cscli decisions add --ip 192.0.2.44 --duration 30m --reason "e2e by hand"' >/dev/null 2>&1 || fail 'cscli cannot add a decision'
	wait_vm 'the decision in the nftables table of the bouncer' 60 'nft list table ip crowdsec | grep -qwF 192.0.2.44'
	vm 'firewall-cmd --reload' >/dev/null || fail 'firewalld does not reload'
	out=$(vm 'nft list table ip crowdsec 2>&1') || fail "the reload of firewalld removed the table of the bouncer: $out"
	printf '%s' "$out" | grep -qwF 192.0.2.44 || fail "the reload of firewalld emptied the table of the bouncer: $out"
	log 'CrowdSec and its bouncer run, and the table of the bouncer outlives a reload of firewalld'
}

# check_firewall_containers sets up the firewall for containers, restarts the VM, and requires that its unit loads the
# table inet qhost from /etc/qhost/firewall-containers.nft at the boot. The denials of the time before the restart go
# to the violations first, then the checkpoint is dropped and the later reads start at the new boot, as the audit
# serial numbers begin again with it.
check_firewall_containers() {
	out=$(vm 'qhost --output json host apply firewall.containers --confirm 2>&1') ||
		fail "host apply firewall.containers failed: $out"
	avc_new >>"$work/violations"
	reboot_vm
	vm 'rm -f /root/qhost-e2e-avc.checkpoint'
	avc_since='-ts boot'
	i=0
	until vm 'systemctl is-active -q qhost-firewall-containers.service' || [ "$i" -ge 60 ]; do
		i=$((i + 1))
		sleep 1
	done
	unit=$(vm 'systemctl is-active qhost-firewall-containers.service 2>&1; systemctl status qhost-firewall-containers.service --no-pager 2>&1 | head -n 15')
	case $unit in active*) ;; *) fail "qhost-firewall-containers.service is not active after the reboot: $unit
$(vm 'journalctl --no-pager -n 30 -u qhost-firewall-containers 2>&1')" ;; esac
	out=$(vm 'nft list table inet qhost 2>&1') ||
		fail "the table inet qhost is not loaded after the reboot: $out
$(vm 'journalctl --no-pager -n 30 -u qhost-firewall-containers 2>&1')"
	log 'the firewall for containers is loaded after the reboot'
}

check_avc() {
	avc_new >>"$work/violations"
	[ "$(vm getenforce)" = Enforcing ] || fail "SELinux left the enforcing mode: $(vm getenforce)"
	if [ -s "$work/violations" ]; then
		avc_reported=1
		cat "$work/violations" >&2
		fail 'SELinux denied the operations above during the run'
	fi
	log 'no SELinux denial in the audit log since the boot'
}

cleanup() {
	rc=$?
	if [ "$rc" -ne 0 ] && [ -n "${ssh_ready:-}" ] && [ -z "${avc_reported:-}" ]; then
		log 'SELinux records since the boot, for the diagnosis (the one of runcon is the provoked self-check):'
		vm "ausearch --input-logs -m $avc_types -i 2>&1" || true
		log 'journal of the qhost units:'
		vm 'journalctl --no-pager -n 60 -u qhost -u qhost-deploy -u "qhost-station-runner@*"' || true
	fi
	if [ -f "$work/qemu.pid" ]; then
		qpid=$(cat "$work/qemu.pid")
		kill "$qpid" 2>/dev/null || true
		i=0
		while kill -0 "$qpid" 2>/dev/null && [ "$i" -lt 20 ]; do
			sleep 0.5
			i=$((i + 1))
		done
	fi
	rm -rf "$work"
	exit "$rc"
}

rocky=${1:-}
case $rocky in 9 | 10) ;; *) fail 'usage: e2e/selinux-vm.sh 9|10' ;; esac
for tool in qemu-system-x86_64 qemu-img genisoimage go ssh scp ssh-keygen openssl curl sha256sum python3; do
	command -v "$tool" >/dev/null 2>&1 || fail "$tool is required"
done
[ -r /dev/kvm ] && [ -w /dev/kvm ] || fail '/dev/kvm is missing or not usable by this user'

work=$(mktemp -d "${TMPDIR:-/tmp}/qhost-selinux-vm.XXXXXX")
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
: >"$work/violations"

fetch_image
web_images
build_test_files
make_seed
boot
prepare_vm
check_avc_detection
install_qhost
check_firewall_enable
bind_stack
self_update
check_labels
check_doctor
check_station_login
check_station_runner
check_ssh_port
check_vpn
check_restore
check_move
check_fail2ban
check_web_host
check_crowdsec
check_firewall_containers
check_netbird
check_avc
