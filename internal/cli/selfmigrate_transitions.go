package cli

// transitions are the steps of this release that bring the setup and the stored state of an earlier one to it, in
// the order they run. 'qhost update migrate' runs them after every update; the start step of the deploy service
// runs only deployServiceTransitions. stackGitTransition stays out of this list: migrate runs while the service of
// the earlier release still runs, which may write the .git it would secure. notifyHostTransition stays out of the
// start step: it relies on the restart of the host service that follows migrate. So do controlAccountTransition and
// controlProposeAccountTransition, which the deploy service has no use for. stationChannelsTransition needs both
// accounts and stays out too: a service cannot change the units it started from.
var transitions = []transition{deployRootTransition, orphanIDsTransition, notifyHostTransition, heavyTurnTransition, backupCheckTransition, backupRuntimeTransition, backupOwnHostTransition, backupCredentialsTransition, backupDescriptionTransition, backupPackageListTransition, controlAccountTransition, revertUnitTransition,
	controlProposeAccountTransition, stationChannelsTransition}
