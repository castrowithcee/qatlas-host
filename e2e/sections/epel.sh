#!/bin/sh
# Section epel: the recipes restic, borg, fzf and micro on the Rocky Linux hosts, where their packages are only in EPEL. A copy of
# EPEL is built into the base image (see base.Dockerfile): the real packages with the signature of EPEL, an index and a
# metalink that names it. The file server of the fakes serves it on the host for mirrors.fedoraproject.org, the
# address of the metalink in the .repo file that qhost writes, and for the mirror the metalink names; the other package
# sources of the host are put aside, since it has no internet, and a stand-in for CRB, off at first, takes their place.
# software install restic first shows its plan, which names EPEL for all packages of the host and CRB, and changes
# nothing. With --confirm it then writes the .repo file and the key of EPEL, turns CRB on and installs the package from
# the copy, whose signature the key checks; the undo takes all of it back, CRB included. A second install, of borg,
# finds the .repo file of the first run, writes nothing of EPEL again and leaves the file as it was; removing both tools
# keeps the file, as it does for every package source qhost wrote. fzf and micro install, are taken over and are removed with
# the same source. The section puts the host back as it found it.
# On Debian it does nothing: the four tools are in the sources of the distribution, which the section software installs
# from.
# Needs install: the host service and the release; the helpers of the section software.
# Sourced by run.sh; defines only functions and constants.

epel_names='mirrors.fedoraproject.org epel-mirror.qhoste2e.test'
epel_repo=/etc/yum.repos.d/qhost-epel.repo
epel_key=/etc/pki/rpm-gpg/RPM-GPG-KEY-qhost-epel
epel_crb=/etc/yum.repos.d/qhost-e2e-crb.repo
epel_off=/var/lib/qhost-e2e/repos-off-epel

# epel_serve makes the copy of EPEL reachable under the names of the metalink and of the mirror, puts the other package
# sources aside and writes the stand-in for CRB, off.
epel_serve() {
	docker cp "$work/ctx/certs" "$host:/certs"
	docker cp "$work/ctx/fakes" "$host:/usr/local/bin/e2e-fakes"
	docker exec "$host" sh -ec '
		echo "127.0.0.1 '"$epel_names"' # qhost-e2e-epel" >>/etc/hosts
		mkdir -p '"$epel_off"'
		mv /etc/yum.repos.d/*.repo '"$epel_off"'/
		printf "[crb]\nname=crb\nbaseurl=file:///srv/e2e-crb\nenabled=0\ngpgcheck=0\n" >'"$epel_crb"
	docker exec -d "$host" sh -c 'echo $$ >/run/qhost-e2e-epel.pid && exec /usr/local/bin/e2e-fakes files /srv/e2e-epel'
	wait_for 'the copy of EPEL' 20 docker exec "$host" curl -fsS -o /dev/null \
		"https://mirrors.fedoraproject.org/metalink?repo=epel-${host_os#rocky}&arch=$(docker exec "$host" uname -m)"
}

# epel_unserve undoes epel_serve and what a run of qhost leaves: the key that dnf imported from the key file, the cache
# of the source, the state file of the recipes and the source and key files.
epel_unserve() {
	docker exec "$host" sh -ec '
		kill "$(cat /run/qhost-e2e-epel.pid)"
		rm -rf /run/qhost-e2e-epel.pid /usr/local/bin/e2e-fakes /certs '"$epel_crb $epel_repo $epel_key"' /var/cache/dnf/qhost-epel* /etc/qhost/recipes.json
		grep -v qhost-e2e-epel /etc/hosts >/tmp/hosts.e2e
		cat /tmp/hosts.e2e >/etc/hosts
		rm -f /tmp/hosts.e2e
		mv '"$epel_off"'/*.repo /etc/yum.repos.d/
		rmdir '"$epel_off"'
		for key in $(rpm -qa gpg-pubkey --queryformat "%{NAME}-%{VERSION}-%{RELEASE} %{SUMMARY}\n" | awk "tolower(\$0) ~ /epel/ { print \$1 }"); do
			rpm -e "$key"
		done'
}

# epel_crb_on prints yes when the stand-in for CRB is on.
epel_crb_on() {
	if docker exec "$host" grep -qx 'enabled=1' "$epel_crb"; then echo yes; else echo no; fi
}

scenario_epel() {
	case $host_os in
	rocky*) ;;
	*)
		log 'scenario: the tools of EPEL come from the distribution on this host; nothing to do for EPEL'
		return 0
		;;
	esac
	epel_serve
	[ "$(epel_crb_on)" = no ] || fail 'the stand-in for CRB is on before the install'

	step 'software install restic shows the plan with EPEL for all packages and CRB, and changes nothing without --confirm'
	if out=$(as_admin 'sudo qhost software install restic 2>&1'); then
		fail "software install without --confirm succeeded: $out"
	else
		rc=$?
		[ "$rc" -eq 2 ] || fail "software install without --confirm ended with the code $rc, want 2: $out"
	fi
	printf '%s' "$out" | grep -q 'qhost-epel.repo' || fail "the plan does not show the package source of EPEL: $out"
	printf '%s' "$out" | grep -q 'all packages of this host' || fail "the plan does not say that EPEL applies to all packages: $out"
	printf '%s' "$out" | grep -q 'CRB' || fail "the plan does not name CRB: $out"
	docker exec "$host" test ! -e "$epel_repo" || fail 'software install without --confirm wrote the source of EPEL'
	[ "$(epel_crb_on)" = no ] || fail 'software install without --confirm turned CRB on'
	[ -z "$(package_version restic)" ] || fail 'software install without --confirm installed restic'

	step 'software install restic --confirm sets EPEL up with its key, turns CRB on and installs the package from the copy'
	flat=$(software_apply install restic)
	install_id=$(json_value "$flat" journal_id)
	[ -n "$install_id" ] || fail "software install reports no journal entry: $flat"
	[ -n "$(package_version restic)" ] || fail 'restic is not installed after software install restic'
	docker exec "$host" restic version >/dev/null || fail 'restic does not run'
	docker exec "$host" grep -qx "metalink=https://mirrors.fedoraproject.org/metalink?repo=epel-${host_os#rocky}&arch=\$basearch" "$epel_repo" ||
		fail 'the source of EPEL does not name the metalink of this release'
	docker exec "$host" grep -qx 'gpgcheck=1' "$epel_repo" || fail 'the source of EPEL does not check the signatures'
	docker exec "$host" grep -q 'BEGIN PGP PUBLIC KEY BLOCK' "$epel_key" || fail 'the key of EPEL is not written'
	[ "$(epel_crb_on)" = yes ] || fail 'CRB is not on after the install'
	[ "$(software_status restic)" = installed ] || fail "software list shows $(software_status restic) after the install, want installed"
	software_journal_has "$install_id" recipe.install

	step 'the undo takes the package, the source, the key and CRB back'
	out=$(as_admin "sudo qhost --output json host undo $install_id --confirm 2>&1") || fail "undo of software install restic failed: $out"
	[ -z "$(package_version restic)" ] || fail 'the undo left restic installed'
	docker exec "$host" test ! -e "$epel_repo" || fail 'the undo left the source of EPEL'
	docker exec "$host" test ! -e "$epel_key" || fail 'the undo left the key of EPEL'
	[ "$(epel_crb_on)" = no ] || fail 'the undo left CRB on'

	step 'a source of EPEL that is there is used as it is: borg installs without a second one, and remove keeps the source'
	flat=$(software_apply install restic)
	sum=$(docker exec "$host" sha256sum "$epel_repo")
	out=$(as_admin 'sudo qhost software install borg 2>&1') && fail "software install borg without --confirm succeeded: $out"
	printf '%s' "$out" | grep -q 'qhost-epel.repo' && fail "the plan of borg sets EPEL up again: $out"
	flat=$(software_apply install borg)
	[ -n "$(package_version borgbackup)" ] || fail 'borgbackup is not installed after software install borg'
	docker exec "$host" borg --version >/dev/null || fail 'borg does not run'
	[ "$(docker exec "$host" sha256sum "$epel_repo")" = "$sum" ] || fail 'the install of borg changed the source of EPEL'
	software_apply remove borg >/dev/null
	software_apply remove restic >/dev/null
	[ -z "$(package_version borgbackup)$(package_version restic)" ] || fail 'software remove left a package'
	docker exec "$host" test -e "$epel_repo" || fail 'software remove took the source of EPEL away'

	step 'fzf and micro install from EPEL, are taken over when they are there, and removing a taken-over tool keeps it'
	for tool in fzf micro; do
		software_apply install "$tool" >/dev/null
		docker exec "$host" "$tool" --version >/dev/null || fail "$tool does not run after software install $tool"
		[ "$(software_status "$tool")" = installed ] || fail "software list shows $(software_status "$tool") for $tool, want installed"
		software_apply remove "$tool" >/dev/null
		[ -z "$(package_version "$tool")" ] || fail "$tool is still installed after software remove $tool"
		docker exec "$host" dnf install -y -q "$tool" >/dev/null || fail "cannot install $tool by hand"
		[ "$(software_status "$tool")" = foreign ] || fail "software list shows $(software_status "$tool") for $tool installed by hand, want foreign"
		software_apply take-over "$tool" >/dev/null
		[ "$(software_status "$tool")" = taken-over ] || fail "software list shows $(software_status "$tool") for $tool, want taken-over"
		software_apply remove "$tool" >/dev/null
		[ -n "$(package_version "$tool")" ] || fail "software remove of a taken-over $tool removed its package"
		docker exec "$host" rpm -e "$tool" || fail "cannot remove $tool"
	done

	step 'a host that has EPEL from epel-release is left alone'
	docker exec "$host" sh -ec 'cp '"$epel_repo"' /etc/yum.repos.d/epel.repo && rm -f '"$epel_repo"
	out=$(as_admin 'sudo qhost software install restic 2>&1') && fail "software install without --confirm succeeded: $out"
	printf '%s' "$out" | grep -q 'qhost-epel.repo' && fail "the plan sets EPEL up although epel.repo is there: $out"
	docker exec "$host" rm -f /etc/yum.repos.d/epel.repo

	epel_unserve
	log "scenario: restic installed with EPEL as $install_id and taken back, borg, fzf and micro installed from the source that was there"
}
