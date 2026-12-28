# The automatic reaction to a suspicion of a break-in under SELinux, for e2e/selinux-vm.sh. The unit runs as root with
# NoNewPrivileges, and the blocking tools have policies of their own, so only an enforcing host shows whether it may.

# The addresses of a network namespace in the VM and of the VM towards it: a login from there is one from outside.
sr_from=198.51.100.2
sr_to=198.51.100.1

# sr_rows prints what the reaction did about the login.
sr_rows() {
	vm 'qhost --output json host security show' | grep -o "done by itself: [^\"]*"
}

# check_reaction breaks in from the namespace with the reaction on and requires that the tool $1 (fail2ban or crowdsec)
# blocks the address and that the session ends, then lifts the block.
check_reaction() {
	log "breaking in with the automatic reaction on; $1 is to block the address"
	vm_in "sh -s $1 $sr_from $sr_to" <<'VM' >/dev/null || fail 'cannot prepare the break-in in the VM'
set -eu
id e2e-suspect >/dev/null 2>&1 || useradd e2e-suspect
echo 'e2e-suspect:E2e-suspect-Login-7719' | chpasswd
ip netns add e2e-out
ip link add e2e-in type veth peer name e2e-up netns e2e-out
ip address add "$3/24" dev e2e-in
ip link set e2e-in up
ip -n e2e-out address add "$2/24" dev e2e-up
ip -n e2e-out link set e2e-up up
printf 'Match Address %s\n\tPasswordAuthentication yes\n' "$2" >/etc/ssh/sshd_config.d/00-e2e-reaction.conf
systemctl reload sshd
printf '#!/bin/sh\necho wrong\n' >/root/e2e-wrong
printf '#!/bin/sh\necho E2e-suspect-Login-7719\n' >/root/e2e-right
chmod 700 /root/e2e-wrong /root/e2e-right
qhost host security reaction on --duration 1m --confirm
# The tool must not block the address before the login that is to succeed.
if [ "$1" = fail2ban ]; then fail2ban-client set sshd addignoreip "$2"; else systemctl stop crowdsec; fi
try() {
	nsenter --net=/run/netns/e2e-out env SSH_ASKPASS="$1" SSH_ASKPASS_REQUIRE=force ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null \
		-o PubkeyAuthentication=no -o PreferredAuthentications=password -o NumberOfPasswordPrompts=5 -o ConnectTimeout=10 "e2e-suspect@$2" sleep 900
}
for _ in 1 2; do if try /root/e2e-wrong "$3" </dev/null 2>/dev/null; then exit 1; fi; done
if [ "$1" = crowdsec ]; then systemctl start crowdsec; fi
try /root/e2e-right "$3" </dev/null >/root/e2e-login 2>&1 &
VM
	sr_n=0
	until sr_done=$(sr_rows) && [ "$(printf '%s\n' "$sr_done" | wc -l)" -ge 2 ]; do
		sr_n=$((sr_n + 1))
		[ "$sr_n" -lt 60 ] || fail "no reaction to the break-in: $sr_done; $(vm 'cat /root/e2e-login; qhost host security show
			journalctl --no-pager -n 40 -u "qhost-break-in-reaction@*"; journalctl --no-pager -n 20 -u qhost; journalctl --no-pager -n 20 -u sshd' 2>&1)"
		sleep 5
	done
	printf '%s\n' "$sr_done" | grep -q 'session.end' || fail "the session was not ended: $sr_done"
	wait_vm 'the end of the suspicious session' 30 '! pgrep -u e2e-suspect -f "sleep 900\$"'
	if [ "$1" = fail2ban ]; then
		vm 'fail2ban-client status qhost-block' | grep -qF "$sr_from" || fail "fail2ban does not block the address: $sr_done"
	else
		wait_vm 'the block in the nftables table of the bouncer' 60 "nft list table ip crowdsec | grep -qwF $sr_from"
	fi
	sr_id=$(printf '%s\n' "$sr_done" | sed -n 's/.*sudo qhost host undo \([^ ]*\) .*/\1/p' | head -n 1)
	out=$(vm "qhost host undo $sr_id --confirm 2>&1") || fail "undo of the block failed: $out"
	sr_suspicion=$(vm 'qhost --output json host security show' | python3 -c 'import json, sys
def rows(v):
    if isinstance(v, dict):
        if v.get("kind") == "break-in-suspicion":
            print(v["id"])
    for x in v.values() if isinstance(v, dict) else v if isinstance(v, list) else ():
        rows(x)
rows(json.load(sys.stdin))' | head -n 1)
	[ -n "$sr_suspicion" ] || fail 'the suspicion is not listed'
	out=$(vm_in "sh -s $1 $sr_from $sr_suspicion" <<'VM' 2>&1
set -eu
qhost host security reaction off --confirm
qhost host security clear "$3" e2e
if [ "$1" = fail2ban ]; then fail2ban-client set sshd delignoreip "$2"; fi
rm -f /etc/ssh/sshd_config.d/00-e2e-reaction.conf /root/e2e-wrong /root/e2e-right /root/e2e-login
systemctl reload sshd
ip netns delete e2e-out
VM
) || fail "cannot clean up after the break-in: $out"
	ssh_reloaded
	log "the reaction ended the session and blocked the address through $1 under SELinux"
}
