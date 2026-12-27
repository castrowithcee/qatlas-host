#!/bin/sh
# Section traefik-labels: the Traefik of the recipe reads the labels of the stacks over the socket that qhost serves it.
# First an installation from before the setting is made up: the setting is turned off and its stored value removed. Then
# the labels do nothing, the route of qhost answers, and 'update migrate' leaves every file of the proxy as it is. Turned
# on, the route answers until the stack is rolled out again, then the labels do. Stacks that carry only
# traefik.enable=true and a Host rule answer over HTTPS without a route, Traefik asks the ACME server for their
# certificates and none for a route with a certificate of its own. No container of one stack reaches another one over an
# internal network. The socket refuses a write and hands out no environment. Without the deploy service the routes
# stay, also over a restart of Traefik, which then lacks those from labels until the service is back. Labels go before a
# route for the same domain, the route takes over once they are gone, and a network stays only for a route. All of it
# answers again after the proxy was made anew and after a restart of Docker.
# A second unit proves the state route list gives labels and their faults, the previews of a route for their domain
# and of the switch to Caddy, and that Caddy does not answer them.
# Needs install: the host service and the release with the recipe. Uses the helpers of the section traefik-routes.
# Leaves the host as before, as that section does.
# Sourced by run.sh; defines only functions and constants.

lbl_socket=/run/qhost-traefik/docker.sock

# lbl_compose prints the compose file of the app $1 with the labels for the domain $2 (none for empty) and with the
# environment variable DEMO_SECRET=$3 where given.
lbl_compose() {
	extra=
	[ -z "${3:-}" ] || extra="      DEMO_SECRET: $3
"
	if [ -n "$2" ]; then
		extra="$extra    expose: [\"8080\"]
    labels:
      - traefik.enable=true
      - traefik.http.routers.$1.rule=Host(\`$2\`)
"
	fi
	rt_app_compose "$1" "$extra"
}

# lbl_rollout waits until the stack $1 is free, then rolls it out.
lbl_rollout() {
	wait_for "$1 to be free" 240 stack_free "$1"
	rt_deploy "$1"
}

# lbl_route sends the domain $1.$rt_domain to the app of the stack $2 and rolls out that stack and the proxy.
lbl_route() {
	out=$(as_admin "sudo qhost --output json route add $1.$rt_domain stack $2 app 8080 --cert internal --confirm 2>&1") ||
		fail "route add $1 failed: $out"
	wait_for 'the route files to be committed' 120 rt_git_clean
	lbl_rollout "$2"
	lbl_rollout traefik
}

# lbl_configure sets the setting stack-labels of the recipe to $1 and waits for the proxy to run with it.
lbl_configure() {
	out=$(as_admin "sudo qhost --output json software configure traefik stack-labels=$1 --confirm 2>&1") ||
		fail "software configure traefik stack-labels=$1 failed: $out"
	wait_for 'the route files to be committed' 120 rt_git_clean
	lbl_rollout traefik
}

# lbl_api calls the socket of qhost with the method $1 and the path $2 and prints the body, then the status code.
lbl_api() {
	docker exec "$host" curl -s --max-time 10 --unix-socket "$lbl_socket" -X "$1" -w '\n%{http_code}' "http://docker$2"
}

# lbl_files prints the checksums of the files of the proxy that are not its data.
lbl_files() {
	docker exec "$host" sh -c 'cd /srv/qhost/stacks/traefik && find . -type f ! -path "./data/*" -exec sha256sum {} + | sort -k 2'
}

# lbl_ips prints the addresses of the running container of the stack $1.
lbl_ips() {
	docker exec "$host" docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}' "$(rt_containers "$1")"
}

# lbl_probe prints what GET / on port 8080 of the host name or address $2 answers inside the network namespace of the
# container $1, and fails when nothing answers.
lbl_probe() {
	docker exec "$host" docker run --rm --network "container:$1" "$backup_image" timeout 5 bash -c \
		"exec 3<>/dev/tcp/$2/8080 && printf 'GET / HTTP/1.0\r\n\r\n' >&3 && cat <&3" 2>&1
}

# lbl_has_network succeeds when the engine has the network of the stack $1 with the proxy.
lbl_has_network() {
	docker exec "$host" docker network ls --format '{{.Name}}' | grep -qxF "qhost-proxy-$1"
}

# lbl_answers_all waits for each pair "domain stack" of the arguments to answer.
lbl_answers_all() {
	while [ $# -gt 0 ]; do
		wait_for "$1.$rt_domain to answer with $2" 180 rt_answers "$1.$rt_domain" "$2 1.0.0"
		shift 2
	done
}

# lbl_acme_asked succeeds when the log of Traefik names the domain $1 in a message of the ACME resolver.
lbl_acme_asked() {
	docker exec "$host" docker logs "$(rt_containers traefik)" 2>&1 | grep -F "$1" | grep -qi acme
}

# lbl_installed_before has the installation look like one from before the setting, then proves what it keeps.
lbl_installed_before() {
	step 'an installation from before the setting: stack-labels is off and no value of it is stored'
	lbl_configure off
	stored=$(docker exec "$host" cat /etc/qhost/recipes.json | jq 'del(.recipes.traefik.settings["stack-labels"])') ||
		fail 'cannot remove the stored value of stack-labels'
	printf '%s\n' "$stored" | docker exec -i "$host" sh -c 'cat >/etc/qhost/recipes.json' || fail 'cannot write recipes.json'
	lbl_compose lbl-a a.$rt_domain | rt_commit lbl-a
	lbl_compose lbl-c '' | rt_commit lbl-c
	lbl_rollout lbl-a
	lbl_rollout lbl-c
	lbl_route a lbl-c
	lbl_answers_all a lbl-c
	lbl_has_network lbl-a && fail 'a stack with labels got a network with the proxy, though the setting is off'

	step 'an update changes no file of the proxy, and the labels stay without effect'
	before=$(lbl_files)
	head=$(rt_git rev-parse HEAD)
	proxy_id=$(rt_containers traefik)
	out=$(as_admin 'sudo qhost update migrate 2>&1') || fail "update migrate failed: $out"
	[ "$(lbl_files)" = "$before" ] || fail "update migrate changed files of the proxy: $(lbl_files)"
	[ "$(rt_git rev-parse HEAD)" = "$head" ] || fail 'update migrate led to a commit'
	[ "$(rt_containers traefik)" = "$proxy_id" ] || fail 'update migrate made the proxy anew'
	lbl_answers_all a lbl-c

	step 'turned on, the route answers until the stack is rolled out again, then the labels do'
	lbl_configure on
	rt_mounts "$(rt_containers traefik)" | grep -qxF /run/qhost-traefik || fail 'the proxy lacks the folder of the socket of qhost'
	lbl_answers_all a lbl-c
	lbl_api GET /containers/json | grep -q lbl-a && fail 'the socket shows the proxy a stack that was not rolled out since'
	lbl_rollout lbl-a
	lbl_answers_all a lbl-a
}

# lbl_separation proves that the stacks lbl-b and lbl-d do not reach each other.
lbl_separation() {
	step 'no network holds containers of both stacks, and neither reaches the other by address or name'
	b=$(rt_containers lbl-b) d=$(rt_containers lbl-d) proxy=$(rt_containers traefik)
	for net_name in $(docker exec "$host" docker network ls --format '{{.Name}}'); do
		in_b=$(docker exec "$host" docker ps -q --filter "network=$net_name" --filter label=com.docker.compose.project=lbl-b)
		in_d=$(docker exec "$host" docker ps -q --filter "network=$net_name" --filter label=com.docker.compose.project=lbl-d)
		[ -z "$in_b" ] || [ -z "$in_d" ] || fail "the network $net_name holds containers of lbl-b and lbl-d"
	done
	# The probe finds what can be reached: the stack itself, and lbl-d from the proxy in the network they share.
	lbl_probe "$b" app | grep -q 'lbl-b 1.0.0' || fail "the probe does not reach lbl-b from itself: $(lbl_probe "$b" app || true)"
	d_ip=$(docker exec "$host" docker inspect -f '{{(index .NetworkSettings.Networks "qhost-proxy-lbl-d").IPAddress}}' "$d")
	lbl_probe "$proxy" "$d_ip" | grep -q 'lbl-d 1.0.0' || fail "the probe does not reach lbl-d at $d_ip from the proxy"
	for ip in $(lbl_ips lbl-d); do
		out=$(lbl_probe "$b" "$ip") && fail "lbl-b reaches lbl-d at $ip: $out"
	done
	for name in lbl-d-app-1 "$d"; do
		out=$(lbl_probe "$b" "$name") && fail "lbl-b reaches lbl-d by the name $name: $out"
	done
	log 'scenario: the stacks with labels do not reach each other'
}

# lbl_read_only proves what the socket of qhost refuses and keeps to itself; $1 is the secret of lbl-b.
lbl_read_only() {
	step 'the socket refuses a write without effect and hands out no environment variable'
	b=$(rt_containers lbl-b)
	docker exec "$host" docker inspect "$b" | grep -qF "$1" || fail 'the container of lbl-b lacks the secret, so the check proves nothing'
	started=$(docker exec "$host" docker inspect -f '{{.State.StartedAt}} {{.State.Running}}' "$b")
	for call in "POST /containers/$b/stop" "POST /containers/create" "DELETE /containers/$b?force=1"; do
		out=$(lbl_api ${call% *} "${call#* }") || fail "the socket does not answer $call: $out"
		[ "$(printf '%s\n' "$out" | tail -n 1)" = 403 ] || fail "the socket answers $call with: $out"
	done
	[ "$(docker exec "$host" docker inspect -f '{{.State.StartedAt}} {{.State.Running}}' "$b")" = "$started" ] || fail 'a refused call changed lbl-b'
	list=$(lbl_api GET /containers/json) || fail 'the socket does not list the containers'
	printf '%s' "$list" | grep -qF "$b" || fail "the list lacks lbl-b: $list"
	one=$(lbl_api GET "/containers/$b/json") || fail 'the socket does not show lbl-b'
	[ "$(printf '%s\n' "$one" | tail -n 1)" = 200 ] || fail "the socket does not show lbl-b: $one"
	printf '%s%s' "$list" "$one" | grep -qF -e "$1" -e DEMO_SECRET && fail 'the socket hands out an environment variable'
	log 'scenario: the socket is read only and keeps the environment to itself'
}

# lbl_without_service stops the deploy service, restarts Traefik in that time and starts the service again.
lbl_without_service() {
	step 'without the deploy service the routes from labels and from files answer'
	docker exec "$host" systemctl stop qhost-deploy || fail 'cannot stop the deploy service'
	lbl_answers_all a lbl-a b lbl-b d lbl-d c lbl-c

	step 'Traefik restarted in that time answers the routes from files, and the labels return with the service'
	docker exec "$host" docker restart "$(rt_containers traefik)" >/dev/null || fail 'cannot restart the proxy'
	lbl_answers_all c lbl-c
	rt_unanswered b.$rt_domain || fail 'Traefik answers labels it cannot have read'
	docker exec "$host" systemctl start qhost-deploy || fail 'cannot start the deploy service'
	lbl_answers_all a lbl-a b lbl-b d lbl-d
	wait_for 'the deploy service to answer' 60 stack_free lbl-b
	lbl_compose lbl-e e.$rt_domain | rt_commit lbl-e
	lbl_rollout lbl-e
	lbl_answers_all e lbl-e
}

# lbl_labels_gone removes the labels of lbl-a, which no route leads to, and of lbl-b, which one does.
lbl_labels_gone() {
	step 'without its labels the route takes over, and the network of the stack is gone'
	lbl_compose lbl-a '' | rt_commit lbl-a
	lbl_rollout lbl-a
	lbl_answers_all a lbl-c
	wait_for 'the network of lbl-a to go' 60 sh -c "! docker exec '$host' docker network ls --format '{{.Name}}' | grep -qxF qhost-proxy-lbl-a"

	step 'a stack that a route leads to keeps its network without its labels'
	lbl_route g lbl-b
	lbl_compose lbl-b '' | rt_commit lbl-b
	lbl_rollout lbl-b
	lbl_answers_all g lbl-b
	wait_for 'the labels of lbl-b to stop answering' 90 rt_unanswered b.$rt_domain
	lbl_has_network lbl-b || fail 'the network of lbl-b is gone, though a route needs it'
}

scenario_label_routes() {
	rt_begin 'lbl-a lbl-b lbl-c lbl-d lbl-e' 'a c g'
	step 'software install traefik runs the proxy'
	out=$(as_admin 'sudo qhost --output json software install traefik --confirm 2>&1') || fail "software install traefik failed: $out"
	wait_for 'the proxy stack to run' 180 rt_proxy_running
	lbl_installed_before

	step 'two stacks with labels and no route answer over HTTPS, and Traefik asks for their certificates'
	secret=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
	lbl_compose lbl-b b.$rt_domain "$secret" | rt_commit lbl-b
	lbl_compose lbl-d d.$rt_domain | rt_commit lbl-d
	lbl_rollout lbl-b
	lbl_rollout lbl-d
	lbl_answers_all b lbl-b d lbl-d
	wait_for 'Traefik to ask for the certificate of the labels' 90 lbl_acme_asked b.$rt_domain
	lbl_route c lbl-c
	lbl_answers_all c lbl-c
	lbl_acme_asked c.$rt_domain && fail 'Traefik asks for a certificate for a route with a certificate of its own'

	lbl_separation
	lbl_read_only "$secret"
	lbl_without_service
	lbl_labels_gone

	step 'the proxy made anew and Docker restarted: everything answers again'
	docker exec "$host" sh -c 'cd /srv/qhost/stacks/traefik && docker compose up -d --force-recreate' >/dev/null 2>&1 ||
		fail 'cannot make the proxy anew'
	lbl_answers_all a lbl-c c lbl-c g lbl-b d lbl-d e lbl-e
	docker_restart >/dev/null 2>&1 || fail 'Docker could not be restarted'
	wait_for 'Docker to run' 60 docker exec "$host" docker info
	lbl_answers_all a lbl-c c lbl-c g lbl-b d lbl-d e lbl-e

	rt_cleanup
	docker exec "$host" test ! -e /srv/qhost || fail '/srv/qhost is still there after the cleanup'
	[ "$(software_status traefik)" = missing ] || fail "software list shows $(software_status traefik) after the cleanup, want missing"
}

# lbl_stack commits the compose file of the stack $1 with a router for the domain $2 (none for empty) and the further
# label lines $3, written without the "traefik." in front.
lbl_stack() {
	extra=
	if [ -n "$2" ]; then
		extra="    expose: [\"8080\"]
    labels:
      - traefik.enable=true
      - traefik.http.routers.$1.rule=Host(\`$2\`)
"
		for route_label in ${3:-}; do
			extra="$extra      - traefik.$route_label
"
		done
	fi
	rt_app_compose "$1" "$extra" | rt_commit "$1"
}

# lbl_state prints state and reason of the labels of the stack $1 for the domain $2, as route list shows them.
lbl_state() {
	as_admin 'qhost --output json route list 2>/dev/null' |
		jq -r --arg s "$1" --arg d "$2" '.. | objects | select(.kind == "label" and .stack == $s and .domain == $d) | "\(.state) \(.reason // "")"'
}

# lbl_is succeeds when the labels of the stack $1 for the domain $2 have the state and reason $3.
lbl_is() {
	[ "$(lbl_state "$1" "$2")" = "$3" ]
}

# lbl_expect waits for the labels of the stack $1 for the domain $2.$rt_domain to have the state and reason $3.
lbl_expect() {
	wait_for "the labels of $1 to be '$3'" 90 lbl_is "$1" "$2.$rt_domain" "$3"
}

scenario_label_state() {
	rt_begin 'lbs-a lbs-b lbs-c lbs-d lbs-e lbs-f' 'a'
	step 'route list says why the labels of a stack do not work before and after the rollout'
	out=$(as_admin 'sudo qhost --output json software install traefik --confirm 2>&1') || fail "software install traefik failed: $out"
	wait_for 'the proxy stack to run' 180 rt_proxy_running
	lbl_stack lbs-a ''
	lbl_rollout lbs-a
	lbl_stack lbs-a a.$rt_domain
	lbl_expect lbs-a a 'inactive not-rolled-out'
	lbl_rollout lbs-a
	lbl_expect lbs-a a 'active '

	step 'each fault of labels has its reason'
	lbl_stack lbs-b b.$rt_domain "http.routers.lbs-b.entrypoints=nope"
	lbl_stack lbs-c c.$rt_domain "http.routers.lbs-c.tls.certresolver=nope"
	lbl_stack lbs-d d.$rt_domain "docker.network=lbs-d_default"
	lbl_stack lbs-e e.$rt_domain
	lbl_stack lbs-f e.$rt_domain
	for name in lbs-b lbs-c lbs-d lbs-e lbs-f; do lbl_rollout "$name"; done
	lbl_expect lbs-b b 'inactive entrypoint-unknown'
	lbl_expect lbs-c c 'inactive resolver-unknown'
	lbl_expect lbs-d d 'inactive no-network'
	lbl_expect lbs-e e 'inactive domain-duplicate'
	lbl_expect lbs-f e 'inactive domain-duplicate'

	step 'the preview of a route for a domain of labels names them, and the added route is replaced'
	add="sudo qhost route add a.$rt_domain stack lbs-a app 8080 --cert internal"
	out=$(as_admin "$add 2>&1") && fail "route add without --confirm went through: $out"
	printf '%s\n' "$out" | grep -q 'labels of lbs-a/app already serve' || fail "the preview does not name the labels: $out"
	out=$(as_admin "$add --confirm 2>&1") || fail "route add failed: $out"
	wait_for 'the route files to be committed' 120 rt_git_clean
	out=$(as_admin 'qhost --output json route list 2>/dev/null') || fail "route list failed: $out"
	printf '%s' "$out" | jq -e --arg d "a.$rt_domain" '[.. | objects | select(.kind == "stack" and .domain == $d and .state == "replaced")] | length == 1' >/dev/null ||
		fail "the route is not shown as replaced: $out"
	out=$(as_admin "sudo qhost route remove a.$rt_domain --confirm 2>&1") || fail "route remove failed: $out"
	wait_for 'the route files to be committed' 120 rt_git_clean

	step 'with the setting off the labels are not read'
	lbl_configure off
	lbl_expect lbs-a a 'inactive labels-off'
	lbl_configure on
	lbl_expect lbs-a a 'active '
	lbl_answers_all a lbs-a

	step 'the preview of the switch to Caddy names the domain that only labels lead to, and after it Caddy does not answer it'
	out=$(as_admin 'sudo qhost software switch caddy 2>&1') && fail "software switch without --confirm went through: $out"
	printf '%s\n' "$out" | grep 'stop working' | grep -qF "a.$rt_domain" || fail "the preview does not name a.$rt_domain: $out"
	wait_for 'the proxy to be free' 240 stack_free traefik
	out=$(as_admin 'sudo qhost --output json software switch caddy --confirm 2>&1') || fail "software switch caddy failed: $out"
	wait_for 'Caddy to run' 180 sh -c "docker exec '$host' docker ps --format '{{.Names}}' | grep -qx caddy-caddy-1"
	lbl_expect lbs-a a 'inactive caddy'
	rt_unanswered a.$rt_domain || fail "Caddy answers a.$rt_domain from labels: $(rt_get a.$rt_domain)"

	rt_cleanup
	docker exec "$host" test ! -e /srv/qhost || fail '/srv/qhost is still there after the cleanup'
}
