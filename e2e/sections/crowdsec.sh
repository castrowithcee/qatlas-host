#!/bin/sh
# Section crowdsec: the recipe CrowdSec. The package source of CrowdSec and what its package fetches from the CrowdSec
# Hub are copied into the base image (see base.Dockerfile); the file server of the fakes serves them on the host for
# packagecloud.io, cdn-hub.crowdsec.net, hub-data.crowdsec.net and version.crowdsec.net, with the signed index of the
# package source as it is, and the packages of Debian that the bouncer needs come from the local package source. A
# CrowdSec installed by hand is foreign: software install refuses it and leaves /etc/crowdsec as it was, and it is
# purged again. sudo qhost software install then runs CrowdSec and its firewall bouncer with the files of qhost, the
# collection of SSH installed, and registers the bouncer qhost-reader, whose key goes to the vault of the host service.
# A decision made by hand with cscli is set by the bouncer in its nftables table and in no other rule. qhost software
# bans lists it without sudo, read from the local API with the key of the vault; sudo qhost software unban crowdsec
# changes nothing without --confirm, deletes the decision with it as a journal entry, and the undo makes it again.
# Logs of failed SSH logins that CrowdSec reads once get their address a decision of four hours, and a longer one when
# the same address comes back.
# A login from a client container after many wrong passwords is a suspected break-in: the proposed block of its address,
# applied in an SSH login of the administrator, makes a decision of CrowdSec, which the undo deletes.
# The automatic reaction is off until then. Switched on, it ends the suspicious session alone and blocks the address
# for a minute by itself, also for a login whose only suspicion is a decision that was deleted before it.
# Removing the recipe removes the packages qhost installed, the bouncer qhost-reader and its key; what the packages
# leave is purged, so the host has the packages it had before.
# Deviation of the test environment only: the host cannot reach the central API of CrowdSec, so every install here
# answers the question of the package about it (debconf crowdsec/capi) with no. On a real host the package registers
# with the central API, which no test can do without the internet.
# On the Rocky Linux hosts the packages come from the copy of the RPM package source of CrowdSec, whose signature the key
# of the recipe checks. The package asks no question there; its registration fails without the internet and is passed over.
# Needs install: the host service, its vault, the release and the journal of the host changes. software bans also
# asks the root helper for fail2ban, which comes with an update only; the section sets it up with the repair of the
# doctor, as the section fail2ban does. It uses the helpers of the section software.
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
		"https://packagecloud.io/crowdsec/crowdsec/$cs_index"
}

# cs_unserve undoes cs_serve and the answer of cs_no_capi.
cs_unserve() {
	docker exec "$host" sh -ec '
		kill "$(cat /run/qhost-e2e-crowdsec.pid)"
		rm -rf /run/qhost-e2e-crowdsec.pid /usr/local/bin/e2e-fakes /certs
		grep -v qhost-e2e-crowdsec /etc/hosts >/tmp/hosts.e2e
		cat /tmp/hosts.e2e >/etc/hosts
		rm -f /tmp/hosts.e2e
		if command -v debconf-communicate >/dev/null; then echo PURGE | debconf-communicate crowdsec >/dev/null || true; fi'
}

# cs_no_capi answers the question of the package about the central API with no; see the head of the section.
cs_no_capi() {
	case $host_os in rocky*) return 0 ;; esac
	echo 'crowdsec crowdsec/capi boolean false' | docker exec -i "$host" debconf-set-selections
}

# cs_by_hand installs CrowdSec without qhost, from its package source.
cs_by_hand() {
	case $host_os in
	rocky*)
		docker exec "$host" sh -ec 'dnf install -y --nogpgcheck --disablerepo="*" --enablerepo=byhand \
			--repofrompath="byhand,https://packagecloud.io/crowdsec/crowdsec/rpm_any/rpm_any/$(uname -m)" crowdsec
			rm -rf /var/cache/dnf/byhand*'
		;;
	*)
		docker exec "$host" sh -ec '
			curl -fsSL -o /etc/apt/keyrings/crowdsec.asc https://packagecloud.io/crowdsec/crowdsec/gpgkey
			echo "deb [signed-by=/etc/apt/keyrings/crowdsec.asc] https://packagecloud.io/crowdsec/crowdsec/debian bookworm main" \
				>/etc/apt/sources.list.d/crowdsec.list
			apt-get update -qq -o Dir::Etc::sourcelist=/etc/apt/sources.list.d/crowdsec.list -o Dir::Etc::sourceparts=- \
				-o APT::Get::List-Cleanup=0
			env DEBIAN_FRONTEND=noninteractive apt-get install -y -q crowdsec'
		;;
	esac
}

# cs_source_drop removes the package source of CrowdSec, the one made by hand or the one of qhost, with its key and cache.
cs_source_drop() {
	case $host_os in
	rocky*)
		docker exec "$host" sh -ec '
			rm -rf /etc/yum.repos.d/qhost-crowdsec.repo /etc/pki/rpm-gpg/RPM-GPG-KEY-qhost-crowdsec /var/cache/dnf/qhost-crowdsec*
			for key in $(rpm -qa gpg-pubkey --queryformat "%{NAME}-%{VERSION}-%{RELEASE} %{SUMMARY}\n" | awk "tolower(\$0) ~ /crowdsec/ { print \$1 }"); do
				rpm -e "$key"
			done'
		;;
	*)
		docker exec "$host" sh -c 'rm -f /etc/apt/sources.list.d/crowdsec.list /etc/apt/keyrings/crowdsec.asc \
			/etc/apt/sources.list.d/qhost-crowdsec.sources /etc/apt/keyrings/qhost-crowdsec.asc /var/lib/apt/lists/packagecloud.io_*'
		;;
	esac
}

# cs_known prints the packages that the host knows, on Debian also those with configuration files left, sorted.
cs_known() {
	case $host_os in
	rocky*) docker exec "$host" rpm -qa --queryformat '%{NAME}\n' | grep -vx gpg-pubkey | sort -u ;;
	*) docker exec "$host" dpkg-query -W -f '${db:Status-Abbrev} ${Package}\n' | awk '$1 != "un" { print $2 }' | sort ;;
	esac
}

# cs_purge purges every package that the host knows now but did not at the start of the section, and what CrowdSec leaves
# that no package owns: the timer of the hub update, the tables of the bouncer, the files and the links of units the
# packages enabled.
cs_purge() {
	docker exec "$host" sh -c 'systemctl stop crowdsec-hubupdate.timer; nft delete table ip crowdsec; nft delete table ip6 crowdsec6' \
		>/dev/null 2>&1 || true
	cs_extra=$(cs_known | comm -13 "$work/crowdsec-packages" -)
	if [ -n "$cs_extra" ]; then
		# The names go unquoted on purpose: one argument per package.
		case $host_os in
		rocky*) docker exec "$host" rpm -e $cs_extra >/dev/null || return 1 ;;
		*) docker exec "$host" env DEBIAN_FRONTEND=noninteractive apt-get purge -y -q $cs_extra >/dev/null || return 1 ;;
		esac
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

# cs_decided succeeds when cscli lists a decision for exactly the address $1.
cs_decided() {
	docker exec "$host" cscli decisions list --ip "$1" -o json | tr -d ' \n' | grep -qF "\"value\":\"$1\""
}

# cs_bans prints the bans that qhost software bans reads without sudo, as JSON with every space and line break
# removed; the warning about fail2ban, which the section does not install, is part of it.
cs_bans() {
	out=$(as_admin 'qhost --output json software bans 2>&1') || fail "qhost software bans failed: $out"
	printf '%s' "$out" | tr -d ' \n'
}

# cs_lists succeeds when the bans $1, as cs_bans prints them, hold the address $2 as a decision made by hand with
# cscli. The bans are read by the caller, so that a failed read ends the section and never passes as no ban.
cs_lists() {
	printf '%s' "$1" | grep -qF "\"tool\":\"crowdsec\",\"jail\":\"cscli\",\"address\":\"$2\""
}

# cs_attack lets CrowdSec read a log of failed SSH logins from the address $1 once.
cs_attack() {
	docker exec "$host" sh -ec '
		now=$(date "+%b %e %H:%M:%S")
		for i in 1 2 3 4 5 6 7 8; do
			echo "$now host sshd[4$i]: Failed password for invalid user demo$i from $1 port 4242 ssh2"
		done >/tmp/e2e-attack.log
		crowdsec -c /etc/crowdsec/config.yaml -dsn file:///tmp/e2e-attack.log -type syslog -no-api
		rm /tmp/e2e-attack.log' sh "$1" >"$work/crowdsec-attack.log" 2>&1 ||
		fail "CrowdSec cannot read the log of failed logins: $(tail -n 20 "$work/crowdsec-attack.log")"
}

# cs_hours succeeds when the longest decision for the address $1 has at least $2 and less than $3 hours left.
cs_hours() {
	docker exec "$host" cscli decisions list --ip "$1" -o json | tr -d ' \n' | grep -o '"duration":"[0-9]*h' | grep -o '[0-9]*' |
		sort -n | tail -n 1 | awk -v min="$2" -v max="$3" '{ ok = $1 >= min && $1 < max } END { exit !ok }'
}

# cs_block breaks in from a client container and lets the administrator, logged in over SSH, apply the proposed block
# of its address, then takes it back. CrowdSec is stopped during the failed logins, or its bouncer would cut the client
# off before the successful one.
cs_block() {
	cs_client=$prefix-crowdsec-client
	docker run -d --name "$cs_client" --label "$label" --network "$net" "$(host_image)" sleep infinity >/dev/null ||
		fail 'cannot start the client container'
	cs_from=$(docker inspect -f "{{(index .NetworkSettings.Networks \"$net\").IPAddress}}" "$cs_client")
	[ -n "$cs_from" ] || fail 'the client container has no address in the test network'
	docker exec "$host" systemctl stop crowdsec || fail 'cannot stop CrowdSec'
	sus_break_in "$cs_client"
	docker exec "$host" systemctl start crowdsec || fail 'cannot start CrowdSec'
	sus_wait_proposals "$cs_from" address.block
	sus_br_off_check "$cs_from" cs_decided
	cs_id=$(sus_proposal "$cs_from" address.block)
	cs_fp=$(as_admin "qhost --output json proposal show $cs_id" | jq -r '.fingerprint')
	[ -n "$cs_fp" ] || fail "cannot read the proposal $cs_id"
	sus_admin_login
	out=$(as_admin "$(sus_ssh_admin) sudo qhost --output json host apply --proposal $cs_id --fingerprint $cs_fp --confirm" 2>&1 </dev/null) ||
		fail "the proposal $cs_id was not applied: $out"
	sus_admin_logout
	cs_decided "$cs_from" || fail "CrowdSec holds no decision for $cs_from: $out"
	cs_block_id=$(as_admin 'sudo qhost --output json host journal' |
		jq -r '[.. | objects | select(.action? == "address.block" and .result? == "applied") | .id] | first // empty')
	[ -n "$cs_block_id" ] || fail 'the journal lacks the block of the address'
	out=$(as_admin "sudo qhost --output json host undo $cs_block_id --confirm 2>&1") || fail "undo of the block failed: $out"
	if cs_decided "$cs_from"; then fail "CrowdSec still decides about $cs_from after the undo"; fi
	sus_cleanup "$cs_from"
	docker rm -f "$cs_client" >/dev/null || fail 'cannot remove the client container'
}

cs_free() { ! cs_decided "$1"; }

cs_nft_free() { ! cs_nft_has "$1"; }

# cs_looks prints how often the root helper has read the logins, which the security watch does once a minute.
cs_looks() {
	docker exec "$host" journalctl --no-pager -o cat -u 'qhost-helper@*' | grep -cx 'task auth-events: ok' || true
}

# cs_looked succeeds after two more reads than $1: the second belongs to a look that read the bans after the first
# call.
cs_looked() {
	[ "$(cs_looks)" -ge $(($1 + 2)) ]
}

# cs_clean_client starts client containers until one has an address without a failed login; cs_clean counts them.
cs_clean_client() {
	for cs_clean in 1 2 3 4 5; do
		sus_client "$prefix-crowdsec-clean$cs_clean"
		docker exec "$host" sh -c "journalctl --no-pager -o cat _COMM=sshd + _COMM=sshd-session | grep -Eq '^(Failed|Invalid) .* from $sus_ip port'" ||
			return 0
	done
	fail 'no client container has an address without failed logins'
}

# cs_reaction breaks in with the automatic reaction on: once after many wrong passwords, with CrowdSec stopped during
# them as in cs_block, and once after none, from an address whose decision was deleted after the watch saw it, which
# only the alerts of CrowdSec still tell.
cs_reaction() {
	cs_client=$prefix-crowdsec-reaction
	sus_client "$cs_client"
	sus_br_on
	sus_other_session
	docker exec "$host" systemctl stop crowdsec || fail 'cannot stop CrowdSec'
	sus_fail_logins "$cs_client"
	docker exec "$host" systemctl start crowdsec || fail 'cannot start CrowdSec'
	sus_open_session "$cs_client"
	sus_br_expect "$sus_ip" cs_decided
	if ! (wait_for "the end of the block of $sus_ip" 150 cs_free "$sus_ip"); then fail "the block of $sus_ip does not end: $(sus_br_log)"; fi
	sus_cleanup "$sus_ip"

	cs_clean_client
	sus_other_session
	sus_askpass "$prefix-crowdsec-clean$cs_clean"
	out=$(docker exec "$host" cscli decisions add --ip "$sus_ip" --duration 10m --reason 'e2e lifted' 2>&1) || fail "cscli decisions add failed: $out"
	cs_seen=$(cs_looks)
	if ! (wait_for 'the security watch to see the decision' 180 cs_looked "$cs_seen"); then fail "the security watch did not look: $(sus_br_log)"; fi
	out=$(docker exec "$host" cscli decisions delete --ip "$sus_ip" 2>&1) || fail "cscli decisions delete failed: $out"
	wait_for "the bouncer to lift $sus_ip" 60 cs_nft_free "$sus_ip"
	sus_open_session "$prefix-crowdsec-clean$cs_clean"
	sus_br_expect "$sus_ip" cs_decided
	sus_cleanup "$sus_ip"
	sus_br_off
	docker rm -f "$cs_client" >/dev/null || fail 'cannot remove the client container'
	while [ "$cs_clean" -gt 0 ]; do
		docker rm -f "$prefix-crowdsec-clean$cs_clean" >/dev/null || fail 'cannot remove a client container'
		cs_clean=$((cs_clean - 1))
	done
}

# scenario_crowdsec runs the section; see its head.
scenario_crowdsec() {
	case $host_os in
	rocky*) cs_index=rpm_any/rpm_any/$(docker exec "$host" uname -m)/repodata/repomd.xml ;;
	*) cs_index=debian/dists/bookworm/InRelease ;;
	esac
	cs_serve
	cs_known >"$work/crowdsec-packages"
	cs_no_capi

	step 'a CrowdSec installed by hand is foreign: install refuses it and changes nothing'
	out=$(cs_by_hand 2>&1) ||
		fail "cannot install CrowdSec by hand from its package source: $(printf '%s' "$out" | tail -n 40)"
	cs_sum=$(cs_etc_sum)
	[ "$(software_status crowdsec)" = foreign ] || fail "software list shows $(software_status crowdsec) for a CrowdSec that qhost did not install, want foreign"
	if out=$(as_admin 'sudo qhost software install crowdsec --confirm 2>&1'); then fail "software install took over a foreign CrowdSec: $out"; fi
	printf '%s' "$out" | grep -q 'take it over' || fail "the refused software install does not point to take-over: $out"
	[ "$(cs_etc_sum)" = "$cs_sum" ] || fail 'the refused software install changed /etc/crowdsec'
	docker exec "$host" test ! -e /etc/qhost/recipes.json || fail 'the refused software install wrote the state file'
	cs_purge || fail 'cannot purge the CrowdSec installed by hand'
	cs_source_drop || fail 'cannot remove the package source of CrowdSec'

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

	step 'qhost software bans lists the decision without sudo, read with the key of the vault'
	out=$(as_admin 'sudo qhost doctor helper-unit.content --confirm 2>&1') || true
	[ "$(docker exec "$host" systemctl is-active qhost-helper.socket)" = active ] || fail "the doctor did not set up the root helper: $out"
	flat=$(cs_bans)
	cs_lists "$flat" "$cs_ip" || fail "qhost software bans does not list $cs_ip as a decision of CrowdSec: $flat"

	step 'sudo qhost software unban crowdsec changes nothing without --confirm, deletes the decision with it, and the undo makes it again'
	if out=$(as_admin "sudo qhost software unban crowdsec $cs_ip 2>&1"); then
		fail "software unban crowdsec without --confirm succeeded: $out"
	else
		rc=$?
		[ "$rc" -eq 2 ] || fail "software unban crowdsec without --confirm ended with the code $rc, want 2: $out"
	fi
	cs_decided "$cs_ip" || fail 'software unban crowdsec without --confirm deleted the decision'
	flat=$(software_apply unban crowdsec "$cs_ip")
	unban_id=$(json_value "$flat" journal_id)
	[ -n "$unban_id" ] || fail "software unban crowdsec reports no journal entry: $flat"
	software_journal_has "$unban_id" crowdsec.unban
	if cs_decided "$cs_ip"; then fail "cscli still lists a decision for $cs_ip after the unban"; fi
	flat=$(cs_bans)
	if cs_lists "$flat" "$cs_ip"; then fail "qhost software bans still lists $cs_ip after the unban: $flat"; fi
	out=$(as_admin "sudo qhost --output json host undo $unban_id --confirm 2>&1") || fail "undo of software unban crowdsec failed: $out"
	cs_decided "$cs_ip" || fail "the undo of software unban crowdsec did not make a decision for $cs_ip again"
	flat=$(cs_bans)
	cs_lists "$flat" "$cs_ip" || fail "qhost software bans does not list $cs_ip after the undo: $flat"
	software_apply unban crowdsec "$cs_ip" >/dev/null
	if cs_decided "$cs_ip"; then fail "cscli still lists a decision for $cs_ip after the second unban"; fi

	step 'an address that attacks again is blocked longer than the first time'
	cs_back=203.0.113.7
	cs_attack "$cs_back"
	if ! (wait_for "the first decision for $cs_back" 30 cs_hours "$cs_back" 3 4); then
		fail "CrowdSec does not block $cs_back for four hours: $(docker exec "$host" cscli decisions list -a 2>&1)"
	fi
	cs_attack "$cs_back"
	if ! (wait_for "a longer decision for $cs_back" 30 cs_hours "$cs_back" 7 169); then
		fail "CrowdSec does not block $cs_back longer the second time: $(docker exec "$host" cscli decisions list -a 2>&1)"
	fi

	step 'a break-in is answered with a proposal to block the address, which blocks it through CrowdSec and can be taken back'
	cs_block

	step 'with the automatic reaction on a break-in ends that session alone and blocks its address for a while'
	cs_reaction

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
	docker exec "$host" rm -f /etc/qhost/recipes.json
	cs_source_drop || fail 'cannot remove the package source of CrowdSec'
	packages_reset_updates || fail 'cannot reset the package source'
	cs_unserve || fail 'cannot stop serving the copy of CrowdSec'
	log "scenario: CrowdSec installed as $install_id and removed as $remove_id; its bouncer set the decision for $cs_ip in nftables, lifted as $unban_id"
}
