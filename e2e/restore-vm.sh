#!/bin/sh
# Restore of a whole server in virtual machines: an old server is saved by its regular backup, switched off and brought
# back on a new one over the command line, on the official cloud image of the system $1. What a simulated host cannot show
# is proved here: disks, network, the identity of the machine, cloud-init, a real restart, and on Rocky Linux SELinux in
# enforcing mode.
#
# The old server has an account whose number the administrator of the new one gets, a second disk in /etc/fstab, a
# package, a service with its program below /usr/local that answers HTTPS for a name in /etc/hosts with a certificate of
# an own authority, a job of cron, a kernel value, a setting of SSH, Docker, restic and fail2ban from their recipes with
# settings of their own, a stack with a database in a volume and an app that writes into a bound folder, a firewall with
# an open port and its reason, a vault with a channel and a control station. It saves to an SFTP server on this machine.
# The new server comes from the same image with another instance ID, name and MAC and gets an administrator with a key, SSH
# with keys only and a firewall. Then the steps run in the order of 'sudo qhost backup restore-host --help'; a new login
# confirms the firewall and SSH. After the restart all of it has to work there while the identity, the disks, the
# network, the name and cloud-init stay those of the new server, and the regular backup has to run.
# On Rocky Linux the audit log of either server since its first start must hold no denial but one provoked on purpose.
# The checks after the restart are counted, so that one run shows every one that fails.
# The servers never run at once: they share the ports of this machine, as the new one takes the place of the old.
#
#   e2e/restore-vm.sh debian|ubuntu|rocky9|rocky10
#
# Debian is 12, Ubuntu 24.04. The parts are in e2e/lib: vm.sh the virtual machines, restore-vm.sh the helpers,
# restore-vm-old.sh and restore-vm-new.sh the servers. Needs the internet for the cloud image with its checksum and, in
# the VMs, for the packages and images; a usable /dev/kvm, the tools of vm_require, sshd and jq.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/.." && pwd)
# Names the test release key that lib/host.sh makes, and the servers.
prefix=qhost-restore-vm
# The public mirror of the Docker library on ECR does not limit anonymous pulls like Docker Hub.
app_image=public.ecr.aws/docker/library/busybox:1.36
db_image=public.ecr.aws/docker/library/postgres:17.6-alpine
stacks=/srv/stacks
stack=ledger
target=e2e-target
own_user=e2e-shop
# The first number that an account gets on the new server after the user of the cloud image.
own_number=1001
own_name=own.example.test
own_port=18443
own_reason='e2e own web'
own_page='the page of the old server'
own_ttl=61
channel=e2e-own
station_id=e2e-station
admin=e2e-boss
mac_new=52:54:00:e2:e0:0b

log() {
	printf 'restore-vm: %s\n' "$*"
}

fail() {
	printf 'restore-vm: FAILED: %s\n' "$*" | if [ -f "${work:-}/secrets" ]; then mask; else cat; fi >&2
	exit 1
}

# host_arch is the architecture the test release is built for; release_build of lib/host.sh asks for it.
host_arch() {
	echo amd64
}

. "$here/lib/host.sh"
. "$here/lib/vm.sh"
. "$here/lib/restore-vm.sh"
. "$here/lib/restore-vm-old.sh"
. "$here/lib/restore-vm-new.sh"

cleanup() {
	rc=$?
	trap - EXIT
	set +e
	if [ "$rc" -ne 0 ]; then diagnose 2>&1 | mask; fi
	stop_vms
	stop_target
	rm -rf "$work"
	exit "$rc"
}

os=${1:-}
case $os in
debian | ubuntu)
	ssh_unit=ssh
	ca_folder=/usr/local/share/ca-certificates ca_update='update-ca-certificates --fresh' ca_bundle=/etc/ssl/certs/ca-certificates.crt
	;;
rocky9 | rocky10)
	ssh_unit=sshd
	ca_folder=/etc/pki/ca-trust/source/anchors ca_update=update-ca-trust ca_bundle=/etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem
	;;
*) fail 'usage: e2e/restore-vm.sh debian|ubuntu|rocky9|rocky10' ;;
esac
PATH=$PATH:/usr/sbin
vm_require sha512sum sshd jq

work=$(mktemp -d "${TMPDIR:-/tmp}/qhost-restore-vm.XXXXXX")
(umask 077 && : >"$work/secrets")
: >"$work/violations"
wrong=0
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

fetch_image "$os"
build_test_files v0.1.0
make_seed old 60-qhost-e2e.conf
make_seed new 60-qhost-e2e.conf
ssh_port=$(free_port)
own_forward=$(free_port)
start_target
scenario_old
scenario_new
[ ! -s "$work/violations" ] || fail 'SELinux denied the operations shown above'
[ "$wrong" = 0 ] || fail "$wrong checks failed, each is named above with WRONG"
log "the old server came back on a new one with $os and works after a restart"
