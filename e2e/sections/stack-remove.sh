#!/bin/sh
# Section stack-remove: qhost stack remove deletes a stack for good and leaves its history. remove-demo is a stack of the
# repository with a named volume, a data folder with a settings file, a secrets.env and a route to its service; the
# route list lives in a local source at /srv/qhost/stacks, which the section binds for the purpose. A bare --yes is
# refused and changes nothing. With the confirmation of the name and the fingerprint of the plan the containers, the
# volume, the folder with secrets.env, the settings file and the route are gone, the run is still there, and the
# remote has exactly one new commit, which deletes only the files of the stack.
# Needs deploy: the repository, its admin clone ~/stacks and the deploy service.
# Leaves the host as before: no stack remove-demo, no source /srv/qhost/stacks (and no /srv/qhost it did not find), the
# stack folders drop-in as found; the remote lacks the folder and settings file of remove-demo, its runs stay.
# Sourced by run.sh; defines only functions and constants.

sr_stack=remove-demo
sr_domain=remove.routes.test
sr_root=/srv/qhost/stacks
sr_dropin=/etc/systemd/system/qhost-deploy.service.d/10-stack-folders.conf

# sr_containers prints the ids of the containers of the stack, also stopped ones.
sr_containers() {
	docker exec "$host" docker ps -aq --filter "label=com.docker.compose.project=$sr_stack"
}

# sr_volume prints the name of the volume of the stack when the engine has it.
sr_volume() {
	docker exec "$host" docker volume ls -q --filter "name=^${sr_stack}_state$"
}

# sr_has_route succeeds when qhost route list shows the route of the stack.
sr_has_route() {
	qd_stdout route list | grep -qF "$sr_domain"
}

# sr_intact proves that nothing of the stack is gone: container, volume, folder, secrets.env, settings file and route.
sr_intact() {
	[ -n "$(sr_containers)" ] || fail "the containers of $sr_stack are gone: $1"
	[ -n "$(sr_volume)" ] || fail "the volume of $sr_stack is gone: $1"
	docker exec "$host" test -f "/opt/stacks/$sr_stack/compose.yaml" || fail "the folder of $sr_stack is gone: $1"
	docker exec "$host" test -f "/opt/stacks/$sr_stack/secrets.env" || fail "secrets.env of $sr_stack is gone: $1"
	docker exec "$host" test -f "/opt/stacks/.qatlas/qhost/$sr_stack.yaml" || fail "the settings file of $sr_stack is gone: $1"
	sr_has_route || fail "the route of $sr_stack is gone: $1"
	[ "$(as_admin 'cd ~/stacks && git fetch -q origin && git rev-parse origin/main')" = "$sr_base" ] || fail "the remote changed: $1"
}

# scenario_stack_remove adds the stack, its secret and its route, shows that --yes alone removes nothing, then removes
# the stack with the confirmation and proves what is gone, what stays and what the remote got.
scenario_stack_remove() {
	step 'the route list has a source of its own, and remove-demo is a stack of the repository with a volume'
	sr_had_srv=
	if docker exec "$host" test -e /srv/qhost; then sr_had_srv=yes; fi
	sr_dropin_saved=$work/stack-remove-stack-folders.conf
	rm -f "$sr_dropin_saved"
	if docker exec "$host" test -e "$sr_dropin"; then docker exec "$host" cat "$sr_dropin" >"$sr_dropin_saved" || fail 'cannot keep the stack folders drop-in'; fi
	docker exec "$host" sh -ec "rm -rf '$sr_root' && mkdir -p '$sr_root' && chmod 0755 '$sr_root' && cd '$sr_root' && git init -q -b main &&
		: >.gitkeep && git add -A && git -c user.name='E2E Root' -c user.email=root.qhoste2e.test commit -q -m 'Start the route source'" ||
		fail 'cannot create the local repository of the routes'
	out=$(qd --output json source add "$sr_root" --yes) || fail "source add of $sr_root failed: $out"
	wait_for 'the deploy service to answer' 30 qd status
	as_admin "cd ~/stacks && git pull -q --ff-only && mkdir $sr_stack"
	cat <<EOF2 | as_admin "cat >\"\$HOME\"/stacks/$sr_stack/compose.yaml"
services:
  app:
    image: registry.$domain/demo/app:1.0.0
    restart: unless-stopped
    environment:
      DEMO_NAME: $sr_stack
      DEMO_VERSION: 1.0.0
    volumes:
      - ./data:/data
      - state:/state

volumes:
  state: {}
EOF2
	as_admin "cd ~/stacks && cp demo-stack/.gitignore $sr_stack/.gitignore &&
		printf 'version: 2\nbackup:\n  paths:\n    - data\n' >.qatlas/qhost/$sr_stack.yaml && git add -A &&
		git -c user.name='E2E Admin' -c user.email=admin.qhoste2e.test commit -q -m 'Add the $sr_stack stack' && git push -q origin main" ||
		fail "cannot push the stack $sr_stack"
	restart_service
	wait_for "the first run of $sr_stack" 240 stack_settled "$sr_stack" succeeded
	sr_run=$(newest_run "$sr_stack")
	[ -n "$sr_run" ] || fail "$sr_stack has no run"
	[ -n "$(sr_containers)" ] && [ -n "$(sr_volume)" ] || fail "$sr_stack has no container or volume after its run"

	step 'a secrets.env and a route make the stack hold more than its files'
	docker exec "$host" sh -ec "umask 077 && printf 'DEMO_SECRET=example-secret\n' >/opt/stacks/$sr_stack/secrets.env" || fail 'cannot write secrets.env'
	out=$(as_admin "sudo qhost --output json route add $sr_domain stack $sr_stack app 8080 --cert internal --confirm 2>&1") ||
		fail "route add failed: $out"
	sr_has_route || fail "route list does not show the route: $(qd_stdout route list)"
	sr_base=$(as_admin 'cd ~/stacks && git pull -q --ff-only && git rev-parse HEAD')
	sr_intact 'before the removal'

	step 'the plan names what goes and changes nothing'
	out=$(qd_stdout --output json stack remove "$sr_stack" --plan) || fail "stack remove --plan failed: $(qd stack remove "$sr_stack" --plan)"
	printf '%s' "$out" | jq -e --arg s "$sr_stack" --arg d "$sr_domain" '((.blocked // []) | length) == 0 and (.containers | length) > 0 and (.volumes | index($s + "_state")) != null and
		.folder == "/opt/stacks/\($s)" and (.routes | index($d)) != null and (.fingerprint | length) > 0' >/dev/null || fail "unexpected plan: $out"
	sr_fingerprint=$(printf '%s' "$out" | jq -r '.fingerprint')
	sr_intact 'after the plan'

	step 'a bare --yes is refused and changes nothing'
	out=$(qd_fails stack remove "$sr_stack" --yes) || fail "stack remove --yes succeeded: $out"
	printf '%s' "$out" | grep -q 'confirmation-required' || fail "the refusal is not a confirmation request: $out"
	out=$(qd_fails stack remove "$sr_stack" --confirm-stack wrong-name) || fail "stack remove with another name succeeded: $out"
	sr_intact 'after the refusals'

	step 'with the name and the fingerprint the stack is removed completely'
	out=$(docker exec -i "$host" qhost --output json stack remove "$sr_stack" --confirm-stack "$sr_stack" --fingerprint "$sr_fingerprint" \
		2>"$work/stack-remove.err" </dev/null) || fail "stack remove failed: $out $(cat "$work/stack-remove.err")"
	printf '%s' "$out" | jq -e --arg s "$sr_stack" '.stack == $s and .complete == true and (.commit | length) > 0' >/dev/null || fail "unexpected result: $out"
	[ -z "$(sr_containers)" ] || fail "containers of $sr_stack are left: $(sr_containers)"
	[ -z "$(sr_volume)" ] || fail "the volume of $sr_stack is left"
	if docker exec "$host" test -e "/opt/stacks/$sr_stack"; then fail "the folder of $sr_stack is left: $(docker exec "$host" ls -A "/opt/stacks/$sr_stack")"; fi
	if docker exec "$host" test -e "/opt/stacks/.qatlas/qhost/$sr_stack.yaml"; then fail "the settings file of $sr_stack is left"; fi
	if sr_has_route; then fail "the route is left: $(qd_stdout route list)"; fi

	step 'the runs stay, and the remote has one commit that deletes only the files of the stack'
	qd stack log "$sr_run" | grep -q ' result succeeded' || fail "the run $sr_run is gone or changed: $(qd stack log "$sr_run")"
	as_admin 'cd ~/stacks && git pull -q --ff-only'
	[ "$(as_admin "cd ~/stacks && git rev-list --count $sr_base..HEAD")" = 1 ] ||
		fail "the remote did not get exactly one commit: $(as_admin "cd ~/stacks && git log --oneline $sr_base..HEAD")"
	want=$(printf 'D\t.qatlas/qhost/%s.yaml\nD\t%s/.gitignore\nD\t%s/compose.yaml' "$sr_stack" "$sr_stack" "$sr_stack")
	got=$(as_admin "cd ~/stacks && git diff --name-status --no-renames $sr_base HEAD | sort")
	[ "$got" = "$want" ] || fail "the commit deletes other paths than the files of the stack: $got"

	step 'the source of the routes and the drop-in are taken away'
	out=$(qd --output json source remove "$sr_root" --yes) || fail "source remove of $sr_root failed: $out"
	docker exec "$host" rm -rf "$sr_root"
	[ -n "$sr_had_srv" ] || docker exec "$host" rmdir /srv/qhost 2>/dev/null || true
	if [ -e "$sr_dropin_saved" ]; then
		docker exec -i "$host" sh -c "cat >'$sr_dropin'" <"$sr_dropin_saved" || fail 'cannot put the stack folders drop-in back'
	else
		docker exec "$host" rm -f "$sr_dropin" || fail 'cannot remove the stack folders drop-in'
	fi
	docker exec "$host" systemctl daemon-reload || fail 'systemctl daemon-reload failed'
	restart_service
	log "scenario: $sr_stack was removed with its container, volume, folder, secret, settings file and route; the run stayed and the remote got one commit"
}
