#!/bin/sh
# Section traefik-routes: the Traefik recipe, the routes from a domain to an app and the switch of the proxy to Caddy and back. The recipe installs Traefik as a
# stack in /srv/qhost/stacks (the test release names a real Traefik image in the registry of the environment). Two
# apps, route-a and route-b, are stacks of the same repository. qhost route add sends a.routes.test, with the
# certificate the proxy makes itself, to the service app of route-a: after the rollout of route-a and of the proxy a
# request over HTTPS (curl -k --resolve, on the host) is answered by route-a, the proxy answers b.routes.test with
# 404 and is not in the network of route-b, so route-b stays out of reach (what labels add is in the section
# traefik-labels). qhost route remove takes the route away:
# the request is no longer answered by route-a and the proxy leaves the network. A third stack, route-l, carries
# Traefik labels of its own: the proxy joins its network and answers them, qhost route list shows them as found labels,
# and neither its files nor its container change. A stack with two services, route-m, has a route to each: both answer, also after the stack is rolled out again, and
# ending the join of one service leaves the other answering. Between the two, scenario_proxy_switch moves the routes to Caddy and back (see there). Whatever the section started is removed at its end and when it fails.
# On the Rocky Linux hosts firewalld leads the firewall during the whole section and Docker is restarted after it, as at
# boot; on Debian ufw is on for the steps with a route to the host.
# Needs install: the host service and the release with the recipe. Uses the helpers fwp_restore of the section access and
# fwd_save and fwd_restore of the section firewalld.
# Leaves the host as before: no stacks of the section, no source /srv/qhost/stacks, no recipe state of Traefik.
# Sourced by run.sh; defines only functions and constants.

rt_domain=routes.test
rt_started=
rt_hostsvc=rt-hostsvc
rt_fwd=
# The stacks and the domains below $rt_domain that rt_cleanup removes; rt_begin takes them.
rt_stacks=
rt_hosts=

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
	log "scenario: files of the proxy: $(docker exec "$host" sh -c 'ls -l /srv/qhost/stacks/traefik /srv/qhost/stacks/traefik/dynamic /srv/qhost/stacks/caddy /srv/qhost/stacks/caddy/routes 2>&1')"
	log "scenario: log of the proxy: $(docker exec "$host" docker logs --tail 40 "$(rt_containers traefik | head -n 1)" 2>&1)"
	log "scenario: log of Caddy: $(docker exec "$host" docker logs --tail 40 caddy-caddy-1 2>&1)"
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
# data folder of the proxy is the host's own, which Git never holds: the proxy keeps its certificates there.
rt_git_clean() {
	[ -z "$(rt_git status --porcelain --untracked-files=all -- . ':(exclude)traefik/data' ':(exclude)caddy/data')" ]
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
	log 'scenario: removing what the section of the proxy started'
	docker exec "$host" systemctl start qhost-deploy >/dev/null 2>&1 || true
	for name in $rt_hosts; do
		as_admin "sudo qhost route remove $name.$rt_domain --confirm" >/dev/null 2>&1 || true
	done
	# The way of an admin comes before the hard cleanup, which would hide why it failed.
	for proxy in traefik caddy; do
		if [ "$(software_status "$proxy")" != missing ]; then
			out=$(as_admin "sudo qhost --output json software remove $proxy --confirm 2>&1") ||
				log "scenario: software remove $proxy failed: $out"
		fi
	done
	docker exec "$host" docker rm -f "$rt_hostsvc" >/dev/null 2>&1 || true
	docker rm -f "$prefix-rt-outside" >/dev/null 2>&1 || true
	rt_ufw_off >/dev/null 2>&1 || true
	for name in $rt_stacks; do
		qd stack network leave "$name" >/dev/null 2>&1 || true
	done
	for name in $rt_stacks traefik caddy; do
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
	rt_fw_end
}

# rt_begin prepares a section of the proxy with its stacks $1 and its domains $2: the cleanup for the exit and, on
# the Rocky Linux hosts, firewalld.
rt_begin() {
	rt_stacks=$1 rt_hosts=$2
	# binding /srv/qhost/stacks writes the stack folders drop-in of the deploy service, and source remove keeps the
	# folder in it; the cleanup puts it back as it found it, so later sections see the host as before
	rt_dropin=/etc/systemd/system/qhost-deploy.service.d/10-stack-folders.conf
	rt_dropin_saved=$work/traefik-routes-stack-folders.conf
	rm -f "$rt_dropin_saved"
	if docker exec "$host" test -e "$rt_dropin"; then docker exec "$host" cat "$rt_dropin" >"$rt_dropin_saved" || fail 'cannot keep the stack folders drop-in'; fi
	trap 'rt_diagnose; rt_cleanup' EXIT
	rt_started=1
	rt_fw_begin
	[ "$(software_status traefik)" = missing ] || fail "software list shows $(software_status traefik) for traefik, want missing"
}

# rt_mounts prints the sources of the mounts of the container $1.
rt_mounts() {
	docker exec "$host" docker inspect -f '{{range .Mounts}}{{.Source}}{{println}}{{end}}' "$1"
}

scenario_traefik_routes() {
	rt_begin 'route-a route-b route-l route-m' 'a b h m n'

	step 'software install traefik writes the stack and the proxy runs, with the socket of qhost and not the one of Docker'
	out=$(as_admin 'sudo qhost --output json software install traefik --confirm 2>&1') || fail "software install traefik failed: $out"
	wait_for 'the proxy stack to run' 180 rt_proxy_running
	proxy_id=$(rt_containers traefik | head -n 1)
	docker exec "$host" docker inspect -f '{{.Config.Image}}' "$proxy_id" | grep -qxF "$test_traefik_image" ||
		fail "the proxy does not run the image $test_traefik_image"
	rt_mounts "$proxy_id" | grep -q 'docker\.sock' && fail 'the proxy has the Docker socket'
	rt_mounts "$proxy_id" | grep -qxF /run/qhost-traefik || fail "the proxy lacks the folder of the socket of qhost: $(rt_mounts "$proxy_id")"

	step 'two apps and an app with labels of its own are stacks of the same source'
	rt_app_compose route-a '' | rt_commit route-a
	rt_app_compose route-b '' | rt_commit route-b
	rt_app_compose route-l '    expose: ["8080"]
    labels:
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
	rt_networks traefik | grep -qw qhost-proxy-route-l || fail "the proxy is not in the network of route-l, whose labels it reads: $(rt_networks traefik)"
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
	rt_two_services
	rt_host_route
}

# rt_two_services_compose prints the compose file of a stack with two services, web and api, that answer with their own names.
rt_two_services_compose() {
	for svc in web api; do
		[ "$svc" = web ] && printf 'services:\n'
		printf '  %s:\n    image: registry.%s/demo/app:1.0.0\n    restart: unless-stopped\n    environment:\n      DEMO_NAME: route-m-%s\n      DEMO_VERSION: 1.0.0\n' \
			"$svc" "$domain" "$svc"
	done
}

# rt_two_services: two domains lead to the two services of one stack, and both answer, also after the stack is rolled out again.
rt_two_services() {
	step 'a stack with two services has a route to each, and both domains answer, also after the stack is rolled out again'
	rt_two_services_compose | rt_commit route-m
	rt_deploy route-m
	out=$(as_admin "sudo qhost --output json route add m.$rt_domain stack route-m web 8080 --cert internal --confirm 2>&1") || fail "route add for web failed: $out"
	out=$(as_admin "sudo qhost --output json route add n.$rt_domain stack route-m api 8080 --cert internal --confirm 2>&1") || fail "route add for api failed: $out"
	wait_for 'the route files to be committed' 120 rt_git_clean
	out=$(qd --output json stack network show route-m) || fail "stack network show failed: $out"
	printf '%s' "$out" | jq -e '.services == ["api","web"]' >/dev/null || fail "the join does not hold both services: $out"
	rt_deploy route-m
	wait_for 'the run of the proxy that the commit started' 240 stack_free traefik
	rt_deploy traefik
	wait_for 'the proxy to answer for m.routes.test with the web service' 90 rt_answers m.$rt_domain 'route-m-web 1.0.0'
	wait_for 'the proxy to answer for n.routes.test with the api service' 90 rt_answers n.$rt_domain 'route-m-api 1.0.0'
	rt_deploy route-m
	wait_for 'm.routes.test to answer after the new rollout' 90 rt_answers m.$rt_domain 'route-m-web 1.0.0'
	wait_for 'n.routes.test to answer after the new rollout' 90 rt_answers n.$rt_domain 'route-m-api 1.0.0'

	step 'ending the join of one service leaves the other joined, and the routes are taken away again'
	out=$(as_admin 'sudo qhost --output json stack network leave route-m api 2>&1') || fail "stack network leave of one service failed: $out"
	out=$(qd --output json stack network show route-m) || fail "stack network show failed: $out"
	printf '%s' "$out" | jq -e '.services == ["web"]' >/dev/null || fail "the join of web did not stay alone: $out"
	as_admin "sudo qhost route remove m.$rt_domain --confirm" >/dev/null 2>&1 || fail 'route remove of m failed'
	as_admin "sudo qhost route remove n.$rt_domain --confirm" >/dev/null 2>&1 || fail 'route remove of n failed'
	wait_for 'the route files to be committed' 120 rt_git_clean
}

# rt_outside_reaches succeeds when a container of the test network, outside the host, gets an answer from the demo service
# on the host, directly at the address of the host.
rt_outside_reaches() {
	docker exec "$prefix-rt-outside" curl -s --max-time 5 -o /dev/null "http://$rt_host_ip:8080/"
}

# rt_fw_begin has firewalld lead the Rocky Linux host, with Docker started after it, and rt_fw_end puts both back.
rt_fw_begin() {
	[ "$host_os" != debian ] || return 0
	fwd_save
	rt_fwd=1
	docker exec "$host" systemctl start firewalld >/dev/null 2>&1 || fail 'firewalld could not be started'
	wait_for 'firewalld to run' 30 docker exec "$host" firewall-cmd --state
	docker_restart >/dev/null 2>&1 || fail 'Docker could not be restarted after firewalld'
	wait_for 'Docker to run after firewalld' 60 docker exec "$host" docker info
}
rt_fw_end() {
	[ -n "$rt_fwd" ] || return 0
	rt_fwd=
	fwd_restore
	docker_restart >/dev/null 2>&1 || fail 'Docker could not be restarted without firewalld'
	wait_for 'Docker to run without firewalld' 60 docker exec "$host" docker info
}

# rt_ufw_on and rt_ufw_off turn ufw on and back off on Debian; on the Rocky Linux hosts firewalld runs already.
rt_ufw_on() {
	[ "$host_os" = debian ] || return 0
	docker exec "$host" ufw --force enable >/dev/null 2>&1 || fail 'ufw could not be turned on'
}
rt_ufw_off() {
	[ "$host_os" = debian ] || return 0
	fwp_restore
}

# rt_fw_8080 prints every rule of the firewall that names port 8080; of firewalld those of both configurations.
rt_fw_8080() {
	case $host_os in
	debian) docker exec "$host" ufw status | grep -F 8080/tcp ;;
	*) docker exec "$host" sh -c 'for p in "" --permanent; do firewall-cmd $p --list-ports; firewall-cmd $p --list-rich-rules; done' | grep -w 8080 ;;
	esac
}

# rt_fw_for_proxy fails unless the firewall lets the network of the proxy, and nobody else, in on port 8080, with the reason.
rt_fw_for_proxy() {
	rules=$(rt_fw_8080) || fail 'the firewall shows no rule for port 8080'
	if [ "$host_os" = debian ]; then
		printf '%s\n' "$rules" | grep -qE 'ALLOW +10\.213\.42\.0/24' || fail "the rule for port 8080 does not name the proxy network: $rules"
		printf '%s\n' "$rules" | grep -q 'reverse proxy route to h.routes.test' || fail "the rule for port 8080 lacks its reason: $rules"
		printf '%s\n' "$rules" | grep -qE 'ALLOW +Anywhere' && fail "port 8080 is open for everyone: $rules"
		return 0
	fi
	want='rule family="ipv4" source address="10.213.42.0/24" port port="8080" protocol="tcp" accept'
	[ "$rules" = "$want
$want" ] || fail "firewalld does not have just the rule for the proxy network in both configurations: $rules"
	out=$(as_admin 'sudo qhost --output json host firewall 2>&1') || true
	printf '%s' "$out" | jq -e '[.ports[] | select(.port == 8080 and .reason == "reverse proxy route to h.routes.test")] | length > 0' >/dev/null ||
		fail "host firewall does not show port 8080 with its reason: $out"
}

# rt_host_route proves the target "host": the proxy reaches a service on the host, the firewall opens the port for the proxy
# network only, and the removal of the route closes it again.
rt_host_route() {
	step 'the firewall is on, a demo service listens on port 8080 of the host, and a container outside the host cannot reach it'
	rt_ufw_on
	docker exec "$host" docker run -d --name "$rt_hostsvc" --network host -e DEMO_NAME=host-svc -e DEMO_VERSION=1.0.0 \
		"registry.$domain/demo/app:1.0.0" >/dev/null || fail 'cannot start the demo service on the host'
	wait_for 'the demo service on the host' 60 docker exec "$host" curl -sf --max-time 5 -o /dev/null http://127.0.0.1:8080/
	rt_host_ip=$(docker inspect -f "{{(index .NetworkSettings.Networks \"$net\").IPAddress}}" "$host")
	[ -n "$rt_host_ip" ] || fail 'the host has no address in the test network'
	docker run -d --name "$prefix-rt-outside" --label "$label" --network "$net" "$(host_image)" sleep infinity >/dev/null ||
		fail 'cannot start the outside container'
	! rt_outside_reaches || fail "port 8080 of the host answers a container outside before the route"

	step 'qhost route add sends h.routes.test to port 8080 on the host and opens the firewall for the proxy network only'
	out=$(as_admin "sudo qhost --output json route add h.$rt_domain host 8080 --cert internal --confirm 2>&1") || fail "route add to the host failed: $out"
	wait_for 'the route files to be committed' 120 rt_git_clean
	rt_git show HEAD:traefik/dynamic/qhost-h.routes.test.yml | grep -qF 'http://10.213.42.1:8080' ||
		fail "the file of the route does not lead to the gateway of the proxy network: $(rt_git show HEAD:traefik/dynamic/qhost-h.routes.test.yml)"
	rt_fw_for_proxy

	step 'the route answers over HTTPS with the service on the host, and the port stays closed to the outside'
	wait_for 'the proxy to answer for h.routes.test with the host service' 90 rt_answers h.$rt_domain 'host-svc 1.0.0'
	! rt_outside_reaches || fail 'port 8080 of the host answers a container outside after the route'

	step 'qhost route remove takes the route and the rule away'
	as_admin "sudo qhost route remove h.$rt_domain --confirm" >/dev/null 2>&1 || fail 'route remove of the host route failed'
	wait_for 'the route files to be committed' 120 rt_git_clean
	wait_for 'the proxy to stop answering for h.routes.test' 90 rt_unanswered h.$rt_domain
	! rt_fw_8080 >/dev/null || fail "the firewall still has a rule for port 8080: $(rt_fw_8080)"
	docker exec "$host" docker rm -f "$rt_hostsvc" >/dev/null
	docker rm -f "$prefix-rt-outside" >/dev/null
	rt_ufw_off
	log 'scenario: h.routes.test answered with the service on the host, the firewall let in the proxy network only, and the removal closed the port'
}

# ps_caddy_running succeeds when the Caddy stack ran at least once and its container is up.
ps_caddy_running() {
	stack_idle caddy && [ -n "$(rt_containers caddy)" ]
}

# ps_serves succeeds when the proxy answers for both routes of the switch: a.routes.test with the app route-a and
# h.routes.test with the service on the host.
ps_serves() {
	rt_answers a.$rt_domain 'route-a 1.0.0' && rt_answers h.$rt_domain 'host-svc 1.0.0'
}

# ps_own_routes prints the routes of qhost without the labels found, whose state follows the proxy.
ps_own_routes() {
	as_admin 'qhost route list' | sed '/^Found labels/,$d' | grep -F routes.test
}

# ps_proxy_is checks which proxy runs after a switch: the container of $1 runs the image $2, the other proxy has no
# container and no stack file in the source, and the new proxy is in the network of route-a and answers both routes.
ps_proxy_is() {
	now=$1 image=$2 gone=$3
	wait_for "the proxy stack $now to run" 240 rt_stack_running "$now"
	proxy_id=$(rt_containers "$now" | head -n 1)
	docker exec "$host" docker inspect -f '{{.Config.Image}}' "$proxy_id" | grep -qxF "$image" || fail "the proxy $now does not run the image $image"
	[ -z "$(rt_containers "$gone")" ] || fail "the containers of $gone still run after the switch: $(rt_containers "$gone")"
	wait_for "the proxy $now to answer both routes" 120 ps_serves
	rt_networks "$now" | grep -qw qhost-proxy-route-a || fail "the proxy $now is not in the network of route-a: $(rt_networks "$now")"
	rt_networks "$now" | grep -qw qhost-proxy-route-b && fail "the proxy $now is in the network of route-b: $(rt_networks "$now")"
	wait_for 'the files of the switch to be committed' 120 rt_git_clean
	rt_git ls-tree -r --name-only HEAD | grep -qx "$gone/compose.yaml" && fail "the stack $gone is still in the commit"
	[ "$(software_status "$gone")" = missing ] || fail "software list shows $(software_status "$gone") for $gone, want missing"
	[ "$(software_status "$now")" != missing ] || fail "software list shows $now missing after the switch"
	list=$(as_admin 'qhost route list')
	printf '%s\n' "$list" | grep -qF "a.$rt_domain" && printf '%s\n' "$list" | grep -qF "h.$rt_domain" || fail "the routes changed with the switch: $list"
}

# rt_stack_running succeeds when the stack $1 ran at least once and its container is up.
rt_stack_running() {
	stack_idle "$1" && [ -n "$(rt_containers "$1")" ]
}

# scenario_proxy_switch moves the proxy from Traefik to Caddy and back with two routes, one to the app route-a and one to
# the service on the host. After each switch the same two requests are answered as before, the list of routes and the
# network of route-a are as they were, and the second install of a proxy is refused while one is led. It ends with Traefik
# installed and no route, as scenario_traefik_routes left it. A last step removes Traefik, undoes and repeats the removal,
# installs Caddy, which answers a route, and, after the list of routes changed without a proxy, installs Traefik again.
scenario_proxy_switch() {
	[ -n "$rt_started" ] || fail 'the stacks of the section traefik-routes are not there'
	step 'a route to route-a and a route to a demo service on the host are added, and Traefik answers both'
	rt_ufw_on
	docker exec "$host" docker run -d --name "$rt_hostsvc" --network host -e DEMO_NAME=host-svc -e DEMO_VERSION=1.0.0 \
		"registry.$domain/demo/app:1.0.0" >/dev/null || fail 'cannot start the demo service on the host'
	wait_for 'the demo service on the host' 60 docker exec "$host" curl -sf --max-time 5 -o /dev/null http://127.0.0.1:8080/
	out=$(as_admin "sudo qhost --output json route add a.$rt_domain stack route-a app 8080 --cert internal --confirm 2>&1") || fail "route add failed: $out"
	out=$(as_admin "sudo qhost --output json route add h.$rt_domain host 8080 --cert internal --confirm 2>&1") || fail "route add to the host failed: $out"
	wait_for 'the route files to be committed' 120 rt_git_clean
	rt_deploy route-a
	wait_for 'the run of the proxy that the commit started' 240 stack_free traefik
	rt_deploy traefik
	wait_for 'Traefik to answer both routes' 90 ps_serves
	routes_before=$(ps_own_routes)

	step 'a second proxy is refused while Traefik is led, with the way to switch'
	out=$(as_admin 'sudo qhost software install caddy --confirm 2>&1') && fail "install caddy was accepted beside Traefik: $out"
	printf '%s\n' "$out" | grep -qF 'qhost software switch caddy' || fail "the refusal does not name the switch: $out"
	[ -z "$(rt_containers caddy)" ] || fail 'a container of caddy runs after the refused install'

	step 'qhost software switch caddy replaces Traefik and keeps both routes and the network of route-a'
	out=$(as_admin 'sudo qhost --output json software switch caddy --confirm 2>&1') || fail "software switch caddy failed: $out"
	ps_proxy_is caddy "$test_caddy_image" traefik
	rt_git ls-tree -r --name-only HEAD | grep -qx 'caddy/routes/qhost-a.routes.test.caddy' || fail "the commit lacks the file of the route a: $(rt_git ls-tree -r --name-only HEAD)"
	rt_git ls-tree -r --name-only HEAD | grep -qx 'caddy/routes/qhost-h.routes.test.caddy' || fail 'the commit lacks the file of the route h'
	rt_git show HEAD:caddy/routes/qhost-h.routes.test.caddy | grep -qF 'http://10.213.42.1:8080' || fail 'the route h does not lead to the gateway of the proxy network'
	rt_fw_for_proxy
	[ "$(ps_own_routes)" = "$routes_before" ] || fail 'qhost route list shows other routes after the switch'
	as_admin 'qhost route list' | grep -F 'running container caddy-caddy-1' && fail 'route list shows the Caddy of qhost as a Caddy it did not set up'

	step 'a route removed and added again while Caddy runs is served again'
	as_admin "sudo qhost route remove h.$rt_domain --confirm" >/dev/null 2>&1 || fail 'route remove of h failed'
	wait_for 'Caddy to stop answering for h.routes.test' 90 rt_unanswered h.$rt_domain
	out=$(as_admin "sudo qhost --output json route add h.$rt_domain host 8080 --cert internal --confirm 2>&1") || fail "route add to the host failed: $out"
	wait_for 'Caddy to answer both routes after the reload' 90 ps_serves

	step 'qhost software switch traefik goes back, and the same routes answer'
	out=$(as_admin 'sudo qhost --output json software switch traefik --confirm 2>&1') || fail "software switch traefik failed: $out"
	ps_proxy_is traefik "$test_traefik_image" caddy
	# The switch to Caddy had stopped Traefik; it runs again without 'qhost stack start' because its removal ended the mark.
	[ -z "$(stack_field traefik stopped)" ] || fail 'Traefik is still marked as stopped after the switch back'
	rt_answers a.$rt_domain 'route-a 1.0.0' || fail 'the route a does not lead to the app after the switch back'

	step 'both routes are removed again, as the section found them'
	as_admin "sudo qhost route remove a.$rt_domain --confirm" >/dev/null 2>&1 || fail 'route remove of a failed'
	as_admin "sudo qhost route remove h.$rt_domain --confirm" >/dev/null 2>&1 || fail 'route remove of h failed'
	wait_for 'the route files to be committed' 120 rt_git_clean
	docker exec "$host" docker rm -f "$rt_hostsvc" >/dev/null
	rt_ufw_off

	step 'software remove traefik frees the network range, its undo runs Traefik again, and software install caddy runs'
	out=$(as_admin 'sudo qhost --output json software remove traefik --confirm 2>&1') || fail "software remove traefik failed: $out"
	[ -z "$(rt_containers traefik)" ] || fail 'a container of traefik runs after the removal'
	docker exec "$host" docker network inspect traefik_default >/dev/null 2>&1 && fail 'the network traefik_default is left after the removal'
	rm_id=$(json_value "$(printf '%s' "$out" | tr -d ' \n')" journal_id)
	[ -n "$rm_id" ] || fail "software remove traefik reports no journal entry: $out"
	out=$(as_admin "sudo qhost --output json host undo $rm_id --confirm 2>&1") || fail "undo of software remove traefik failed: $out"
	wait_for 'Traefik to run again after the undo of its removal' 180 rt_proxy_running
	out=$(as_admin 'sudo qhost --output json software remove traefik --confirm 2>&1') || fail "software remove traefik after the undo failed: $out"
	[ -z "$(rt_containers traefik)" ] || fail 'a container of traefik runs after the second removal'
	out=$(as_admin 'sudo qhost --output json software install caddy --confirm 2>&1') || fail "software install caddy after the removal failed: $out"
	wait_for 'Caddy to run' 240 rt_stack_running caddy
	out=$(as_admin "sudo qhost --output json route add a.$rt_domain stack route-a app 8080 --cert internal --confirm 2>&1") || fail "route add failed: $out"
	wait_for 'Caddy to answer the route a' 120 rt_answers a.$rt_domain 'route-a 1.0.0'
	as_admin "sudo qhost route remove a.$rt_domain --confirm" >/dev/null 2>&1 || fail 'route remove of a failed'
	wait_for 'the route files to be committed' 120 rt_git_clean

	step 'a proxy that goes takes its route files along, and Traefik installed again serves the routes the list has then'
	out=$(as_admin "sudo qhost --output json route add a.$rt_domain stack route-a app 8080 --cert internal --confirm 2>&1") || fail "route add failed: $out"
	out=$(as_admin 'sudo qhost --output json software remove caddy --confirm 2>&1') || fail "software remove caddy failed: $out"
	out=$(docker exec "$host" sh -c 'cd /srv/qhost/stacks/caddy && ls -d routes/qhost-* compose.override.yaml 2>/dev/null' || true)
	[ -z "$out" ] || fail "the removed proxy left files of the routes: $out"
	rt_git ls-tree -r --name-only HEAD | grep '^caddy/' && fail 'the commit still has files of the removed proxy'
	as_admin "sudo qhost route remove a.$rt_domain --confirm" >/dev/null 2>&1 || fail 'route remove of a without a proxy failed'
	out=$(as_admin "sudo qhost --output json route add b.$rt_domain stack route-b app 8080 --cert internal --confirm 2>&1") || fail "route add without a proxy failed: $out"
	rt_deploy route-b
	out=$(as_admin 'sudo qhost --output json software install traefik --confirm 2>&1') || fail "software install traefik after the removal failed: $out"
	wait_for 'the proxy stack to run' 180 rt_proxy_running
	wait_for 'Traefik to answer the new route' 120 rt_answers b.$rt_domain 'route-b 1.0.0'
	rt_unanswered a.$rt_domain || fail 'Traefik serves a route that is not in the list any more'
	out=$(docker exec "$host" ls /srv/qhost/stacks/traefik/dynamic)
	[ "$out" = qhost-b.routes.test.yml ] || fail "Traefik has other route files than the list: $out"

	step 'the route is removed again, as the section found it'
	as_admin "sudo qhost route remove b.$rt_domain --confirm" >/dev/null 2>&1 || fail 'route remove of b failed'
	wait_for 'the route files to be committed' 120 rt_git_clean
	wait_for 'Traefik to stop answering for b.routes.test' 90 rt_unanswered b.$rt_domain
	log 'scenario: the routes to route-a and to the host were answered by Traefik, by Caddy and by Traefik again, with the list and the network unchanged; Caddy ran after the removal of Traefik'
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
	printf '%s\n' "$out" | grep -F 'route-l' | grep -F 'running container' | grep -qw 'active' || fail "route list does not show the labels of route-l as active: $out"

	step 'nothing changes at the stack with the labels'
	[ "$(rt_git rev-parse HEAD:route-l)" = "$before_tree" ] || fail 'the files of route-l changed'
	rt_git_clean || fail "the source has changes after route list: $(rt_git status --porcelain)"
	[ "$(rt_containers route-l)" = "$before_container" ] || fail 'the container of route-l changed'
	[ "$(docker exec "$host" docker inspect -f '{{json .Config.Labels}}' "$before_container")" = "$before_labels" ] || fail 'the labels of the container of route-l changed'
	docker exec "$host" test ! -e /srv/qhost/stacks/route-l/compose.override.yaml || fail 'a file of qhost appeared in route-l'
	[ "$(docker exec "$host" ls /srv/qhost/stacks/traefik/dynamic)" = "$before_dynamic" ] || fail 'route list wrote a file for the proxy'
	out=$(qd --output json stack network show route-l) || fail "stack network show failed: $out"
	printf '%s' "$out" | jq -e '.state == "none"' >/dev/null || fail "route-l has a join: $out"
	wait_for 'the proxy to answer the labels of route-l' 90 rt_answers legacy.$rt_domain 'route-l 1.0.0'

	rt_cleanup
	docker exec "$host" test ! -e /srv/qhost || fail '/srv/qhost is still there after the cleanup'
	[ "$(software_status traefik)" = missing ] || fail "software list shows $(software_status traefik) after the cleanup, want missing"
	[ "$(software_status caddy)" = missing ] || fail "software list shows $(software_status caddy) after the cleanup, want missing"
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
