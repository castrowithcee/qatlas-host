#!/bin/sh
# Section heal: qhost repairs a failing container and halts after three attempts, the failure monitor reports and
# restarts a dead or unhealthy container, and an update that fails after its start is rolled back in its observation
# time. A stack whose HTTP check stays red after an update ends not-ready: it becomes ready by itself without a
# rollback, or is rolled back at the end of a short observation (scenario_ready_start and scenario_ready_end,
# overlapped with the observation of observe-demo). A run that waits for a red HTTP check is cancelled by qhost stack
# cancel and ends rolled-back with the reason cancelled (scenario_cancel). The repair and the observation run in real time: in the full run their start units run early and their end
# units late, so the delays overlap with other sections; in a run of this section the end units follow at once and
# wait the time themselves, scenario_repair_end up to 7 minutes and scenario_observe_end up to 10 minutes.
# scenario_outside_stop stops containers outside qhost and restarts the Docker service, so it runs last.
# Needs deploy: the bound /opt/stacks, the admin clone and demo-stack running with its data folder.
# scenario_repair_start sets repair_demo_broken and scenario_observe_start sets observe_from, observe_update and
# observe_update_at for the end units of this section.
# The waits are shortened for the test (see setup_service). Restarts of the deploy service do not end an open
# failure of an unhealthy container, and the states between the attempts show only for a while, so the order of the
# register is part of the proof. The first attempt comes about 35 seconds after the break and shows until the
# second, about 130 seconds after the break, as the first restart waits a minute for a health the container never
# reaches, so scenario_repair_attempt follows at once. scenario_container_monitor fills the time to the second attempt, which
# shows for 150 seconds; scenario_repair_second checks it before access and tui-sudo, which restarts the service.
# The third attempt and the halt, about 5 minutes after the break, fall into the later sections; a restart moves a
# due attempt or the halt to about 40 seconds after it. scenario_observe_end and scenario_repair_end run after
# rootless, before source-local and source-git restart the service often.
# Sourced by run.sh; defines only functions and constants.

# stack_removed succeeds when qhost status marks the stack as removed from the repository.
stack_removed() {
	qd --output json status | jq -e --arg k "stack.$1.removed" '.[$k] == true' >/dev/null
}

# stack_leftovers_clean waits until the service has noticed that the stack $1 left the repository, which it only
# records: it stops no container and deletes no folder. Then it removes the containers and the unversioned folder
# $2 (data and the like) and proves that nothing of the stack is left on the host. The caller makes the service
# poll first.
stack_leftovers_clean() {
	wait_for "the service to report $1 as removed" 120 stack_removed "$1"
	docker exec "$host" sh -c "docker ps -aq --filter label=com.docker.compose.project=$1 | xargs -r docker rm -f" >/dev/null ||
		fail "cannot remove the containers of $1"
	docker exec "$host" rm -rf "$2" || fail "cannot remove $2"
	if docker exec "$host" test -e "$2"; then fail "$2 is left on the host"; fi
}

# demo_leftovers_clean removes what observe-demo and repair-demo leave on the host once scenario_observe_end and
# scenario_repair_end took them out of the repository. It runs after both, as its restart of the deploy service
# would delay the rollback or the halt that the other one still waits for.
demo_leftovers_clean() {
	restart_service
	stack_leftovers_clean observe-demo /opt/stacks/observe-demo
	if docker exec "$host" test -e /opt/stacks/.qatlas/qhost/observe-demo.yaml; then fail 'the settings of observe-demo are left on the host'; fi
	stack_leftovers_clean repair-demo /opt/stacks/repair-demo
	stack_leftovers_clean ready-demo /opt/stacks/ready-demo
	stack_leftovers_clean never-demo /opt/stacks/never-demo
	stack_leftovers_clean cancel-demo /opt/stacks/cancel-demo
}

# od_compose runs Docker Compose in the folder of outside-demo, outside qhost.
od_compose() {
	docker exec "$host" sh -ec "cd /opt/stacks/outside-demo && docker compose $1" >/dev/null 2>&1 || fail "docker compose $1 of outside-demo failed"
}

od_containers() {
	docker exec "$host" docker ps -q --filter label=com.docker.compose.project=outside-demo
}

od_marked() { [ -n "$(stack_field outside-demo stopped_outside)" ]; }
od_unmarked() { ! od_marked; }
# od_deployed succeeds when the run of the pending commit, the one after od_run, is over.
od_deployed() { [ "$(newest_run outside-demo)" != "$od_run" ] && stack_settled outside-demo succeeded; }
od_pending() { [ -n "$(stack_field outside-demo pending)" ]; }

# od_notices prints how many stopped-outside notices of outside-demo the webhook receiver recorded.
od_notices() {
	docker exec "$prefix-hooks" cat /data/requests.jsonl | grep -F '"path":"/notify"' | grep -F '"X-Qhost-Event":"stopped-outside"' |
		grep -cF '\"stack\":\"outside-demo\"'
}

od_reported() { [ "$(od_notices)" = "$1" ]; }

od_diagnose() {
	log "scenario: status: $(qd --output json status | tr ',' '\n' | grep 'outside-demo')"
	log "scenario: containers: $(docker exec "$host" docker ps -a --format '{{.Names}} {{.Status}}' 2>&1)"
	log "scenario: events: $(docker exec "$host" docker events --since 5m --until 0s --filter type=container --filter label=com.docker.compose.project=outside-demo --format '{{.TimeNano}} {{.Action}}' 2>&1 | tail -n 40)"
	log "scenario: deploy service: $(docker exec "$host" journalctl -u qhost-deploy -n 60 --no-pager -o cat 2>&1)"
}

# od_wait_mark waits for the mark and writes the diagnosis when it does not come.
od_wait_mark() {
	od_i=0
	until od_marked; do
		od_i=$((od_i + 1))
		if [ "$od_i" -ge 240 ]; then
			od_diagnose
			fail 'outside-demo does not show as stopped outside qhost'
		fi
		sleep 0.5
	done
}

# od_stays_off proves that outside-demo is marked as stopped as a whole and that nothing started or repaired it.
od_stays_off() {
	od_wait_mark
	stack_field outside-demo stopped_outside | grep -q '^stopped outside qhost since ' || fail "status: $(stack_field outside-demo stopped_outside)"
	[ -z "$(od_containers)" ] || fail 'a container of outside-demo runs after the stop outside qhost'
	[ -z "$(repair_text outside-demo)" ] || fail "a repair of outside-demo: $(repair_text outside-demo)"
	no_finding outside-demo container-failed || fail 'the stop outside qhost counts as a failure'
}

# scenario_outside_stop proves that a stop or removal of containers outside qhost counts as wanted: down and docker
# stop stay, a new commit starts no run, a start outside qhost lifts the mark, each stop is reported once, and a
# restart of the Docker service marks nothing. A crash is still repaired, see scenario_container_monitor. A stop
# counts once the stack was left alone for 30 seconds, plus one reading of the monitor.
scenario_outside_stop() {
	step 'the stack outside-demo is deployed and a channel for stopped-outside is added'
	as_admin 'cd ~/stacks && git pull -q --ff-only && mkdir outside-demo'
	cat <<EOF | as_admin 'cat >"$HOME"/stacks/outside-demo/compose.yaml'
services:
  app:
    image: registry.$domain/demo/app:1.0.0
    restart: unless-stopped
    environment:
      DEMO_NAME: outside-demo
EOF
	as_admin 'cd ~/stacks && git add -A && git -c user.name="E2E Admin" -c user.email=admin.qhoste2e.test commit -q -m "Add the outside-demo stack" && git push -q origin main'
	restart_service
	wait_for 'the first run of outside-demo' 240 stack_settled outside-demo succeeded
	wait_for 'outside-demo healthy' 60 stack_healthy outside-demo
	own_channels
	out=$(qd_in "$hook_url
$hook_signing_value
" notify add --engine system out --type webhook --events stopped-outside,container-failed) || fail "notify add out failed: $out"

	step 'docker compose down outside qhost stays, is reported once and a new commit starts no run'
	od_compose down
	od_stays_off
	wait_for 'the notice of the stop outside qhost' 60 od_reported 1
	od_run=$(newest_run outside-demo)
	as_admin 'cd ~/stacks && git pull -q --ff-only && echo "      DEMO_NOTE: changed" >>outside-demo/compose.yaml &&
		git -c user.name="E2E Admin" -c user.email=admin.qhoste2e.test commit -q -am "Change outside-demo" && git push -q origin main'
	restart_service
	wait_for 'the pending commit of outside-demo' 120 od_pending
	od_stays_off
	[ "$(newest_run outside-demo)" = "$od_run" ] || fail 'a new commit started a run of the stack stopped outside qhost'
	od_reported 1 || fail "the stop was reported $(od_notices) times"

	step 'docker compose up -d lifts the mark, the pending commit is deployed and docker stop stays too'
	od_compose 'up -d'
	wait_for 'the mark of outside-demo to end' 60 od_unmarked
	restart_service
	wait_for 'the run of the pending commit of outside-demo' 180 od_deployed
	wait_for 'outside-demo healthy' 90 stack_healthy outside-demo
	docker exec "$host" docker stop "$(od_containers)" >/dev/null || fail 'cannot stop the container of outside-demo'
	od_stays_off
	wait_for 'the second notice' 60 od_reported 2
	od_compose start
	wait_for 'the mark of outside-demo to end' 60 od_unmarked

	step 'a restart of the Docker service marks no stack as stopped outside qhost'
	wait_for 'outside-demo healthy' 90 stack_healthy outside-demo
	docker_restart || fail 'cannot restart Docker'
	wait_for 'outside-demo healthy after the restart of Docker' 180 stack_healthy outside-demo
	# Longer than the grace of 30 seconds and a reading: a mark would show by now.
	sleep 45
	if qd --output json status | grep -q '\.stopped_outside"'; then fail "a restart of Docker marked a stack: $(qd --output json status)"; fi
	od_reported 2 || fail "the two stops were reported $(od_notices) times"

	step 'outside-demo leaves the repository'
	out=$(qd notify remove --engine system out --yes) || fail "notify remove out failed: $out"
	as_admin 'cd ~/stacks && git pull -q --ff-only && git rm -r -q outside-demo &&
		git -c user.name="E2E Admin" -c user.email=admin.qhoste2e.test commit -q -m "Remove the outside-demo stack" && git push -q origin main'
	restart_service
	stack_leftovers_clean outside-demo /opt/stacks/outside-demo
}

# scenario_container_monitor proves that the failure monitor reports a container that dies outside qhost and then
# repairs it: the webhook hears container-failed and qhost status shows the finding; qhost restarts the container
# after seconds, and the webhook hears recovered with restarted. The same for a container that turns unhealthy.
# The two cases run at once on two stacks, demo-cache is killed and demo-stack turns unhealthy, so their real-time
# waits overlap; a stack's first failure in an hour is repaired after 15 seconds, a later one only 45 seconds
# after the restart before. The restart policy is switched off for the kill, so only qhost can bring the container
# back; the monitor reads every 5 seconds and ends a failure after two clean readings.
scenario_container_monitor() {
	step 'a channel for the failure monitor events is added'
	own_channels
	out=$(qd_in "$hook_url
$hook_signing_value
" notify add --engine system mon --type webhook --events container-failed,recovered) || fail "notify add failed: $out"
	qd notify list --engine system | grep -q 'mon *webhook *container-failed,recovered' || fail "notify list does not show the channel: $(qd notify list --engine system)"

	step 'a container killed outside qhost is reported and shown in status'
	for stack in demo-cache demo-stack; do
		wait_for "$stack idle" 120 stack_idle "$stack"
		stack_healthy "$stack" || fail "$stack is not healthy before its failure"
		no_finding "$stack" container-failed || fail "$stack shows a failure before its failure: $(qd --output json status)"
	done
	victim=$(docker exec "$host" docker ps -q --filter label=com.docker.compose.project=demo-cache | head -n 1)
	[ -n "$victim" ] || fail 'demo-cache has no container to kill'
	docker exec "$host" docker update --restart=no "$victim" >/dev/null || fail 'cannot switch off the restart policy'
	docker exec "$host" docker kill "$victim" >/dev/null || fail 'cannot kill the container'
	docker exec "$host" touch /opt/stacks/demo-stack/data/break-once || fail 'cannot break the health of demo-stack'
	wait_for 'the webhook for the failed container' 120 hook_seen /notify container-failed demo-cache
	wait_for 'the finding container-failed in status' 60 has_finding demo-cache container-failed
	stack_field demo-cache findings | grep -q 'exited' || fail "the finding does not name the kind exited: $(qd --output json status)"
	log 'scenario: the killed container was reported and shown as a finding'

	# The unhealthy finding of demo-stack lasts only until one restart ends it, so it is checked before the
	# recovery of demo-cache, which stays recorded.
	step 'a container that turns unhealthy is restarted by qhost'
	wait_for 'the webhook for the unhealthy container' 90 hook_has /notify container-failed '\"stack\":\"demo-stack\"' '\"kind\":\"unhealthy\"'
	wait_for 'the finding container-failed in status' 60 has_finding demo-stack unhealthy
	wait_for 'the webhook for the recovered container' 150 hook_has /notify recovered '\"stack\":\"demo-stack\"' '\"kind\":\"unhealthy\"' '\"restarted\":true'
	wait_for 'the finding to end' 60 no_finding demo-stack container-failed
	stack_healthy demo-stack || fail 'demo-stack is not healthy after the repair'
	if docker exec "$host" test -e /opt/stacks/demo-stack/data/break-once; then fail 'the restart did not clear the break'; fi
	log 'scenario: the unhealthy container was restarted by qhost and recovered'

	step 'qhost restarts the container: recovered is reported with restarted and the finding ends'
	wait_for 'demo-cache healthy again' 90 stack_healthy demo-cache
	wait_for 'the webhook for the recovered container' 90 hook_has /notify recovered '\"stack\":\"demo-cache\"' '\"kind\":\"exited\"' '\"restarted\":true'
	wait_for 'the finding to end' 60 no_finding demo-cache container-failed
	docker exec "$host" docker update --restart=unless-stopped "$victim" >/dev/null || fail 'cannot restore the restart policy'
	out=$(qd notify remove --engine system mon --yes) || fail "notify remove failed: $out"
	log 'scenario: qhost restarted the killed container and the finding ended'
}

# repair_text prints the repair line of a stack in qhost status.
repair_text() {
	stack_field "$1" repair
}

repair_first_attempt() {
	repair_text repair-demo | grep -q '^1 of 3 attempts, next '
}

repair_second_attempt() {
	repair_text repair-demo | grep -q '^2 of 3 attempts, next '
}

repair_halted() {
	repair_text "$1" | grep -q '^halted since '
}

# scenario_repair_start adds the stack repair-demo and breaks it for good: its health check fails while the file
# data/break exists, which a restart does not remove. qhost restarts it 15 seconds after the failure began, then 45
# and 150 seconds after the attempt before, and then halts. The delays run in real time; scenario_repair_attempt,
# scenario_repair_second and scenario_repair_end check them later, so they overlap with the other scenarios. The
# stored failure survives a restart of the deploy service and stays open while the container is unhealthy, so only
# a due attempt or the halt that falls shortly before the restart is delayed.
scenario_repair_start() {
	step 'the stack repair-demo is deployed and a channel for recovery-failed is added'
	as_admin 'cd ~/stacks && git pull -q --ff-only && mkdir repair-demo'
	cat <<EOF | as_admin 'cat >"$HOME"/stacks/repair-demo/compose.yaml'
services:
  app:
    image: registry.$domain/demo/app:1.0.0
    restart: unless-stopped
    environment:
      DEMO_NAME: repair-demo
    volumes:
      - ./data:/data
EOF
	as_admin 'cd ~/stacks && cp demo-stack/.gitignore repair-demo/.gitignore && git add -A &&
		git -c user.name="E2E Admin" -c user.email=admin.qhoste2e.test commit -q -m "Add the repair-demo stack" && git push -q origin main'
	restart_service
	wait_for 'the first run of repair-demo' 240 stack_settled repair-demo succeeded
	wait_for 'repair-demo healthy' 60 stack_healthy repair-demo
	own_channels
	out=$(qd_in "$hook_url
$hook_signing_value
" notify add --engine system rep --type webhook --events recovered,recovery-failed) || fail "notify add rep failed: $out"
	[ -z "$(repair_text repair-demo)" ] || fail "a healthy stack shows a repair: $(repair_text repair-demo)"

	step 'repair-demo turns unhealthy for good; the first attempt shows in status'
	docker exec "$host" touch /opt/stacks/repair-demo/data/break || fail 'cannot break repair-demo'
	repair_demo_broken=$(date +%s)
}

# scenario_repair_attempt waits for the first repair attempt of repair-demo. No scenario between
# scenario_repair_start and this one restarts the deploy service, so the attempt comes on time.
scenario_repair_attempt() {
	wait_for 'the finding container-failed of repair-demo' 90 has_finding repair-demo container-failed
	wait_for 'the first repair attempt' 90 repair_first_attempt
	log "scenario: repair-demo $(repair_text repair-demo)"
}

# scenario_repair_second waits for the second repair attempt of repair-demo. The failure monitor scenario before it
# restarts no deploy service, while the scenarios after it do so often and would delay the attempt.
scenario_repair_second() {
	wait_for 'the second repair attempt' 150 repair_second_attempt
	log "scenario: repair-demo $(repair_text repair-demo)"
}

# scenario_repair_end waits until qhost gave up on repair-demo and proves that the halt is shown, reported
# once and released by resume; then it fixes the stack and removes it from the repository.
scenario_repair_end() {
	step 'after three attempts the repair is halted, shown in status and the TUI, and reported once'
	wait_for 'the repair of repair-demo to halt' 420 repair_halted repair-demo
	log "scenario: repair-demo halted after $(($(date +%s) - repair_demo_broken)) seconds: $(repair_text repair-demo)"
	repair_text repair-demo | grep -q 'after 3 of 3 attempts' || fail "status does not name the attempts: $(repair_text repair-demo)"
	wait_for 'the webhook for the failed recovery' 60 hook_has /notify recovery-failed '\"stack\":\"repair-demo\"' '\"attempts\":3'
	tui_tmux kill-server >/dev/null 2>&1 || true
	tui_tmux new-session -d -s qdtui -x 120 -y 40 "env LANG=C.UTF-8 sh -c 'sudo qhost; echo qhost-exit=\$?; sleep 600'" ||
		fail 'cannot start tmux for the interface'
	tui_wait 'repair-demo' 30
	tui_wait 'halted' 10
	tui_tmux kill-server >/dev/null 2>&1 || true

	step 'resume releases the halted repair and prints no pause time'
	docker exec "$host" rm -f /opt/stacks/repair-demo/data/break
	out=$(qd --output json stack resume repair-demo) || fail "stack resume failed: $out"
	printf '%s' "$out" | grep -q '"repair": *"released"' || fail "resume does not say that the repair was released: $out"
	if printf '%s' "$out" | grep -q '0001-01-01\|paused_since'; then fail "resume prints a pause time: $out"; fi
	if repair_halted repair-demo; then fail "status still shows the repair as halted: $(repair_text repair-demo)"; fi
	if qd stack resume repair-demo >/dev/null; then fail 'a second resume succeeded'; fi

	step 'repair-demo is healthy again and leaves the repository'
	wait_for 'repair-demo healthy' 120 stack_healthy repair-demo
	wait_for 'the finding of repair-demo to end' 120 no_finding repair-demo container-failed
	# A repeated recovery-failed could only come from a monitor cycle after the halt. The finding ended and recovered
	# was sent by such cycles, so the count is final here.
	wait_for 'the webhook for the recovery of repair-demo' 60 hook_has /notify recovered '\"stack\":\"repair-demo\"'
	[ "$(docker exec "$prefix-hooks" cat /data/requests.jsonl | grep -F '"path":"/notify"' | grep -F '"X-Qhost-Event":"recovery-failed"' | grep -cF '\"stack\":\"repair-demo\"')" = 1 ] ||
		fail 'recovery-failed was not sent exactly once'
	out=$(qd notify remove --engine system rep --yes) || fail "notify remove rep failed: $out"
	as_admin 'cd ~/stacks && git pull -q --ff-only && git rm -r -q repair-demo &&
		git -c user.name="E2E Admin" -c user.email=admin.qhoste2e.test commit -q -m "Remove the repair-demo stack" && git push -q origin main'
	log 'scenario: resume released the repair; repair-demo is fixed and removed'
}

# scenario_observe_start deploys the stack observe-demo, whose image 1.1.0 turns unhealthy for good 100 seconds
# after it starts, and updates it to 1.1.0 with a marker in its data before and one after the update. The
# observation time of the update (60 minutes by default) is running; qhost restarts the container once after
# the failure began and, if it lasts 45 more seconds, rolls the update back (a failure that ended with the
# restart counts again once the container is unhealthy for 15 seconds, about 2 minutes after the restart).
# The delays run in real time;
# scenario_observe_end checks the outcome after the source scenarios, so they overlap with them. observe-demo is
# set up after the terminal interface scenario on purpose: its row and containers stay out of the screens there.
# Every update by qhost starts an observation time, also for the other stacks, and none of them needs
# update.observe: 0: no later step makes such a stack fail except through a run that rolls itself back (the failing
# middle step of scenario_update), a stop or a mark that exempts it from repair, or a failure that one restart ends
# (scenario_container_monitor, which runs before the first update anyway).
scenario_observe_start() {
	step 'the stack observe-demo is deployed and a channel for rolled-back is added'
	as_admin 'cd ~/stacks && git pull -q --ff-only && mkdir observe-demo'
	cat <<EOF | as_admin 'cat >"$HOME"/stacks/observe-demo/compose.yaml'
services:
  app:
    image: registry.$domain/demo/late:\${DEMO_APP_VERSION}
    restart: unless-stopped
    environment:
      DEMO_NAME: observe-demo
    volumes:
      - ./data:/data
EOF
	as_admin 'cd ~/stacks && cp demo-stack/.gitignore observe-demo/.gitignore && printf "DEMO_APP_VERSION=1.0.0\n" >observe-demo/.env &&
		printf "version: 1\nbackup:\n  paths:\n    - data\n" >.qatlas/qhost/observe-demo.yaml && git add -A &&
		git -c user.name="E2E Admin" -c user.email=admin.qhoste2e.test commit -q -m "Add the observe-demo stack" && git push -q origin main'
	restart_service
	wait_for 'the first run of observe-demo' 240 stack_settled observe-demo succeeded
	wait_for 'observe-demo healthy' 60 stack_healthy observe-demo
	own_channels
	out=$(qd_in "$hook_url
$hook_signing_value
" notify add --engine system obs --type webhook --events rolled-back,rollback-failed) || fail "notify add obs failed: $out"
	[ -z "$(stack_field observe-demo observe)" ] || fail "a stack that was not updated shows an observation: $(stack_field observe-demo observe)"

	step 'observe-demo is updated to 1.1.0 and shows its observation time; data is marked before and after the update'
	docker exec "$host" sh -c 'echo before >/opt/stacks/observe-demo/data/marker.txt' || fail 'cannot write the marker before the update'
	observe_from=$(as_admin 'cd ~/stacks && git pull -q --ff-only && git rev-parse HEAD')
	out=$(qd --output json stack update observe-demo --version 1.1.0) || fail "update of observe-demo failed: $out"
	observe_update=$(json_values "$out" commit | head -n 1)
	[ -n "$observe_update" ] || fail "update reported no commit: $out"
	observe_update_at=$(date +%s)
	printf '%s' "$out" | grep -q '"result": *"succeeded"' || fail "the update of observe-demo did not succeed: $out"
	[ "$(stack_images observe-demo)" = "registry.$domain/demo/late:1.1.0" ] || fail "observe-demo does not run 1.1.0: $(stack_images observe-demo)"
	docker exec "$host" sh -c 'echo after >/opt/stacks/observe-demo/data/after.txt' || fail 'cannot write the marker after the update'
	case $(stack_field observe-demo observe) in
	until\ *", update $observe_update") ;;
	*) fail "status does not show the observation of $observe_update: $(stack_field observe-demo observe)" ;;
	esac
	log "scenario: observe-demo updated by commit $observe_update; $(stack_field observe-demo observe)"
}

# scenario_observe_end waits until qhost rolled the update of observe-demo back and proves the outcome: the
# rollback as a run of its own with trigger observe, the backup of the update restored, the revert commit on the
# branch, rolled-back with cause observation at the webhook and the previous version running; then it removes
# the stack from the repository.
scenario_observe_end() {
	step 'the failing update of observe-demo is rolled back in its observation time'
	wait_for 'the webhook for the rolled-back update' 600 hook_has /notify rolled-back '\"stack\":\"observe-demo\"' '\"cause\":\"observation\"' "\\\"commit\\\":\\\"$observe_update\\\""
	log "scenario: observe-demo rolled back $(($(date +%s) - observe_update_at)) seconds after its update"
	wait_for 'the rollback run of observe-demo' 120 stack_settled observe-demo rolled-back
	runs=$(qd stack runs observe-demo) || fail "stack runs observe-demo failed: $runs"
	newest=$(printf '%s\n' "$runs" | sed -n 2p)
	printf '%s\n' "$newest" | grep -q ' observe ' || fail "the newest run of observe-demo is not the rollback of the observation: $runs"
	printf '%s\n' "$newest" | grep -q 'rolled-back' || fail "the rollback run of observe-demo is not rolled-back: $runs"
	run=$(newest_run observe-demo)
	[ -n "$run" ] || fail "no run of observe-demo in: $runs"
	run_log=$(qd stack log "$run") || fail "stack log $run failed: $run_log"
	printf '%s' "$run_log" | grep -q ' result rolled-back' || fail "the rollback run did not end rolled-back: $run_log"
	log "scenario: observe rollback steps: $(update_steps "$run_log")"
	case ,$(update_steps "$run_log"), in
	,rollback,stop,*restore,*revert,*up,check,) ;;
	*) fail "unexpected steps of the rollback run: $(update_steps "$run_log")" ;;
	esac
	as_admin 'cd ~/stacks && git pull -q --ff-only'
	# Other stacks of the section commit meanwhile, so the order is read from the commits of this stack only.
	revert=$(as_admin 'cd ~/stacks && git log -1 --format=%H -- observe-demo')
	[ "$(as_admin 'cd ~/stacks && git log -2 --format=%H -- observe-demo' | sed -n 2p)" = "$observe_update" ] ||
		fail "the revert commit does not follow the update commit $observe_update"
	[ "$(as_admin "cd ~/stacks && git log -1 --format='%an|%ae' $revert")" = 'qhost|qhost@localhost.invalid' ] || fail 'the revert commit is not by qhost'
	as_admin "cd ~/stacks && git log -1 --format=%s $revert" | grep -q '^Revert observe-demo to ' ||
		fail "unexpected subject of the revert commit: $(as_admin "cd ~/stacks && git log -1 --format=%s $revert")"
	[ "$(as_admin "cd ~/stacks && git rev-parse $revert:observe-demo")" = "$(as_admin "cd ~/stacks && git rev-parse $observe_from:observe-demo")" ] ||
		fail 'the revert commit does not restore the observe-demo folder from before the update'
	[ "$(as_admin "git ls-remote $repo refs/heads/main" | cut -f 1)" = "$revert" ] || fail 'the revert commit is not the head of the remote branch'
	[ "$(stack_field observe-demo deployed)" = "$revert" ] || fail "observe-demo is not recorded as deployed at the revert commit $revert"
	[ "$(stack_images observe-demo)" = "registry.$domain/demo/late:1.0.0" ] || fail "observe-demo does not run 1.0.0 again: $(stack_images observe-demo)"
	wait_for 'observe-demo healthy' 60 stack_healthy observe-demo

	step 'the data of the backup of the update is back and the data written since is gone'
	[ "$(docker exec "$host" cat /opt/stacks/observe-demo/data/marker.txt)" = before ] || fail 'the marker from before the update is not back'
	if docker exec "$host" test -e /opt/stacks/observe-demo/data/after.txt; then fail 'the marker written after the update survived the rollback'; fi
	if docker exec "$host" test -e /opt/stacks/observe-demo/data/late-failed; then fail 'the failure state of the update survived the rollback'; fi
	[ -z "$(stack_field observe-demo observe)" ] || fail "status still shows an observation after the rollback: $(stack_field observe-demo observe)"
	wait_for 'the finding of observe-demo to end' 120 no_finding observe-demo container-failed

	step 'the rolled-back version is locked: the status shows it and an automatic check starts no second run'
	[ "$(stack_field observe-demo failed_versions)" = DEMO_APP_VERSION=1.1.0 ] ||
		fail "status does not show the locked version: $(stack_field observe-demo failed_versions)"
	settings_set observe-demo 'version: 1
update:
  mode: automatic
  trigger: interval
  interval: 30
backup:
  paths:
    - data
'
	runs_before=$(stack_run_count observe-demo)
	# One check per 30 seconds finds 1.1.0 in the registry; the lock keeps it from planning that version again.
	sleep 35
	[ "$(stack_run_count observe-demo)" = "$runs_before" ] || fail "a check started a run for the locked version: $(qd stack runs observe-demo)"
	[ "$(stack_images observe-demo)" = "registry.$domain/demo/late:1.0.0" ] || fail "observe-demo left 1.0.0: $(stack_images observe-demo)"
	[ "$(stack_field observe-demo failed_versions)" = DEMO_APP_VERSION=1.1.0 ] || fail 'the lock is gone after the check'

	step 'observe-demo leaves the repository'
	out=$(qd notify remove --engine system obs --yes) || fail "notify remove obs failed: $out"
	as_admin 'cd ~/stacks && git pull -q --ff-only && git rm -r -q observe-demo .qatlas/qhost/observe-demo.yaml &&
		git -c user.name="E2E Admin" -c user.email=admin.qhoste2e.test commit -q -m "Remove the observe-demo stack" && git push -q origin main'
	log 'scenario: the update of observe-demo was rolled back by qhost; observe-demo is removed'
}

# ready_stack adds the stack $1 (demo/ready 1.0.0, published on port $2) with a backup, an HTTP check of
# http://127.0.0.1:$2/ready and the extra settings $3 (printf %b) to the stacks repository. The app answers /ready at
# once in 1.0.0, 75 seconds after its start in 1.2.0 and never in 1.3.0, while its Docker healthcheck stays green,
# so only the HTTP check tells the difference.
ready_stack() {
	as_admin "cd ~/stacks && git pull -q --ff-only && mkdir $1"
	cat <<EOF | as_admin "cat >\"\$HOME\"/stacks/$1/compose.yaml"
services:
  app:
    image: registry.$domain/demo/ready:\${DEMO_APP_VERSION}
    restart: unless-stopped
    environment:
      DEMO_NAME: $1
    ports:
      - 127.0.0.1:$2:8080
    volumes:
      - ./data:/data
EOF
	as_admin "cd ~/stacks && cp demo-stack/.gitignore $1/.gitignore && printf 'DEMO_APP_VERSION=1.0.0\n' >$1/.env &&
		printf 'version: 2\n%b' '$3check:\n  http:\n    url: http://127.0.0.1:$2/ready\n    ready_within: 5s\nbackup:\n  paths:\n    - data\n' >.qatlas/qhost/$1.yaml &&
		git add -A && git -c user.name='E2E Admin' -c user.email=admin.qhoste2e.test commit -q -m 'Add the $1 stack' && git push -q origin main"
}

# not_ready_gone succeeds when qhost status no longer shows the stack $1 as not ready.
not_ready_gone() {
	[ -z "$(stack_field "$1" not_ready)" ]
}

# ready_update updates the stack $1 to $2, which must end not-ready: exit code 4, the commit deployed, the new
# version running and status showing not_ready. It prints the update commit.
ready_update() {
	rc=0
	out=$(qd --output json stack update "$1" --version "$2" --yes) || rc=$?
	[ "$rc" = 4 ] || fail "the update of $1 exited $rc, not 4: $out"
	commit=$(json_values "$out" commit | head -n 1)
	[ -n "$commit" ] || fail "the update of $1 reported no commit: $out"
	printf '%s' "$out" | grep -q '"result": *"not-ready"' || fail "the update of $1 did not end not-ready: $out"
	[ "$(stack_images "$1")" = "registry.$domain/demo/ready:$2" ] || fail "$1 does not run $2: $(stack_images "$1")"
	[ -n "$(stack_field "$1" not_ready)" ] || fail "status does not show $1 as not ready: $(qd --output json status)"
	printf '%s\n' "$commit"
}

# scenario_ready_start deploys the stacks ready-demo (default observation time) and never-demo (observation time of
# one minute), adds a channel for ready, not-ready and rolled-back and updates both: ready-demo to 1.2.0, whose
# /ready turns green 75 seconds after its start, and never-demo to 1.3.0, whose /ready never does. Both updates end
# not-ready. scenario_ready_end waits for the outcomes, so the waits overlap with the scenarios in between.
scenario_ready_start() {
	step 'the stacks ready-demo and never-demo are deployed with an HTTP check and a channel for ready is added'
	ready_stack ready-demo 18181 ''
	ready_stack never-demo 18182 'update:\n  observe: 1\n'
	restart_service
	wait_for 'the first run of ready-demo' 240 stack_settled ready-demo succeeded
	wait_for 'the first run of never-demo' 240 stack_settled never-demo succeeded
	own_channels
	out=$(qd_in "$hook_url
$hook_signing_value
" notify add --engine system rdy --type webhook --events ready,not-ready,rolled-back) || fail "notify add rdy failed: $out"
	docker exec "$host" sh -c 'echo before >/opt/stacks/never-demo/data/marker.txt' || fail 'cannot write the marker before the update'

	step 'both stacks are updated and end not-ready, without a rollback'
	ready_runs=$(stack_run_count ready-demo)
	ready_update ready-demo 1.2.0 >/dev/null
	ready_update_at=$(date +%s)
	never_update=$(ready_update never-demo 1.3.0)
	[ "$(stack_run_count ready-demo)" = "$((ready_runs + 1))" ] || fail "the update of ready-demo made other runs: $(qd stack runs ready-demo)"
	log "scenario: ready-demo and never-demo are not ready after their updates; never-demo by commit $never_update"
}

# scenario_ready_end proves both outcomes of not-ready. ready-demo becomes ready by itself in a cycle of the monitor
# once its app answers /ready: the webhook hears ready, status shows no not_ready and no rollback ran. never-demo is
# rolled back at the end of its observation: a run with trigger observe, the revert commit, the old version and its
# data back, and rolled-back with the cause not-ready at the webhook. Then both leave the repository.
scenario_ready_end() {
	step 'ready-demo becomes ready without a rollback'
	wait_for 'the webhook for the not-ready update of ready-demo' 60 hook_seen /notify not-ready ready-demo
	wait_for 'the webhook for the ready ready-demo' 180 hook_seen /notify ready ready-demo
	log "scenario: ready-demo was reported ready $(($(date +%s) - ready_update_at)) seconds after its update"
	wait_for 'ready-demo to leave not ready in status' 60 not_ready_gone ready-demo
	if qd stack runs ready-demo | grep -q ' observe '; then fail "a rollback of the observation ran for ready-demo: $(qd stack runs ready-demo)"; fi
	if as_admin 'cd ~/stacks && git pull -q --ff-only && git log --format=%s' | grep -q '^Revert ready-demo'; then fail 'ready-demo was reverted'; fi
	[ "$(stack_images ready-demo)" = "registry.$domain/demo/ready:1.2.0" ] || fail "ready-demo does not run 1.2.0: $(stack_images ready-demo)"

	step 'never-demo is rolled back at the end of its observation with the cause not-ready'
	wait_for 'the webhook for the rolled-back never-demo' 240 hook_has /notify rolled-back '\"stack\":\"never-demo\"' '\"cause\":\"not-ready\"' "\\\"commit\\\":\\\"$never_update\\\""
	wait_for 'the rollback run of never-demo' 120 stack_settled never-demo rolled-back
	newest=$(qd stack runs never-demo | sed -n 2p)
	printf '%s\n' "$newest" | grep -q ' observe ' || fail "the newest run of never-demo is not the rollback of the observation: $(qd stack runs never-demo)"
	printf '%s\n' "$newest" | grep -q 'rolled-back' || fail "the rollback run of never-demo is not rolled-back: $(qd stack runs never-demo)"
	as_admin 'cd ~/stacks && git pull -q --ff-only'
	# Other stacks of the section commit meanwhile, so the order is read from the commits of this stack only.
	revert=$(as_admin 'cd ~/stacks && git log -1 --format=%H -- never-demo')
	[ "$(as_admin 'cd ~/stacks && git log -2 --format=%H -- never-demo' | sed -n 2p)" = "$never_update" ] ||
		fail "the revert commit does not follow the update commit $never_update"
	as_admin "cd ~/stacks && git log -1 --format=%s $revert" | grep -q '^Revert never-demo to ' ||
		fail "unexpected subject of the revert commit: $(as_admin "cd ~/stacks && git log -1 --format=%s $revert")"
	[ "$(stack_images never-demo)" = "registry.$domain/demo/ready:1.0.0" ] || fail "never-demo does not run 1.0.0 again: $(stack_images never-demo)"
	not_ready_gone never-demo || fail "status shows never-demo as not ready after its rollback: $(stack_field never-demo not_ready)"
	[ "$(docker exec "$host" cat /opt/stacks/never-demo/data/marker.txt)" = before ] || fail 'the marker from before the update is not back'

	step 'ready-demo and never-demo leave the repository'
	out=$(qd notify remove --engine system rdy --yes) || fail "notify remove rdy failed: $out"
	as_admin 'cd ~/stacks && git pull -q --ff-only && git rm -r -q ready-demo never-demo .qatlas/qhost/ready-demo.yaml .qatlas/qhost/never-demo.yaml &&
		git -c user.name="E2E Admin" -c user.email=admin.qhoste2e.test commit -q -m "Remove the ready-demo and never-demo stacks" && git push -q origin main'
	log 'scenario: ready-demo became ready, never-demo was rolled back for not being ready'
}

# scenario_cancel proves qhost stack cancel in the check step: cancel-demo gets a commit whose version 1.3.0 never
# answers /ready, within a wait of two minutes. While the run waits for it, the cancel answers at once, the run ends
# rolled-back with the reason cancelled and the old version runs again. It restarts the deploy service, so it runs after
# scenario_repair_end.
scenario_cancel() {
	step 'cancel-demo is deployed with an HTTP check'
	ready_stack cancel-demo 18183 ''
	restart_service
	wait_for 'the first run of cancel-demo' 240 stack_settled cancel-demo succeeded
	good=$(as_admin 'cd ~/stacks && git pull -q --ff-only && git rev-parse HEAD')
	prev=$(newest_run cancel-demo)

	step 'a run waiting for the HTTP check is cancelled and rolled back with the reason cancelled'
	as_admin 'cd ~/stacks && sed -i "s/^DEMO_APP_VERSION=.*/DEMO_APP_VERSION=1.3.0/" cancel-demo/.env &&
		sed -i "s/ready_within: 5s/ready_within: 120s/" .qatlas/qhost/cancel-demo.yaml &&
		git -c user.name="E2E Admin" -c user.email=admin.qhoste2e.test commit -q -am "Update cancel-demo to a version that is never ready" && git push -q origin main'
	bad=$(as_admin 'cd ~/stacks && git rev-parse HEAD')
	restart_service
	run=$(next_run cancel-demo "$prev") || fail 'no run of cancel-demo started for the update commit'
	wait_for "the check step of the run $run" 120 sh -c "docker exec $host qhost stack log $run | grep -q ' step check\$'"
	out=$(qd --output json stack cancel cancel-demo --yes) || fail "stack cancel failed: $out"
	[ "$(json_value "$out" run)" = "$run" ] && [ "$(json_value "$out" stack)" = cancel-demo ] || fail "stack cancel names another run or stack: $out"
	printf '%s' "$out" | grep -q '"cancelled": *true' || fail "stack cancel does not say cancelled: $out"
	wait_for "the run $run" 120 run_finished cancel-demo "$run"
	run_log=$(qd stack log "$run")
	printf '%s' "$run_log" | grep -q ' result rolled-back' || fail "the cancelled run did not end rolled-back: $run_log"
	printf '%s' "$run_log" | grep -q 'cancelled' || fail "the run log does not name the reason cancelled: $run_log"
	qd stack runs cancel-demo | grep -m 1 "$run" | grep -q 'cancelled' || fail "stack runs does not name the reason cancelled: $(qd stack runs cancel-demo)"
	revert=$(as_admin 'cd ~/stacks && git pull -q --ff-only && git rev-parse HEAD')
	[ "$revert" != "$bad" ] || fail 'no revert commit reached the remote branch'
	[ "$(stack_field cancel-demo deployed)" = "$revert" ] || fail "cancel-demo is not recorded as deployed at the revert commit $revert"
	[ "$(stack_images cancel-demo)" = "registry.$domain/demo/ready:1.0.0" ] || fail "cancel-demo does not run 1.0.0 again: $(stack_images cancel-demo)"
	[ "$(as_admin "cd ~/stacks && git rev-parse $revert:cancel-demo")" = "$(as_admin "cd ~/stacks && git rev-parse $good:cancel-demo")" ] ||
		fail 'the revert commit does not restore the cancel-demo folder'
	log "scenario: run $run was cancelled in its check and rolled back by $revert"

	step 'a stack without a run refuses the cancel'
	out=$(qd_fails stack cancel cancel-demo --yes) || fail "stack cancel of an idle stack succeeded: $out"
	printf '%s' "$out" | grep -q 'no run in progress' || fail "the refusal does not say that no run is in progress: $out"

	step 'cancel-demo leaves the repository'
	as_admin 'cd ~/stacks && git pull -q --ff-only && git rm -r -q cancel-demo .qatlas/qhost/cancel-demo.yaml &&
		git -c user.name="E2E Admin" -c user.email=admin.qhoste2e.test commit -q -m "Remove the cancel-demo stack" && git push -q origin main'
}
