#!/bin/sh
# The checks of selinux-vm.sh for the reverse proxies, the collection Web host and NetBird. It uses the helpers of
# selinux-vm.sh (vm, wait_vm, fail, log, label_type) and the stack folder of qhost. The test releases of the VM name the
# real images of the recipes, because the VM has no registry of its own.
# Sourced by selinux-vm.sh; defines only functions and constants.

web_stacks=/srv/qhost/stacks
web_domain=w.routes.test
web_port=8088
web_label_domain=lbl.routes.test

# web_image prints the image the source file $1 sets as the variable $2.
web_image() {
	ref=$(sed -n "s/^var $2 = \"\\(.*\\)\"\$/\\1/p" "$root/internal/software/recipes/$1")
	[ -n "$ref" ] || fail "the image $2 is not found in $1"
	printf '%s\n' "$ref"
}

# web_images names the real images of the recipes for the test releases. Traefik and Caddy come from the public mirror
# of the Docker library on ECR, which keeps their digests and does not limit anonymous pulls like Docker Hub.
web_images() {
	test_traefik_image=public.ecr.aws/docker/library/$(web_image traefik.go traefikImage)
	test_caddy_image=public.ecr.aws/docker/library/$(web_image caddy.go caddyImage)
	test_netbird_image=$(web_image recipes.go netbirdImage)
}

# web_software runs qhost software with the arguments $1 and the confirmation as root in the VM.
web_software() {
	out=$(vm "qhost --output json software $1 --confirm 2>&1") || fail "software $1 failed: $out"
}

# web_answers succeeds when the proxy of the VM answers https://$web_domain/ with the page of the service on the host.
web_answers() {
	[ "$(vm "curl -sk --max-time 10 --resolve $web_domain:443:127.0.0.1 https://$web_domain/")" = host-ok ]
}

# web_check_proxy waits for the proxy $1 to answer the route and requires it to run confined with its files labelled for
# containers.
web_check_proxy() {
	i=0
	until web_answers; do
		i=$((i + 1))
		[ "$i" -lt 180 ] || fail "$1 does not answer the route: $(vm "docker ps -a; docker inspect --format '{{.State.Error}}' \$(docker ps -aq --filter label=com.docker.compose.project=$1); docker logs --tail 30 \$(docker ps -aq --filter label=com.docker.compose.project=$1)" 2>&1)"
		sleep 1
	done
	label=$(vm "docker inspect --format '{{.ProcessLabel}}' \$(docker ps -q --filter label=com.docker.compose.project=$1)") ||
		fail "cannot read the label of the container of $1"
	case $label in *:container_t:*) ;; *) fail "the container of $1 does not run confined as container_t: $label" ;; esac
	for p in $web_stacks/$1 $web_stacks/$1/compose.yaml $web_stacks/$1/data; do
		[ "$(label_type "$p")" = container_file_t ] || fail "$p is not container_file_t: $(vm "ls -Zd $p")"
	done
	log "$1 runs confined and answers the route over HTTPS"
}

# web_remove removes the recipe $1 and requires that none of its containers runs: a removal stops a stack and keeps its
# containers, only a proxy is taken down with them.
web_remove() {
	web_software "remove $1"
	wait_vm "the containers of $1 to stop" 60 "test -z \"\$(docker ps -q --filter label=com.docker.compose.project=$1)\""
}

# check_web_host sets up the collection Web host with Caddy (Docker is there and only taken over, fail2ban is set up
# already by check_fail2ban), routes a domain to a service on the host behind firewalld and gets an answer through
# Caddy, then does the same with Traefik, after Caddy is removed, and removes all of it again. Both proxies need the
# ports 80 and 443, so they run one after the other.
check_web_host() {
	# The releases fake holds port 443, which the proxies publish; no later check asks for a release.
	vm 'systemctl stop qhost-e2e-releases' || fail 'cannot stop the releases fake'
	log 'installing the collection Web host with Caddy in the VM'
	web_software 'install web-host proxy=caddy --enable-deploy'
	wait_vm 'the jail sshd' 30 'fail2ban-client status sshd'
	vm "mkdir -p /srv/e2e-web && echo host-ok >/srv/e2e-web/index.html &&
		systemd-run --quiet --unit=qhost-e2e-web python3 -m http.server $web_port --directory /srv/e2e-web" ||
		fail 'cannot start the service on the host'
	out=$(vm "qhost --output json route add $web_domain host $web_port --cert internal --confirm 2>&1") || fail "route add failed: $out"
	web_check_proxy caddy
	web_remove caddy
	vm 'nft list table inet f2b-table' >/dev/null || fail 'fail2ban has no table with bans before its removal'
	web_remove fail2ban
	# The policy of fail2ban denies grep -P its executable memory; the bans must be gone all the same.
	out=$(vm 'nft list table inet f2b-table 2>/dev/null') && fail "the removal of fail2ban left its bans: $out"

	log 'installing the recipe traefik in the VM'
	web_software 'install traefik'
	web_check_proxy traefik
	web_check_labels
	out=$(vm "qhost --output json route remove $web_domain --confirm 2>&1") || fail "route remove failed: $out"
	web_remove traefik
	# Docker was taken over, so this ends only the lead of qhost.
	web_software 'remove docker'
	vm 'systemctl stop qhost-e2e-web' || fail 'cannot stop the service on the host'
	log 'the collection Web host, Caddy and Traefik were set up, answered and removed'
}

# web_label_answers succeeds when Traefik answers the domain of the labels with the page of the stack label.
web_label_answers() {
	[ "$(vm "curl -sk --max-time 10 --resolve $web_label_domain:443:127.0.0.1 https://$web_label_domain/")" = label-ok ]
}

# web_check_labels rolls out a stack of the bound source with Traefik labels and no route, and requires an answer
# through Traefik: its confined container reads the labels over the socket that the deploy service serves it.
web_check_labels() {
	[ "$(label_type /run/qhost-traefik)" = container_file_t ] || fail "/run/qhost-traefik is not container_file_t: $(vm 'ls -Zd /run/qhost-traefik')"
	vm "mkdir -p $stacks/label && printf '%s\n' 'services:' '  web:' '    image: $stack_image' '    pull_policy: missing' \
		'    command: [\"sh\", \"-c\", \"echo label-ok >/tmp/index.html && exec httpd -f -p 8080 -h /tmp\"]' \
		'    expose: [\"8080\"]' '    labels:' '      - traefik.enable=true' \
		'      - traefik.http.routers.label.rule=Host(\`$web_label_domain\`)' >$stacks/label/compose.yaml" ||
		fail 'cannot write the stack label'
	vault_commit 'Add the stack label'
	wait_vm 'the first run of label' 240 "qhost stack runs label | grep -q ' succeeded'"
	i=0
	until web_label_answers; do
		i=$((i + 1))
		[ "$i" -lt 180 ] || fail "Traefik does not answer the labels: $(vm 'ls -lZ /run/qhost-traefik; docker ps -a; docker logs --tail 30 $(docker ps -aq --filter label=com.docker.compose.project=traefik); journalctl --no-pager -n 30 -u qhost-deploy' 2>&1)"
		sleep 1
	done
	out=$(vm 'qhost stack remove label --confirm-stack label 2>&1') || fail "stack remove of label failed: $out"
	log 'Traefik answers the labels of a stack over the socket of qhost'
}

# web_module_loaded succeeds when the WireGuard module of the VM is loaded.
web_module_loaded() {
	vm 'test -d /sys/module/wireguard'
}

# check_netbird installs the recipe NetBird without a setup key, which needs no account: the client starts confined with
# the capabilities of its stack, and the check does in its container what a connected client does with the kernel, a
# WireGuard interface and a rule of netfilter. A refusal goes to the violations, next to the denials of the audit log.
# On Rocky Linux 9 the recipe loads the WireGuard module on the host, because a confined container may not, and writes
# the file that loads it at boot; the check unloads the module and has systemd read that file again, as at boot. On
# Rocky Linux 10 it writes no such file. Without a key the client joins no network, so a connection is not proven.
check_netbird() {
	file=/etc/modules-load.d/qhost-wireguard.conf
	log "installing the recipe netbird in the VM; WireGuard module before: $(web_module_loaded && echo loaded || echo not loaded)"
	web_software 'install netbird'
	if [ "$rocky" = 9 ]; then
		vm "test -f $file" || fail "the recipe netbird did not write $file"
		web_module_loaded || fail 'the recipe netbird did not load the WireGuard module'
	else
		vm "test ! -e $file" || fail "the recipe netbird wrote $file on Rocky Linux $rocky"
	fi
	nb="\$(docker ps -q --filter label=com.docker.compose.project=netbird --filter status=running)"
	wait_vm 'the client of NetBird' 120 "test -n \"$nb\""
	label=$(vm "docker inspect --format '{{.ProcessLabel}}' $nb") || fail 'cannot read the label of the container of NetBird'
	case $label in *:container_t:*) ;; *) fail "the container of NetBird does not run confined as container_t: $label" ;; esac
	if out=$(vm "docker exec $nb sh -ec 'ip link add qhoste2e type wireguard; ip link del qhoste2e
		iptables -N QHOSTE2E; iptables -X QHOSTE2E' 2>&1"); then
		log "NetBird runs confined as $label, and its container makes a WireGuard interface and a netfilter chain"
	else
		printf 'NetBird cannot make a WireGuard interface or a netfilter chain in its container: %s\n' "$out" >>"$work/violations"
	fi
	web_remove netbird
	vm "test ! -e $file" || fail "the removal of netbird left $file"
	[ "$rocky" = 9 ] || return 0
	# The removal unloads no module; an install after it writes the file again.
	web_module_loaded || fail 'the removal of netbird unloaded the WireGuard module'
	web_software 'install netbird'
	vm 'modprobe -r wireguard' || fail 'cannot unload the WireGuard module'
	vm 'systemctl restart systemd-modules-load.service' || fail 'systemd cannot load the modules of modules-load.d'
	web_module_loaded || fail "systemd did not load the WireGuard module of $file"
	web_remove netbird
	log 'the WireGuard module is loaded at boot through the file of the recipe'
}
