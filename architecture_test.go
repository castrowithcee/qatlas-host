package main

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/archtest"
)

func TestArchitecture(t *testing.T) {
	archtest.Check(t, os.DirFS("."), append(slices.Concat(hostRules(), helperRules(), restoreRules(), commandRules(), interfaceRules(), stationRules()), []archtest.Rule{
		{
			Name:  "service-stays-below-the-command-surface",
			Files: archtest.Files{Under: []string{"internal/service"}, Tests: archtest.WithTests},
			Check: archtest.ForbidImports("internal/cli"),
			Hint:  "the command surface calls the service, never the other way round",
		},
		{
			Name:  "service-does-not-call-its-own-client",
			Files: archtest.Files{Under: []string{"internal/service"}, Tests: archtest.SkipTests},
			Check: archtest.ForbidImports("internal/client"),
			Hint:  "the service answers over the channel; the client is how others call it",
		},
		{
			Name:  "control-holds-the-protocol-only",
			Files: archtest.Files{Under: []string{"internal/control"}, Tests: archtest.WithTests},
			Check: archtest.ForbidImports("internal/service", "internal/client", "internal/cli"),
			Hint:  "the protocol sits below the service and the client and knows neither",
		},
		{
			Name:  "client-talks-protocol-only",
			Files: archtest.Files{Under: []string{"internal/client"}, Tests: archtest.WithTests},
			Check: archtest.ForbidImports("internal/service", "internal/cli"),
			Hint:  "the client reaches the service over the channel, never by import",
		},
		{
			Name:  "tui-reaches-the-service-over-the-channel-only",
			Files: archtest.Files{Under: []string{"internal/tui"}, Tests: archtest.SkipTests},
			Check: archtest.ForbidImports("internal/service", "internal/cli", "internal/engine", "internal/stacks",
				"internal/stackcheck", "internal/gitrepo", "internal/compose", "internal/backup", "internal/credentials",
				"internal/registry", "internal/changelog", "internal/envfile"),
			Hint: "the terminal interface reads the stacks, Docker and the service state through the service channel, never directly",
		},
		{
			Name:  "cli-and-tui-read-containers-over-the-channel-only",
			Files: archtest.Files{Under: []string{"internal/cli", "internal/tui"}, Tests: archtest.SkipTests},
			Check: archtest.ForbidImportPaths(archtest.Exact("github.com/castrowithcee/qatlas-kit/docker")),
			Hint:  "only the service talks to the container engine; the command surface and the terminal interface ask the service",
		},
		{
			Name:  "diagnose-reaches-the-service-through-a-call-only",
			Files: archtest.Files{Under: []string{"internal/diagnose"}, Tests: archtest.SkipTests},
			Check: archtest.ForbidImports("internal/service", "internal/client", "internal/cli", "internal/tui", "internal/engine", "internal/stacks"),
			Hint:  "the package is built from channel answers handed in by the caller, so the command line and the terminal interface share it",
		},
		{
			Name:  "helptopics-import-nothing-of-the-module",
			Files: archtest.Files{Under: []string{"internal/helptopics"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports(),
			Hint:  "help topics are plain text shared by every surface",
		},
		{
			Name:  "credentials-import-nothing-of-the-module",
			Files: archtest.Files{Under: []string{"internal/credentials"}, Tests: archtest.WithTests},
			Check: archtest.ForbidImports("internal/service", "internal/client", "internal/cli", "internal/control"),
			Hint:  "the store sits below the service and the command surface and knows neither",
		},
		{
			Name:  "stacks-read-the-working-copy-only",
			Files: archtest.Files{Under: []string{"internal/stacks"}, Tests: archtest.WithTests},
			Check: archtest.ForbidImports("internal/service", "internal/client", "internal/cli", "internal/control"),
			Hint:  "reading stacks is pure and sits below the service and the command surface",
		},
		{
			Name:  "stackcheck-sees-stacks-and-an-interface-only",
			Files: archtest.Files{Under: []string{"internal/stackcheck"}, Tests: archtest.WithTests},
			Check: archtest.ForbidImports("internal/service", "internal/client", "internal/cli", "internal/control", "internal/gitrepo"),
			Hint:  "the check sits below the service and the command surface and reaches git only through its own interface",
		},
		{
			Name:  "hostkey-knows-no-service-layer",
			Files: archtest.Files{Under: []string{"internal/hostkey"}, Tests: archtest.WithTests},
			Check: archtest.ForbidImports("internal/service", "internal/client", "internal/cli", "internal/control"),
			Hint:  "host key handling sits below the service and the command surface and knows neither",
		},
		{
			Name:  "gitrepo-runs-git-only",
			Files: archtest.Files{Under: []string{"internal/gitrepo"}, Tests: archtest.WithTests},
			Check: archtest.ForbidImports("internal/service", "internal/client", "internal/cli", "internal/control"),
			Hint:  "the git layer sits below the service and the command surface and knows neither",
		},
		{
			Name:  "compose-sees-stacks-and-the-engine-log-only",
			Files: archtest.Files{Under: []string{"internal/compose"}, Tests: archtest.WithTests},
			Check: archtest.ForbidImports("internal/service", "internal/client", "internal/cli", "internal/control", "internal/gitrepo"),
			Hint:  "the compose layer sits below the service and the command surface and knows neither",
		},
		{
			Name:  "backup-sees-compose-and-stacks-only",
			Files: archtest.Files{Under: []string{"internal/backup"}, Tests: archtest.WithTests},
			Check: archtest.ForbidImports("internal/service", "internal/client", "internal/cli", "internal/control", "internal/gitrepo", "internal/engine"),
			Hint:  "the backup layer sits below the service and the command surface and gets the deployed commit as a value",
		},
		{
			Name:  "engine-knows-no-service-layer",
			Files: archtest.Files{Under: []string{"internal/engine"}, Tests: archtest.WithTests},
			Check: archtest.ForbidImports("internal/service", "internal/client", "internal/cli", "internal/control"),
			Hint:  "the engine sits below the service and the command surface and knows neither",
		},
		{
			Name:  "host-proposal-check-sees-the-actions-only",
			Files: archtest.Files{Under: []string{"internal/host/hostproposal"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports("internal/host/hostchange", "internal/host/hostadmin", "internal/host/hostservices", "internal/host/pkgmgr", "internal/software/recipes"),
			Hint:  "the check of host proposals builds plans of the actions and imports no other package of the module, so the host service can use it without the runner; only its tests build the recipes of the recipe actions",
		},
		{
			Name:  "formatnum-imports-nothing-of-the-module",
			Files: archtest.Files{Under: []string{"internal/formatnum"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports("internal/formatnum", "internal/formatnum/formatnumtest"),
			Hint:  "the refusal of an unknown format number sits below every store and knows none of them",
		},
		{
			Name:  "proposals-know-the-protocol-only",
			Files: archtest.Files{Under: []string{"internal/proposals"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports("internal/control", "internal/formatnum", "internal/formatnum/formatnumtest"),
			Hint:  "the proposal store is shared by both services and knows neither, nor any kind of proposal",
		},
		{
			Name:  "logview-knows-the-protocol-only",
			Files: archtest.Files{Under: []string{"internal/logview"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports("internal/control"),
			Hint:  "the log views are shared by both services and know neither",
		},
		{
			Name:  "deploylog-knows-the-protocol-only",
			Files: archtest.Files{Under: []string{"internal/deploylog"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports("internal/control", "internal/formatnum"),
			Hint:  "the action log of a deploy service knows the wire protocol and nothing of the services that write it",
		},
		{
			Name:  "grants-know-the-protocol-only",
			Files: archtest.Files{Under: []string{"internal/grants"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports("internal/control", "internal/formatnum", "internal/formatnum/formatnumtest"),
			Hint:  "the grant store sits below the service and decides validity from values handed in, so it knows neither the service nor the user database",
		},
		{
			Name:  "admins-know-the-protocol-only",
			Files: archtest.Files{Under: []string{"internal/admins"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports("internal/control"),
			Hint:  "the administrator check is shared by both services and knows neither",
		},
		{
			Name:  "host-service-does-not-touch-the-container-engine",
			Files: archtest.Files{Under: []string{"internal/hostservice"}, Tests: archtest.WithTests},
			Check: archtest.ForbidImportPaths(archtest.Exact("github.com/castrowithcee/qatlas-kit/docker")),
			Hint:  "containers belong to the deploy service; the host service runs without access to the container engine",
		},
		{
			Name:  "hostadmin-imports-no-other-package-of-the-module",
			Files: archtest.Files{Under: []string{"internal/host/hostadmin"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports(),
			Hint:  "the read model of the host sits below the changes and imports nothing of the module",
		},
		{
			Name:  "hostservices-imports-only-the-names-of-the-own-units",
			Files: archtest.Files{Under: []string{"internal/host/hostservices"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports("internal/host/ownunits"),
			Hint:  "the read model of the services sits below the changes and knows only which units are qhost's own",
		},
		{
			Name:  "root-helper-sees-hostadmin-only",
			Files: archtest.Files{Under: []string{"internal/host/roothelper"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports("internal/host/hostadmin", "internal/host/hostchange", "internal/host/loginsession", "internal/host/persistence", "internal/host/rootresult"),
			Hint: "the root helper runs as root and reaches the host only through the read models and, for its task revert, the undo " +
				"of a journaled change, so its reach stays the fixed task list",
		},
		{
			Name:  "hostchange-sees-hostadmin-only",
			Files: archtest.Files{Under: []string{"internal/host/hostchange"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports("internal/host/breakin", "internal/host/ownermap", "internal/host/toolrelease/...", "internal/host/oldaccounts", "internal/idmap", "internal/host/hostadmin", "internal/host/hostservices", "internal/host/ownunits", "internal/host/pkgmgr", "internal/host/hostfirewall", "internal/host/hostsecurity", "internal/host/loginsession", "internal/host/profile", "internal/host/backuptarget", "internal/host/backuprun", "internal/host/vpnhub", "internal/host/netshow", "internal/backupforeign", "internal/software/recipe", "internal/software/recipes", "internal/software/routes", "internal/keyescrow", "internal/stationperms", "internal/areas", "internal/formatnum", "internal/formatnum/formatnumtest", "internal/testwait"),
			Hint:  "the host changes read the host through hostadmin, hostservices, pkgmgr, hostfirewall, hostsecurity, loginsession, profile and backupforeign, turn the recipes of internal/software, the backup targets, the regular backup, the VPN hub and the network display into actions, encrypt backup keys for a control station, write what a control station may run without an approval, move the owners of a rootless engine into the range of another with their ID mappings, compare the accounts of an old server with those here, install the signed release of a tool with the rights of its user, switch a purpose area on through internal/areas, switch the reaction to a suspicion of a break-in and import no other package of the module",
		},
		{
			Name:  "host-service-reads-the-tool-table-in-tests-only",
			Files: archtest.Files{Under: []string{"internal/hostservice"}, Tests: archtest.SkipTests},
			Check: archtest.ForbidImports("internal/tools"),
			Hint:  "only the test that holds the table to the registry may import it",
		},
		{
			Name:  "tools-import-nothing-of-the-module",
			Files: archtest.Files{Under: []string{"internal/tools"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports(),
			Hint:  "the tool table is plain data below the services and the command surface and knows none of them",
		},
		{
			Name:  "tool-table-is-read-by-the-command-surface-and-the-service-tests-only",
			Files: archtest.Files{Under: []string{"internal"}, Except: []string{"internal/tools", "internal/cli", "internal/service/tools_test.go", "internal/hostservice/tools_test.go"}, Tests: archtest.WithTests},
			Check: archtest.ForbidImports("internal/tools"),
			Hint:  "the table describes what the services serve; a service never reads it, and only the tests that hold it to the registries do",
		},
	}...), nil)
}

// TestControlStationBuildsWithoutHostAdministration builds the packages of the control station for macOS and keeps
// the packages that change a host out of them, so a station can run on a PC.
func TestControlStationBuildsWithoutHostAdministration(t *testing.T) {
	pkgs := []string{"./internal/control", "./internal/client", "./internal/stationquery", "./internal/pairclient", "./internal/pairings",
		"./internal/pairtoken", "./internal/hostwatch", "./internal/station", "./internal/stationdial", "./internal/stationorder", "./internal/ownstation", "./internal/devicetext"}
	// The commands of the station also reach the software recipes, to refuse a recipe for another host that needs a person, and
	// the format of a profile, to refuse one with a password before it leaves the computer.
	commands := []string{"./internal/controlcli", "./internal/clitext", "./internal/tuiparts", "./internal/controlview", "./internal/stationtui", "./tuidocs/own"}
	run := func(args ...string) string {
		cmd := exec.Command("go", args...)
		cmd.Env = append(os.Environ(), "GOOS=darwin", "CGO_ENABLED=0")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("go %s: %v\n%s", args[0], err, out)
		}
		return string(out)
	}
	run(append([]string{"build"}, append(pkgs, commands...)...)...)
	const module = "github.com/castrowithcee/qatlas-host/"
	// What is left of internal/host is data and measures the protocol carries.
	allowed := map[string]bool{"internal/host/auditlog": true, "internal/host/resourcealert": true, "internal/host/rootresult": true, "internal/host/usage": true}
	recipeParts := map[string]bool{"internal/host/pkgmgr": true, "internal/software/recipe": true, "internal/software/recipes": true, "internal/software/routes": true, "internal/host/profile": true}
	for group, list := range [][]string{pkgs, commands} {
		for _, dep := range strings.Fields(run(append([]string{"list", "-deps"}, list...)...)) {
			p, ok := strings.CutPrefix(dep, module)
			if ok && (strings.HasPrefix(p, "internal/host/") || strings.HasPrefix(p, "internal/software/")) && !allowed[p] && !(group == 1 && recipeParts[p]) {
				t.Errorf("a package of the control station depends on %s", p)
			}
		}
	}
}

// commandRules keep the commands of a control station, which also run on macOS, free of what administers a host.
func commandRules() []archtest.Rule {
	return []archtest.Rule{
		{
			Name:  "control-commands-build-for-every-system",
			Files: archtest.Files{Under: []string{"internal/controlcli", "internal/clitext"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports("internal/areas", "internal/client", "internal/clitext", "internal/clitext/asktest", "internal/control", "internal/devicetext", "internal/host/profile", "internal/ownstation", "internal/pairclient/pairclienttest",
				"internal/pairtoken", "internal/software/recipes", "internal/station", "internal/userinstall"),
			Hint: "the commands of a control station also run in the program for macOS, so they reach the host service only through the backend they are given and know no package of the host administration or of the command surface of a host",
		},
		{
			Name:  "user-installation-builds-for-every-system",
			Files: archtest.Files{Under: []string{"internal/userinstall"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports("internal/clitext", "internal/clitext/asktest", "internal/ownstation", "internal/release"),
			Hint:  "the update and the removal of a user installation also run in the program for macOS, so they know no package of the host administration",
		},
	}
}

// interfaceRules keep the interface of a control station, which also runs on macOS, free of what administers a host.
func interfaceRules() []archtest.Rule {
	return []archtest.Rule{
		{
			Name:  "station-interface-builds-for-every-system",
			Files: archtest.Files{Under: []string{"internal/tuiparts", "internal/controlview", "internal/stationtui"}},
			Check: archtest.AllowImports("internal/client", "internal/control", "internal/controlcli", "internal/controlview", "internal/devicetext", "internal/displayname", "internal/host/profile", "internal/host/usage", "internal/movepreview",
				"internal/ownstation", "internal/pairings", "internal/pairtoken", "internal/software/recipes", "internal/tuiparts", "tuidocs/own"),
			Hint: "the page Control and the interface of an own control station also run in the program for macOS, so they reach a station only through the reader they are given and know neither internal/tui nor a package of the host administration",
		},
	}
}

// stationRules keep one place that connects a control station to a host, and what it leads apart from the service.
func stationRules() []archtest.Rule {
	return []archtest.Rule{
		{
			Name:  "stationorder-imports-nothing-of-the-module",
			Files: archtest.Files{Under: []string{"internal/stationorder"}},
			Check: archtest.AllowImports(),
			Hint:  "the station signs an order and the host checks it with the same package, which knows neither side and needs no root",
		},
		{
			Name:  "stationperms-knows-its-file-only",
			Files: archtest.Files{Under: []string{"internal/stationperms"}},
			Check: archtest.AllowImports("internal/formatnum", "internal/nofollow"),
			Hint:  "the permissions of the control stations sit below the actions of the host; only the tests hold the actions of a group to the registry",
		},
		{
			Name:  "stationgate-trusts-files-of-root-only",
			Files: archtest.Files{Under: []string{"internal/stationgate"}},
			Check: archtest.AllowImports("internal/control", "internal/sshdinfo", "internal/stationkeys", "internal/stationorder", "internal/stationperms"),
			Hint:  "whether an order runs without an approval is decided from what only root writes, never from an answer of a service",
		},
		{
			Name:  "stationrecords-knows-the-order-and-its-folder-only",
			Files: archtest.Files{Under: []string{"internal/stationrecords"}},
			Check: archtest.AllowImports("internal/control", "internal/formatnum", "internal/nofollow", "internal/stationorder", "internal/stationperms"),
			Hint:  "the records of used orders are shared by the station runner and the deploy services and know neither",
		},
		{
			Name:  "stationrun-runs-only-the-journaled-actions-of-a-checked-order",
			Files: archtest.Files{Under: []string{"internal/stationrun"}, Tests: archtest.SkipTests},
			Check: archtest.AllowImports("internal/control", "internal/formatnum", "internal/host/hostchange", "internal/host/hostservices", "internal/host/ownunits", "internal/host/pkgmgr", "internal/host/profile", "internal/host/profilehost", "internal/host/profileoffer", "internal/stationrun",
				"internal/nofollow", "internal/software/recipes", "internal/stationgate", "internal/stationorder", "internal/stationperms", "internal/stationrecords"),
			Hint: "the station runner is root for an order it did not write: it knows the check of the order, the registered actions with their journal, the readers of the services and packages, the recipes and the comparison of a profile with the host, and no service or network",
		},
		{
			Name:  "handover-knows-the-proposals-and-the-archive-only",
			Files: archtest.Files{Under: []string{"internal/handover"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports("internal/control", "internal/formatnum", "internal/formatnum/formatnumtest", "internal/nofollow", "internal/proposals"),
			Hint:  "the handovers sit below the service, which hands them the stacks and the store of the proposals, so root uses their files without the service",
		},
		{
			Name:  "stationdial-knows-the-ways-to-a-host-only",
			Files: archtest.Files{Under: []string{"internal/stationdial"}},
			Check: archtest.AllowImports("internal/control", "internal/pairings"),
			Hint:  "the login of a control station on a host knows the names of the ways and the form of the way over qrelay, neither the questions nor who asks",
		},
		{
			Name:  "stations-start-a-program-in-stationdial-only",
			Files: archtest.Files{Under: []string{"internal/stationquery", "internal/pairclient", "internal/hostwatch", "internal/station", "internal/ownstation", "internal/pairings", "internal/controlcli", "internal/controlview", "internal/stationtui"}, Except: []string{"internal/pairclient/pairclienttest"}},
			Check: archtest.ForbidImportPaths(archtest.Exact("os/exec")),
			Hint:  "qrelay is the one program a control station starts, and stationdial passes it checked names as single arguments",
		},
		{
			Name:  "stations-reach-a-host-through-stationdial-only",
			Files: archtest.Files{Under: []string{"internal/stationquery", "internal/pairclient", "internal/hostwatch", "internal/station", "internal/ownstation", "internal/controlcli", "internal/controlview", "internal/stationtui"}, Except: []string{"internal/pairclient/pairclienttest"}},
			Check: archtest.ForbidSelectors("golang.org/x/crypto/ssh", "Dial", "NewClientConn", "InsecureIgnoreHostKey"),
			Hint:  "stationdial checks the host key on every way to a host and decides about the next way, so no other package of a control station opens a connection",
		},
	}
}

// restoreRules keep the steps that restore a host apart from who leads them.
func restoreRules() []archtest.Rule {
	return []archtest.Rule{
		{
			Name:  "guided-restore-knows-neither-a-service-nor-a-surface",
			Files: archtest.Files{Under: []string{"internal/hostrestore"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports("internal/backupcompare", "internal/formatnum", "internal/formatnum/formatnumtest", "internal/host/...", "internal/hostdescription", "internal/hostrestore",
				"internal/nofollow", "internal/security/firewall", "internal/software/recipe", "internal/software/recipes"),
			Hint: "the steps that restore a host and their progress serve the command line and the terminal interface alike and know neither; they read the changes through the journal and run none",
		},
	}
}

// helperRules are the rules for what the root helper runs in a package of its own.
func helperRules() []archtest.Rule {
	return []archtest.Rule{
		{
			Name:  "persistence-reads-the-package-files-only",
			Files: archtest.Files{Under: []string{"internal/host/persistence"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports("internal/host/pkgmgr", "internal/nofollow"),
			Hint:  "the scan runs as root in the root helper; what qhost wrote and when it changed the host comes in as functions",
		},
		{
			Name:  "breakin-knows-its-setting-only",
			Files: archtest.Files{Under: []string{"internal/host/breakin"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports("internal/formatnum", "internal/stationperms"),
			Hint:  "the rule of a suspicion and the setting of the reaction are shared by the host service and by what runs as root",
		},
		{
			Name:  "breakinrun-trusts-no-store-of-the-host-service",
			Files: archtest.Files{Under: []string{"internal/host/breakinrun"}, Tests: archtest.SkipTests},
			Check: archtest.AllowImports("internal/formatnum", "internal/host/breakin", "internal/host/hostchange", "internal/host/roothelper", "internal/nofollow", "internal/stationperms"),
			Hint:  "the reaction runs as root for an order it did not write: it proves the suspicion from the logs and tools of the host and never opens the database of the host service",
		},
	}
}

// hostRules keep the host part and the host service, with what it may read, apart from the deploy part.
func hostRules() []archtest.Rule {
	return []archtest.Rule{
		{
			Name:  "keyescrow-imports-nothing-of-the-module",
			Files: archtest.Files{Under: []string{"internal/keyescrow"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports(),
			Hint:  "the encryption of backup keys serves a led host and a control station alike and knows neither",
		},
		{
			Name:  "control-station-knows-neither-a-service-nor-a-surface",
			Files: archtest.Files{Under: []string{"internal/station", "internal/ownstation", "internal/hostwatch", "internal/pairings"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports("internal/control", "internal/devicetext", "internal/formatnum", "internal/hostwatch", "internal/keyescrow", "internal/movepreview", "internal/pairclient", "internal/pairclient/pairclienttest",
				"internal/pairings", "internal/pairtoken", "internal/station", "internal/stationorder", "internal/stationquery", "internal/testwait"),
			Hint: "the host service and the own control station of a person share what a control station does, so it knows neither the host service, the purpose areas of a host nor the command surface",
		},
		{
			Name:  "host-part-imports-only-its-own-packages",
			Files: archtest.Files{Under: []string{"internal/host"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports("internal/host/...", "internal/software/recipe", "internal/software/recipes", "internal/software/routes", "internal/backupforeign", "internal/keyescrow", "internal/stationperms", "internal/areas", "internal/idmap", "internal/nofollow", "internal/formatnum", "internal/formatnum/formatnumtest", "internal/testwait"),
			Hint:  "the host administration sits below the service and the command surface and knows no package of the deploy part; the software recipes are the one package family it reads, to turn them into actions, and the read model of the backups that exist without qhost the one other, to take one over; the encryption of backup keys for a control station and the ID mapping of a user namespace know no package at all, as does the walk through folders without following a link, the permissions of the control stations are a file only root writes, and the choice of the purpose areas is one the host changes write and the profiles read",
		},
		{
			Name:  "software-recipes-sit-below-the-host-changes",
			Files: archtest.Files{Under: []string{"internal/software"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports("internal/software/...", "internal/host/pkgmgr", "internal/formatnum", "internal/formatnum/formatnumtest", "internal/version"),
			Hint:  "recipes are plain data that the host changes turn into actions: they know the package name check, the format number refusal and the order of image versions and no host change, service or command surface",
		},
		{
			Name:  "host-part-does-not-touch-the-container-engine",
			Files: archtest.Files{Under: []string{"internal/host"}, Tests: archtest.WithTests},
			Check: archtest.ForbidImportPaths(archtest.Exact("github.com/castrowithcee/qatlas-kit/docker")),
			Hint:  "containers belong to the deploy part; the host administration never talks to the container engine",
		},
		{
			Name:  "host-service-imports-only-the-protocol-the-admin-check-the-action-log-and-the-proposals",
			Files: archtest.Files{Under: []string{"internal/hostservice"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports("internal/control", "internal/client", "internal/channeltest", "internal/admins", "internal/host/auditlog",
				"internal/logview", "internal/proposals", "internal/host/hostproposal", "internal/host/usage", "internal/host/usagehistory", "internal/host/resourcealert", "internal/tools", "internal/notifier", "internal/credentials",
				"internal/eventdrop", "internal/nofollow", "internal/formatnum", "internal/hostvault", "internal/host/roothelper", "internal/host/hostservices", "internal/host/backuprun", "internal/host/backuptarget", "internal/host/hostadmin", "internal/host/loginsession", "internal/host/persistence", "internal/host/securitystore", "internal/security/firewall", "internal/stationkeys", "internal/testwait",
				"internal/security/assess", "internal/host/pkgmgr", "internal/host/profile", "internal/host/profilehost", "internal/schedule", "internal/window", "internal/heavy",
				"internal/software/recipe", "internal/software/recipes",
				"internal/pairclient", "internal/pairclient/pairclienttest", "internal/pairings", "internal/keyescrow", "internal/pairtoken", "internal/station", "internal/stationquery", "internal/hostwatch", "internal/areas", "internal/displayname",
				"internal/stationrun", "internal/stationrun/stationruntest", "internal/stationgate", "internal/stationorder", "internal/stationperms",
				"internal/gitrepo", "internal/hostkey", "internal/hostkey/hostkeytest", "internal/host/profile", "internal/host/programcheck", "internal/host/filecheck", "internal/host/breakin", "internal/host/breakinrun"),
			Hint: "the host service knows the wire protocol, the administrator check, the action log with its shared log views, the shared proposal store, the check of host proposals, the usage history store, " +
				"the shared notification channels with their credential store and its vault and the drop folders of the deploy instances with the reading that follows no link, the client of the root helper, the reader of the system services, the reader of the accounts, the store of the security watch, the result of the comparison of the installed programs with their packages and of the look for changed system files, the reader of the listening ports, the files the regular backup leaves, the list of the backup targets with their keys encrypted for control stations, the security assessment with the reader of the updates, the schedule of the host with its window and the line of heavy tasks for the security report, the key file of the control stations with what they may run without an approval, the client of the station runner and of the reaction to a suspicion of a break-in with its rule and setting, the encryption of backup keys to a station, the software recipes whose secret settings its vault takes, the pairing with another host and its records, the rounds that query the paired hosts with what a control station does with them, the purpose area switch, the display name of the host, the reader of Git repositories with the check of a server's host key and the profile format for the profile source, which it only reads, the assigned profiles with their comparison with the host, and nothing else of the deploy part or the command surface; " +
				"it reaches the actions of the host only through that check, never the runner",
		},
		{
			Name:  "eventdrop-knows-the-notifications-only",
			Files: archtest.Files{Under: []string{"internal/eventdrop"}, Tests: archtest.WithTests},
			Check: archtest.AllowImports("internal/notifier", "internal/formatnum", "internal/formatnum/formatnumtest", "internal/nofollow"),
			Hint:  "the drop folder is shared by a deploy instance and the host service and knows neither, so the host service can read it without the deploy part",
		},
	}
}
