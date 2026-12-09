#!/bin/sh
# Section traefik-routes: the Traefik recipe and the routes from a domain to an app. The recipe installs Traefik as a
# stack in /srv/qhost/stacks (the test release names a real Traefik image in the registry of the environment). Two
# apps, route-a and route-b, are stacks of the same repository. qhost route add sends a.routes.test, with the
# certificate the proxy makes itself, to the service app of route-a: after the rollout of route-a and of the proxy a
# request over HTTPS (curl -k --resolve, on the host) is answered by route-a, the proxy answers b.routes.test with
# 404 and is not in the network of route-b, so route-b stays out of reach. qhost route remove takes the route away:
# the request is no longer answered by route-a and the proxy leaves the network. A third stack, route-l, carries
# Traefik labels of its own: qhost route list shows them as found labels, and neither its files, its container nor
# its network change. Whatever the section started is removed at its end and when it fails.
# Debian only. Needs install: the host service and the release with the recipe.
# Leaves the host as before: no stacks of the section, no source /srv/qhost/stacks, no recipe state of Traefik.
# Sourced by run.sh; defines only functions and constants.

rt_domain=routes.test
rt_started=
rt_hostsvc=rt-hostsvc

# rt_git runs git in the local source of the stacks as root, which owns its .git.
rt_git() {
	docker exec "$host" git -C /srv/qhost/stacks "$@"
}

# rt_containers prints the ids of the running containers of the Compose project $1.
rt_containers() {
	docker exec "$host" docker ps -q --filter "label=com.docker.compose.project=$1"
}

# rt_diagnose logs what shows why a route does not answer: the proxy, its files and its end of the log.
rt_diagnose() {
	log 'scenario: the route does not behave as expected; its diagnosis follows'
	log "scenario: containers: $(docker exec "$host" docker ps -a --format '{{.Names}} {{.Image}} {{.Status}} {{.Networks}}' 2>&1)"
	log "scenario: routes: $(as_admin 'qhost route list 2>&1')"
	log "scenario: files of the proxy: $(docker exec "$host" sh -c 'ls -l /srv/qhost/stacks/traefik /srv/qhost/stacks/traefik/dynamic 2>&1')"
	log "scenario: log of the proxy: $(docker exec "$host" docker logs --tail 40 "$(rt_containers traefik | head -n 1)" 2>&1)"
	log "scenario: journal of the deploy service: $(docker exec "$host" journalctl -u qhost-deploy -n 40 --no-pager 2>&1)"
}

# rt_commit writes the compose file $2 (standard input) of the stack $1 into the source and commits it with git, as
# root may: the deploy service reads the new head only at its next poll, and route add must commit all the same.
rt_commit() {
	docker exec -i "$host" sh -ec "mkdir -p /srv/qhost/stacks/$1 && cat >/srv/qhost/stacks/$1/compose.yaml" || fail "cannot write the stack $1"
	rt_git add "$1" >/dev/null
	rt_git -c user.name='E2E Admin' -c user.email=admin.qhoste2e.test commit -q -m "Add the stack $1" || fail "cannot commit the stack $1"
}

# rt_app_compose prints the compose file of an app that answers GET / with "<name> 1.0.0" on port 8080, with the
# label lines $2 (empty for none).
rt_app_compose() {
	printf 'services:\n  app:\n    image: registry.%s/demo/app:1.0.0\n    restart: unless-stopped\n    environment:\n      DEMO_NAME: %s\n      DEMO_VERSION: 1.0.0\n%s' \
		"$domain" "$1" "$2"
}

# rt_deploy starts a manual run of the stack $1, waits for it and fails unless it succeeded.
rt_deploy() {
	out=$(qd --output json stack deploy "$1") || fail "deploy of $1 failed: $out"
	id=$(json_values "$out" run | head -n 1)
	[ -n "$id" ] || fail "deploy of $1 reported no run: $out"
	wait_for "the run $id of $1" 240 run_finished "$1" "$id"
	qd stack log "$id" | grep -q ' result succeeded' || fail "the run $id of $1 did not succeed: $(qd stack log "$id")"
}

# rt_get prints the status code and the body that the proxy answers for https://$1/ on the host, certificate unchecked.
rt_get() {
	docker exec "$host" curl -sk --max-time 10 --resolve "$1:443:127.0.0.1" -w '\n%{http_code}' "https://$1/" 2>&1
}

# rt_answers succeeds when the proxy answers 200 for the host name $1 with the body $2.
rt_answers() {
	rt_got=$(rt_get "$1")
	[ "$(printf '%s\n' "$rt_got" | tail -n 1)" = 200 ] && [ "$(printf '%s\n' "$rt_got" | head -n 1)" = "$2" ]
}

# rt_unanswered succeeds when the proxy does not answer 200 for the host name $1.
rt_unanswered() {
	[ "$(rt_get "$1" | tail -n 1)" != 200 ]
}

# rt_git_clean succeeds when the source has nothing uncommitted: the deploy service committed what qhost wrote. The
# data folder of the proxy is the host's own, which Git never holds: Traefik keeps its certificates there.
rt_git_clean() {
	[ -z "$(rt_git status --porcelain --untracked-files=all -- . ':(exclude)traefik/data')" ]
}

# rt_networks prints the networks of the running container of the Compose project $1.
rt_networks() {
	docker exec "$host" docker inspect -f '{{range $n, $_ := .NetworkSettings.Networks}}{{$n}} {{end}}' "$(rt_containers "$1" | head -n 1)"
}

# rt_cleanup removes what the section started: the stacks, their networks, the recipe and the source. It runs at the
# end of the section and as the exit handler when a step fails; every step tolerates what is not there.
rt_cleanup() {
	trap - EXIT
	[ -n "$rt_started" ] || return 0
	rt_started=
	log 'scenario: removing what the section traefik-routes started'
	as_admin "sudo qhost route remove a.$rt_domain --confirm" >/dev/null 2>&1 || true
	as_admin "sudo qhost route remove h.$rt_domain --confirm" >/dev/null 2>&1 || true
	# The way of an admin comes before the hard cleanup, which would hide why it failed.
	if [ "$(software_status traefik)" != missing ]; then
		out=$(as_admin 'sudo qhost --output json software remove traefik --confirm 2>&1') ||
			log "scenario: software remove traefik failed: $out"
	fi
	docker exec "$host" docker rm -f "$rt_hostsvc" >/dev/null 2>&1 || true
	docker rm -f "$prefix-rt-outside" >/dev/null 2>&1 || true
	fwp_restore >/dev/null 2>&1 || true
	for name in route-a route-b route-l; do
		qd stack network leave "$name" >/dev/null 2>&1 || true
	done
	for name in route-a route-b route-l traefik; do
		docker exec "$host" docker compose -p "$name" down --remove-orphans >/dev/null 2>&1 || true
		docker exec "$host" docker network rm "qhost-proxy-$name" >/dev/null 2>&1 || true
	done
	qd --output json source remove /srv/qhost/stacks --yes >/dev/null 2>&1 || true
	docker exec "$host" rm -rf /srv/qhost /etc/qhost/recipes.json
	if [ -e "$rt_dropin_saved" ]; then
		docker exec -i "$host" sh -c "cat >'$rt_dropin'" <"$rt_dropin_saved" || fail 'cannot put the stack folders drop-in back'
	else
		docker exec "$host" rm -f "$rt_dropin" || fail 'cannot remove the stack folders drop-in'
	fi
	docker exec "$host" systemctl daemon-reload || fail 'systemctl daemon-reload failed'
}

scenario_traefik_routes() {
	# binding /srv/qhost/stacks writes the stack folders drop-in of the deploy service, and source remove keeps the
	# folder in it; the cleanup puts it back as it found it, so later sections see the host as before
	rt_dropin=/etc/systemd/system/qhost-deploy.service.d/10-stack-folders.conf
	rt_dropin_saved=$work/traefik-routes-stack-folders.conf
	rm -f "$rt_dropin_saved"
	if docker exec "$host" test -e "$rt_dropin"; then docker exec "$host" cat "$rt_dropin" >"$rt_dropin_saved" || fail 'cannot keep the stack folders drop-in'; fi
	trap 'rt_diagnose; rt_cleanup' EXIT
	rt_started=1
	[ "$(software_status traefik)" = missing ] || fail "software list shows $(software_status traefik) for traefik, want missing"

	step 'software install traefik writes the stack and the proxy runs, with its ports and without a Docker socket'
	out=$(as_admin 'sudo qhost --output json software install traefik --confirm 2>&1') || fail "software install traefik failed: $out"
	wait_for 'the proxy stack to run' 180 rt_proxy_running
	proxy_id=$(rt_containers traefik | head -n 1)
	docker exec "$host" docker inspect -f '{{.Config.Image}}' "$proxy_id" | grep -qxF "$test_traefik_image" ||
		fail "the proxy does not run the image $test_traefik_image"
	[ -z "$(docker exec "$host" docker inspect -f '{{range .Mounts}}{{.Source}} {{end}}' "$proxy_id" | grep docker.sock)" ] ||
		fail 'the proxy has the Docker socket'

	step 'two apps and an app with labels of its own are stacks of the same source'
	rt_app_compose route-a '' | rt_commit route-a
	rt_app_compose route-b '' | rt_commit route-b
	rt_app_compose route-l '    labels:
      - traefik.enable=true
      - traefik.http.routers.legacy.rule=Host(`legacy.routes.test`)
' | rt_commit route-l
	for name in route-a route-b route-l; do rt_deploy "$name"; done
	wait_for 'the apps to run' 120 rt_apps_running

	step 'a.routes.test is no route yet: the proxy has no answer for it'
	rt_unanswered a.$rt_domain || fail "the proxy answers a.$rt_domain before the route: $(rt_get a.$rt_domain)"

	step 'qhost route add sends a.routes.test to route-a and the deploy service commits the list and the file for the proxy'
	out=$(as_admin "sudo qhost --output json route add a.$rt_domain stack route-a app 8080 --cert internal --confirm 2>&1") ||
		fail "route add failed: $out"
	wait_for 'the route files to be committed' 120 rt_git_clean
	rt_git ls-tree -r --name-only HEAD | grep -qx 'traefik/dynamic/qhost-a.routes.test.yml' || fail "the commit lacks the file of the route: $(rt_git ls-tree -r --name-only HEAD)"
	rt_git ls-tree -r --name-only HEAD | grep -qx 'traefik/compose.override.yaml' || fail 'the commit lacks the networks of the proxy'
	as_admin 'qhost route list' | grep -F "a.$rt_domain" | grep -q 'route-a' || fail "route list does not show the route: $(as_admin 'qhost route list')"
	override=$(rt_git show HEAD:traefik/compose.override.yaml)
	printf '%s\n' "$override" | grep -qF 'qhost-proxy-route-a' || fail "the networks of the proxy lack route-a: $override"
	printf '%s\n' "$override" | grep -qF 'route-b' && fail "the networks of the proxy name route-b: $override"

	step 'after the rollout of route-a and of the proxy the route answers over HTTPS with route-a, and route-b stays out of reach'
	rt_deploy route-a
	# The commit of the route started a run of the proxy; a manual run while it is active would be refused.
	wait_for 'the run of the proxy that the commit started' 240 stack_free traefik
	rt_deploy traefik
	wait_for 'the proxy to answer for a.routes.test with route-a' 90 rt_answers a.$rt_domain 'route-a 1.0.0'
	rt_networks traefik | grep -qw qhost-proxy-route-a || fail "the proxy is not in the network of route-a: $(rt_networks traefik)"
	rt_networks traefik | grep -qw qhost-proxy-route-b && fail "the proxy is in the network of route-b: $(rt_networks traefik)"
	rt_networks traefik | grep -qw qhost-proxy-route-l && fail "the proxy is in the network of route-l: $(rt_networks traefik)"
	rt_networks route-a | grep -qw qhost-proxy-route-a || fail "route-a is not in its network: $(rt_networks route-a)"
	rt_unanswered b.$rt_domain || fail "the proxy answers b.$rt_domain: $(rt_get b.$rt_domain)"
	[ "$(rt_get b.$rt_domain | tail -n 1)" = 404 ] || fail "the proxy does not answer 404 for b.$rt_domain: $(rt_get b.$rt_domain)"
	rt_get a.$rt_domain | grep -q 'route-b' && fail 'the route to route-a answers as route-b'

	step 'qhost route remove takes the route away, the files go and the request is no longer answered by route-a'
	as_admin "sudo qhost route remove a.$rt_domain --confirm" >/dev/null 2>&1 || fail 'route remove failed'
	wait_for 'the route files to be committed' 120 rt_git_clean
	rt_git ls-tree -r --name-only HEAD | grep -q 'qhost-a.routes.test.yml' && fail 'the file of the route is still in the commit'
	wait_for 'the proxy to stop answering for a.routes.test' 90 rt_unanswered a.$rt_domain
	as_admin 'qhost route list' | grep -qF "a.$rt_domain" && fail 'route list still shows the removed route'
	log 'scenario: a.routes.test answered with route-a over HTTPS, route-b stayed out of reach, and the removal ended it'
	rt_host_route
}

# rt_outside_reaches succeeds when a container of the test network, outside the host, gets an answer from the demo service
# on the host, directly at the address of the host.
rt_outside_reaches() {
	docker exec "$prefix-rt-outside" curl -s --max-time 5 -o /dev/null "http://$rt_host_ip:8080/"
}

# rt_ufw_8080 prints the lines of ufw status that name port 8080.
rt_ufw_8080() {
	docker exec "$host" ufw status | grep -F 8080/tcp
}

# rt_host_route proves the target "host": the proxy reaches a service on the host, ufw opens the port for the proxy
# network only, and the removal of the route closes it again.
rt_host_route() {
	step 'ufw is on, a demo service listens on port 8080 of the host, and a container outside the host cannot reach it'
	docker exec "$host" ufw --force enable >/dev/null 2>&1 || fail 'ufw could not be turned on'
	docker exec "$host" docker run -d --name "$rt_hostsvc" --network host -e DEMO_NAME=host-svc -e DEMO_VERSION=1.0.0 \
		"registry.$domain/demo/app:1.0.0" >/dev/null || fail 'cannot start the demo service on the host'
	wait_for 'the demo service on the host' 60 docker exec "$host" curl -sf --max-time 5 -o /dev/null http://127.0.0.1:8080/
	rt_host_ip=$(docker inspect -f "{{(index .NetworkSettings.Networks \"$net\").IPAddress}}" "$host")
	[ -n "$rt_host_ip" ] || fail 'the host has no address in the test network'
	docker run -d --name "$prefix-rt-outside" --label "$label" --network "$net" "$(host_image)" sleep infinity >/dev/null ||
		fail 'cannot start the outside container'
	! rt_outside_reaches || fail "port 8080 of the host answers a container outside before the route"

	step 'qhost route add sends h.routes.test to port 8080 on the host and opens ufw for the proxy network only'
	out=$(as_admin "sudo qhost --output json route add h.$rt_domain host 8080 --cert internal --confirm 2>&1") || fail "route add to the host failed: $out"
	wait_for 'the route files to be committed' 120 rt_git_clean
	rt_git show HEAD:traefik/dynamic/qhost-h.routes.test.yml | grep -qF 'http://10.213.42.1:8080' ||
		fail "the file of the route does not lead to the gateway of the proxy network: $(rt_git show HEAD:traefik/dynamic/qhost-h.routes.test.yml)"
	rules=$(rt_ufw_8080) || fail "ufw status shows no rule for port 8080: $(docker exec "$host" ufw status)"
	printf '%s\n' "$rules" | grep -qE 'ALLOW +10\.213\.42\.0/24' || fail "the rule for port 8080 does not name the proxy network: $rules"
	printf '%s\n' "$rules" | grep -q 'reverse proxy route to h.routes.test' || fail "the rule for port 8080 lacks its reason: $rules"
	printf '%s\n' "$rules" | grep -qE 'ALLOW +Anywhere' && fail "port 8080 is open for everyone: $rules"

	step 'the route answers over HTTPS with the service on the host, and the port stays closed to the outside'
	wait_for 'the proxy to answer for h.routes.test with the host service' 90 rt_answers h.$rt_domain 'host-svc 1.0.0'
	! rt_outside_reaches || fail 'port 8080 of the host answers a container outside after the route'

	step 'qhost route remove takes the route and the rule away'
	as_admin "sudo qhost route remove h.$rt_domain --confirm" >/dev/null 2>&1 || fail 'route remove of the host route failed'
	wait_for 'the route files to be committed' 120 rt_git_clean
	wait_for 'the proxy to stop answering for h.routes.test' 90 rt_unanswered h.$rt_domain
	! rt_ufw_8080 >/dev/null || fail "ufw still has a rule for port 8080: $(rt_ufw_8080)"
	docker exec "$host" docker rm -f "$rt_hostsvc" >/dev/null
	docker rm -f "$prefix-rt-outside" >/dev/null
	fwp_restore
	log 'scenario: h.routes.test answered with the service on the host, ufw let in the proxy network only, and the removal closed the port'
}

scenario_traefik_labels() {
	[ -n "$rt_started" ] || fail 'the stacks of the section traefik-routes are not there'
	step 'a stack with Traefik labels is shown by qhost route list as found labels'
	before_tree=$(rt_git rev-parse HEAD:route-l)
	before_container=$(rt_containers route-l)
	before_labels=$(docker exec "$host" docker inspect -f '{{json .Config.Labels}}' "$before_container")
	before_dynamic=$(docker exec "$host" ls /srv/qhost/stacks/traefik/dynamic)
	out=$(as_admin 'qhost route list') || fail "route list failed: $out"
	printf '%s\n' "$out" | grep -q 'Found labels' || fail "route list shows no found labels: $out"
	printf '%s\n' "$out" | grep -F 'route-l' | grep -qF 'Host(`legacy.routes.test`)' || fail "route list does not show the rule of route-l: $out"
	printf '%s\n' "$out" | grep -F 'route-l' | grep -q 'compose file' || fail "route list does not say the label stands in the compose file: $out"
	printf '%s\n' "$out" | grep -F 'route-l' | grep -q 'running container' || fail "route list does not say the label is on a running container: $out"

	step 'nothing changes at the stack with the labels'
	[ "$(rt_git rev-parse HEAD:route-l)" = "$before_tree" ] || fail 'the files of route-l changed'
	rt_git_clean || fail "the source has changes after route list: $(rt_git status --porcelain)"
	[ "$(rt_containers route-l)" = "$before_container" ] || fail 'the container of route-l changed'
	[ "$(docker exec "$host" docker inspect -f '{{json .Config.Labels}}' "$before_container")" = "$before_labels" ] || fail 'the labels of the container of route-l changed'
	docker exec "$host" test ! -e /srv/qhost/stacks/route-l/compose.override.yaml || fail 'a file of qhost appeared in route-l'
	[ "$(docker exec "$host" ls /srv/qhost/stacks/traefik/dynamic)" = "$before_dynamic" ] || fail 'route list wrote a file for the proxy'
	out=$(qd --output json stack network show route-l) || fail "stack network show failed: $out"
	printf '%s' "$out" | jq -e '.state == "none"' >/dev/null || fail "route-l has a join: $out"
	rt_unanswered legacy.$rt_domain || fail 'the proxy routes the labels of route-l, though it has no Docker provider'

	rt_cleanup
	docker exec "$host" test ! -e /srv/qhost || fail '/srv/qhost is still there after the cleanup'
	[ "$(software_status traefik)" = missing ] || fail "software list shows $(software_status traefik) after the cleanup, want missing"
	log 'scenario: qhost route list showed the labels of route-l and changed nothing at the stack'
}

# rt_proxy_running succeeds when the proxy stack ran at least once and its container is up.
rt_proxy_running() {
	stack_idle traefik && [ -n "$(rt_containers traefik)" ]
}

# rt_apps_running succeeds when each app of the section has a running container.
rt_apps_running() {
	for name in route-a route-b route-l; do
		[ -n "$(rt_containers "$name")" ] || return 1
	done
}
