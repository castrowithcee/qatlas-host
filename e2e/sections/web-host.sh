#!/bin/sh
# Section web-host: the collection Web host, set up on a simulated host without Docker (the base image debian-nodocker,
# started here beside the first one, with the package source of Docker served as in the section docker and the local
# package source of the image for fail2ban; the file server of the first leaves port 443 once Docker is installed, so that
# Caddy can publish it). A bad answer
# (proxy=nginx) and a call without --confirm change nothing: no Docker, no stack, no state. Then one call, qhost software
# install web-host proxy=caddy --enable-deploy --confirm, installs Docker CE, sets up the deploy service and the Caddy stack
# and installs fail2ban, as three changes of their own in this order: the journal lists recipe.install for each, Docker
# runs, Caddy runs (the test release names the Caddy image of the registry of the environment), fail2ban runs and
# software list shows all three as installed. A route from w.routes.test to a demo service on port 8080 of that host is
# answered by Caddy over HTTPS. A second call changes nothing and a call for the other proxy is refused while qhost leads
# Caddy. The simulated host is removed at the end, and when a step fails the environment is torn down with the others.
# Debian only: fail2ban comes from EPEL on the RHEL family, which the local package source does not hold.
# Needs install: the host service and the release with the recipes; it uses the helpers of the sections software and
# traefik-routes (the answers of a proxy).
# Sourced by run.sh; defines only functions and constants.

# wh_diagnose logs what shows why the collection did not reach its end.
wh_diagnose() {
	log 'scenario: the collection did not behave as expected; its diagnosis follows'
	log "scenario: software: $(as_admin 'qhost software list --output table 2>&1')"
	log "scenario: journal: $(as_admin 'sudo qhost host journal --output table 2>&1' | cut -c 1-200)"
	log "scenario: containers: $(docker exec "$host" docker ps -a --format '{{.Names}} {{.Image}} {{.Status}}' 2>&1)"
	log "scenario: state of Caddy: $(docker exec "$host" docker inspect -f '{{.State.Status}} {{.State.Error}} {{.State.ExitCode}}' caddy-caddy-1 2>&1)"
	log "scenario: log of Caddy: $(docker exec "$host" docker logs --tail 30 caddy-caddy-1 2>&1)"
	log "scenario: networks: $(docker exec "$host" docker network ls 2>&1)"
	log "scenario: stacks: $(qd stack list 2>&1)"
	log "scenario: status of the stack caddy: $(qd --output json status | grep 'stack.caddy' 2>&1)"
	log "scenario: listeners: $(docker exec "$host" ss -ltnp 2>&1)"
	log "scenario: journal of the deploy service: $(docker exec "$host" journalctl -u qhost-deploy -n 80 --no-pager 2>&1)"
}

# wh_nothing_changed fails unless the host still has no Docker, no state file of the recipes and no stack folder.
wh_nothing_changed() {
	[ -z "$(package_version docker-ce)" ] || fail "$1 installed Docker"
	docker exec "$host" test ! -e /etc/qhost/recipes.json || fail "$1 wrote the state of the recipes"
	docker exec "$host" test ! -e /srv/qhost/stacks/caddy || fail "$1 wrote the stack of Caddy"
}

scenario_web_host() {
	main_host=$host
	docker_nodocker_start
	trap 'wh_diagnose' EXIT
	# The image without Docker has no package source but that of Docker; fail2ban comes from the local one, as in the section fail2ban.
	packages_provide_updates || fail 'cannot set up the local package source on the host without Docker'
	[ "$(software_status docker)" = missing ] || fail "software list shows $(software_status docker) for Docker on the host without Docker, want missing"

	step 'a bad answer and a call without --confirm change nothing, and the plan names every step'
	if out=$(as_admin 'sudo qhost software install web-host proxy=nginx --confirm 2>&1'); then fail "the answer proxy=nginx was accepted: $out"; fi
	wh_nothing_changed 'the refused answer'
	if out=$(as_admin 'sudo qhost software install web-host proxy=caddy --enable-deploy 2>&1'); then
		fail "software install web-host without --confirm succeeded: $out"
	else
		rc=$?
		[ "$rc" -eq 2 ] || fail "software install web-host without --confirm ended with the code $rc, want 2: $out"
	fi
	for want in 'Step 1 of 3, docker: install' 'Step 2 of 3, caddy: install' 'Step 3 of 3, fail2ban: install' 'qhost-docker.sources'; do
		printf '%s' "$out" | grep -qF "$want" || fail "the plan lacks '$want': $out"
	done
	wh_nothing_changed 'the call without --confirm'

	step 'software install web-host sets up Docker, Caddy and fail2ban in this order, each as a change of its own'
	# The file server for download.docker.com listens on port 443 of the host, which Caddy publishes too: it goes as soon as
	# the packages of Docker are installed, which are all it serves.
	docker exec -d "$host" sh -c 'until dpkg-query -W -f "\${Status}" docker-compose-plugin 2>/dev/null | grep -q "install ok installed"; do sleep 0.2; done
		pkill -f "e2e-fakes fil[e]s"'
	flat=$(software_apply install web-host proxy=caddy --enable-deploy)
	ids=$(json_value "$flat" journal_id | tr ',' ' ')
	[ "$(printf '%s\n' $ids | wc -l)" -eq 3 ] || fail "software install web-host reports no three journal entries: $flat"
	set -- $ids
	software_journal_has "$1" recipe.install
	software_journal_has "$2" recipe.install
	software_journal_has "$3" recipe.install
	for want in docker caddy fail2ban; do
		[ "$(software_status "$want")" = installed ] || fail "software list shows $(software_status "$want") for $want, want installed"
	done
	[ "$(docker exec "$host" systemctl is-active docker)" = active ] || fail 'Docker does not run after the collection'
	[ "$(docker exec "$host" systemctl is-active fail2ban)" = active ] || fail 'fail2ban does not run after the collection'
	docker exec "$host" fail2ban-client ping >/dev/null || fail 'fail2ban does not answer after the collection'
	wait_for 'the Caddy stack to run' 180 rt_stack_running caddy
	docker exec "$host" docker inspect -f '{{.Config.Image}}' "$(rt_containers caddy | head -n 1)" | grep -qxF "$test_caddy_image" ||
		fail "Caddy does not run the image $test_caddy_image"

	step 'a second call changes nothing and the other proxy is refused while Caddy is led'
	flat=$(software_apply install web-host)
	[ -z "$(json_value "$flat" journal_id)" ] || fail "the second call made a change: $flat"
	if out=$(as_admin 'sudo qhost software install web-host proxy=traefik --confirm 2>&1'); then fail "a second proxy was accepted: $out"; fi
	printf '%s' "$out" | grep -q 'no second one' || fail "the refusal of the second proxy does not say so: $out"
	[ "$(software_status traefik)" = missing ] || fail 'a Traefik exists after the refused call'

	step 'a route to a demo service on the host is answered by Caddy over HTTPS'
	docker exec "$host" ufw --force enable >/dev/null 2>&1 || fail 'ufw could not be turned on'
	docker exec "$host" docker run -d --name "$rt_hostsvc" --network host -e DEMO_NAME=host-svc -e DEMO_VERSION=1.0.0 \
		"registry.$domain/demo/app:1.0.0" >/dev/null || fail 'cannot start the demo service on the host'
	wait_for 'the demo service on the host' 60 docker exec "$host" curl -sf --max-time 5 -o /dev/null http://127.0.0.1:8080/
	out=$(as_admin "sudo qhost --output json route add w.$rt_domain host 8080 --cert internal --confirm 2>&1") || fail "route add failed: $out"
	wait_for 'Caddy to answer w.routes.test with the host service' 120 rt_answers w.$rt_domain 'host-svc 1.0.0'

	trap - EXIT
	docker rm -f -v "$host" >/dev/null
	docker volume rm "$host-docker" "$host-containerd" >/dev/null
	host=$main_host
	log "scenario: the collection Web host set up Docker, Caddy and fail2ban as $(printf '%s' "$ids" | tr ' ' ',') and Caddy answered a route"
}
