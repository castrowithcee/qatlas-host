#!/bin/sh
# Section tailscale: the recipe Tailscale on the Rocky Linux hosts. A copy of the package source of Tailscale is built
# into the base image (see base.Dockerfile): the real package with the signature of Tailscale and an index. The file
# server of the fakes serves it on the host for pkgs.tailscale.com; the other package sources are put aside, since the
# host has no internet. software install tailscale without an auth key writes the source for this release with its key,
# installs the package, whose signature the key checks, and starts the service; software remove takes the package away.
# A client that is there already shows as foreign, is taken over unchanged, and removing the lead keeps it. The section
# puts the host back as it found it.
# On Debian it does nothing: the section host-tui covers the recipe there.
# Needs install: the host service and the release; the helpers of the section software.
# Sourced by run.sh; defines only functions and constants.

ts_repo=/etc/yum.repos.d/qhost-tailscale.repo
ts_key=/etc/pki/rpm-gpg/RPM-GPG-KEY-qhost-tailscale
ts_off=/var/lib/qhost-e2e/repos-off-tailscale

# ts_serve makes the copy reachable under the name of the package source and puts the other package sources aside.
ts_serve() {
	docker cp "$work/ctx/certs" "$host:/certs"
	docker cp "$work/ctx/fakes" "$host:/usr/local/bin/e2e-fakes"
	docker exec "$host" sh -ec '
		echo "127.0.0.1 pkgs.tailscale.com # qhost-e2e-tailscale" >>/etc/hosts
		mkdir -p '"$ts_off"'
		mv /etc/yum.repos.d/*.repo '"$ts_off"'/'
	docker exec -d "$host" sh -c 'echo $$ >/run/qhost-e2e-tailscale.pid && exec /usr/local/bin/e2e-fakes files /srv/e2e-tailscale'
	wait_for 'the copy of the package source of Tailscale' 20 docker exec "$host" curl -fsS -o /dev/null \
		"https://pkgs.tailscale.com/stable/rhel/${host_os#rocky}/$(docker exec "$host" uname -m)/repodata/repomd.xml"
}

# ts_unserve undoes ts_serve and what a run of qhost and the client leave: the key that dnf imported, the cache of the
# source, the state file of the recipes, the source and key files and the files of the client.
ts_unserve() {
	docker exec "$host" sh -ec '
		kill "$(cat /run/qhost-e2e-tailscale.pid)"
		rm -rf /run/qhost-e2e-tailscale.pid /usr/local/bin/e2e-fakes /certs '"$ts_repo $ts_key"' /var/cache/dnf/qhost-tailscale* \
			/etc/qhost/recipes.json /etc/default/tailscaled* /var/lib/tailscale /var/cache/tailscale
		grep -v qhost-e2e-tailscale /etc/hosts >/tmp/hosts.e2e
		cat /tmp/hosts.e2e >/etc/hosts
		rm -f /tmp/hosts.e2e
		mv '"$ts_off"'/*.repo /etc/yum.repos.d/
		rmdir '"$ts_off"'
		for key in $(rpm -qa gpg-pubkey --queryformat "%{NAME}-%{VERSION}-%{RELEASE} %{SUMMARY}\n" | awk "tolower(\$0) ~ /tailscale/ { print \$1 }"); do
			rpm -e "$key"
		done'
}

scenario_tailscale() {
	case $host_os in
	rocky*) ;;
	*)
		log 'scenario: the section host-tui covers the recipe tailscale on this host'
		return 0
		;;
	esac
	ts_serve

	step 'software install tailscale writes the source of this release with its key, installs the signed package and starts the service'
	flat=$(software_apply install tailscale)
	ts_install_id=$(json_value "$flat" journal_id)
	[ -n "$ts_install_id" ] || fail "software install reports no journal entry: $flat"
	[ -n "$(package_version tailscale)" ] || fail 'tailscale is not installed after software install'
	docker exec "$host" grep -qx 'baseurl=https://pkgs.tailscale.com/stable/rhel/$releasever/$basearch' "$ts_repo" ||
		fail 'the package source of Tailscale does not name the path of RHEL'
	docker exec "$host" grep -qx 'gpgcheck=1' "$ts_repo" || fail 'the package source of Tailscale does not check the signatures'
	docker exec "$host" rpm -qa gpg-pubkey --queryformat '%{SUMMARY}\n' | grep -qi tailscale || fail 'dnf did not import the key of Tailscale'
	[ "$(docker exec "$host" systemctl is-active tailscaled.service)" = active ] || fail 'tailscaled.service is not active after software install'
	[ "$(software_status tailscale)" = installed ] || fail "software list shows $(software_status tailscale) after the install, want installed"
	software_journal_has "$ts_install_id" recipe.install

	step 'software remove takes the client away'
	software_apply remove tailscale >/dev/null
	[ -z "$(package_version tailscale)" ] || fail 'tailscale is still installed after software remove'
	[ "$(software_status tailscale)" = missing ] || fail "software list shows $(software_status tailscale) after the removal, want missing"

	step 'a client that is there already is taken over unchanged, and removing the lead keeps it'
	docker exec "$host" sh -ec 'rpm -i /srv/e2e-tailscale/stable/rhel/*/*/tailscale-*.rpm && systemctl enable --now tailscaled.service' ||
		fail 'cannot install tailscale by hand'
	[ "$(software_status tailscale)" = foreign ] || fail "software list shows $(software_status tailscale) for the client of the host, want foreign"
	ts_pid=$(docker exec "$host" systemctl show -p MainPID --value tailscaled.service)
	software_apply take-over tailscale >/dev/null
	[ "$(software_status tailscale)" = taken-over ] || fail "software list shows $(software_status tailscale) after the take-over, want taken-over"
	[ "$(docker exec "$host" systemctl show -p MainPID --value tailscaled.service)" = "$ts_pid" ] || fail 'the take-over restarted the client'
	software_apply remove tailscale >/dev/null
	[ "$(software_status tailscale)" = foreign ] || fail "software list shows $(software_status tailscale) after removing the lead, want foreign"
	[ -n "$(package_version tailscale)" ] || fail 'removing the lead of Tailscale removed the package'
	docker exec "$host" sh -ec 'systemctl disable --now tailscaled.service && rpm -e tailscale' >/dev/null 2>&1 || fail 'cannot remove tailscale by hand'

	ts_unserve
	log "scenario: tailscale installed as $ts_install_id from the signed source of Rocky ${host_os#rocky}, removed, and a client that was there taken over"
}
