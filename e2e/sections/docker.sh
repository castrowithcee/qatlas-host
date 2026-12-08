#!/bin/sh
# Section docker: the recipe Docker. On the simulated host, which has Docker CE from the package source of Docker,
# software list shows Docker as foreign, an install is refused in favour of the take-over, and the take-over changes
# no package and not the daemon.json: the packages, the file and the running daemon stay as they were, and removing
# the lead changes none of them either. On a second simulated host without Docker (the base image debian-nodocker,
# started here beside the first one), the deploy service cannot be set up and the refusal names the recipe; software
# install docker then writes the package source of Docker with its key, installs the five packages, starts the
# daemon and records the state, and the deploy service can be set up. The package source of that host is a local copy
# of the one of Docker, served for download.docker.com by the file server of the fakes inside that host.
# It runs on Debian and on the Rocky Linux hosts, where the recipe writes a .repo file for the repository of RHEL
# and the RPM key of Docker and installs the same five packages with dnf.
# Needs install: the host service and the release with the recipe; the helpers of the section software.
# Sourced by run.sh; defines only functions and constants.

docker_packages='docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin'

# docker_state prints a digest of everything the take-over must leave alone on the host $host: the version of every
# installed package, the daemon.json and the id of the running daemon process.
docker_state() {
	case $host_os in
	rocky*) list="rpm -qa --queryformat '%{NAME} %{VERSION}-%{RELEASE}\n'" ;;
	*) list="dpkg-query -W -f '\${Package} \${Version}\n'" ;;
	esac
	docker exec "$host" sh -c "$list | sort | sha256sum; sha256sum /etc/docker/daemon.json; systemctl show -p MainPID --value docker"
}

# docker_nodocker_start starts the simulated host without Docker, ready for qhost: booted, trusting the test CA, with
# the package source of Docker at download.docker.com and qhost installed from the test release. It sets $host to it.
docker_nodocker_start() {
	host=$prefix-nodocker
	docker volume create --label "$label" "$host-docker" >/dev/null
	docker volume create --label "$label" "$host-containerd" >/dev/null
	docker run -d --name "$host" --label "$label" --hostname qhost-e2e-nodocker --network "$net" \
		--add-host download.docker.com:127.0.0.1 --privileged --cgroupns=private --tmpfs /run --tmpfs /run/lock $(host_limits) \
		-v "$host-docker:/var/lib/docker" -v "$host-containerd:/var/lib/containerd" \
		"$(base_image "$host_os-nodocker")" >/dev/null || fail 'cannot start the host without Docker'
	wait_for 'the host without Docker to boot' 90 host_booted
	docker cp "$work/ctx/certs/ca.crt" "$host:$ca_dir/$prefix-ca.crt"
	docker exec "$host" $ca_update >/dev/null
	docker cp "$work/ctx/certs" "$host:/certs"
	docker cp "$work/ctx/fakes" "$host:/usr/local/bin/e2e-fakes"
	docker exec -d "$host" /usr/local/bin/e2e-fakes files /srv/e2e-docker
	case $host_os in
	rocky*) docker_index=rhel/${host_os#rocky}/$(docker exec "$host" uname -m)/stable/repodata/repomd.xml ;;
	*) docker_index=debian/dists/bookworm/Release ;;
	esac
	wait_for 'the package source of Docker' 20 docker exec "$host" curl -fsS -o /dev/null "https://download.docker.com/linux/$docker_index"
	as_admin 'curl -fsSL -o /tmp/install.sh https://github.com/castrowithcee/qatlas-host/releases/latest/download/install.sh &&
		sudo sh /tmp/install.sh && rm -f /tmp/install.sh' || fail 'the installer failed on the host without Docker'
	wait_for 'the host service channel' 20 docker exec "$host" sh -c 'ls /run/qhost | grep -q sock'
}

scenario_docker() {
	step 'a host that has Docker CE shows it as foreign, refuses an install and keeps everything through the take-over'
	[ "$(software_status docker)" = foreign ] || fail "software list shows $(software_status docker) for the Docker of the host, want foreign"
	if out=$(as_admin 'sudo qhost software install docker --confirm 2>&1'); then fail "software install replaced a Docker that was there: $out"; fi
	printf '%s' "$out" | grep -q 'take it over' || fail "software install over a Docker does not name the take-over: $out"
	before=$(docker_state)
	flat=$(software_apply take-over docker)
	takeover_id=$(json_value "$flat" journal_id)
	[ -n "$takeover_id" ] || fail "software take-over reports no journal entry: $flat"
	[ "$(software_status docker)" = taken-over ] || fail "software list shows $(software_status docker) after the take-over, want taken-over"
	[ "$(docker_state)" = "$before" ] || fail 'the take-over changed a package, the daemon.json or restarted the daemon'
	software_journal_has "$takeover_id" recipe.take-over
	software_apply remove docker >/dev/null
	[ "$(software_status docker)" = foreign ] || fail "software list shows $(software_status docker) after removing the lead, want foreign"
	[ "$(docker_state)" = "$before" ] || fail 'removing the lead of Docker changed a package, the daemon.json or the daemon'
	docker exec "$host" rm -f /etc/qhost/recipes.json

	step 'on a host without Docker the deploy service cannot be set up and the refusal names the recipe'
	main_host=$host
	docker_nodocker_start
	[ "$(software_status docker)" = missing ] || fail "software list shows $(software_status docker) on a host without Docker, want missing"
	if out=$(as_admin 'sudo qhost deploy-service setup --confirm --yes 2>&1'); then fail "the setup succeeded without Docker: $out"; fi
	printf '%s' "$out" | grep -q 'qhost software install docker' || fail "the refusal of the setup does not name the recipe: $out"

	step 'software install docker shows its plan, then writes the source with its key, installs Docker CE and starts it'
	if out=$(as_admin 'sudo qhost software install docker 2>&1'); then
		fail "software install without --confirm succeeded: $out"
	else
		rc=$?
		[ "$rc" -eq 2 ] || fail "software install without --confirm ended with the code $rc, want 2: $out"
	fi
	printf '%s' "$out" | grep -q 'qhost-docker.\(sources\|repo\)' || fail "the plan does not show the package source: $out"
	printf '%s' "$out" | grep -q 'docker-compose-plugin' || fail "the plan does not show the packages: $out"
	[ -z "$(package_version docker-ce)" ] || fail 'software install without --confirm installed Docker'
	flat=$(software_apply install docker)
	install_id=$(json_value "$flat" journal_id)
	[ -n "$install_id" ] || fail "software install reports no journal entry: $flat"
	for pkg in $docker_packages; do
		[ -n "$(package_version "$pkg")" ] || fail "$pkg is not installed after software install docker"
	done
	case $host_os in
	rocky*)
		docker exec "$host" grep -qx 'baseurl=https://download.docker.com/linux/rhel/$releasever/$basearch/stable' /etc/yum.repos.d/qhost-docker.repo ||
			fail 'the package source of Docker is not written for this release'
		docker exec "$host" grep -qx 'gpgcheck=1' /etc/yum.repos.d/qhost-docker.repo || fail 'the package source of Docker does not check the signatures'
		key=/etc/pki/rpm-gpg/RPM-GPG-KEY-qhost-docker
		;;
	*)
		docker exec "$host" grep -qx 'URIs: https://download.docker.com/linux/debian' /etc/apt/sources.list.d/qhost-docker.sources || fail 'the package source of Docker is not written for this release'
		docker exec "$host" grep -qx 'Suites: bookworm' /etc/apt/sources.list.d/qhost-docker.sources || fail 'the package source of Docker names the wrong suite'
		key=/etc/apt/keyrings/qhost-docker.asc
		;;
	esac
	docker exec "$host" grep -q 'BEGIN PGP PUBLIC KEY BLOCK' "$key" || fail 'the key of Docker is not written'
	[ "$(docker exec "$host" systemctl is-active docker)" = active ] || fail 'the daemon does not run after software install docker'
	docker exec "$host" docker compose version >/dev/null || fail 'docker compose does not run after software install docker'
	[ "$(software_status docker)" = installed ] || fail "software list shows $(software_status docker) after the install, want installed"
	software_journal_has "$install_id" recipe.install

	step 'the deploy service can be set up on the host that got Docker from the recipe'
	out=$(as_admin 'sudo qhost --output json deploy-service setup --confirm --yes 2>&1') || fail "the setup failed after the recipe: $out"
	printf '%s' "$out" | grep -q '"changed": *true' || fail "the setup did not report a change: $out"
	wait_for 'the deploy service to run' 30 docker exec "$host" systemctl is-active qhost-deploy

	docker rm -f -v "$host" >/dev/null
	docker volume rm "$host-docker" "$host-containerd" >/dev/null
	host=$main_host
	log "scenario: Docker taken over as $takeover_id and installed as $install_id, deploy service set up on the new host"
}
