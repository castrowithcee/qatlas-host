#!/bin/sh
# Section crowdsec: the recipe CrowdSec. The package source of CrowdSec and what its package fetches from the CrowdSec
# Hub are copied into the base image (see base.Dockerfile); the file server of the fakes serves them on the host for
# packagecloud.io, cdn-hub.crowdsec.net, hub-data.crowdsec.net and version.crowdsec.net, with the signed index of the
# package source as it is, and the packages of Debian that the bouncer needs come from the local package source. A
# CrowdSec installed by hand is foreign: software install refuses it and leaves /etc/crowdsec as it was, and it is
# purged again. sudo qhost software install then runs CrowdSec and its firewall bouncer with the files of qhost, the
# collection of SSH installed, and registers the bouncer qhost-reader, whose key goes to the vault of the host service.
# A decision made by hand with cscli is set by the bouncer in its nftables table and in no other rule. Removing the
# recipe removes the packages qhost installed, the bouncer qhost-reader and its key; what the packages leave is purged,
# so the host has the packages it had before.
# Deviation of the test environment only: the host cannot reach the central API of CrowdSec, so every install here
# answers the question of the package about it (debconf crowdsec/capi) with no. On a real host the package registers
# with the central API, which no test can do without the internet.
# Debian only: the recipe has no package source for the RHEL family.
# Needs install: the host service, its vault, the release and the journal of the host changes. It uses the helpers of
# the section software.
# Sourced by run.sh; defines only functions and constants.

cs_names='packagecloud.io cdn-hub.crowdsec.net hub-data.crowdsec.net version.crowdsec.net'

# cs_serve makes the copy of CrowdSec in the base image reachable under the real names: the names point to the host
# itself, where the file server of the fakes answers with the test certificate.
cs_serve() {
	docker cp "$work/ctx/certs" "$host:/certs"
	docker cp "$work/ctx/fakes" "$host:/usr/local/bin/e2e-fakes"
	docker exec "$host" sh -c "echo '127.0.0.1 $cs_names # qhost-e2e-crowdsec' >>/etc/hosts"
	docker exec -d "$host" sh -c 'echo $$ >/run/qhost-e2e-crowdsec.pid && exec /usr/local/bin/e2e-fakes files /srv/e2e-crowdsec'
	wait_for 'the copy of the package source of CrowdSec' 20 docker exec "$host" curl -fsS -o /dev/null \
		https://packagecloud.io/crowdsec/crowdsec/debian/dists/bookworm/InRelease
}

# cs_unserve undoes cs_serve and the answer of cs_no_capi.
cs_unserve() {
	docker exec "$host" sh -ec '
		kill "$(cat /run/qhost-e2e-crowdsec.pid)"
		rm -rf /run/qhost-e2e-crowdsec.pid /usr/local/bin/e2e-fakes /certs
		grep -v qhost-e2e-crowdsec /etc/hosts >/tmp/hosts.e2e
		cat /tmp/hosts.e2e >/etc/hosts
		rm -f /tmp/hosts.e2e
		echo PURGE | debconf-communicate crowdsec >/dev/null || true'
}

# cs_no_capi answers the question of the package about the central API with no; see the head of the section.
cs_no_capi() {
	echo 'crowdsec crowdsec/capi boolean false' | docker exec -i "$host" debconf-set-selections
}

# cs_known prints the packages that dpkg knows on the host, installed or with configuration files left, sorted.
cs_known() {
	docker exec "$host" dpkg-query -W -f '${db:Status-Abbrev} ${Package}\n' | awk '$1 != "un" { print $2 }' | sort
}

# cs_purge purges every package that dpkg knows now but did not at the start of the section, and what CrowdSec leaves
# that no package owns: the timer of the hub update, the tables of the bouncer, the files and the links of units the
# packages enabled.
cs_purge() {
	docker exec "$host" sh -c 'systemctl stop crowdsec-hubupdate.timer; nft delete table ip crowdsec; nft delete table ip6 crowdsec6' \
		>/dev/null 2>&1 || true
	cs_extra=$(cs_known | comm -13 "$work/crowdsec-packages" -)
	if [ -n "$cs_extra" ]; then
		# The names go unquoted on purpose: one argument per package.
		docker exec "$host" env DEBIAN_FRONTEND=noninteractive apt-get purge -y -q $cs_extra >/dev/null || return 1
	fi
	docker exec "$host" sh -c 'rm -rf /etc/crowdsec /var/lib/crowdsec /var/log/crowdsec*
		find /etc/systemd/system -xtype l -name "crowdsec*" -delete && systemctl daemon-reload'
}

# cs_etc_sum prints one checksum over the names, modes and contents of everything in /etc/crowdsec.
cs_etc_sum() {
	docker exec "$host" sh -c 'cd /etc/crowdsec && find . -printf "%p %m\n" | sort && find . -type f -exec sha256sum {} + | sort' |
		sha256sum | cut -d ' ' -f 1
}

# cs_vault_plain prints how many credentials the host service keeps; the section expects it without a vault, where
# vault status counts them.
cs_vault_plain() {
	out=$(qd_stdout --output json vault status) || fail "qhost vault status failed: $out"
	printf '%s' "$out" | jq -e 'select(.state == "none") | .plain' || fail "the host service has a vault, which the section does not expect: $out"
}

# cs_nft_has succeeds when the nftables table of the bouncer holds the address $1.
cs_nft_has() {
	docker exec "$host" nft list table ip crowdsec | grep -qFw "$1"
}

# scenario_crowdsec runs the section; see its head.
scenario_crowdsec() {
	cs_serve
	cs_known >"$work/crowdsec-packages"
	cs_no_capi

	step 'a CrowdSec installed by hand is foreign: install refuses it and changes nothing'
	out=$(docker exec "$host" sh -ec '
		curl -fsSL -o /etc/apt/keyrings/crowdsec.asc https://packagecloud.io/crowdsec/crowdsec/gpgkey
		echo "deb [signed-by=/etc/apt/keyrings/crowdsec.asc] https://packagecloud.io/crowdsec/crowdsec/debian bookworm main" \
			>/etc/apt/sources.list.d/crowdsec.list
		apt-get update -qq -o Dir::Etc::sourcelist=/etc/apt/sources.list.d/crowdsec.list -o Dir::Etc::sourceparts=- \
			-o APT::Get::List-Cleanup=0
		env DEBIAN_FRONTEND=noninteractive apt-get install -y -q crowdsec' 2>&1) ||
		fail "cannot install CrowdSec by hand from its package source: $(printf '%s' "$out" | tail -n 40)"
	cs_sum=$(cs_etc_sum)
	[ "$(software_status crowdsec)" = foreign ] || fail "software list shows $(software_status crowdsec) for a CrowdSec that qhost did not install, want foreign"
	if out=$(as_admin 'sudo qhost software install crowdsec --confirm 2>&1'); then fail "software install took over a foreign CrowdSec: $out"; fi
	printf '%s' "$out" | grep -q 'take it over' || fail "the refused software install does not point to take-over: $out"
	[ "$(cs_etc_sum)" = "$cs_sum" ] || fail 'the refused software install changed /etc/crowdsec'
	docker exec "$host" test ! -e /etc/qhost/recipes.json || fail 'the refused software install wrote the state file'
	cs_purge || fail 'cannot purge the CrowdSec installed by hand'
	docker exec "$host" sh -c 'rm -f /etc/apt/sources.list.d/crowdsec.list /etc/apt/keyrings/crowdsec.asc /var/lib/apt/lists/packagecloud.io_*'

	step 'sudo qhost software install runs CrowdSec and its bouncer with the files of qhost and gives qhost its read access'
	packages_provide_updates || fail 'cannot refresh the local package source'
	cs_no_capi
	plain=$(cs_vault_plain)
	[ -n "$plain" ] || fail 'cannot read the vault of the host service'
	flat=$(software_apply install crowdsec ignore=198.51.100.0/24)
	install_id=$(json_value "$flat" journal_id)
	[ -n "$install_id" ] || fail "software install reports no journal entry: $flat"
	software_journal_has "$install_id" recipe.install
	[ "$(software_status crowdsec)" = installed ] || fail "software list shows $(software_status crowdsec) after software install, want installed"
	for unit in crowdsec crowdsec-firewall-bouncer; do
		[ "$(docker exec "$host" systemctl is-active "$unit")" = active ] || fail "$unit does not run after software install"
	done
	for want in 'config.yaml.local|listen_uri: "127.0.0.1:8080"' 'local_api_credentials.yaml.local|url: "http://127.0.0.1:8080/"' \
		'bouncers/crowdsec-firewall-bouncer.yaml.local|api_url: "http://127.0.0.1:8080/"' \
		'parsers/s02-enrich/qhost-whitelist.yaml|- "198.51.100.0/24"'; do
		file=/etc/crowdsec/${want%%|*}
		docker exec "$host" grep -qF -- "${want#*|}" "$file" || fail "$file lacks '${want#*|}': $(docker exec "$host" cat "$file" 2>&1)"
	done
	out=$(docker exec "$host" cscli collections list -o json 2>&1) || fail "cscli collections list failed: $out"
	printf '%s' "$out" | tr -d ' \n' | grep -q '"name":"crowdsecurity/sshd"' || fail "the collection crowdsecurity/sshd is not installed: $out"
	out=$(docker exec "$host" cscli bouncers list -o json 2>&1) || fail "cscli bouncers list failed: $out"
	printf '%s' "$out" | tr -d ' \n' | grep -q '"name":"qhost-reader"' || fail "the bouncer qhost-reader is not registered: $out"
	# cscli never shows the key again, so the vault, read without its values, shows where it went.
	[ "$(cs_vault_plain)" = $((plain + 1)) ] || fail 'the vault of the host service holds no new entry for the read key of qhost'

	step 'a decision made with cscli is set by the bouncer in its nftables table and in no other rule'
	cs_ip=192.0.2.44
	out=$(docker exec "$host" cscli decisions add --ip "$cs_ip" --duration 5m --reason 'e2e by hand' 2>&1) ||
		fail "cscli decisions add failed: $out"
	if ! (wait_for "the decision for $cs_ip in nftables" 60 cs_nft_has "$cs_ip"); then
		fail "the bouncer did not set $cs_ip: $(docker exec "$host" sh -c 'nft list ruleset; tail -n 20 /var/log/crowdsec-firewall-bouncer.log' 2>&1)"
	fi
	rules=$(docker exec "$host" nft list ruleset) || fail 'cannot read the nftables rules'
	if printf '%s\n' "$rules" | awk '/^table ip crowdsec /{ skip = 1 } !skip; /^}/{ skip = 0 }' | grep -qFw "$cs_ip"; then
		fail "an nftables rule outside the table crowdsec names $cs_ip: $rules"
	fi
	if docker exec "$host" iptables-save 2>/dev/null | grep -qFw "$cs_ip"; then fail "an iptables rule names $cs_ip"; fi

	# list and unban: added with the bans list

	step 'sudo qhost software remove removes the packages qhost installed, the bouncer qhost-reader and its key'
	flat=$(software_apply remove crowdsec)
	remove_id=$(json_value "$flat" journal_id)
	[ -n "$remove_id" ] || fail "software remove reports no journal entry: $flat"
	software_journal_has "$remove_id" recipe.remove
	for pkg in crowdsec crowdsec-firewall-bouncer-nftables; do
		[ -z "$(package_version "$pkg")" ] || fail "$pkg is still installed after software remove"
	done
	[ "$(software_status crowdsec)" = missing ] || fail "software list shows $(software_status crowdsec) after software remove, want missing"
	# The key leaves the vault only after cscli deleted the bouncer, and cscli is gone with the packages.
	[ "$(cs_vault_plain)" = "$plain" ] || fail 'the read key of qhost is still in the vault of the host service after software remove'
	cs_purge || fail 'cannot purge what the packages of CrowdSec left'
	docker exec "$host" rm -f /etc/apt/sources.list.d/qhost-crowdsec.sources /etc/apt/keyrings/qhost-crowdsec.asc /etc/qhost/recipes.json
	docker exec "$host" sh -c 'rm -f /var/lib/apt/lists/packagecloud.io_*'
	packages_reset_updates || fail 'cannot reset the package source'
	cs_unserve || fail 'cannot stop serving the copy of CrowdSec'
	log "scenario: CrowdSec installed as $install_id and removed as $remove_id; its bouncer set the decision for $cs_ip in nftables"
}
