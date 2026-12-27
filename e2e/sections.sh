#!/bin/sh
# Register of the e2e scenario. The scenario runs on the host of run.sh up, in sections; each section is a file in
# sections/ whose head says what it proves, which sections it needs and why, and which values it sets for others.
# A unit is a scenario function of a section. A run with section names runs the units of those sections and of all
# they need, transitively, in the order of scenario_register; without names it runs every unit, the full run.
# Sourced by run.sh, also before up; defines only functions and constants.

# The units in the order of the full run, each after its section.
scenario_register='
base           scenario_environment
base           scenario_package_source
base           scenario_rootless_engine
base           scenario_compose_integration
install        setup_service
install        scenario_host_service
install        scenario_host_changes
profiles       scenario_profiles
profiles       scenario_profile_source
profiles       scenario_profile_ssh
profiles       scenario_profile_firewall
profiles       scenario_profile_export
packages       scenario_package_updates
packages       scenario_package_auto_updates
firewalld      scenario_firewalld
firewalld      scenario_firewalld_ssh
firewalld      scenario_firewalld_profile
firewalld-containers scenario_firewalld_containers
host-tui       scenario_tui_system
host-tui       scenario_tui_changes
host-tui       scenario_tui_acl
host-tui       scenario_tui_end_processes
host-tui       scenario_tui_files
host-tui       scenario_tui_services
host-tui       scenario_tui_updates
host-tui       scenario_tui_auto_updates
host-tui       scenario_tui_file_edit
host-tui       scenario_tui_host_proposal
host-tui       scenario_free_command_proposal
host-tui       scenario_tui_reboot_needed
host-tui       scenario_tui_service_failed
host-tui       scenario_tui_logs
host-tui       scenario_tui_usage
host-tui       scenario_tui_network
host-tui       scenario_tui_addresses
host-tui       scenario_tui_software
host-tui       scenario_tui_netbird
host-tui       scenario_ssh_harden
host-tui       scenario_ssh_port
host-tui       scenario_security_assess
host-setup     scenario_host_setup
host-setup     scenario_host_setup_file
host-setup     scenario_host_setup_recipes
host-resources scenario_host_resources
software       scenario_software
argus          scenario_argus
control-software scenario_control_software
control-device scenario_control_device
epel           scenario_epel
tailscale      scenario_tailscale
docker         scenario_docker
docker-stack   scenario_software_stack
traefik-routes scenario_traefik_routes
traefik-routes scenario_proxy_switch
traefik-routes scenario_traefik_labels
traefik-labels scenario_label_routes
traefik-labels scenario_label_state
fail2ban       scenario_fail2ban
aide           scenario_aide
web-host       scenario_web_host
crowdsec       scenario_crowdsec
vpn            scenario_vpn_takeover
vpn            scenario_vpn_hub
instance       scenario_rootless_instance
instance       scenario_service_log
deploy         bind_source
deploy         deploy_baseline
deploy         scenario_service_sandbox
deploy         scenario_deploy
deploy         scenario_containers
deploy         scenario_container_logs
deploy         scenario_read_access
deploy         scenario_mcp
deploy         scenario_proposals
deploy         scenario_container_actions
deploy         scenario_stack_actions
proxy-network  scenario_proxy_join
proxy-network  scenario_proxy_update
proxy-network  scenario_proxy_by_hand
proxy-network  scenario_proxy_compose
proxy-network  scenario_proxy_leave
stack-remove   scenario_stack_remove
stack-move     scenario_stack_move
stack-handover scenario_stack_handover
stack-moves    scenario_stack_moves
rootless-move  scenario_rootless_move
rootless-handover scenario_rootless_handover
heal           scenario_repair_start
heal           scenario_repair_attempt
heal           scenario_container_monitor
heal           scenario_repair_second
access         scenario_deploy_audit
access         scenario_firewall_ports
access         scenario_firewall_open
access         scenario_firewall_revert
access         scenario_firewall_takeover
access         scenario_firewall_containers
access         scenario_grants
access         scenario_grant_proposal
tui-sudo       scenario_tui_sudo
tui-sudo       scenario_tui_deploy_sudo
tui-sudo       scenario_datadir_nested
tui-sudo       scenario_tui_secrets
tui-sudo       scenario_tui_stack_files
tui-sudo       scenario_tui_stack_changes
tui-sudo       scenario_tui_commit_stacks
tui-sudo       scenario_tui_stack_network
tui-sudo       scenario_tui_folder_sudo
backups        scenario_backup_target_tui
backups        scenario_backup_target_sftp
backups        scenario_backup_adopt
backups        scenario_backup_regular
backups        scenario_backup_dumps
backups        scenario_backup_borg
backups        scenario_backup_stopped
backup-archive scenario_backup_archive
backup-archive scenario_backup_fresh
restore-host   scenario_restore_host
restore-state  scenario_restore_state
restore-access scenario_restore_access
restore-guided scenario_restore_guided
update         scenario_backup
update         scenario_backup_space
update         scenario_updates
update         scenario_rollback
update         scenario_diagnose
update         scenario_update
window         scenario_window
window         scenario_window_instances
window         scenario_tui
host-key       scenario_host_key
heal           scenario_observe_start
heal           scenario_ready_start
sources        scenario_sources
sources        scenario_root_source
sources        scenario_source_inspect
rootless       scenario_source_inspect_engines
rootless       scenario_source_rootless
rootless       scenario_source_engine
rootless       scenario_tui_engine
rootless       scenario_tui_containers_engine
rootless       scenario_backup_rootless
rootless       scenario_proposal_engine
rootless       scenario_tui_engine_choice
sources        scenario_key_set
heal           scenario_observe_end
heal           scenario_ready_end
heal           scenario_repair_end
heal           scenario_cancel
heal           demo_leftovers_clean
heal           scenario_outside_stop
source-local   scenario_source_local
source-local   scenario_private_registry
source-local   scenario_source_files
source-local   scenario_source_git_root_only
source-git     scenario_source_remote
source-git     scenario_source_move
source-git     scenario_source_move_several
source-git     scenario_source_follow
source-git     scenario_source_merge
source-git     scenario_tui_move
source-git     scenario_tui_remote
source-git     scenario_source_resolve
source-git     scenario_source_limits
tui-proposals  scenario_adopt
tui-proposals  scenario_tui_proposals
tui-proposals  scenario_tui_proposal_kinds
first-setup    scenario_tui_setup
first-setup    scenario_tui_rules
first-setup    scenario_tui_backup
first-setup    scenario_tui_check
selfupdate     scenario_selfupdate
control        scenario_control_pairing
uninstall      scenario_uninstall
old-release    scenario_old_vault
old-release    scenario_old_update
old-release    scenario_old_reboot
recipe-corrections scenario_recipe_corrections
'

# Each section, followed by the sections it needs, in the order of their first unit.
scenario_needs='
base
install
packages       install
profiles       install
firewalld      install
firewalld-containers install
host-tui       install
host-setup     install
host-resources install
software       install
argus          install
control-software install
control-device install
epel           install
tailscale      install
docker         install
docker-stack   install
traefik-routes install
traefik-labels install
fail2ban       install
aide           install
web-host       install
crowdsec       install
vpn            install
instance       install
deploy         base instance
proxy-network  deploy
stack-remove   deploy
stack-move     install
stack-handover install
stack-moves    install
rootless-move  install
rootless-handover install
access         deploy
tui-sudo       deploy
backups        install
backup-archive backups
restore-host   backups
restore-state  backups
restore-access backups
restore-guided backups
heal           deploy
update         deploy
window         update
host-key       deploy
sources        deploy
rootless       deploy
source-local   sources
source-git     source-local
tui-proposals  deploy
first-setup    window sources
selfupdate     deploy
control        selfupdate
uninstall      selfupdate rootless backups
old-release
recipe-corrections
'

# The sections that also run on the simulated Rocky Linux hosts (E2E_HOST=rocky9 or rocky10 in run.sh). The final check
# runs these on both Rocky releases; a section joins this list when it runs there.
scenario_rhel='
base
install
profiles
packages
firewalld
firewalld-containers
host-setup
software
argus
control-software
control-device
epel
tailscale
docker
traefik-routes
fail2ban
aide
web-host
crowdsec
backups
backup-archive
restore-host
restore-state
restore-access
restore-guided
host-tui
vpn
host-resources
docker-stack
instance
deploy
proxy-network
stack-remove
heal
host-key
rootless
tui-proposals
sources
source-local
source-git
update
window
tui-sudo
first-setup
selfupdate
control
access
uninstall
recipe-corrections
'

# scenario_sections prints the names of all sections.
scenario_sections() {
	printf '%s\n' "$scenario_needs" | awk 'NF { print $1 }'
}

# scenario_add adds the section $1 and the sections it needs to $sc_selected.
scenario_add() {
	case " $sc_selected " in *" $1 "*) return 0 ;; esac
	sc_line=$(printf '%s\n' "$scenario_needs" | awk -v s="$1" '$1 == s')
	[ -n "$sc_line" ] || fail "unknown section $1; valid sections: $(scenario_sections | paste -sd ' ' -)"
	sc_selected="$sc_selected $1"
	set -- $sc_line
	shift
	for sc_need in "$@"; do scenario_add "$sc_need"; done
}

# scenario_select sets $sc_selected to the sections $@ and all they need; without names to every section of the host,
# which on a Rocky host are those of scenario_rhel, and all it selects must run there.
scenario_select() {
	sc_selected=
	if [ $# -eq 0 ]; then
		if [ "$host_os" = debian ]; then set -- $(scenario_sections); else set -- $scenario_rhel; fi
	fi
	for sc_name in "$@"; do scenario_add "$sc_name"; done
	[ "$host_os" != debian ] || return 0
	for sc_name in $sc_selected; do
		case " $(echo $scenario_rhel) " in
		*" $sc_name "*) ;;
		*) fail "the section $sc_name does not run on the host $host_os; sections there: $(echo $scenario_rhel)" ;;
		esac
	done
}

# scenario_units prints the units of the sections in $sc_selected in the order of the full run.
scenario_units() {
	printf '%s\n' "$scenario_register" | awk -v sel=" $sc_selected " 'NF && index(sel, " " $1 " ") { print $2 }'
}

# run_scenario runs the units of the sections $@ and of all they need, or every unit without names. The register is
# checked before the first step: every section of a unit is known and every unit is a function of the sections.
run_scenario() {
	for sc_section in $(printf '%s\n' "$scenario_register" | awk 'NF { print $1 }'); do
		scenario_sections | grep -qx -- "$sc_section" || fail "the register names the unknown section $sc_section"
	done
	scenario_select "$@"
	sc_units=$(scenario_units)
	for sc_unit in $sc_units; do
		case $(LC_ALL=C type "$sc_unit" 2>/dev/null) in
		*function*) ;;
		*) fail "the unit $sc_unit of the register is no function" ;;
		esac
	done
	if [ $# -gt 0 ]; then
		log "scenario: sections $(scenario_sections | awk -v s=" $sc_selected " 'index(s, " " $0 " ")' | paste -sd ' ' -)"
	fi
	for sc_unit in $sc_units; do "$sc_unit"; done
	log 'scenario: passed'
}
